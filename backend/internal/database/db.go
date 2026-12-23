// Package database provides the SQLite connection and versioned migrations.
package database

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

// Open opens (creating if necessary) the SQLite database at path, enables
// WAL mode and foreign keys, and applies all pending versioned migrations.
func Open(path string) (*sql.DB, error) {
	if path != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, fmt.Errorf("create database dir: %w", err)
		}
	}
	dsn := path
	if path == ":memory:" {
		dsn = "file:signalfoundry?mode=memory&cache=shared"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(4) // Allow concurrent reads; writes serialize via WAL

	pragmas := []string{
		"PRAGMA journal_mode=WAL;",
		"PRAGMA foreign_keys=ON;",
		"PRAGMA busy_timeout=5000;",
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("apply pragma: %w", err)
		}
	}
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}
	if err := migrate(db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

// migrate applies embedded versioned migration files that have not yet run.
func migrate(db *sql.DB) error {
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS migrations (
			version INTEGER PRIMARY KEY,
			name TEXT NOT NULL,
			applied_at TEXT NOT NULL DEFAULT (datetime('now'))
		)`); err != nil {
		return fmt.Errorf("create migrations table: %w", err)
	}

	seen := map[int]bool{}
	rows, err := db.Query(`SELECT version FROM migrations`)
	if err != nil {
		return fmt.Errorf("list migrations: %w", err)
	}
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			_ = rows.Close()
			return fmt.Errorf("scan migrations: %w", err)
		}
		seen[v] = true
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("iterate migrations: %w", err)
	}
	if err := rows.Close(); err != nil {
		return err
	}

	files, err := migrationFiles()
	if err != nil {
		return err
	}
	for _, f := range files {
		if seen[f.version] {
			continue
		}
		if err := applyMigration(db, f.version, f.name, f.sql); err != nil {
			return err
		}
	}
	return nil
}

type migrationFile struct {
	version int
	name    string
	sql     string
}

// applyMigration runs one migration file inside a transaction. Multi-statement
// files are split on semicolons at statement ends.
func applyMigration(db *sql.DB, version int, name, script string) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	stmts := strings.Split(script, ";\n")
	var applied bool
	for i, s := range stmts {
		stmt := strings.TrimSpace(s)
		if stmt == "" {
			continue
		}
		if i == len(stmts)-1 && !strings.HasSuffix(strings.TrimSpace(script), ";") {
			stmt = strings.TrimSuffix(stmt, ";")
		}
		if _, err := tx.Exec(stmt); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migration %d (%s): %w", version, name, err)
		}
		applied = true
	}
	if applied {
		if _, err := tx.Exec(`INSERT INTO migrations (version, name) VALUES (?, ?)`, version, name); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("record migration %d: %w", version, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit migration %d: %w", version, err)
	}
	return nil
}
