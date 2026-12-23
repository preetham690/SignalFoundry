// Package jobs implements a SQLite-persisted background job queue.
package jobs

import (
	"database/sql"
	"log/slog"
	"testing"

	_ "modernc.org/sqlite"
)

// TestRecoverRunning_NoRunningJobs verifies recovery is a no-op when no running jobs exist.
func TestRecoverRunning_NoRunningJobs(t *testing.T) {
	db, err := sql.Open("sqlite", "file:test_recover_none?mode=memory&cache=shared")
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

	createScan(t, db, "Scan 1", "completed")
	createScan(t, db, "Scan 2", "queued")

	q := NewQueue(db, 1, slog.Default())
	recovered, err := q.RecoverRunning()
	if err != nil {
		t.Fatalf("RecoverRunning failed: %v", err)
	}
	if recovered != 0 {
		t.Errorf("expected 0 recovered jobs, got %d", recovered)
	}
}