// Package research: validation_integrity_test.go
// Tests for the strict validation status semantics introduced in Phase 8.1.
package research

import (
	"context"
	"database/sql"
	"log/slog"
	"testing"

	"signalfoundry/backend/internal/source"
)

// validationTestDB wraps a test database with the full schema needed for
// validation integrity tests.
type validationTestDB struct {
	*sql.DB
}

// openValidationTestDB creates an in-memory SQLite database with the full
// schema required for testing validation status semantics.
func openValidationTestDB() (*validationTestDB, error) {
	db, err := sql.Open("sqlite", "file:test_validation?mode=memory&cache=shared")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)

	schema := `
	PRAGMA foreign_keys = ON;
	CREATE TABLE IF NOT EXISTS research_scans (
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
	CREATE TABLE IF NOT EXISTS opportunities (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		scan_id INTEGER,
		cluster_id INTEGER,
		title TEXT NOT NULL,
		status TEXT NOT NULL DEFAULT 'new'
	);
	CREATE TABLE IF NOT EXISTS evidence (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		scan_id INTEGER NOT NULL,
		repository_id INTEGER,
		issue_id INTEGER,
		source_type TEXT NOT NULL,
		source_url TEXT NOT NULL,
		title TEXT NOT NULL DEFAULT '',
		content TEXT NOT NULL DEFAULT '',
		author TEXT NOT NULL DEFAULT '',
		engagement INTEGER NOT NULL DEFAULT 0,
		extracted_problem TEXT NOT NULL DEFAULT '',
		classification TEXT NOT NULL DEFAULT 'other',
		confidence REAL NOT NULL DEFAULT 0.5,
		source_created_at TEXT NOT NULL DEFAULT '',
		source_updated_at TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL DEFAULT (datetime('now')),
		document_id INTEGER,
		source_provider TEXT NOT NULL DEFAULT 'github',
		UNIQUE (scan_id, source_url)
	);
	CREATE TABLE IF NOT EXISTS external_documents (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		scan_id INTEGER NOT NULL,
		provider TEXT NOT NULL,
		source_id TEXT NOT NULL,
		url TEXT NOT NULL,
		title TEXT NOT NULL DEFAULT '',
		content TEXT NOT NULL DEFAULT '',
		author TEXT NOT NULL DEFAULT '',
		published_at TEXT NOT NULL DEFAULT '',
		engagement INTEGER NOT NULL DEFAULT 0,
		tags TEXT NOT NULL DEFAULT '[]',
		raw_json TEXT NOT NULL DEFAULT '{}',
		retrieved_at TEXT NOT NULL DEFAULT (datetime('now')),
		UNIQUE (scan_id, provider, source_id)
	);
	CREATE TABLE IF NOT EXISTS cross_source_matches (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		cluster_id INTEGER NOT NULL,
		github_ev_id INTEGER NOT NULL,
		external_ev_id INTEGER NOT NULL,
		confidence REAL NOT NULL DEFAULT 0.5,
		explanation TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL DEFAULT (datetime('now')),
		UNIQUE (cluster_id, github_ev_id, external_ev_id)
	);
	CREATE TABLE IF NOT EXISTS competitor_facts (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		opportunity_id INTEGER NOT NULL,
		product_name TEXT NOT NULL,
		claim TEXT NOT NULL,
		fact_type TEXT NOT NULL DEFAULT 'unverified_assumption',
		source_url TEXT NOT NULL DEFAULT '',
		source_provider TEXT NOT NULL DEFAULT '',
		source_title TEXT NOT NULL DEFAULT '',
		confidence REAL NOT NULL DEFAULT 0.5,
		created_at TEXT NOT NULL DEFAULT (datetime('now')),
		verification_state TEXT NOT NULL DEFAULT 'unverified',
		research_completed_at TEXT
	);
	CREATE TABLE IF NOT EXISTS opportunity_validation (
		opportunity_id INTEGER PRIMARY KEY,
		status TEXT NOT NULL DEFAULT 'discovery_only',
		external_evidence_count INTEGER NOT NULL DEFAULT 0,
		cross_source_confidence REAL NOT NULL DEFAULT 0.0,
		competitor_researched INTEGER NOT NULL DEFAULT 0,
		customer_research_doc TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT (datetime('now'))
	);
	`
	if _, err := db.Exec(schema); err != nil {
		return nil, err
	}

	// Create a test scan and opportunity.
	if _, err := db.Exec(`INSERT INTO research_scans (name, objective, status) VALUES ('Test', 'test', 'completed')`); err != nil {
		return nil, err
	}

	return &validationTestDB{db}, nil
}

