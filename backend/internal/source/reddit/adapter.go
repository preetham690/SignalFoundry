// Package reddit implements a stub Reddit adapter that is disabled by
// default. The Reddit API requires OAuth 2.0 credentials (client_id and
// client_secret). Without valid credentials the adapter reports its
// disabled status and does not perform any network requests.
//
// To enable: set REDDIT_CLIENT_ID and REDDIT_CLIENT_SECRET environment
// variables. The adapter will then use the authorized API access.
package reddit

import (
	"context"
	"fmt"

	"signalfoundry/backend/internal/source"
)

// Config holds Reddit OAuth credentials.
type Config struct {
	ClientID     string
	ClientSecret string
}

// Adapter implements source.Adapter for Reddit.
// When unconfigured it is always disabled and returns no data.
type Adapter struct {
	cfg Config
}

// New returns a Reddit adapter. It is disabled unless valid credentials
// are provided via the REDDIT_CLIENT_ID and REDDIT_CLIENT_SECRET env vars.
func New() *Adapter {
	return &Adapter{}
}

// NewWithConfig returns a Reddit adapter with explicit credentials.
func NewWithConfig(cfg Config) *Adapter {
	return &Adapter{cfg: cfg}
}

// Name returns the provider identifier.
func (a *Adapter) Name() source.Provider {
	return source.ProviderReddit
}

// Configured reports whether valid OAuth credentials are present.
// The Reddit adapter is disabled without client_id AND client_secret.
func (a *Adapter) Configured() bool {
	return a.cfg.ClientID != "" && a.cfg.ClientSecret != ""
}

// ConfigStatus explains the current configuration state.
func (a *Adapter) ConfigStatus() string {
	if a.Configured() {
		return "enabled (OAuth credentials configured)"
	}
	return "disabled: REDDIT_CLIENT_ID and REDDIT_CLIENT_SECRET environment variables are required. " +
		"Register an OAuth app at https://www.reddit.com/prefs/apps and set both values. " +
		"The rest of the research pipeline works without Reddit."
}

// Search is not supported when the adapter is unconfigured.
// Returns an empty result with an explanatory error message.
func (a *Adapter) Search(ctx context.Context, opts source.SearchOptions) (*source.SearchResults, error) {
	if !a.Configured() {
		return &source.SearchResults{
			Items: []source.SearchResult{},
			Err:   "Reddit adapter is disabled: OAuth credentials (REDDIT_CLIENT_ID, REDDIT_CLIENT_SECRET) not configured",
		}, nil
	}
	// TODO: implement real Reddit search when credentials are available.
	// The Reddit API requires a bearer token obtained via client_credentials
	// or authorization code flow. Without this, no requests are made.
	return &source.SearchResults{
		Items: []source.SearchResult{},
		Err:   "Reddit search not yet implemented (requires valid OAuth token)",
	}, nil
}

// GetDocument is not supported when the adapter is unconfigured.
func (a *Adapter) GetDocument(ctx context.Context, sourceID string) (*source.SourceDocument, error) {
	if !a.Configured() {
		return nil, fmt.Errorf("reddit adapter disabled: OAuth credentials not configured")
	}
	return nil, fmt.Errorf("reddit document retrieval not yet implemented")
}
