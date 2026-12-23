// Package jobs implements a SQLite-persisted background job queue.
package jobs

import (
	"database/sql"
	"log/slog"
	"testing"

	_ "modernc.org/sqlite"
)

// TestRecoverRunning verifies that interrupted jobs and their scans
// are both marked as failed with meaningful error messages.
func TestRecoverRunning(t *testing.T) {
	db, err := sql.Open("sqlite", "file:test_recover?mode=memory&cache=shared")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	// Apply schema.
	schema := `
	PRAGMA foreign_keys = ON;
	CREATE TABLE research_scans (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		objective TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued','running','completed','failed','cancelled')),
		progress_json TEXT NOT NULL DEFAULT '{}',
		error_message TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL DEFAULT (datetime('now')),
		updated_at TEXT NOT NULL DEFAULT (datetime('now')),
		started_at TEXT,
		completed_at TEXT
	);
	CREATE TABLE jobs (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		scan_id INTEGER NOT NULL REFERENCES research_scans(id) ON DELETE CASCADE,
		kind TEXT NOT NULL,
		status TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued','running','completed','failed','cancelled')),
		progress_json TEXT NOT NULL DEFAULT '{}',
		error TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL DEFAULT (datetime('now')),
		updated_at TEXT NOT NULL DEFAULT (datetime('now')),
		started_at TEXT,
		finished_at TEXT
	);
	`
	if _, err := db.Exec(schema); err != nil {
		t.Fatalf("apply schema: %v", err)
	}

	// Create test scans.
	scan1ID := createScan(t, db, "Scan 1", "running")
	scan2ID := createScan(t, db, "Scan 2", "running")
	scan3ID := createScan(t, db, "Scan 3", "completed") // Should not be affected

	// Create running jobs for scan1 and scan2.
	job1ID := createJob(t, db, scan1ID, "research", "running")
	job2ID := createJob(t, db, scan2ID, "research", "running")
	createJob(t, db, scan3ID, "research", "completed") // Completed job, should not be affected

	q := NewQueue(db, 1, slog.Default())

	// Run recovery.
	recovered, err := q.RecoverRunning()
	if err != nil {
		t.Fatalf("RecoverRunning failed: %v", err)
	}
	if recovered != 2 {
		t.Errorf("expected 2 recovered jobs, got %d", recovered)
	}

	// Verify jobs are marked failed with correct error.
	for _, jobID := range []int64{job1ID, job2ID} {
		var status, errorMsg string
		err := db.QueryRow(`SELECT status, error FROM jobs WHERE id=?`, jobID).Scan(&status, &errorMsg)
		if err != nil {
			t.Fatalf("query job %d: %v", jobID, err)
		}
		if status != "failed" {
			t.Errorf("job %d: expected status 'failed', got %q", jobID, status)
		}
		if errorMsg != "SERVER_RESTART_INTERRUPTED: Interrupted by backend restart; retry to continue." {
			t.Errorf("job %d: unexpected error message: %q", jobID, errorMsg)
		}
	}

	// Verify scans are marked failed with correct error.
	for _, scanID := range []int64{scan1ID, scan2ID} {
		var status, errorMsg string
		err := db.QueryRow(`SELECT status, error_message FROM research_scans WHERE id=?`, scanID).Scan(&status, &errorMsg)
		if err != nil {
			t.Fatalf("query scan %d: %v", scanID, err)
		}
		if status != "failed" {
			t.Errorf("scan %d: expected status 'failed', got %q", scanID, status)
		}
		if errorMsg != "SERVER_RESTART_INTERRUPTED: Job interrupted by backend restart; collected data preserved." {
			t.Errorf("scan %d: unexpected error message: %q", scanID, errorMsg)
		}
	}

	// Verify scan3 (completed) is unchanged.
	var status3 string
	err = db.QueryRow(`SELECT status FROM research_scans WHERE id=?`, scan3ID).Scan(&status3)
	if err != nil {
		t.Fatalf("query scan 3: %v", err)
	}
	if status3 != "completed" {
		t.Errorf("scan 3: expected status 'completed', got %q", status3)
	}
}