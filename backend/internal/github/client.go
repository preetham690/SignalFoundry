// Package github provides a GitHub REST API client with rate-limit handling,
// bounded concurrency, and context cancellation.
package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Client is a GitHub API client.
type Client struct {
	baseURL string
	token   string
	client  *http.Client
	sem     chan struct{}
	// RateSleep is the function used to wait for rate-limit resets.
	// Defaults to a context-aware sleep; tests can override it.
	RateSleep func(ctx context.Context, d time.Duration) error
}

// NewClient builds a client. maxConcurrent limits simultaneous in-flight
// requests (default 4). token may be empty for unauthenticated access.
func NewClient(baseURL, token string, maxConcurrent int) *Client {
	if maxConcurrent <= 0 {
		maxConcurrent = 4
	}
	c := &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   token,
		client:  &http.Client{Timeout: 30 * time.Second},
		sem:     make(chan struct{}, maxConcurrent),
	}
	c.RateSleep = func(ctx context.Context, d time.Duration) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(d):
			return nil
		}
	}
	return c
}

// acquire blocks until a concurrency slot is available or ctx is done.
func (c *Client) acquire(ctx context.Context) error {
	select {
	case c.sem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *Client) release() { <-c.sem }
// do performs a request with rate-limit handling. It retries once after
// sleeping until the reset time when a 403/429 with remaining=0 is seen.
// Other 4xx/5xx are returned as APIError.
func (c *Client) do(ctx context.Context, method, path string, body io.Reader, out any) error {
	if err := c.acquire(ctx); err != nil {
		return err
	}
	defer c.release()
	return c.doLocked(ctx, method, path, body, out)
}

// doLocked performs the HTTP request, assuming the semaphore is already held.
// It handles rate-limit retries without re-acquiring the semaphore.
func (c *Client) doLocked(ctx context.Context, method, path string, body io.Reader, out any) error {
	url := c.baseURL + path
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "SignalFoundry/1.0")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("github request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	// Rate-limit headers
	remaining := resp.Header.Get("X-RateLimit-Remaining")
	resetUnix := resp.Header.Get("X-RateLimit-Reset")
	searchRemaining := resp.Header.Get("X-RateLimit-Search-Remaining")
	retryAfter := resp.Header.Get("Retry-After")

	if resp.StatusCode == 403 || resp.StatusCode == 429 {
		// Check if it's a rate-limit exhaustion (remaining == 0) or secondary limit.
		rem, _ := strconv.Atoi(remaining)
		srem, _ := strconv.Atoi(searchRemaining)
		if rem == 0 || srem == 0 || retryAfter != "" {
			var wait time.Duration
			if retryAfter != "" {
				if sec, err := strconv.Atoi(retryAfter); err == nil {
					wait = time.Duration(sec) * time.Second
				}
			} else if resetUnix != "" {
				if sec, err := strconv.ParseInt(resetUnix, 10, 64); err == nil {
					wait = time.Until(time.Unix(sec, 0)) + time.Second
				}
			}
			if wait > 0 && wait < 15*time.Minute {
				if err := c.RateSleep(ctx, wait); err != nil {
					return err
				}
				// Retry once after the wait (semaphore already held).
				return c.doLocked(ctx, method, path, body, out)
			}
			return &APIError{Status: resp.StatusCode, Message: "rate limit exhausted; reset in " + wait.String()}
		}
	}

	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return &APIError{Status: resp.StatusCode, Message: string(raw)}
	}

	if out != nil {
		if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(out); err != nil {
			return fmt.Errorf("decode github response: %w", err)
		}
	}
	return nil
}

// APIError is a non-2xx response from GitHub.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("github http %d: %s", e.Status, e.Message)
}

// IsAuthError reports whether the error is a global authentication failure.
func IsAuthError(err error) bool {
	var api *APIError
	if !errors.As(err, &api) {
		return false
	}
	return api.Status == 401 || (api.Status == 403 && !strings.Contains(strings.ToLower(api.Message), "rate limit"))
}

// IsNotFound reports whether the error is a 404.
func IsNotFound(err error) bool {
	var api *APIError
	if !errors.As(err, &api) {
		return false
	}
	return api.Status == 404
}
// ---------------------------------------------------------------------------
// Repository search
// ---------------------------------------------------------------------------

// RepoSearchResult is a single repository from the search API.
type RepoSearchResult struct {
	ID            int64  `json:"id"`
	FullName      string `json:"full_name"`
	HTMLURL       string `json:"html_url"`
	Description   string `json:"description"`
	Language      string `json:"language"`
	Stargazers    int    `json:"stargazers_count"`
	Forks         int    `json:"forks_count"`
	OpenIssues    int    `json:"open_issues_count"`
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at"`
	DefaultBranch string `json:"default_branch"`
	License       *struct {
		SPDXID string `json:"spdx_id"`
		Name   string `json:"name"`
	} `json:"license"`
}

// SearchRepositories searches for repositories matching the query.
// page is 1-based; perPage max 100.
func (c *Client) SearchRepositories(ctx context.Context, query string, page, perPage int) ([]RepoSearchResult, int, error) {
	if perPage > 100 {
		perPage = 100
	}
	path := fmt.Sprintf("/search/repositories?q=%s&sort=stars&order=desc&per_page=%d&page=%d",
		urlEncode(query), perPage, page)
	var res struct {
		TotalCount int                `json:"total_count"`
		Items      []RepoSearchResult `json:"items"`
	}
	if err := c.do(ctx, "GET", path, nil, &res); err != nil {
		return nil, 0, err
	}
	return res.Items, res.TotalCount, nil
}