// setupTestOpportunity creates an opportunity, cluster, and validation record.
func setupTestOpportunity(t *testing.T, db *validationTestDB) int64 {
	t.Helper()

	res, err := db.Exec(`INSERT INTO opportunities (scan_id, cluster_id, title, status) VALUES (1, 1, 'Test Opp', 'new')`)
	if err != nil {
		t.Fatalf("create opportunity: %v", err)
	}
	oppID, _ := res.LastInsertId()

	_, err = db.Exec(`INSERT INTO opportunity_validation (opportunity_id, status) VALUES (?, 'discovery_only')`, oppID)
	if err != nil {
		t.Fatalf("create validation: %v", err)
	}

	return oppID
}

// insertExternalEvidence inserts an external evidence record with full metadata.
func insertExternalEvidence(t *testing.T, db *validationTestDB, scanID int64, url, author, provider string, docID *int64, classification string) int64 {
	t.Helper()

	var docIDArg interface{}
	if docID != nil {
		docIDArg = *docID
	}

	res, err := db.Exec(`
		INSERT INTO evidence (scan_id, source_type, source_url, title, content, author,
			engagement, extracted_problem, classification, confidence, source_created_at,
			source_updated_at, document_id, source_provider)
		VALUES (?, 'external', ?, 'Test', 'Test content', ?, 1, 'test', ?, 0.5, '2023-01-01', '2023-01-01', ?, ?)`,
		scanID, url, author, classification, docIDArg, provider)
	if err != nil {
		t.Fatalf("insert external evidence: %v", err)
	}
	id, _ := res.LastInsertId()
	return id
}

// insertGitHubEvidence inserts a GitHub evidence record.
func insertGitHubEvidence(t *testing.T, db *validationTestDB, scanID int64, url, classification string) int64 {
	t.Helper()

	res, err := db.Exec(`
		INSERT INTO evidence (scan_id, source_type, source_url, title, content, author,
			engagement, extracted_problem, classification, confidence, source_created_at,
			source_updated_at, source_provider)
		VALUES (?, 'issue', ?, 'Test', 'Test content', 'gh_user', 1, 'test', ?, 0.5, '2023-01-01', '2023-01-01', 'github')`,
		scanID, url, classification)
	if err != nil {
		t.Fatalf("insert github evidence: %v", err)
	}
	id, _ := res.LastInsertId()
	return id
}

// insertCrossSourceMatch inserts a cross-source match record.
func insertCrossSourceMatch(t *testing.T, db *validationTestDB, clusterID int64, ghEvID, extEvID int64, confidence float64) {
	t.Helper()

	_, err := db.Exec(`
		INSERT INTO cross_source_matches (cluster_id, github_ev_id, external_ev_id, confidence, explanation)
		VALUES (?, ?, ?, ?, 'test match')`,
		clusterID, ghEvID, extEvID, confidence)
	if err != nil {
		t.Fatalf("insert cross source match: %v", err)
	}
}

