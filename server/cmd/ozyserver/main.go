package main

import (
	"context"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ozyshield/ozyshield-server/internal/api"
	"github.com/ozyshield/ozyshield-server/internal/config"
	"github.com/ozyshield/ozyshield-server/internal/db"
	"github.com/ozyshield/ozyshield-server/internal/engine"
	"github.com/ozyshield/ozyshield-server/internal/monitor"
	"github.com/ozyshield/ozyshield-server/internal/store/postgres"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	slog.Info("starting ozyshield central server")

	cfg := config.Load()
	if errs := cfg.Validate(); len(errs) > 0 {
		for _, e := range errs {
			slog.Error("configuration error", "detail", e)
		}
		os.Exit(1)
	}

	portFlag := flag.String("port", cfg.Port, "Port to listen on")
	flag.Parse()

	port := cfg.Port
	if *portFlag != "8080" {
		port = *portFlag
	}
	if p := os.Getenv("PORT"); p != "" {
		port = p
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	var store db.Store
	if cfg.DatabaseURL != "" {
		pgStore, err := postgres.Open(ctx, cfg.DatabaseURL)
		if err != nil {
			slog.Error("failed to initialize postgresql store", "error", err)
			os.Exit(1)
		}
		defer pgStore.Close()
		store = pgStore
		slog.Info("postgresql store connected and migrated")
	} else {
		slog.Warn("DATABASE_URL not set; running with ephemeral in-memory store")
		store = db.NewMemoryStore()
	}

	cache := engine.NewDiagnosticsCache()
	preseedDiagnostics(cache)

	if cfg.SeedData {
		slog.Info("seeding demo data")
		seedMockData(store)
	}

	serverAPI := api.NewServerAPI(store, cache, cfg)
	mux := http.NewServeMux()
	api.RegisterRoutes(mux, serverAPI)

	offlineMon := monitor.NewOfflineMonitor(store)
	go offlineMon.Run(ctx)
	if serverAPI.Automation != nil {
		go serverAPI.Automation.Start(ctx)
	}

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      35 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		slog.Info("http server listening",
			"addr", srv.Addr,
			"registration_enabled", cfg.EnableRegister,
			"seed_data", cfg.SeedData,
		)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("http server error", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	slog.Info("shutting down http server")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("graceful shutdown failed", "error", err)
	}
}

func preseedDiagnostics(cache *engine.DiagnosticsCache) {
	cache.PreSeed(
		"[CRITICAL] postgresql database query failed: lock timeout after 10000ms. transaction blocked.",
		engine.CachedDiagnosis{
			Cause: "Database query has blocked resources beyond the configured time limit, generating a deadlock.",
			Steps: []string{
				"Identify blocking transactions via pg_stat_activity and pg_locks.",
				"Terminate the blocking query with: SELECT pg_cancel_backend(PID) or SELECT pg_terminate_backend(PID).",
				"Optimize indexes on involved queries to reduce lock retention.",
			},
		},
	)

	cache.PreSeed(
		"[ERROR] nginx worker failed to connect to upstream unix:/var/run/php/php8.2-fpm.sock: Connection refused",
		engine.CachedDiagnosis{
			Cause: "Nginx cannot communicate with the upstream application server because it is down or not listening on the socket.",
			Steps: []string{
				"Check the upstream backend service status (e.g. systemctl status php8.2-fpm).",
				"Verify the unix socket path or IP/puerto configured in the nginx upstream section.",
				"Inspect backend upstream error logs to determine why it is not responding.",
			},
		},
	)
}

func seedMockData(store db.Store) {
	node1 := db.Node{
		NodeID:   "vm-primary-postgres",
		Name:     "db-primary-postgres",
		OS:       "linux",
		Platform: "amd64",
		CPUCount: 4,
		Services: map[string]string{
			"postgresql": "active",
			"docker":     "active",
			"redis":      "inactive",
		},
	}
	_ = store.RegisterNode(node1)
}
