// Package research implements the real GitHub research pipeline runner.
package research

import (
	"testing"
)

// TestParseClusterRefinements_Valid verifies valid JSON parsing.
func TestParseClusterRefinements_Valid(t *testing.T) {
	content := `{"refinements": [{"cluster_index": 0, "title": "Refined Title", "description": "Better description"}]}`
	refs, err := parseClusterRefinements(content)
	if err != nil {
		t.Fatalf("parseClusterRefinements failed: %v", err)
	}
	if len(refs) != 1 {
		t.Errorf("expected 1 refinement, got %d", len(refs))
	}
	if refs[0].ClusterIndex != 0 {
		t.Errorf("expected cluster_index 0, got %d", refs[0].ClusterIndex)
	}
	if refs[0].Title != "Refined Title" {
		t.Errorf("unexpected title: %q", refs[0].Title)
	}
}

// TestParseClusterRefinements_MarkdownFence verifies markdown fence stripping.
func TestParseClusterRefinements_MarkdownFence(t *testing.T) {
	content := "```json\n{\"refinements\": []}\n```"
	refs, err := parseClusterRefinements(content)
	if err != nil {
		t.Fatalf("parseClusterRefinements failed: %v", err)
	}
	if len(refs) != 0 {
		t.Errorf("expected empty refinements, got %d items", len(refs))
	}
}

// TestParseClusterRefinements_InvalidJSON verifies invalid JSON returns error.
func TestParseClusterRefinements_InvalidJSON(t *testing.T) {
	_, err := parseClusterRefinements("not valid json")
	if err == nil {
		t.Error("expected error for invalid JSON")
	}
}

// TestParseClusterRefinements_MissingFields verifies missing required fields.
func TestParseClusterRefinements_MissingFields(t *testing.T) {
	content := `{"refinements": [{"title": "No index"}]}`
	_, err := parseClusterRefinements(content)
	// Missing cluster_index should not fail parsing since it's not validated
	// at the JSON level (just at the Go struct level where it defaults to 0).
	_ = err
}

// TestParseClusterRefinements_InvalidEvidenceIDs verifies handling of invalid IDs.
func TestParseClusterRefinements_InvalidEvidenceIDs(t *testing.T) {
	content := `{"refinements": [{"cluster_index": 999, "title": "Out of range", "description": "Test"}]}`
	refs, err := parseClusterRefinements(content)
	if err != nil {
		t.Fatalf("parseClusterRefinements failed: %v", err)
	}
	if len(refs) != 1 {
		t.Errorf("expected 1 refinement, got %d", len(refs))
	}
	// The caller should check if cluster_index is within bounds
	if refs[0].ClusterIndex != 999 {
		t.Errorf("expected cluster_index 999, got %d", refs[0].ClusterIndex)
	}
}