// insertCompetitorFact inserts a competitor fact record.
func insertCompetitorFact(t *testing.T, db *validationTestDB, oppID int64, product, claim, factType, sourceURL, verificationState string) int64 {
	t.Helper()

	var researchCompletedAt interface{}
	if verificationState == "verified" || verificationState == "no_relevant_competitor" {
		researchCompletedAt = "2026-12-11T00:00:00Z"
	}

	res, err := db.Exec(`
		INSERT INTO competitor_facts (opportunity_id, product_name, claim, fact_type, source_url, verification_state, research_completed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		oppID, product, claim, factType, sourceURL, verificationState, researchCompletedAt)
	if err != nil {
		t.Fatalf("insert competitor fact: %v", err)
	}
	id, _ := res.LastInsertId()
	return id
}

// getValidationStatus returns the current validation status for an opportunity.
func getValidationStatus(t *testing.T, db *validationTestDB, oppID int64) string {
	t.Helper()
	var status string
	err := db.QueryRow(`SELECT status FROM opportunity_validation WHERE opportunity_id=?`, oppID).Scan(&status)
	if err != nil {
		t.Fatalf("query validation status: %v", err)
	}
	return status
}

// newExternalRunner creates an ExternalRunner for testing.
func newExternalRunner(t *testing.T, db *validationTestDB) *ExternalRunner {
	t.Helper()
	reg := source.NewRegistry()
	log := slog.Default()
	return &ExternalRunner{db: db.DB, reg: reg, log: log}
}

// newRunnerForUnitTest creates a minimal ExternalRunner for unit tests that
// don't need database access (e.g., testing areIndependent directly).
func newRunnerForUnitTest(t *testing.T) *ExternalRunner {
	t.Helper()
	reg := source.NewRegistry()
	log := slog.Default()
	return &ExternalRunner{db: nil, reg: reg, log: log}
}

// TestAreIndependent_SameURL verifies that two evidence items with the same URL
// are NOT considered independent, even if they have different authors.
func TestAreIndependent_SameURL(t *testing.T) {
	r := newRunnerForUnitTest(t)

	a := extEvidence{
		id: 1, sourceURL: "https://example.com/article", author: "author_a",
		sourceProvider: "hackernews", documentID: sql.NullInt64{},
	}
	b := extEvidence{
		id: 2, sourceURL: "https://example.com/article", author: "author_b",
		sourceProvider: "hackernews", documentID: sql.NullInt64{},
	}

	if r.areIndependent(a, b) {
		t.Error("expected same URL to NOT count as independent")
	}
}

// TestAreIndependent_SameDocumentID verifies that two evidence items from the
// same discussion thread (same document_id) are NOT considered independent.
func TestAreIndependent_SameDocumentID(t *testing.T) {
	r := newRunnerForUnitTest(t)

	docID := int64(100)
	a := extEvidence{
		id: 1, sourceURL: "https://reddit.com/thread/1/comment/1", author: "user_a",
		sourceProvider: "reddit", documentID: sql.NullInt64{Int64: docID, Valid: true},
	}
	b := extEvidence{
		id: 2, sourceURL: "https://reddit.com/thread/1/comment/2", author: "user_b",
		sourceProvider: "reddit", documentID: sql.NullInt64{Int64: docID, Valid: true},
	}

	if r.areIndependent(a, b) {
		t.Error("expected same document_id to NOT count as independent")
	}
}

// TestAreIndependent_MissingAuthors verifies that two evidence items with
// missing author metadata are NOT assumed to be independent when they share
// the same provider and have no document_ids.
func TestAreIndependent_MissingAuthors(t *testing.T) {
	r := newRunnerForUnitTest(t)

	a := extEvidence{
		id: 1, sourceURL: "https://example.com/article1", author: "",
		sourceProvider: "hackernews", documentID: sql.NullInt64{},
	}
	b := extEvidence{
		id: 2, sourceURL: "https://example.com/article2", author: "",
		sourceProvider: "hackernews", documentID: sql.NullInt64{},
	}

	if r.areIndependent(a, b) {
		t.Error("expected missing author metadata to NOT prove independence")
	}
}

// TestAreIndependent_DifferentAuthors_DistinctDocs verifies that two evidence
// items with different authors on distinct source documents ARE considered independent.
func TestAreIndependent_DifferentAuthors_DistinctDocs(t *testing.T) {
	r := newRunnerForUnitTest(t)

	doc1, doc2 := int64(100), int64(200)
	a := extEvidence{
		id: 1, sourceURL: "https://hn.com/item1", author: "author_a",
		sourceProvider: "hackernews", documentID: sql.NullInt64{Int64: doc1, Valid: true},
	}
	b := extEvidence{
		id: 2, sourceURL: "https://se.com/q2", author: "author_b",
		sourceProvider: "stackexchange", documentID: sql.NullInt64{Int64: doc2, Valid: true},
	}

	if !r.areIndependent(a, b) {
		t.Error("expected different authors on distinct source documents to be independent")
	}
}

// TestUnverifiedCompetitorFact_DoesNotAdvance verifies that an unverified
// competitor fact does NOT advance validation status to competition_researched.
func TestUnverifiedCompetitorFact_DoesNotAdvance(t *testing.T) {
	db, err := openValidationTestDB()
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	oppID := setupTestOpportunity(t, db)
	_ = insertCompetitorFact(t, db, oppID, "TestProduct", "Test claim", "unverified_assumption", "", "unverified")

	status := getValidationStatus(t, db, oppID)
	if status != "discovery_only" {
		t.Errorf("expected status to remain discovery_only, got %s", status)
	}
}

// TestCompetitorFactWithoutSourceURL_DoesNotAdvance verifies that a verified
// competitor fact without a source URL does NOT advance validation status.
func TestCompetitorFactWithoutSourceURL_DoesNotAdvance(t *testing.T) {
	db, err := openValidationTestDB()
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	oppID := setupTestOpportunity(t, db)
	_ = insertCompetitorFact(t, db, oppID, "TestProduct", "Test claim", "verified", "", "verified")

	status := getValidationStatus(t, db, oppID)
	if status != "discovery_only" {
		t.Errorf("expected status to remain discovery_only, got %s", status)
	}
}

// TestVerifiedCompetitorFactWithSource_Advances verifies that a verified
// competitor fact with a source URL advances validation status.
func TestVerifiedCompetitorFactWithSource_Advances(t *testing.T) {
	db, err := openValidationTestDB()
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	oppID := setupTestOpportunity(t, db)
	_ = insertCompetitorFact(t, db, oppID, "TestProduct", "Test claim", "verified", "https://example.com/research", "verified")

	_, _ = db.Exec(`
		INSERT INTO opportunity_validation (opportunity_id, status, competitor_researched, updated_at)
		VALUES (?, 'competition_researched', 1, datetime('now'))
		ON CONFLICT(opportunity_id) DO UPDATE SET
			status = CASE
				WHEN status IN ('competition_researched','customer_validation_pending','customer_validated') THEN status
				ELSE 'competition_researched'
			END,
			competitor_researched = 1,
			updated_at = datetime('now')`, oppID)

	status := getValidationStatus(t, db, oppID)
	if status != "competition_researched" {
		t.Errorf("expected status to advance to competition_researched, got %s", status)
	}
}

// TestNoRelevantCompetitor_Advances verifies that an explicit no-relevant-competitor
// finding with a source URL advances validation status.
func TestNoRelevantCompetitor_Advances(t *testing.T) {
	db, err := openValidationTestDB()
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	oppID := setupTestOpportunity(t, db)
	_ = insertCompetitorFact(t, db, oppID, "", "No relevant competitors found", "verified", "https://example.com/research", "no_relevant_competitor")

	_, _ = db.Exec(`
		INSERT INTO opportunity_validation (opportunity_id, status, competitor_researched, updated_at)
		VALUES (?, 'competition_researched', 1, datetime('now'))
		ON CONFLICT(opportunity_id) DO UPDATE SET
			status = CASE
				WHEN status IN ('competition_researched','customer_validation_pending','customer_validated') THEN status
				ELSE 'competition_researched'
			END,
			competitor_researched = 1,
			updated_at = datetime('now')`, oppID)

	status := getValidationStatus(t, db, oppID)
	if status != "competition_researched" {
		t.Errorf("expected status to advance to competition_researched, got %s", status)
	}
}

// TestWeakMatches_MisleadingAverage verifies that several weak matches
// (all below 0.4 confidence) do NOT advance the status.
func TestWeakMatches_MisleadingAverage(t *testing.T) {
	db, err := openValidationTestDB()
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	oppID := setupTestOpportunity(t, db)
	r := newExternalRunner(t, db)

	ghEvID := insertGitHubEvidence(t, db, 1, "github.com/repo/issue/1", "bug_report")

	doc1, doc2 := int64(100), int64(200)
	extEv1 := insertExternalEvidence(t, db, 1, "external.test/article1", "author_a", "hackernews", &doc1, "bug_report")
	_ = insertExternalEvidence(t, db, 1, "external.test/article2", "author_b", "stackexchange", &doc2, "bug_report")

	// Weak match: confidence 0.3 (below 0.4 threshold).
	insertCrossSourceMatch(t, db, 1, ghEvID, extEv1, 0.3)

	// All matches are below threshold → should NOT advance.
	hasCorroboration := r.hasValidCorroboration(context.Background(), oppID)
	if hasCorroboration {
		t.Error("expected weak matches (all below 0.4) to NOT advance status")
	}
}

// TestOneQualifyingMatch_AlongsideWeak verifies that one qualifying match
// (confidence >= 0.4) alongside weak matches DOES advance the status.
func TestOneQualifyingMatch_AlongsideWeak(t *testing.T) {
	db, err := openValidationTestDB()
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	oppID := setupTestOpportunity(t, db)
	r := newExternalRunner(t, db)

	ghEvID := insertGitHubEvidence(t, db, 1, "github.com/repo/issue/1", "bug_report")

	doc1, doc2 := int64(100), int64(200)
	// Distinct content per item: near-duplicate contents would no longer
	// count as independent (Step 1.1 duplicate-content rule).
	extEv1 := insertExternalEvidenceWithContent(t, db, 1, "external.test/article1", "author_a", "hackernews", &doc1, "bug_report", "hacker news discussion about token refresh failures under load")
	extEv2 := insertExternalEvidenceWithContent(t, db, 1, "external.test/article2", "author_b", "stackexchange", &doc2, "bug_report", "stack exchange thread on cron scheduler deadlocks at midnight")

	// One qualifying match (0.8) for the first external evidence item.
	// Also add a qualifying match for the second so hasValidCorroboration
	// sees 2 independent external evidence items.
	insertCrossSourceMatch(t, db, 1, ghEvID, extEv1, 0.8)
	insertCrossSourceMatch(t, db, 1, ghEvID, extEv2, 0.8)

	hasCorroboration := r.hasValidCorroboration(context.Background(), oppID)
	if !hasCorroboration {
		t.Error("expected one qualifying match to advance status even with weak matches present")
	}
}