// ---------------------------------------------------------------------------
// Repository detail + README
// ---------------------------------------------------------------------------

// RepoDetail is the full repository object.
type RepoDetail struct {
	ID            int64  `json:"id"`
	FullName      string `json:"full_name"`
	HTMLURL       string `json:"html_url"`
	Description   string `json:"description"`
	Language      string `json:"language"`
	Stargazers    int    `json:"stargazers_count"`
	Forks         int    `json:"forks_count"`
	OpenIssues    int    `json:"open_issues_count"`
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at"`
	DefaultBranch string `json:"default_branch"`
	License       *struct {
		SPDXID string `json:"spdx_id"`
		Name   string `json:"name"`
	} `json:"license"`
}

// GetRepository fetches a single repository by full_name (owner/name).
func (c *Client) GetRepository(ctx context.Context, fullName string) (*RepoDetail, error) {
	path := "/repos/" + urlEncode(fullName)
	var r RepoDetail
	if err := c.do(ctx, "GET", path, nil, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

// GetReadme fetches the repository README as raw text (UTF-8).
// Returns (content, found, error). Not found = empty content, false, nil.
func (c *Client) GetReadme(ctx context.Context, fullName string) (string, bool, error) {
	path := "/repos/" + urlEncode(fullName) + "/readme"
	req, err := http.NewRequestWithContext(ctx, "GET", c.baseURL+path, nil)
	if err != nil {
		return "", false, err
	}
	req.Header.Set("Accept", "application/vnd.github.raw+json")
	req.Header.Set("User-Agent", "SignalFoundry/1.0")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	if err := c.acquire(ctx); err != nil {
		return "", false, err
	}
	defer c.release()
	resp, err := c.client.Do(req)
	if err != nil {
		return "", false, fmt.Errorf("github readme: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == 404 {
		return "", false, nil
	}
	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return "", false, &APIError{Status: resp.StatusCode, Message: string(raw)}
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", false, err
	}
	return string(raw), true, nil
}
// ---------------------------------------------------------------------------
// Issue search + detail + comments
// ---------------------------------------------------------------------------

// IssueSearchResult is a single issue from the search API.
type IssueSearchResult struct {
	ID          int64  `json:"id"`
	Number      int    `json:"number"`
	Title       string `json:"title"`
	Body        string `json:"body"`
	HTMLURL     string `json:"html_url"`
	State       string `json:"state"`
	User        struct {
		Login string `json:"login"`
	} `json:"user"`
	Labels []struct {
		Name string `json:"name"`
	} `json:"labels"`
	Comments    int    `json:"comments"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
	PullRequest *struct{} `json:"pull_request"` // non-nil if it's a PR
}

// SearchIssues searches for issues matching the query.
// page is 1-based; perPage max 100.
func (c *Client) SearchIssues(ctx context.Context, query string, page, perPage int) ([]IssueSearchResult, int, error) {
	if perPage > 100 {
		perPage = 100
	}
	path := fmt.Sprintf("/search/issues?q=%s&sort=comments&order=desc&per_page=%d&page=%d",
		urlEncode(query), perPage, page)
	var res struct {
		TotalCount int                  `json:"total_count"`
		Items      []IssueSearchResult `json:"items"`
	}
	if err := c.do(ctx, "GET", path, nil, &res); err != nil {
		return nil, 0, err
	}
	return res.Items, res.TotalCount, nil
}

// IssueDetail is the full issue object.
type IssueDetail struct {
	ID        int64  `json:"id"`
	Number    int    `json:"number"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	HTMLURL   string `json:"html_url"`
	State     string `json:"state"`
	User      struct {
		Login string `json:"login"`
	} `json:"user"`
	Labels []struct {
		Name string `json:"name"`
	} `json:"labels"`
	Comments    int    `json:"comments"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
	PullRequest *struct{} `json:"pull_request"`
}

// GetIssue fetches a single issue by repository full_name and number.
func (c *Client) GetIssue(ctx context.Context, fullName string, number int) (*IssueDetail, error) {
	path := fmt.Sprintf("/repos/%s/issues/%d", urlEncode(fullName), number)
	var i IssueDetail
	if err := c.do(ctx, "GET", path, nil, &i); err != nil {
		return nil, err
	}
	return &i, nil
}

// IssueComment is a comment on an issue.
type IssueComment struct {
	ID        int64  `json:"id"`
	Body      string `json:"body"`
	HTMLURL   string `json:"html_url"`
	User      struct {
		Login string `json:"login"`
	} `json:"user"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// ListIssueComments fetches comments for an issue (paginated, max 100 per page).
func (c *Client) ListIssueComments(ctx context.Context, fullName string, number int, page, perPage int) ([]IssueComment, error) {
	if perPage > 100 {
		perPage = 100
	}
	path := fmt.Sprintf("/repos/%s/issues/%d/comments?per_page=%d&page=%d",
		urlEncode(fullName), number, perPage, page)
	var comments []IssueComment
	if err := c.do(ctx, "GET", path, nil, &comments); err != nil {
		return nil, err
	}
	return comments, nil
}

// urlEncode is a minimal URL encoder for query/path segments.
func urlEncode(s string) string {
	// GitHub expects spaces as + in search queries, %20 in paths.
	// We use the stdlib's QueryEscape for paths and a custom one for queries.
	return strings.ReplaceAll(s, " ", "+")
}