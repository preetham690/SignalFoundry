package hackernews

import (
	"context"
	"errors"

	"signalfoundry/backend/internal/source"
)

// Adapter implements source.Adapter for Hacker News.
type Adapter struct {
	client *Client
}

// New returns a configured Hacker News adapter.
func New() *Adapter {
	return &Adapter{client: NewClient()}
}

// NewWithClient returns an adapter with a custom client (for testing).
func NewWithClient(c *Client) *Adapter {
	return &Adapter{client: c}
}

// Name returns the provider identifier.
func (a *Adapter) Name() source.Provider {
	return source.ProviderHackerNews
}

// Configured always returns true; HN Algolia API is public.
func (a *Adapter) Configured() bool {
	return true
}

// ConfigStatus describes the current configuration.
func (a *Adapter) ConfigStatus() string {
	return "enabled (public Algolia API, no authentication required)"
}

// Search queries the HN Algolia search endpoint and returns normalized results.
// On rate-limit it returns a populated SearchResults (not an error) so the
// caller can decide whether to retry or skip.
func (a *Adapter) Search(ctx context.Context, opts source.SearchOptions) (*source.SearchResults, error) {
	// Convert 1-based page to 0-based for Algolia.
	algoliaPage := opts.Page - 1
	if algoliaPage < 0 {
		algoliaPage = 0
	}

	resp, err := a.client.searchStories(ctx, opts.Query, algoliaPage, opts.PageSize, opts.SortBy)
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

	items := make([]source.SearchResult, 0, len(resp.Hits))
	for _, h := range resp.Hits {
		items = append(items, normalizeHit(h))
	}

	hasMore := false
	if resp.NbPages > 0 {
		hasMore = (algoliaPage+1) < resp.NbPages
	} else {
		hasMore = len(resp.Hits) >= defaultPage
	}

	return &source.SearchResults{
		Items:    items,
		Total:    resp.NbHits,
		HasMore:  hasMore,
		Page:     opts.Page,
		PageSize: opts.PageSize,
	}, nil
}

// GetDocument retrieves a full HN story by its Algolia objectID.
func (a *Adapter) GetDocument(ctx context.Context, sourceID string) (*source.SourceDocument, error) {
	hit, err := a.client.getItem(ctx, sourceID)
	if err != nil {
		return nil, err
	}
	doc := &source.SourceDocument{
		SearchResult: normalizeHit(*hit),
		Comments:     []source.SourceComment{},
	}
	return doc, nil
}
