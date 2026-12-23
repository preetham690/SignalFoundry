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

// TestGetRepository_Parsing verifies repository detail parsing.
func TestGetRepository_Parsing(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/owner/repo1" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]any{
			"id":              int64(123),
			"full_name":       "owner/repo1",
			"html_url":        "https://github.com/owner/repo1",
			"description":     "Updated description",
			"language":        "Go",
			"stargazers_count": 150,
			"forks_count":     30,
			"open_issues_count": 8,
			"created_at":      "2023-01-01T00:00:00Z",
			"updated_at":      "2023-06-15T00:00:00Z",
			"default_branch":  "main",
			"license": map[string]string{
				"spdx_id": "Apache-2.0",
				"name":    "Apache License 2.0",
			},
		})
	}))
	defer server.Close()

	client := NewClient(server.URL, "", 1)
	ctx := context.Background()

	repo, err := client.GetRepository(ctx, "owner/repo1")
	if err != nil {
		t.Fatalf("GetRepository failed: %v", err)
	}
	if repo.FullName != "owner/repo1" {
		t.Errorf("expected full_name 'owner/repo1', got %q", repo.FullName)
	}
	if repo.Description != "Updated description" {
		t.Errorf("expected description 'Updated description', got %q", repo.Description)
	}
	if repo.License == nil || repo.License.SPDXID != "Apache-2.0" {
		t.Errorf("expected license Apache-2.0, got %v", repo.License)
	}
}

// TestGetReadme_Parsing verifies README fetching and decoding.
func TestGetReadme_Parsing(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/owner/repo1/readme" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Accept") != "application/vnd.github.raw+json" {
			t.Errorf("expected raw accept header")
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		// The client expects raw text, not JSON-encoded.
		w.Write([]byte("# Test README\n\nThis is a test."))
	}))
	defer server.Close()

	client := NewClient(server.URL, "", 1)
	ctx := context.Background()

	content, found, err := client.GetReadme(ctx, "owner/repo1")
	if err != nil {
		t.Fatalf("GetReadme failed: %v", err)
	}
	if !found {
		t.Fatal("expected README to be found")
	}
	if content != "# Test README\n\nThis is a test." {
		t.Errorf("unexpected README content: %q", content)
	}
}

// TestGetReadme_NotFound verifies 404 for missing README.
func TestGetReadme_NotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]string{"message": "Not Found"})
	}))
	defer server.Close()

	client := NewClient(server.URL, "", 1)
	ctx := context.Background()

	content, found, err := client.GetReadme(ctx, "owner/repo1")
	if err != nil {
		t.Fatalf("GetReadme failed: %v", err)
	}
	if found {
		t.Fatal("expected README not found")
	}
	if content != "" {
		t.Errorf("expected empty content, got %q", content)
	}
}