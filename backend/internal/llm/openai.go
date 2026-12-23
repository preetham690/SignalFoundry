package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// OpenAICompatible is a Provider that speaks the OpenAI Chat Completions
// wire protocol. FreeLLMAPI exposes this protocol at /v1.
type OpenAICompatible struct {
	cfg    Config
	client *http.Client
}

// NewOpenAICompatible builds a client with a bounded HTTP timeout.
func NewOpenAICompatible(cfg Config, timeout time.Duration) *OpenAICompatible {
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	return &OpenAICompatible{
		cfg:    cfg,
		client: &http.Client{Timeout: timeout},
	}
}

// Name implements Provider.
func (c *OpenAICompatible) Name() string {
	if c.cfg.Provider != "" {
		return c.cfg.Provider
	}
	return "openai-compatible"
}

// Configured implements Provider.
func (c *OpenAICompatible) Configured() bool {
	return c.cfg.Configured()
}

type openAIRequest struct {
	Model          string        `json:"model"`
	Messages       []ChatMessage `json:"messages"`
	MaxTokens      *int          `json:"max_tokens,omitempty"`
	Temperature    *float64      `json:"temperature,omitempty"`
	ResponseFormat *struct {
		Type       string          `json:"type"`
		JSONSchema json.RawMessage `json:"json_schema,omitempty"`
	} `json:"response_format,omitempty"`
}

type openAIResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Model string `json:"model"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
		Code    string `json:"code"`
	} `json:"error"`
}

func (c *OpenAICompatible) do(ctx context.Context, endpoint string, body any, out any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	u := strings.TrimRight(c.cfg.BaseURL, "/") + "/" + endpoint
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if c.cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("llm request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20)) // 4 MiB cap
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &APIError{Status: resp.StatusCode, Body: string(raw)}
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("decode llm response: %w", err)
		}
	}
	return nil
}

// Chat implements Provider.
func (c *OpenAICompatible) Chat(ctx context.Context, params CompletionParams) (*Completion, error) {
	if !c.cfg.Configured() {
		return nil, fmt.Errorf("llm provider not configured (need base_url and model)")
	}
	req := openAIRequest{Model: c.cfg.Model, Messages: params.Messages, MaxTokens: params.MaxTokens, Temperature: params.Temperature}
	if params.ResponseSchema != nil {
		schema, err := json.Marshal(params.ResponseSchema)
		if err == nil {
			req.ResponseFormat = &struct {
				Type       string          `json:"type"`
				JSONSchema json.RawMessage `json:"json_schema,omitempty"`
			}{Type: "json_schema", JSONSchema: schema}
		}
	}
	var res openAIResponse
	if err := c.do(ctx, "chat/completions", &req, &res); err != nil {
		return nil, err
	}
	if res.Error != nil {
		return nil, fmt.Errorf("llm api error: %s", res.Error.Message)
	}
	if len(res.Choices) == 0 {
		return nil, fmt.Errorf("llm returned no choices")
	}
	return &Completion{Content: res.Choices[0].Message.Content, Model: res.Model}, nil
}

// Ping implements Provider: it verifies reachability, authentication and
// model availability by requesting the model catalog.
func (c *OpenAICompatible) Ping(ctx context.Context) (bool, string, error) {
	if c.cfg.BaseURL == "" {
		return false, "", fmt.Errorf("llm base_url is not configured")
	}
	u := strings.TrimRight(c.cfg.BaseURL, "/") + "/models"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return false, "", err
	}
	if c.cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return false, "", fmt.Errorf("unreachable: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return false, "", fmt.Errorf("unexpected status %s: %s", resp.Status, strings.TrimSpace(string(raw)))
	}
	var catalog struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &catalog); err != nil {
		return true, "", nil // endpoint reachable; catalog format optional
	}
	// No model configured: suggest the first catalog entry so the UI can prefill settings.
	if c.cfg.Model == "" {
		if len(catalog.Data) > 0 {
			return true, catalog.Data[0].ID, nil
		}
		return true, "", nil
	}
	for _, m := range catalog.Data {
		if m.ID == c.cfg.Model {
			return true, m.ID, nil
		}
	}
	// Model not in catalog but gateway reachable; trust the configured name.
	return true, c.cfg.Model, nil
}

// APIError is a non-2xx response from the LLM gateway.
type APIError struct {
	Status int
	Body   string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("llm http %d: %s", e.Status, e.Body)
}

// NewProvider builds a Provider from logical configuration. MVP supports the
// OpenAI-compatible protocol (which FreeLLMAPI implements); unknown provider
// names also fall back to it since the wire format is the same.
func NewProvider(providerName, baseURL, apiKey, model string, timeout time.Duration) Provider {
	return NewOpenAICompatible(Config{Provider: providerName, BaseURL: baseURL, APIKey: apiKey, Model: model}, timeout)
}
