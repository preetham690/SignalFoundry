// Package config loads runtime configuration from environment variables with
// safe local-development defaults. Secrets are never returned to the frontend.
package config

import (
	"log"
	"os"
	"strconv"
	"time"
)

// Config holds all runtime configuration for the SignalFoundry backend.
type Config struct {
	AppEnv string

	BackendPort  int
	FrontendURL  string
	DatabasePath string

	// GitHub. Token is optional: without it the API client runs unauthenticated
	// with the much lower public rate limits.
	GitHubToken   string
	GitHubBaseURL string

	// LLM provider (FreeLLMAPI or any OpenAI-compatible gateway).
	LLMProvider string
	LLMBaseURL  string
	LLMAPIKey   string
	LLMModel    string
	LLMTimeout  time.Duration
}

// Load reads configuration from the environment.
func Load() Config {
	return Config{
		AppEnv:        getEnv("APP_ENV", "development"),
		BackendPort:   getEnvInt("BACKEND_PORT", 8080),
		FrontendURL:   getEnv("FRONTEND_URL", "http://localhost:3000"),
		DatabasePath:  getEnv("DATABASE_PATH", "./data/signalfoundry.db"),
		GitHubToken:   os.Getenv("GITHUB_TOKEN"),
		GitHubBaseURL: getEnv("GITHUB_API_BASE", "https://api.github.com"),
		LLMProvider:   getEnv("LLM_PROVIDER", "openai-compatible"),
		LLMBaseURL:    getEnv("LLM_BASE_URL", "http://127.0.0.1:31415/v1"),
		LLMAPIKey:     os.Getenv("LLM_API_KEY"),
		LLMModel:      os.Getenv("LLM_MODEL"),
		LLMTimeout:    getEnvDuration("LLM_TIMEOUT_SECONDS", 120),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
		log.Printf("config: invalid integer %s=%q, using %d", key, v, fallback)
	}
	return fallback
}

func getEnvDuration(key string, fallbackSeconds int) time.Duration {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return time.Duration(n) * time.Second
		}
		log.Printf("config: invalid duration %s=%q, using %ds", key, v, fallbackSeconds)
	}
	return time.Duration(fallbackSeconds) * time.Second
}

// HasGitHubToken reports whether authenticated GitHub access is available.
func (c Config) HasGitHubToken() bool { return c.GitHubToken != "" }

// LLMConfigured reports whether the LLM provider has enough configuration to
// reach the gateway. The model is optional: the gateway may pick a default and
// the LLM test endpoint suggests one, so only base_url + key are required.
func (c Config) LLMConfigured() bool {
	return c.LLMAPIKey != "" && c.LLMBaseURL != ""
}
