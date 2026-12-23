// Package jobs implements a SQLite-persisted background job queue.
package jobs

import (
	"database/sql"
	"log/slog"
	"testing"

	_ "modernc.org/sqlite"
)

// TestJobFinishUpdatesScan verifies that job completion updates the scan status.
func TestJobFinishUpdatesScan(t *testing.T) {
	db, err := sql.Open("sqlite", "file:test_finish?mode=memory&cache=shared")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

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

	scanID := createScan(t, db, "Test Scan", "running")
	jobID := createJob(t, db, scanID, "research", "running")

	q := NewQueue(db, 1, slog.Default())

	// Simulate job completion by calling finish directly.
	job := &Job{ID: jobID, ScanID: scanID, Kind: "research"}
	q.finish(job, Completed, "", []byte(`{"phase":"complete"}`))

	// Verify scan is updated to completed.
	var status, errorMsg string
	err = db.QueryRow(`SELECT status, error_message FROM research_scans WHERE id=?`, scanID).Scan(&status, &errorMsg)
	if err != nil {
		t.Fatalf("query scan: %v", err)
	}
	if status != "completed" {
		t.Errorf("expected scan status 'completed', got %q", status)
	}
	if errorMsg != "" {
		t.Errorf("expected empty error_message, got %q", errorMsg)
	}

	// Verify job is completed.
	var jobStatus string
	err = db.QueryRow(`SELECT status FROM jobs WHERE id=?`, jobID).Scan(&jobStatus)
	if err != nil {
		t.Fatalf("query job: %v", err)
	}
	if jobStatus != "completed" {
		t.Errorf("expected job status 'completed', got %q", jobStatus)
	}
}

// TestJobFinishFailedUpdatesScan verifies that job failure updates the scan status.
func TestJobFinishFailedUpdatesScan(t *testing.T) {
	db, err := sql.Open("sqlite", "file:test_finish_failed?mode=memory&cache=shared")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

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

	scanID := createScan(t, db, "Test Scan", "running")
	jobID := createJob(t, db, scanID, "research", "running")

	q := NewQueue(db, 1, slog.Default())
	job := &Job{ID: jobID, ScanID: scanID, Kind: "research"}
	q.finish(job, Failed, "some error", []byte(`{"phase":"failed"}`))

	var status, errorMsg string
	err = db.QueryRow(`SELECT status, error_message FROM research_scans WHERE id=?`, scanID).Scan(&status, &errorMsg)
	if err != nil {
		t.Fatalf("query scan: %v", err)
	}
	if status != "failed" {
		t.Errorf("expected scan status 'failed', got %q", status)
	}
	if errorMsg != "some error" {
		t.Errorf("expected error_message 'some error', got %q", errorMsg)
	}
}

// Helper functions.
func createScan(t *testing.T, db *sql.DB, name, status string) int64 {
	res, err := db.Exec(`INSERT INTO research_scans (name, objective, status) VALUES (?, ?, ?)`, name, "test objective", status)
	if err != nil {
		t.Fatalf("create scan: %v", err)
	}
	id, _ := res.LastInsertId()
	return id
}

func createJob(t *testing.T, db *sql.DB, scanID int64, kind, status string) int64 {
	res, err := db.Exec(`INSERT INTO jobs (scan_id, kind, status) VALUES (?, ?, ?)`, scanID, kind, status)
	if err != nil {
		t.Fatalf("create job: %v", err)
	}
	id, _ := res.LastInsertId()
	return id
}