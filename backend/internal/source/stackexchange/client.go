// Package stackexchange implements the Stack Exchange (Stack Overflow)
// source adapter. The API is public but throttled: 300 requests/day and
// 10 requests/minute unauthenticated.
package stackexchange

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
	productionBaseURL = "https://api.stackexchange.com/2.2"
	defaultPageSize   = 20
	// SE API returns JSONP by default. We always pass callback="" for plain JSON.
	JSONPCallback = ""
)

// Config holds optional settings for the Stack Exchange adapter.
type Config struct {
	BaseURL    string
	APIKey     string
	HTTPClient *http.Client
}

// Client is a thin HTTP client for the Stack Exchange API.
type Client struct {
	base   string
	apiKey string
	httpc  *http.Client
}

// NewClient builds a production Stack Exchange client.
func NewClient(apiKey string) *Client {
	return &Client{
		base:   productionBaseURL,
		apiKey: apiKey,
		httpc:  &http.Client{Timeout: 30 * time.Second},
	}
}

// NewClientWithConfig builds a client with custom settings (for tests).
func NewClientWithConfig(cfg Config) *Client {
	base := cfg.BaseURL
	if base == "" {
		base = productionBaseURL
	}
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	return &Client{base: base, apiKey: cfg.APIKey, httpc: hc}
}

// seItem is one question or answer in the SE API response.
type seItem struct {
	QuestionID       int     `json:"question_id"`
	AnswerID         int     `json:"answer_id"`
	Owner            seOwner `json:"owner"`
	Body             string  `json:"body"`
	Tags             []string `json:"tags"`
	ViewCount        int     `json:"view_count"`
	AnswerCount      int     `json:"answer_count"`
	IsAccepted       bool    `json:"is_accepted"`
	Score            int     `json:"score"`
	CreationDate     int64   `json:"creation_date"`
	LastActivityDate int64   `json:"last_activity_date"`
	Title            string  `json:"title"`
}

type seOwner struct {
	DisplayName string `json:"display_name"`
	Reputation  int    `json:"reputation"`
}

type seSearchResponse struct {
	Items          []seItem `json:"items"`
	HasMore        bool     `json:"has_more"`
	QuotaMax       int      `json:"quota_max"`
	QuotaRemaining int      `json:"quota_remaining"`
}

type seQuestionsResponse struct {
	Items []seItem `json:"items"`
}

// SearchQuestions searches Stack Overflow for questions matching the query.
func (c *Client) SearchQuestions(ctx context.Context, query string, page, pageSize int, site string) (*seSearchResponse, error) {
	if pageSize <= 0 {
		pageSize = defaultPageSize
	}
	if page < 1 {
		page = 1
	}
	if site == "" {
		site = "stackoverflow"
	}

	params := url.Values{}
	params.Set("q", query)
	params.Set("site", site)
	params.Set("pagesize", strconv.Itoa(pageSize))
	params.Set("page", strconv.Itoa(page))
	params.Set("order", "desc")
	params.Set("sort", "relevance")
	params.Set("callback", JSONPCallback)
	if c.apiKey != "" {
		params.Set("key", c.apiKey)
	}
	return c.getSearch(ctx, params)
}

// GetQuestion fetches a full question by ID.
func (c *Client) GetQuestion(ctx context.Context, questionID int, site string) (*seItem, error) {
	if site == "" {
		site = "stackoverflow"
	}
	params := url.Values{}
	params.Set("site", site)
	params.Set("callback", JSONPCallback)
	if c.apiKey != "" {
		params.Set("key", c.apiKey)
	}

	u := fmt.Sprintf("%s/questions/%d?%s", c.base, questionID, params.Encode())
	raw, err := c.doGet(ctx, u)
	if err != nil {
		return nil, err
	}
	var out seQuestionsResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("decode question: %w", err)
	}
	if len(out.Items) == 0 {
		return nil, fmt.Errorf("question %d not found on site %q", questionID, site)
	}
	return &out.Items[0], nil
}

// GetAnswers fetches top-voted answers for a question.
func (c *Client) GetAnswers(ctx context.Context, questionID int, site string, limit int) ([]seItem, error) {
	if site == "" {
		site = "stackoverflow"
	}
	if limit <= 0 {
		limit = 5
	}
	params := url.Values{}
	params.Set("site", site)
	params.Set("callback", JSONPCallback)
	params.Set("pagesize", strconv.Itoa(limit))
	params.Set("order", "desc")
	params.Set("sort", "votes")
	if c.apiKey != "" {
		params.Set("key", c.apiKey)
	}

	u := fmt.Sprintf("%s/questions/%d/answers?%s", c.base, questionID, params.Encode())
	raw, err := c.doGet(ctx, u)
	if err != nil {
		return nil, err
	}
	var out seQuestionsResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("decode answers: %w", err)
	}
	return out.Items, nil
}

// getSearch performs the /search endpoint call.
func (c *Client) getSearch(ctx context.Context, params url.Values) (*seSearchResponse, error) {
	u := c.base + "/search?" + params.Encode()
	raw, err := c.doGet(ctx, u)
	if err != nil {
		return nil, err
	}
	var out seSearchResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("decode search: %w", err)
	}
	return &out, nil
}

// doGet performs a GET request and returns the raw JSON body.
func (c *Client) doGet(ctx context.Context, rawURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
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
		return nil, &RateLimitError{RetryAfter: ra, QuotaRemaining: resp.Header.Get("Quota-Remaining")}
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("stack exchange returned %d: %s", resp.StatusCode, string(body))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 512<<10))
	if err != nil {
		return nil, fmt.Errorf("read body: %w", err)
	}
	return stripJSONP(body), nil
}

// RateLimitError is returned when the SE API signals quota exhaustion.
type RateLimitError struct {
	RetryAfter     string
	QuotaRemaining string
}

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("stack exchange rate limited (quota_remaining=%s, retry_after=%s)",
		e.QuotaRemaining, e.RetryAfter)
}

// stripJSONP removes a JSONP callback wrapper if present.
func stripJSONP(body []byte) []byte {
	s := string(body)
	if strings.HasPrefix(s, "cb(") || strings.HasPrefix(s, "callback(") {
		start := strings.Index(s, "(")
		end := strings.LastIndex(s, ")")
		if start >= 0 && end > start {
			s = s[start+1 : end]
		}
	}
	return []byte(s)
}

// normalizeQuestion converts a seItem into a source.SearchResult.
func normalizeQuestion(q seItem) source.SearchResult {
	engagement := q.Score + q.AnswerCount + (q.ViewCount / 100)
	return source.SearchResult{
		Provider:    source.ProviderStackExchange,
		SourceID:    strconv.Itoa(q.QuestionID),
		URL:         "https://stackoverflow.com/questions/" + strconv.Itoa(q.QuestionID),
		Title:       q.Title,
		Content:     q.Body,
		Author:      q.Owner.DisplayName,
		PublishedAt: unixToRFC3339(q.CreationDate),
		Engagement:  engagement,
		Tags:        q.Tags,
	}
}

// normalizeAnswer converts an answer seItem into a source.SourceComment.
func normalizeAnswer(a seItem) source.SourceComment {
	return source.SourceComment{
		Author:      a.Owner.DisplayName,
		Content:     a.Body,
		PublishedAt: unixToRFC3339(a.CreationDate),
		URL:         "https://stackoverflow.com/questions/" + strconv.Itoa(a.QuestionID),
	}
}

func unixToRFC3339(ts int64) string {
	if ts == 0 {
		return ""
	}
	return time.Unix(ts, 0).UTC().Format(time.RFC3339)
}
