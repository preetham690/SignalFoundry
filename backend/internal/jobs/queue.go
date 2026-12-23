// Package jobs implements a SQLite-persisted background job queue.
//
// Jobs survive backend restarts: state (status, progress JSON, error) is
// stored in the jobs table, and queued jobs are re-picked up on startup.
// Running jobs that died with the process are marked failed with a
// recoverable error so users can retry without rerunning everything.
package jobs

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// Status mirrors models.ScanStatus values for job records.
type Status string

const (
	Queued    Status = "queued"
	Running   Status = "running"
	Completed Status = "completed"
	Failed    Status = "failed"
	Cancelled Status = "cancelled"
)

// Runner executes a job. It must respect ctx cancellation (the RunContext's
// context) and report progress via RunContext.UpdateProgress.
type Runner interface {
	Run(rc *RunContext) error
}

// RunContext gives a Runner cancellation awareness and progress reporting.
type RunContext struct {
	JobID   int64
	ScanID  int64
	Context context.Context
	Cancel  context.CancelFunc
	// OnProgress, when set by the queue, persists each progress payload to the
	// jobs and research_scans tables so live progress polling sees current
	// data while the job is still running (not just at completion).
	OnProgress func(v any) error

	mu       sync.Mutex
	progress []byte
}

// UpdateProgress marshals a JSON progress payload (e.g. models.ScanProgress),
// keeps it in memory and persists it via OnProgress when available.
func (r *RunContext) UpdateProgress(v any) error {
	r.mu.Lock()
	data, err := json.Marshal(v)
	if err != nil {
		r.mu.Unlock()
		return err
	}
	r.progress = data
	r.mu.Unlock()
	if r.OnProgress != nil {
		if err := r.OnProgress(v); err != nil {
			return err
		}
	}
	return nil
}

// ProgressJSON returns the last progress payload.
func (r *RunContext) ProgressJSON() []byte {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.progress
}

// Job is a claimed job record.
type Job struct {
	ID     int64
	ScanID int64
	Kind   string
}

// Queue is a SQLite-backed job queue with a small worker pool.
type Queue struct {
	db      *sql.DB
	workers int
	log     *slog.Logger

	mu        sync.Mutex
	runners   map[string]Runner
	cancels   map[int64]context.CancelFunc
	startOnce sync.Once
	wg        sync.WaitGroup
	quitCh    chan struct{}
}

// NewQueue builds a queue with the given worker pool size.
func NewQueue(db *sql.DB, workers int, log *slog.Logger) *Queue {
	if workers <= 0 {
		workers = 1
	}
	return &Queue{
		db:      db,
		workers: workers,
		log:     log,
		runners: map[string]Runner{},
		cancels: map[int64]context.CancelFunc{},
		quitCh:  make(chan struct{}),
	}
}

// RegisterRunner associates a job kind with its executor.
func (q *Queue) RegisterRunner(kind string, r Runner) {
	q.mu.Lock()
	q.runners[kind] = r
	q.mu.Unlock()
}

// Enqueue persists a new queued job for a scan.
func (q *Queue) Enqueue(scanID int64, kind string) (int64, error) {
	res, err := q.db.Exec(
		`INSERT INTO jobs (scan_id, kind, status) VALUES (?, ?, 'queued')`,
		scanID, kind,
	)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	return id, err
}

// Start launches the worker pool (safe to call multiple times).
func (q *Queue) Start() {
	q.startOnce.Do(func() {
		for i := 0; i < q.workers; i++ {
			q.wg.Add(1)
			go q.workerLoop()
		}
	})
}

// Stop cancels running jobs and drains the pool.
func (q *Queue) Stop() {
	close(q.quitCh)
	q.mu.Lock()
	for _, cancel := range q.cancels {
		cancel()
	}
	q.mu.Unlock()
	q.wg.Wait()
}

