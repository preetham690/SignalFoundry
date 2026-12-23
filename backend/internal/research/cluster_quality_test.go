// Package research implements the real GitHub research pipeline runner.
package research

import (
	"testing"
)

// TestEvaluateSingleCluster_NoEvidence verifies that clusters with no evidence
// get a low quality score.
func TestEvaluateSingleCluster_NoEvidence(t *testing.T) {
	// Create a minimal in-memory DB with required tables.
	db, cleanup := setupTestDB(t)
	defer cleanup()

	r := NewRunner(db.DB, nil, nil, 0, nil)

	cluster := clusterEvalRow{
		ID:          1,
		Title:       "Test Cluster",
		Description: "Test description",
		RawJSON:     `{"evidence_ids": []}`,
	}

	summary, err := r.evaluateSingleCluster(nil, 1, cluster)
	if err != nil {
		t.Fatalf("evaluateSingleCluster failed: %v", err)
	}
	if summary.QualityScore != 0 {
		t.Errorf("expected quality score 0 for no evidence, got %f", summary.QualityScore)
	}
}

// TestEvaluateSingleCluster_SingleRepo verifies single-repo clusters get flagged.
func TestEvaluateSingleCluster_SingleRepo(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	r := NewRunner(db.DB, nil, nil, 0, nil)

	// Create test data.
	createTestEvidence(t, db, 1, "repo1", "author1", "bug_report", "url1")
	createTestEvidence(t, db, 2, "repo1", "author2", "bug_report", "url2")

	cluster := clusterEvalRow{
		ID:          1,
		Title:       "Test Cluster",
		Description: "Test description",
		RawJSON:     `{"evidence_ids": [1, 2]}`,
	}

	summary, err := r.evaluateSingleCluster(nil, 1, cluster)
	if err != nil {
		t.Fatalf("evaluateSingleCluster failed: %v", err)
	}
	if summary.DistinctRepositoryCount != 1 {
		t.Errorf("expected 1 distinct repo, got %d", summary.DistinctRepositoryCount)
	}
	if summary.DistinctAuthorCount != 2 {
		t.Errorf("expected 2 distinct authors, got %d", summary.DistinctAuthorCount)
	}
	// Single repo should reduce quality score.
	if summary.QualityScore >= 0.5 {
		t.Errorf("expected quality score < 0.5 for single repo, got %f", summary.QualityScore)
	}
	// Should have quality flags.
	if len(summary.QualityFlags) == 0 {
		t.Error("expected quality flags for single-repo cluster")
	}
}

// TestEvaluateSingleCluster_MultiRepo verifies multi-repo clusters get boosted.
func TestEvaluateSingleCluster_MultiRepo(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	r := NewRunner(db.DB, nil, nil, 0, nil)

	// Create test data across 2 repos and 3 authors.
	createTestEvidence(t, db, 1, "repo1", "author1", "bug_report", "url1")
	createTestEvidence(t, db, 2, "repo2", "author2", "bug_report", "url2")
	createTestEvidence(t, db, 3, "repo1", "author3", "bug_report", "url3")

	cluster := clusterEvalRow{
		ID:          1,
		Title:       "Test Cluster",
		Description: "Test description",
		RawJSON:     `{"evidence_ids": [1, 2, 3]}`,
	}

	summary, err := r.evaluateSingleCluster(nil, 1, cluster)
	if err != nil {
		t.Fatalf("evaluateSingleCluster failed: %v", err)
	}
	if summary.DistinctRepositoryCount != 2 {
		t.Errorf("expected 2 distinct repos, got %d", summary.DistinctRepositoryCount)
	}
	if summary.DistinctAuthorCount != 3 {
		t.Errorf("expected 3 distinct authors, got %d", summary.DistinctAuthorCount)
	}
	// Multi-repo should boost quality score.
	if summary.QualityScore < 0.5 {
		t.Errorf("expected quality score >= 0.5 for multi-repo, got %f", summary.QualityScore)
	}
}

// Helper to set up a test database.
func setupTestDB(t *testing.T) (*testDB, func()) {
	t.Helper()
	db, err := openTestDB()
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	cleanup := func() { db.Close() }
	return db, cleanup
}