package stackexchange

import (
	"context"
	"errors"
	"strconv"

	"signalfoundry/backend/internal/source"
)

// Adapter implements source.Adapter for Stack Exchange / Stack Overflow.
type Adapter struct {
	client *Client
	site   string
}

// New returns a Stack Exchange adapter using the public API (no key).
func New(cfg Config) *Adapter {
	client := NewClientWithConfig(cfg)
	return &Adapter{client: client, site: "stackoverflow"}
}

// NewWithClient returns an adapter with a custom client (for testing).
func NewWithClient(c *Client, site string) *Adapter {
	if site == "" {
		site = "stackoverflow"
	}
	return &Adapter{client: c, site: site}
}

// Name returns the provider identifier.
func (a *Adapter) Name() source.Provider {
	return source.ProviderStackExchange
}

// Configured reports whether the adapter can make API calls.
// The public SE API works without a key (lower rate limits).
func (a *Adapter) Configured() bool {
	return true
}

// ConfigStatus describes the current configuration state.
func (a *Adapter) ConfigStatus() string {
	if a.client.apiKey != "" {
		return "enabled (API key configured, site=" + a.site + ")"
	}
	return "enabled (public API, no key — 300 requests/day, site=" + a.site + ")"
}

// Search queries Stack Exchange for questions matching the query string.
// On rate-limit it returns a populated SearchResults (not an error).
func (a *Adapter) Search(ctx context.Context, opts source.SearchOptions) (*source.SearchResults, error) {
	resp, err := a.client.SearchQuestions(ctx, opts.Query, opts.Page, opts.PageSize, a.site)
	if err != nil {
		var rle *RateLimitError
		if errors.As(err, &rle) {
			return &source.SearchResults{
				Items:       []source.SearchResult{},
				Page:        opts.Page,
				PageSize:    opts.PageSize,
				RateLimited: true,
				RetryAfter:  rle.RetryAfter,
				Err:         "rate limited: " + err.Error(),
			}, nil
		}
		return &source.SearchResults{
			Items: []source.SearchResult{},
			Err:   err.Error(),
		}, nil
	}

	items := make([]source.SearchResult, 0, len(resp.Items))
	for _, q := range resp.Items {
		items = append(items, normalizeQuestion(q))
	}

	return &source.SearchResults{
		Items:    items,
		HasMore:  resp.HasMore,
		Page:     opts.Page,
		PageSize: opts.PageSize,
	}, nil
}

// GetDocument retrieves a full question including its top answers.
func (a *Adapter) GetDocument(ctx context.Context, sourceID string) (*source.SourceDocument, error) {
	qid, err := strconv.Atoi(sourceID)
	if err != nil {
		return nil, errors.New("invalid Stack Exchange source ID: " + sourceID)
	}
	q, err := a.client.GetQuestion(ctx, qid, a.site)
	if err != nil {
		return nil, err
	}

	answers, _ := a.client.GetAnswers(ctx, qid, a.site, 5)
	comments := make([]source.SourceComment, 0, len(answers))
	for _, ans := range answers {
		comments = append(comments, normalizeAnswer(ans))
	}

	doc := &source.SourceDocument{
		SearchResult: normalizeQuestion(*q),
		Comments:     comments,
	}
	return doc, nil
}
