// Package github provides a GitHub REST API client with rate-limit handling,
// bounded concurrency, and context cancellation.
package github

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestSearchIssues_Parsing verifies issue search response parsing.
func TestSearchIssues_Parsing(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]any{
			"total_count": 2,
			"items": []map[string]any{
				{
					"id":       int64(111),
					"number":   42,
					"title":    "Bug: crash on startup",
					"body":     "App crashes when...",
					"html_url": "https://github.com/owner/repo/issues/42",
					"state":    "open",
					"user":     map[string]string{"login": "user1"},
					"labels":   []map[string]string{{"name": "bug"}},
					"comments": 5,
					"created_at": "2023-01-01T00:00:00Z",
					"updated_at": "2023-01-02T00:00:00Z",
				},
				{
					"id":       int64(222),
					"number":   43,
					"title":    "Feature: add dark mode",
					"body":     "Would be nice to have...",
					"html_url": "https://github.com/owner/repo/issues/43",
					"state":    "open",
					"user":     map[string]string{"login": "user2"},
					"labels":   []map[string]string{{"name": "enhancement"}},
					"comments": 3,
					"created_at": "2023-01-03T00:00:00Z",
					"updated_at": "2023-01-04T00:00:00Z",
				},
			},
		})
	}))
	defer server.Close()

	client := NewClient(server.URL, "", 1)
	ctx := context.Background()

	items, total, err := client.SearchIssues(ctx, "repo:owner/repo is:issue", 1, 100)
	if err != nil {
		t.Fatalf("SearchIssues failed: %v", err)
	}
	if total != 2 {
		t.Errorf("expected total=2, got %d", total)
	}
	if len(items) != 2 {
		t.Errorf("expected 2 items, got %d", len(items))
	}
	if items[0].Title != "Bug: crash on startup" {
		t.Errorf("unexpected title: %q", items[0].Title)
	}
	if items[0].Labels[0].Name != "bug" {
		t.Errorf("unexpected label: %q", items[0].Labels[0].Name)
	}
	if items[1].PullRequest != nil {
		t.Errorf("expected no pull request for issue")
	}
}

// TestListIssueComments_Parsing verifies comment fetching.
func TestListIssueComments_Parsing(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode([]map[string]any{
			{
				"id":        int64(1001),
				"body":      "This is a comment",
				"html_url":  "https://github.com/owner/repo/issues/42#issuecomment-1001",
				"user":      map[string]string{"login": "commenter1"},
				"created_at": "2023-01-01T12:00:00Z",
				"updated_at": "2023-01-01T12:00:00Z",
			},
			{
				"id":        int64(1002),
				"body":      "Another comment",
				"html_url":  "https://github.com/owner/repo/issues/42#issuecomment-1002",
				"user":      map[string]string{"login": "commenter2"},
				"created_at": "2023-01-01T13:00:00Z",
				"updated_at": "2023-01-01T13:00:00Z",
			},
		})
	}))
	defer server.Close()

	client := NewClient(server.URL, "", 1)
	ctx := context.Background()

	comments, err := client.ListIssueComments(ctx, "owner/repo", 42, 1, 100)
	if err != nil {
		t.Fatalf("ListIssueComments failed: %v", err)
	}
	if len(comments) != 2 {
		t.Errorf("expected 2 comments, got %d", len(comments))
	}
	if comments[0].Body != "This is a comment" {
		t.Errorf("unexpected comment body: %q", comments[0].Body)
	}
	if comments[1].User.Login != "commenter2" {
		t.Errorf("unexpected author: %q", comments[1].User.Login)
	}
}