// Command server starts the SignalFoundry backend.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"signalfoundry/backend/internal/api"
	"signalfoundry/backend/internal/config"
	"signalfoundry/backend/internal/database"
	"signalfoundry/backend/internal/github"
	"signalfoundry/backend/internal/jobs"
	"signalfoundry/backend/internal/llm"
	"signalfoundry/backend/internal/research"
	"signalfoundry/backend/internal/source"
	"signalfoundry/backend/internal/source/hackernews"
	"signalfoundry/backend/internal/source/reddit"
	"signalfoundry/backend/internal/source/stackexchange"
)

func main() {
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println("signal-foundry backend (MVP)")
		return
	}

	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	cfg := config.Load()

	db, err := database.Open(cfg.DatabasePath)
	if err != nil {
		log.Error("open database", "error", err)
		os.Exit(1)
	}
	defer func() { _ = db.Close() }()

	queue := jobs.NewQueue(db, 1, log.With("component", "jobs"))
	// Recover jobs that were running when the process last exited.
	if n, err := queue.RecoverRunning(); err != nil {
		log.Error("recover interrupted jobs", "error", err)
	} else if n > 0 {
		log.Warn("marked interrupted jobs as failed", "count", n)
	}

	provider := llm.NewProvider(cfg.LLMProvider, cfg.LLMBaseURL, cfg.LLMAPIKey, cfg.LLMModel, cfg.LLMTimeout)
	a := api.New(cfg, db, queue, provider, log.With("component", "api"))

	// Real GitHub research runner.
	gh := github.NewClient(cfg.GitHubBaseURL, cfg.GitHubToken, 4)
	runner := research.NewRunner(db, gh, provider, cfg.LLMTimeout, log.With("component", "research"))
	queue.RegisterRunner(api.JobKindResearch, runner)

	// External source research (Phase 8).
	extLog := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	srcReg := source.NewRegistry()
	srcReg.Register(hackernews.New())
	srcReg.Register(stackexchange.New(stackexchange.Config{}))
	srcReg.Register(reddit.New())
	extRunner := research.NewExternalRunner(db, srcReg, extLog)
	queue.RegisterRunner(api.JobKindExternalResearch, extRunner)
	a.SetSourceRegistry(srcReg)
	queue.Start()
	defer queue.Stop()

	addr := fmt.Sprintf(":%d", cfg.BackendPort)
	srv := &http.Server{
		Addr:              addr,
		Handler:           a.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Info("backend listening", "addr", addr, "env", cfg.AppEnv,
			"github_authenticated", cfg.HasGitHubToken(), "llm_configured", cfg.LLMConfigured())
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("server stopped", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}
