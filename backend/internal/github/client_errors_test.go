// Package github provides a GitHub REST API client with rate-limit handling,
// bounded concurrency, and context cancellation.
package github

import (
	"testing"
)

// TestIsAuthError verifies authentication error detection.
func TestIsAuthError(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{"401 unauthorized", &APIError{Status: 401, Message: "Bad credentials"}, true},
		{"403 forbidden (not rate limit)", &APIError{Status: 403, Message: "Forbidden"}, true},
		{"403 rate limit", &APIError{Status: 403, Message: "rate limit exceeded"}, false},
		{"404 not found", &APIError{Status: 404, Message: "Not Found"}, false},
		{"500 server error", &APIError{Status: 500, Message: "Internal Server Error"}, false},
		{"nil error", nil, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := IsAuthError(tt.err)
			if result != tt.expected {
				t.Errorf("IsAuthError(%v) = %v, want %v", tt.err, result, tt.expected)
			}
		})
	}
}

// TestIsNotFound verifies 404 detection.
func TestIsNotFound(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{"404 not found", &APIError{Status: 404, Message: "Not Found"}, true},
		{"401 unauthorized", &APIError{Status: 401, Message: "Bad credentials"}, false},
		{"403 forbidden", &APIError{Status: 403, Message: "Forbidden"}, false},
		{"nil error", nil, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := IsNotFound(tt.err)
			if result != tt.expected {
				t.Errorf("IsNotFound(%v) = %v, want %v", tt.err, result, tt.expected)
			}
		})
	}
}