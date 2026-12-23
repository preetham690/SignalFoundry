// Package research implements the real GitHub research pipeline runner.
package research

import (
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"
)

// testDB wraps a sql.DB for testing.
type testDB struct {
	*sql.DB
}

// openTestDB creates an in-memory SQLite database with the required schema.
func openTestDB() (*testDB, error) {
	db, err := sql.Open("sqlite", "file:test_research?mode=memory&cache=shared")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)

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
	CREATE TABLE repositories (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		scan_id INTEGER NOT NULL,
		github_id INTEGER NOT NULL,
		full_name TEXT NOT NULL,
		url TEXT NOT NULL,
		description TEXT NOT NULL DEFAULT '',
		language TEXT NOT NULL DEFAULT '',
		stars INTEGER NOT NULL DEFAULT 0,
		forks INTEGER NOT NULL DEFAULT 0,
		open_issues INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		default_branch TEXT NOT NULL DEFAULT '',
		license_spdx TEXT NOT NULL DEFAULT '',
		license_name TEXT NOT NULL DEFAULT '',
		readme TEXT NOT NULL DEFAULT '',
		readme_fetched INTEGER NOT NULL DEFAULT 0,
		fetch_error TEXT NOT NULL DEFAULT '',
		discovered_at TEXT NOT NULL DEFAULT (datetime('now')),
		UNIQUE (scan_id, github_id)
	);
	CREATE TABLE issues (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		scan_id INTEGER NOT NULL,
		repository_id INTEGER NOT NULL,
		github_id INTEGER NOT NULL,
		number INTEGER NOT NULL,
		title TEXT NOT NULL,
		body TEXT NOT NULL DEFAULT '',
		url TEXT NOT NULL,
		labels TEXT NOT NULL DEFAULT '[]',
		state TEXT NOT NULL,
		author_login TEXT NOT NULL DEFAULT '',
		is_pull_request INTEGER NOT NULL DEFAULT 0,
		comments_count INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		fetch_error TEXT NOT NULL DEFAULT '',
		discovered_at TEXT NOT NULL DEFAULT (datetime('now')),
		UNIQUE (repository_id, number)
	);
	CREATE TABLE evidence (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		scan_id INTEGER NOT NULL,
		repository_id INTEGER,
		issue_id INTEGER,
		source_type TEXT NOT NULL,
		source_url TEXT NOT NULL,
		title TEXT NOT NULL DEFAULT '',
		content TEXT NOT NULL,
		author TEXT NOT NULL DEFAULT '',
		engagement INTEGER NOT NULL DEFAULT 0,
		extracted_problem TEXT NOT NULL DEFAULT '',
		classification TEXT NOT NULL DEFAULT 'other',
		confidence REAL NOT NULL DEFAULT 0.5,
		source_created_at TEXT NOT NULL,
		source_updated_at TEXT NOT NULL,
		created_at TEXT NOT NULL DEFAULT (datetime('now')),
		UNIQUE (scan_id, source_url)
	);
	CREATE TABLE problem_clusters (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		scan_id INTEGER NOT NULL,
		title TEXT NOT NULL,
		description TEXT NOT NULL DEFAULT '',
		evidence_count INTEGER NOT NULL DEFAULT 0,
		raw_json TEXT NOT NULL DEFAULT '{}',
		created_at TEXT NOT NULL DEFAULT (datetime('now')),
		updated_at TEXT NOT NULL DEFAULT (datetime('now'))
	);
	`
	if _, err := db.Exec(schema); err != nil {
		return nil, err
	}

	// Create a test scan.
	if _, err := db.Exec(`INSERT INTO research_scans (name, objective, status) VALUES ('Test', 'test', 'completed')`); err != nil {
		return nil, err
	}

	return &testDB{db}, nil
}

// createTestEvidence inserts a test evidence record and returns its ID.
func createTestEvidence(t *testing.T, db *testDB, id int, repo, author, classification, url string) int64 {
	t.Helper()
	res, err := db.Exec(`
		INSERT INTO evidence (scan_id, repository_id, issue_id, source_type, source_url,
			title, content, author, engagement, extracted_problem, classification,
			confidence, source_created_at, source_updated_at)
		VALUES (1, ?, ?, 'issue', ?, ?, ?, ?, 1, 'test problem', ?, 0.5, '2023-01-01', '2023-01-01')`,
		repo, nil, url, "Test", "Test", author, classification)
	if err != nil {
		t.Fatalf("create evidence: %v", err)
	}
	evtID, _ := res.LastInsertId()
	return evtID
}