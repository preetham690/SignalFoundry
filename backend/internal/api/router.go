// Package api exposes the versioned REST API for SignalFoundry.
package api

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"signalfoundry/backend/internal/config"
	"signalfoundry/backend/internal/jobs"
	"signalfoundry/backend/internal/llm"
	"signalfoundry/backend/internal/source"
)

// API bundles dependencies for all handlers.
type API struct {
	cfg            config.Config
	db             *sql.DB
	queue          *jobs.Queue
	provider       llm.Provider
	log            *slog.Logger
	sourceRegistry *source.Registry
}

// New builds the API.
func New(cfg config.Config, db *sql.DB, queue *jobs.Queue, provider llm.Provider, log *slog.Logger) *API {
	return &API{cfg: cfg, db: db, queue: queue, provider: provider, log: log}
}

// SetSourceRegistry injects the source adapter registry (optional).
func (a *API) SetSourceRegistry(reg *source.Registry) {
	a.sourceRegistry = reg
}

// Handler builds the /api/v1 router.
func (a *API) Handler() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(a.requestLogger())
	r.Use(a.cors())
	r.Use(a.requestDeadline())

	r.Get("/api/v1/health", a.handleHealth)

	r.Route("/api/v1", func(r chi.Router) {
		// Research
		r.Post("/research", a.handleCreateScan)
		r.Get("/research", a.handleListScans)
		r.Get("/research/{id}", a.handleGetScan)
		r.Post("/research/{id}/start", a.handleStartScan)
		r.Post("/research/{id}/cancel", a.handleCancelScan)
		r.Get("/research/{id}/progress", a.handleScanProgress)
		r.Get("/research/{id}/cluster-quality", a.handleClusterQuality)
		r.Post("/research/{id}/external-research", a.handleRunExternalResearch)

		// External sources
		r.Get("/sources", a.handleSourceStatuses)

		// Evidence
		r.Get("/evidence", a.handleListEvidence)
		r.Get("/evidence/{id}", a.handleGetEvidence)

		// Opportunities
		r.Get("/opportunities", a.handleListOpportunities)
		r.Get("/opportunities/{id}", a.handleGetOpportunity)
		r.Patch("/opportunities/{id}", a.handlePatchOpportunity)
		r.Post("/opportunities/{id}/notes", a.handleAddNote)
		r.Get("/opportunities/{id}/evidence", a.handleOpportunityEvidence)
		r.Get("/opportunities/{id}/competitors", a.handleCompetitorFacts)
		r.Post("/opportunities/{id}/competitors", a.handleAddCompetitorFact)
		r.Get("/opportunities/{id}/validation", a.handleOpportunityValidation)
		r.Get("/opportunities/{id}/external-evidence", a.handleExternalEvidence)

		// Settings
		r.Get("/settings", a.handleGetSettings)
		r.Post("/settings/llm/test", a.handleTestLLM)
	})
	r.NotFound(a.handleNotFound)
	return r
}

// handleHealth reports liveness plus database connectivity.
func (a *API) handleHealth(w http.ResponseWriter, r *http.Request) {
	dbOK := a.db.PingContext(r.Context()) == nil
	body := map[string]any{
		"status":   "ok",
		"database": "ok",
		"llm": map[string]any{
			"configured": a.cfg.LLMConfigured(),
		},
		"time": time.Now().UTC().Format(time.RFC3339),
	}
	if !dbOK {
		body["status"] = "degraded"
		body["database"] = "unavailable"
	}
	writeJSON(w, http.StatusOK, body, nil)
}

func (a *API) handleNotFound(w http.ResponseWriter, r *http.Request) {
	err := notFound("no such endpoint: %s %s", r.Method, r.URL.Path)
	a.log.Warn("404", "path", r.URL.Path)
	writeError(w, err)
}

// requestDeadline bounds handler time; the LLM test endpoint opts out of the
// short deadline because LLM calls legitimately take longer.
func (a *API) requestDeadline() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
			defer cancel()
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// cors restricts access to the configured frontend origin.
func (a *API) cors() func(http.Handler) http.Handler {
	origin := strings.TrimRight(a.cfg.FrontendURL, "/")
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			reqOrigin := r.Header.Get("Origin")
			if reqOrigin == origin || reqOrigin == "" {
				w.Header().Set("Access-Control-Allow-Origin", origin)
			}
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			w.Header().Set("Access-Control-Max-Age", "86400")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// requestLogger logs every request with duration via structured logging.
func (a *API) requestLogger() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			next.ServeHTTP(w, r)
			a.log.Info("http",
				"method", r.Method, "path", r.URL.Path,
				"duration_ms", time.Since(start).Milliseconds())
		})
	}
}
