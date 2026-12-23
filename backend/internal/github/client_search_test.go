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

// TestSearchRepositories_Parsing verifies repository search response parsing.
func TestSearchRepositories_Parsing(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search/repositories" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]any{
			"total_count": 2,
			"items": []map[string]any{
				{
					"id":              int64(123),
					"full_name":       "owner/repo1",
					"html_url":        "https://github.com/owner/repo1",
					"description":     "Test repo 1",
					"language":        "Go",
					"stargazers_count": 100,
					"forks_count":     20,
					"open_issues_count": 5,
					"created_at":      "2023-01-01T00:00:00Z",
					"updated_at":      "2023-06-01T00:00:00Z",
					"default_branch":  "main",
					"license": map[string]string{
						"spdx_id": "MIT",
						"name":    "MIT License",
					},
				},
				{
					"id":              int64(456),
					"full_name":       "owner/repo2",
					"html_url":        "https://github.com/owner/repo2",
					"description":     "Test repo 2",
					"language":        "Python",
					"stargazers_count": 50,
					"forks_count":     10,
					"open_issues_count": 3,
					"created_at":      "2023-02-01T00:00:00Z",
					"updated_at":      "2023-07-01T00:00:00Z",
					"default_branch":  "master",
					"license":         nil,
				},
			},
		})
	}))
	defer server.Close()

	client := NewClient(server.URL, "", 1)
	ctx := context.Background()

	items, total, err := client.SearchRepositories(ctx, "test", 1, 100)
	if err != nil {
		t.Fatalf("SearchRepositories failed: %v", err)
	}
	if total != 2 {
		t.Errorf("expected total=2, got %d", total)
	}
	if len(items) != 2 {
		t.Errorf("expected 2 items, got %d", len(items))
	}
	if items[0].FullName != "owner/repo1" {
		t.Errorf("expected first repo 'owner/repo1', got %q", items[0].FullName)
	}
	if items[1].FullName != "owner/repo2" {
		t.Errorf("expected second repo 'owner/repo2', got %q", items[1].FullName)
	}
	if items[1].License != nil {
		t.Errorf("expected nil license for repo2, got %v", items[1].License)
	}
}

// TestSearchRepositories_Pagination verifies pagination works correctly.
func TestSearchRepositories_Pagination(t *testing.T) {
	callCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		page := r.URL.Query().Get("page")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]any{
			"total_count": 10,
			"items": []map[string]any{
				{
					"id":              int64(callCount),
					"full_name":       "owner/repo" + page,
					"html_url":        "https://github.com/owner/repo" + page,
					"description":     "Test repo " + page,
					"language":        "Go",
					"stargazers_count": 100,
					"forks_count":     20,
					"open_issues_count": 5,
					"created_at":      "2023-01-01T00:00:00Z",
					"updated_at":      "2023-06-01T00:00:00Z",
					"default_branch":  "main",
					"license":         nil,
				},
			},
		})
	}))
	defer server.Close()

	client := NewClient(server.URL, "", 1)
	ctx := context.Background()

	// Page 1
	items1, _, err := client.SearchRepositories(ctx, "test", 1, 100)
	if err != nil {
		t.Fatalf("page 1 failed: %v", err)
	}
	if len(items1) != 1 || items1[0].FullName != "owner/repo1" {
		t.Errorf("page 1 unexpected: %v", items1)
	}

	// Page 2
	items2, _, err := client.SearchRepositories(ctx, "test", 2, 100)
	if err != nil {
		t.Fatalf("page 2 failed: %v", err)
	}
	if len(items2) != 1 || items2[0].FullName != "owner/repo2" {
		t.Errorf("page 2 unexpected: %v", items2)
	}

	if callCount != 2 {
		t.Errorf("expected 2 calls, got %d", callCount)
	}
}