// Cancel cancels a running or queued job by ID.
func (q *Queue) Cancel(id int64) error {
	q.mu.Lock()
	cancel, running := q.cancels[id]
	q.mu.Unlock()
	if running {
		cancel()
		return nil
	}
	_, err := q.db.Exec(
		`UPDATE jobs SET status='cancelled', updated_at=datetime('now') WHERE id=? AND status IN ('queued','running')`,
		id,
	)
	return err
}

func (q *Queue) workerLoop() {
	defer q.wg.Done()
	for {
		select {
		case <-q.quitCh:
			return
		default:
		}
		job, err := q.claimNext()
		if err != nil {
			q.log.Error("claim job", "error", err)
			select {
			case <-q.quitCh:
				return
			case <-time.After(2 * time.Second):
			}
			continue
		}
		if job == nil {
			select {
			case <-q.quitCh:
				return
			case <-time.After(500 * time.Millisecond):
			}
			continue
		}
		q.execute(job)
	}
}

// claimNext atomically grabs the oldest queued job.
func (q *Queue) claimNext() (*Job, error) {
	tx, err := q.db.Begin()
	if err != nil {
		return nil, err
	}
	var job Job
	err = tx.QueryRow(`
		SELECT id, scan_id, kind FROM jobs
		WHERE status = 'queued'
		ORDER BY id ASC
		LIMIT 1`).Scan(&job.ID, &job.ScanID, &job.Kind)
	if err == sql.ErrNoRows {
		_ = tx.Rollback()
		return nil, nil
	}
	if err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	if _, err := tx.Exec(
		`UPDATE jobs SET status='running', started_at=datetime('now'), updated_at=datetime('now') WHERE id=?`,
		job.ID); err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &job, nil
}

func (q *Queue) execute(job *Job) {
	ctx, cancel := context.WithCancel(context.Background())
	q.mu.Lock()
	q.cancels[job.ID] = cancel
	runner, ok := q.runners[job.Kind]
	q.mu.Unlock()

	rc := &RunContext{JobID: job.ID, ScanID: job.ScanID, Context: ctx, Cancel: cancel}
	// Live progress: every UpdateProgress mirrors the payload into the jobs
	// and research_scans tables so pollers see it while the job runs.
	rc.OnProgress = func(v any) error {
		data, err := json.Marshal(v)
		if err != nil {
			return err
		}
		if _, err := q.db.Exec(
			`UPDATE jobs SET progress_json=?, updated_at=datetime('now') WHERE id=?`,
			string(data), job.ID); err != nil {
			return err
		}
		_, err = q.db.Exec(
			`UPDATE research_scans
			 SET progress_json=?, status='running',
				started_at=COALESCE(started_at, datetime('now')), updated_at=datetime('now')
			 WHERE id=? AND status IN ('queued','running')`,
			string(data), job.ScanID)
		return err
	}
	defer func() {
		q.mu.Lock()
		delete(q.cancels, job.ID)
		q.mu.Unlock()
		cancel()
	}()

	if !ok {
		q.log.Warn("no runner for job kind", "kind", job.Kind)
		q.finish(job, Failed, "no runner registered for kind "+job.Kind, nil)
		return
	}

	err := runner.Run(rc)
	if ctx.Err() != nil {
		// Preserve the last live progress snapshot (stage checkpoints) so a
		// later retry can resume instead of refetching everything.
		q.finish(job, Cancelled, "cancelled", rc.ProgressJSON())
		return
	}
	if err != nil {
		q.finish(job, Failed, err.Error(), rc.ProgressJSON())
		return
	}
	q.finish(job, Completed, "", rc.ProgressJSON())
}

