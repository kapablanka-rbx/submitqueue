package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/roblox/submitqueue/internal/config"
	"github.com/roblox/submitqueue/internal/conflict"
	"github.com/roblox/submitqueue/internal/github"
	"github.com/roblox/submitqueue/internal/model"
	"github.com/roblox/submitqueue/internal/observability"
	"github.com/roblox/submitqueue/internal/planner"
	"github.com/roblox/submitqueue/internal/store"
	"github.com/roblox/submitqueue/internal/teamcity"
)

func main() {
	os.Exit(run())
}

func run() int {
	migrate := flag.Bool("migrate", false, "run database migrations and exit")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		slog.Error("loading config", "error", err)
		return 1
	}

	logger := observability.NewLogger(cfg.LogLevel)
	slog.SetDefault(logger)

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	pgStore, err := store.NewPostgresStore(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("connecting to database", "error", err)
		return 1
	}
	defer pgStore.Close()

	if *migrate {
		if err := pgStore.RunMigrations(ctx); err != nil {
			slog.Error("running migrations", "error", err)
			return 1
		}
		slog.Info("migrations completed")
		return 0
	}

	ghClient := github.NewClient("https://api.github.com", os.Getenv("SQ_GITHUB_TOKEN"))
	tcClient := teamcity.NewClient(cfg.TeamCityURL, cfg.TeamCityToken)
	predictor := model.NewBootstrapPredictor(0.85, 0.7)
	analyzer := conflict.NewFileOverlapAnalyzer(cfg.ConflictDepth)

	engine := planner.NewPlannerEngine(planner.PlannerConfig{
		Store:            pgStore,
		TeamCity:         tcClient,
		GitHub:           ghClient,
		Predictor:        predictor,
		ConflictAnalyzer: analyzer,
		EpochInterval:    cfg.EpochInterval,
		MaxWorkers:       cfg.MaxWorkers,
		MergeMethod:      github.MergeMethodSquash,
		Logger:           logger,
	})

	webhookHandler := github.NewWebhookHandler(
		[]byte(cfg.GitHubWebhookSecret),
		func(event *github.WebhookEvent) {
			logger.Info("webhook received", "type", event.Type, "action", event.Action)
		},
	)

	mux := http.NewServeMux()
	mux.HandleFunc("POST /webhooks/github", webhookHandler.Handle)
	mux.HandleFunc("GET /api/v1/health", healthHandler(pgStore))
	mux.HandleFunc("GET /api/v1/queue", queueHandler(pgStore))
	mux.HandleFunc("GET /api/v1/stats", statsHandler(pgStore))
	mux.HandleFunc("DELETE /api/v1/queue/{id}", removeHandler(pgStore))

	server := &http.Server{
		Addr:    fmt.Sprintf(":%d", cfg.ServerPort),
		Handler: mux,
	}

	go func() {
		slog.Info("starting HTTP server", "port", cfg.ServerPort)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("HTTP server failed", "error", err)
			cancel()
		}
	}()

	go func() {
		slog.Info("starting planner engine")
		if err := engine.Run(ctx); err != nil && err != context.Canceled {
			slog.Error("planner engine failed", "error", err)
			cancel()
		}
	}()

	<-ctx.Done()
	slog.Info("shutting down")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer shutdownCancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		slog.Error("HTTP server shutdown failed", "error", err)
		return 1
	}

	slog.Info("shutdown complete")
	return 0
}

func healthHandler(s store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		if _, err := s.LoadEpochState(ctx); err != nil {
			http.Error(w, "database unhealthy", http.StatusServiceUnavailable)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	}
}

func queueHandler(s store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		changes, err := s.ListPendingChanges(r.Context())
		if err != nil {
			http.Error(w, "failed to list queue", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(changes)
	}
}

func statsHandler(s store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		pending, err := s.ListPendingChanges(r.Context())
		if err != nil {
			http.Error(w, "failed to get stats", http.StatusInternalServerError)
			return
		}

		active, err := s.ListActiveBuilds(r.Context())
		if err != nil {
			http.Error(w, "failed to get stats", http.StatusInternalServerError)
			return
		}

		stats := map[string]any{
			"pending_count": len(pending),
			"active_builds": len(active),
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(stats)
	}
}

func removeHandler(s store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if id == "" {
			http.Error(w, "missing id", http.StatusBadRequest)
			return
		}

		if err := s.DequeueChange(r.Context(), id, "removed via admin API"); err != nil {
			http.Error(w, "failed to remove change", http.StatusInternalServerError)
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}
