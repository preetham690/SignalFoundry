package api

import (
	"context"
	"net/http"
	"time"

	"signalfoundry/backend/internal/config"
	"signalfoundry/backend/internal/llm"
	"signalfoundry/backend/internal/models"
)

// newLLMProvider builds the active provider from configuration.
func newLLMProvider(cfg config.Config, timeout time.Duration) llm.Provider {
	return llm.NewProvider(cfg.LLMProvider, cfg.LLMBaseURL, cfg.LLMAPIKey, cfg.LLMModel, timeout)
}

// handleGetSettings exposes non-secret configuration status.
func (a *API) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	var s models.SettingsSummary
	s.GitHub.Authenticated = a.cfg.HasGitHubToken()
	s.GitHub.APIBase = a.cfg.GitHubBaseURL
	s.LLM.Provider = a.cfg.LLMProvider
	s.LLM.BaseURL = a.cfg.LLMBaseURL
	s.LLM.Model = a.cfg.LLMModel
	s.LLM.TimeoutSeconds = int(a.cfg.LLMTimeout.Seconds())
	s.LLM.HasKey = a.cfg.LLMAPIKey != ""
	s.LLM.Configured = a.cfg.LLMConfigured()
	s.App.Env = a.cfg.AppEnv
	s.App.Frontend = a.cfg.FrontendURL
	writeJSON(w, http.StatusOK, s, nil)
}

// handleTestLLM verifies LLM gateway connectivity with an optional override
// of provider settings. It uses a dedicated deadline because LLM calls may
// legitimately exceed the default request deadline.
func (a *API) handleTestLLM(w http.ResponseWriter, r *http.Request) {
	var req models.LLMTestRequest
	if err := decodeBody(w, r, &req, 8<<10); err != nil {
		writeError(w, err)
		return
	}

	cfg := a.cfg
	if req.BaseURL != "" {
		cfg.LLMBaseURL = req.BaseURL
	}
	if req.APIKey != "" {
		cfg.LLMAPIKey = req.APIKey
	}
	if req.Model != "" {
		cfg.LLMModel = req.Model
	}
	if req.Provider != "" {
		cfg.LLMProvider = req.Provider
	}
	timeout := a.cfg.LLMTimeout
	if req.TimeoutSeconds > 0 {
		timeout = time.Duration(req.TimeoutSeconds) * time.Second
	}

	provider := newLLMProvider(cfg, timeout)
	ctx, cancel := context.WithTimeout(context.Background(), timeout+10*time.Second)
	defer cancel()

	ok, confirmedModel, err := provider.Ping(ctx)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":    false,
			"error": err.Error(),
		}, nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          ok,
		"model":       confirmedModel,
		"provider":    provider.Name(),
		"base_url":    cfg.LLMBaseURL,
		"model_known": confirmedModel != "" || cfg.LLMModel != "",
	}, nil)
}
