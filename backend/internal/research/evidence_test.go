// Package research implements the real GitHub research pipeline runner.
package research

import (
	"strings"
	"testing"
)

// TestExtractProblem verifies the problem extraction heuristics.
func TestExtractProblem(t *testing.T) {
	tests := []struct {
		name     string
		title    string
		body     string
		expected string
	}{
		{"empty body uses title", "Fix crash on startup", "", "Fix crash on startup"},
		{"first paragraph", "Bug: slow query", "The query takes 30 seconds to run.\n\n## Steps\n1. Run query\n2. Wait", "The query takes 30 seconds to run."},
		{"template marker stops", "Issue", "Some description before template\n\n### Expected\nShould work", "Some description before template"},
		{"long body truncated", "Test", strings.Repeat("x", 600), strings.Repeat("x", 500) + "..."},
		{"short body uses title", "Detailed issue", "Short", "Detailed issue"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := extractProblem(tt.title, tt.body)
			if result != tt.expected {
				t.Errorf("extractProblem(%q, %q) = %q, want %q", tt.title, tt.body, result, tt.expected)
			}
		})
	}
}

// TestClassifyIssue verifies the classification logic.
func TestClassifyIssue(t *testing.T) {
	tests := []struct {
		name         string
		title        string
		body         string
		labels       []string
		expected     string
	}{
		{"bug label", "Crash", "App crashes", []string{"bug"}, "bug_report"},
		{"enhancement label", "Feature", "Add dark mode", []string{"enhancement"}, "feature_request"},
		{"performance keyword", "Slow", "Query is very slow", nil, "performance_problem"},
		{"security keyword", "Vulnerability", "SQL injection possible", nil, "security_concern"},
		{"documentation keyword", "Typo in docs", "README has typo", nil, "documentation_problem"},
		{"no match", "Random", "Something else", nil, "other"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			classification, _ := classifyIssue(tt.title, tt.body, tt.labels)
			if classification != tt.expected {
				t.Errorf("classifyIssue(%q, %q, %v) = %q, want %q", tt.title, tt.body, tt.labels, classification, tt.expected)
			}
		})
	}
}

// TestJaccard verifies Jaccard similarity calculation.
func TestJaccard(t *testing.T) {
	a := map[string]bool{"a": true, "b": true, "c": true}
	b := map[string]bool{"b": true, "c": true, "d": true}

	// Intersection: {b, c} = 2, Union: {a, b, c, d} = 4
	// Jaccard = 2/4 = 0.5
	result := jaccard(a, b)
	if result != 0.5 {
		t.Errorf("jaccard = %f, want 0.5", result)
	}

	// Empty set
	result = jaccard(map[string]bool{}, a)
	if result != 0 {
		t.Errorf("jaccard(empty, a) = %f, want 0", result)
	}
}

// TestTokenize verifies tokenization.
func TestTokenize(t *testing.T) {
	result := tokenize("The Quick Brown Fox Jumps Over The Lazy Dog")
	if !result["quick"] {
		t.Error("expected 'quick' in tokens")
	}
	if !result["brown"] {
		t.Error("expected 'brown' in tokens")
	}
	// Stopwords should be filtered
	if result["the"] {
		t.Error("stopword 'the' should be filtered")
	}
	// Short words should be filtered
	if result["a"] {
		t.Error("short word 'a' should be filtered")
	}
}

// TestTopTerms verifies top terms extraction.
func TestTopTerms(t *testing.T) {
	terms := map[string]int{"alpha": 5, "beta": 3, "gamma": 7, "delta": 1}
	result := topTerms(terms, 2)
	if len(result) != 2 {
		t.Errorf("expected 2 terms, got %d", len(result))
	}
	// The top two should be gamma (7) and alpha (5)
	found := map[string]bool{}
	for _, t := range result {
		found[t] = true
	}
	if !found["gamma"] || !found["alpha"] {
		t.Errorf("expected gamma and alpha in top 2, got %v", result)
	}
}