func (q *Queue) finish(job *Job, status Status, errMsg string, progress []byte) {
	if progress == nil || len(progress) == 0 {
		progress = []byte("{}")
	}
	if _, err := q.db.Exec(`
		UPDATE jobs
		SET status=?, error=?, progress_json=?, updated_at=datetime('now'), finished_at=datetime('now')
		WHERE id=?`, status, errMsg, string(progress), job.ID); err != nil {
		q.log.Error("finish job", "job", job.ID, "status", status, "error", err)
	}
	// Mirror terminal state onto the owning scan.
	if _, err := q.db.Exec(
		`UPDATE research_scans SET status=?, error_message=?, updated_at=datetime('now'),
			completed_at = CASE WHEN ? IN ('completed','failed','cancelled') THEN datetime('now') ELSE completed_at END
		 WHERE id=?`, status, errMsg, status, job.ScanID); err != nil {
		q.log.Error("mirror scan status", "scan", job.ScanID, "error", err)
	}
	q.log.Info("job finished", "job", job.ID, "scan", job.ScanID, "kind", job.Kind, "status", status)
}

// RecoverRunning marks jobs stuck in 'running' from a previous process as
// failed so the user can retry without rerunning the whole GitHub scan.
// It also updates the corresponding research_scans records to 'failed' with
// a meaningful error message, preserving all collected GitHub data.
func (q *Queue) RecoverRunning() (int64, error) {
	// First, get the scan IDs of running jobs so we can update scans too.
	rows, err := q.db.Query(`SELECT id, scan_id FROM jobs WHERE status='running'`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	type jobInfo struct {
		id     int64
		scanID int64
	}
	var jobs []jobInfo
	for rows.Next() {
		var j jobInfo
		if err := rows.Scan(&j.id, &j.scanID); err != nil {
			return 0, err
		}
		jobs = append(jobs, j)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	if len(jobs) == 0 {
		return 0, nil
	}

	// Update jobs and scans in a transaction for consistency.
	tx, err := q.db.Begin()
	if err != nil {
		return 0, err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	// Update jobs.
	jobIDs := make([]string, len(jobs))
	scanIDs := make(map[int64]bool)
	for i, j := range jobs {
		jobIDs[i] = fmt.Sprintf("%d", j.id)
		scanIDs[j.scanID] = true
	}

	jobIDList := strings.Join(jobIDs, ",")
	_, err = tx.Exec(fmt.Sprintf(`
		UPDATE jobs
		SET status='failed',
			error='SERVER_RESTART_INTERRUPTED: Interrupted by backend restart; retry to continue.',
			updated_at=datetime('now'),
			finished_at=datetime('now')
		WHERE id IN (%s)`, jobIDList))
	if err != nil {
		return 0, err
	}

	// Update corresponding research_scans.
	for scanID := range scanIDs {
		_, err = tx.Exec(`
			UPDATE research_scans
			SET status='failed',
				error_message='SERVER_RESTART_INTERRUPTED: Job interrupted by backend restart; collected data preserved.',
				updated_at=datetime('now'),
				completed_at=datetime('now')
			WHERE id=? AND status IN ('queued','running')`, scanID)
		if err != nil {
			return 0, err
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}

	fmt.Printf("jobs: recovered %d interrupted job(s) as failed, updated %d scan(s)\n", len(jobs), len(scanIDs))
	return int64(len(jobs)), nil
}

// ProgressForScan returns the most recent job's status and progress for a scan.
func ProgressForScan(db *sql.DB, scanID int64) (Status, []byte, error) {
	var s Status
	var p string
	err := db.QueryRow(`
		SELECT status, progress_json FROM jobs WHERE scan_id=? ORDER BY id DESC LIMIT 1`,
		scanID).Scan(&s, &p)
	if err == sql.ErrNoRows {
		return "", []byte("{}"), nil
	}
	return s, []byte(p), err
}

// LatestJobForScan returns the newest job ID for a scan, or 0 if none.
func LatestJobForScan(db *sql.DB, scanID int64) (int64, error) {
	var id int64
	err := db.QueryRow(`SELECT id FROM jobs WHERE scan_id=? ORDER BY id DESC LIMIT 1`, scanID).Scan(&id)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return id, err
}
