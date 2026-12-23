// Package github provides a GitHub REST API client with rate-limit handling,
// bounded concurrency, and context cancellation.
package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestSearchRepositories_RateLimit403 verifies 403 rate limit handling with retry.
func TestSearchRepositories_RateLimit403(t *testing.T) {
	callCount := 0
	// Use a reset time 10 seconds in the future (within 15 min retry window)
	resetTime := time.Now().Add(10 * time.Second).Unix()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		if callCount == 1 {
			// First call: rate limited
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.Header().Set("X-RateLimit-Reset", fmt.Sprintf("%d", resetTime))
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{"message": "rate limit exceeded"})
			return
		}
		// Second call: success
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-RateLimit-Remaining", "100")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]any{
			"total_count": 1,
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
					"license":         nil,
				},
			},
		})
	}))
	defer server.Close()

	client := NewClient(server.URL, "", 1)
	// Override RateSleep to not actually sleep in tests
	client.RateSleep = func(ctx context.Context, d time.Duration) error {
		return nil
	}
	ctx := context.Background()

	_, total, err := client.SearchRepositories(ctx, "test", 1, 100)
	if err != nil {
		t.Fatalf("SearchRepositories failed after retry: %v", err)
	}
	if total != 1 {
		t.Errorf("expected total=1, got %d", total)
	}
	if callCount != 2 {
		t.Errorf("expected 2 calls (1 retry), got %d", callCount)
	}
}

// TestSearchRepositories_RateLimit429 verifies 429 rate limit handling with Retry-After.
func TestSearchRepositories_RateLimit429(t *testing.T) {
	callCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		if callCount == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			json.NewEncoder(w).Encode(map[string]string{"message": "rate limit exceeded"})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]any{
			"total_count": 1,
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
					"license":         nil,
				},
			},
		})
	}))
	defer server.Close()

	client := NewClient(server.URL, "", 1)
	client.RateSleep = func(ctx context.Context, d time.Duration) error {
		return nil
	}
	ctx := context.Background()

	_, total, err := client.SearchRepositories(ctx, "test", 1, 100)
	if err != nil {
		t.Fatalf("SearchRepositories failed after retry: %v", err)
	}
	if total != 1 {
		t.Errorf("expected total=1, got %d", total)
	}
	if callCount != 2 {
		t.Errorf("expected 2 calls (1 retry), got %d", callCount)
	}
}

// TestSearchRepositories_AuthError verifies 401 authentication error is returned.
func TestSearchRepositories_AuthError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]string{"message": "Bad credentials"})
	}))
	defer server.Close()

	client := NewClient(server.URL, "bad-token", 1)
	ctx := context.Background()

	_, _, err := client.SearchRepositories(ctx, "test", 1, 100)
	if err == nil {
		t.Fatal("expected authentication error, got nil")
	}
	if !IsAuthError(err) {
		t.Errorf("expected IsAuthError to return true, got false: %v", err)
	}
}

// TestSearchRepositories_NotFound verifies 404 is handled.
func TestSearchRepositories_NotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]string{"message": "Not Found"})
	}))
	defer server.Close()

	client := NewClient(server.URL, "", 1)
	ctx := context.Background()

	_, _, err := client.SearchRepositories(ctx, "test", 1, 100)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if IsNotFound(err) {
		t.Logf("got expected 404: %v", err)
	}
}