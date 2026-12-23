// Package llm defines a provider-agnostic LLM interface plus an
// OpenAI-compatible client. Research logic depends only on the Provider
// interface so providers can be swapped without touching analysis code.
package llm

import "context"

// Config describes a provider endpoint. No model or endpoint is hardcoded:
// everything comes from configuration so FreeLLMAPI (or any
// OpenAI-compatible gateway) can be used.
type Config struct {
	Provider string // logical provider name, e.g. "openai-compatible"
	BaseURL  string // e.g. "http://127.0.0.1:31415/v1"
	APIKey   string
	Model    string
}

// Configured reports whether the config has enough information to call.
func (c Config) Configured() bool {
	return c.BaseURL != "" && c.Model != ""
}

// ChatMessage is one message in a conversation.
type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// CompletionParams controls a single completion.
type CompletionParams struct {
	Messages []ChatMessage
	// ResponseSchema, when set, is included in the request to guide
	// structured output (providers that ignore it still work; validation
	// happens on our side).
	ResponseSchema any
	Temperature    *float64
	MaxTokens      *int
}

// Completion is the result of a chat completion.
type Completion struct {
	Content string
	Model   string
}

// Provider is the interface research logic programs against.
type Provider interface {
	Name() string
	// Configured reports whether the provider has all required settings
	// (base URL and model) to make calls.
	Configured() bool
	// Chat performs a single chat completion.
	Chat(ctx context.Context, params CompletionParams) (*Completion, error)
	// Ping verifies connectivity/authentication and returns the model
	// identifier the provider confirmed.
	Ping(ctx context.Context) (bool, string, error)
}
