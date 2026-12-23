// Package source defines the adapter interface for external research providers.
// Each adapter normalizes records from a specific API into a common shape so
// the research pipeline can treat all sources uniformly.
package source

import "context"

// Provider identifies an external research source.
type Provider string

const (
	ProviderHackerNews    Provider = "hackernews"
	ProviderStackExchange Provider = "stackexchange"
	ProviderReddit        Provider = "reddit"
)

// AllProviders lists every known provider.
func AllProviders() []Provider {
	return []Provider{ProviderHackerNews, ProviderStackExchange, ProviderReddit}
}

// IsKnown reports whether p is a recognised provider.
func IsKnown(p Provider) bool {
	for _, v := range AllProviders() {
		if v == p {
			return true
		}
	}
	return false
}

// SearchOptions configures a single search request.
type SearchOptions struct {
	Query    string   `json:"query"`
	Page     int      `json:"page"`     // 1-based; 0 = first page
	PageSize int      `json:"page_size"` // 0 = provider default
	Tags     []string `json:"tags,omitempty"`
	SortBy   string   `json:"sort_by,omitempty"` // "relevance", "newest", "oldest"
	DateFrom string   `json:"date_from,omitempty"`
	DateTo   string   `json:"date_to,omitempty"`
}

// SearchResult is one normalized document from a provider search.
type SearchResult struct {
	Provider    Provider `json:"provider"`
	SourceID    string   `json:"source_id"`
	URL         string   `json:"url"`
	Title       string   `json:"title"`
	Content     string   `json:"content"`
	Author      string   `json:"author,omitempty"`
	PublishedAt string   `json:"published_at,omitempty"`
	Engagement  int      `json:"engagement,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	RawJSON     string   `json:"raw_json,omitempty"` // source-specific metadata
}

// SearchResults is a paginated search response.
type SearchResults struct {
	Items       []SearchResult `json:"items"`
	Total       int            `json:"total"`   // 0 if the provider does not report totals
	HasMore     bool           `json:"has_more"`
	Page        int            `json:"page"`
	PageSize    int            `json:"page_size"`
	RateLimited bool           `json:"rate_limited"`
	RetryAfter  string         `json:"retry_after,omitempty"`
	Err         string         `json:"error,omitempty"`
}

// SourceComment is a comment on a source document.
type SourceComment struct {
	Author      string `json:"author"`
	Content     string `json:"content"`
	PublishedAt string `json:"published_at,omitempty"`
	URL         string `json:"url,omitempty"`
}

// SourceDocument is a fully retrieved document including its comments.
type SourceDocument struct {
	SearchResult
	Comments []SourceComment `json:"comments,omitempty"`
}

// Adapter is the interface every external research source must implement.
// Adapters are independent: a failure in one source never blocks others.
type Adapter interface {
	// Name returns the provider identifier.
	Name() Provider

	// Configured reports whether the adapter has all settings required
	// to make API calls. Adapters that need credentials (e.g. Reddit)
	// return false when unconfigured.
	Configured() bool

	// ConfigStatus returns a human-readable description of the current
	// configuration state (e.g. "enabled (public API)", "disabled: missing
	// client_id and client_secret").
	ConfigStatus() string

	// Search executes a search query against the provider.
	// Implementations must respect pagination and rate limits.
	Search(ctx context.Context, opts SearchOptions) (*SearchResults, error)

	// GetDocument retrieves a full document (including comments when
	// available) by its provider-specific source ID.
	GetDocument(ctx context.Context, sourceID string) (*SourceDocument, error)
}

// AdapterFactory creates an adapter. Passed to the registry so that new
// providers can be added without modifying existing code.
type AdapterFactory func() Adapter

// registry holds all registered adapters keyed by provider.
type registry struct {
	adapters map[Provider]Adapter
}

func newRegistry() *registry {
	return &registry{adapters: make(map[Provider]Adapter)}
}

// Register adds an adapter to the registry.
func (r *registry) Register(a Adapter) {
	r.adapters[a.Name()] = a
}

// Get returns the adapter for a provider, or nil.
func (r *registry) Get(p Provider) Adapter {
	return r.adapters[p]
}

// All returns every registered adapter.
func (r *registry) All() []Adapter {
	out := make([]Adapter, 0, len(r.adapters))
	for _, a := range r.adapters {
		out = append(out, a)
	}
	return out
}

// Statuses returns configuration status for every registered provider.
func (r *registry) Statuses() []ProviderStatus {
	out := make([]ProviderStatus, 0, len(r.adapters))
	for _, a := range r.adapters {
		out = append(out, ProviderStatus{
			Provider:     a.Name(),
			Configured:   a.Configured(),
			Status:       a.ConfigStatus(),
		})
	}
	return out
}

// ProviderStatus is the API-visible configuration summary for one provider.
type ProviderStatus struct {
	Provider   Provider `json:"provider"`
	Configured bool     `json:"configured"`
	Status     string   `json:"status"`
}
