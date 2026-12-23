// Package hackernews implements the Hacker News (Algolia) source adapter.
// The Algolia HN Search API is public and requires no authentication.
// Rate limit: 4 requests/second unauthenticated.
package hackernews

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"signalfoundry/backend/internal/source"
)

const (
	baseURL     = "https://hn.algolia.com/api/v1"
	defaultPage = 20
)

// Config holds optional settings for the HN adapter.
type Config struct {
	BaseURL    string        // override for testing; empty = production
	HTTPClient *http.Client // override for testing; nil = default
}

// Client is a thin HTTP client for the Algolia HN API.
type Client struct {
	base   string
	httpc  *http.Client
}

// NewClient builds a production HN client.
func NewClient() *Client {
	return &Client{
		base:  baseURL,
		httpc: &http.Client{Timeout: 30 * time.Second},
	}
}

// NewClientWithConfig builds a client with custom settings (for tests).
func NewClientWithConfig(cfg Config) *Client {
	base := cfg.BaseURL
	if base == "" {
		base = baseURL
	}
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	return &Client{base: base, httpc: hc}
}

// algoliaResponse is the raw JSON shape returned by the Algolia HN API.
type algoliaResponse struct {
	Hits         []algoliaHit `json:"hits"`
	NbHits       int          `json:"nbHits"`
	Page         int          `json:"page"`
	PerPage      int          `json:"perPage"`
	NbPages      int          `json:"nbPages"`
	ExhaustiveNbHits bool     `json:"exhaustiveNbHits"`
}

type algoliaHit struct {
	ObjectID  string `json:"objectID"`
	Title     string `json:"title"`
	StoryText string `json:"story_text"`
	URL       string `json:"url"`
	Author    string `json:"author"`
	CreatedAt string `json:"created_at"` // RFC3339
	Points    int    `json:"points"`
	NumComments int  `json:"num_comments"`
	CommentText string `json:"comment_text"`
	ParentID  string `json:"parent"`
	Type      string `json:"_tags"` // raw tags array
	TagName   string `json:"story_id"`
}

// searchStories queries the HN Algolia search endpoint for stories.
func (c *Client) searchStories(ctx context.Context, query string, page, pageSize int, sortBy string) (*algoliaResponse, error) {
	if pageSize <= 0 {
		pageSize = defaultPage
	}
	// Algolia is 0-indexed for page.
	if page < 0 {
		page = 0
	}

	params := url.Values{}
	if query != "" {
		params.Set("query", query)
	}
	params.Set("tags", "story")
	params.Set("hitsPerPage", strconv.Itoa(pageSize))
	params.Set("page", strconv.Itoa(page))
	if sortBy == "newest" {
		params.Set("numericFilters", "created_at_i>"+strconv.FormatInt(time.Now().AddDate(0, -365, 0).Unix(), 10))
		params.Set("sortBy", "created_at")
		params.Set("order", "desc")
	}

	u := c.base + "/search?" + params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}

	resp, err := c.httpc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusTooManyRequests {
		ra := resp.Header.Get("Retry-After")
		return nil, &RateLimitError{RetryAfter: ra}
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("algolia returned %d: %s", resp.StatusCode, string(body))
	}

	var out algoliaResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	return &out, nil
}

// getItem fetches a single HN item by its Algolia objectID.
func (c *Client) getItem(ctx context.Context, objectID string) (*algoliaHit, error) {
	u := c.base + "/items/" + url.PathEscape(objectID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	resp, err := c.httpc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("item %s not found", objectID)
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("algolia returned %d: %s", resp.StatusCode, string(body))
	}
	var hit algoliaHit
	if err := json.NewDecoder(resp.Body).Decode(&hit); err != nil {
		return nil, fmt.Errorf("decode item: %w", err)
	}
	return &hit, nil
}

// RateLimitError is returned when the Algolia API signals rate limiting.
type RateLimitError struct {
	RetryAfter string
}

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("rate limited by algolia HN API (retry_after=%s)", e.RetryAfter)
}

// normalizeHit converts an Algolia hit into a source.SearchResult.
func normalizeHit(h algoliaHit) source.SearchResult {
	title := h.Title
	if title == "" {
		// Comments may not have a title; use a prefix of the comment text.
		title = h.Author + "'s comment"
	}
	// Prefer the story URL; fall back to the HN discussion URL.
	hnURL := "https://news.ycombinator.com/item?id=" + h.ObjectID
	if h.URL != "" {
		// For stories that link to an external URL, use that; for comments use HN URL.
		if h.CommentText != "" {
			hnURL = "https://news.ycombinator.com/item?id=" + h.ObjectID
		} else {
			// Use the story's external URL if present, otherwise HN URL.
			if h.URL != "" {
				hnURL = h.URL
			}
		}
	}
	engagement := h.Points + h.NumComments
	return source.SearchResult{
		Provider:    source.ProviderHackerNews,
		SourceID:    h.ObjectID,
		URL:         hnURL,
		Title:       title,
		Content:     firstNonEmpty(h.StoryText, h.CommentText),
		Author:      h.Author,
		PublishedAt: h.CreatedAt,
		Engagement:  engagement,
		Tags:        []string{"hackernews"},
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
