// Command api is the HTTP API process. It owns the contact endpoints, health
// probes, /metrics, /version and (when enabled) the chaos endpoints.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Linkify-Solutions-Inc/devops-tutorial-app/internal/api"
	"github.com/Linkify-Solutions-Inc/devops-tutorial-app/internal/chaos"
	"github.com/Linkify-Solutions-Inc/devops-tutorial-app/internal/config"
	"github.com/Linkify-Solutions-Inc/devops-tutorial-app/internal/contacts"
	"github.com/Linkify-Solutions-Inc/devops-tutorial-app/internal/flags"
	"github.com/Linkify-Solutions-Inc/devops-tutorial-app/internal/storage"
	"github.com/Linkify-Solutions-Inc/devops-tutorial-app/internal/telemetry"
	"github.com/Linkify-Solutions-Inc/devops-tutorial-app/migrations"
)

func main() {
	cfg := config.Load()
	slog.SetDefault(telemetry.NewLogger(slog.LevelInfo))

	if err := run(cfg); err != nil {
		slog.Error("api exited with error", "error", err)
		os.Exit(1)
	}
}

func run(cfg config.Config) error {
	ctx := context.Background()

	// If /chaos/slow-start armed a slow boot, honour it BEFORE opening the
	// listener so the readiness probe fails for the whole 90s. This is the
	// readiness-vs-startup-probe lesson.
	var chaosCtl *chaos.Chaos
	if cfg.ChaosEnabled {
		chaosCtl = chaos.New(cfg.ChaosSlowStart)
		if chaosCtl.SlowStartArmed() {
			slog.Warn("chaos slow-start armed")
			chaosCtl.WaitSlowStart(ctx)
		}
	}

	shutdownTelemetry, err := telemetry.Setup(ctx, cfg.ServiceName, cfg.Version, cfg.OTLPEndpoint)
	if err != nil {
		return err
	}
	defer func() {
		flushCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := shutdownTelemetry(flushCtx); err != nil {
			slog.Error("telemetry shutdown failed", "error", err)
		}
	}()

	pool, err := storage.NewPostgres(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := storage.Migrate(ctx, pool, migrations.FS); err != nil {
		return err
	}

	rdb, err := storage.NewRedis(ctx, cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	if err != nil {
		return err
	}
	defer rdb.Close()

	if err := flags.Init(); err != nil {
		return err
	}

	vi := api.VersionInfo{
		Version:   cfg.Version,
		Commit:    cfg.Commit,
		BuildTime: cfg.BuildTime,
		Flavour:   cfg.Flavour,
	}
	server := api.NewServer(contacts.NewStore(pool), rdb, chaosCtl, vi, cfg.ServiceName)

	httpServer := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           server.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() {
		slog.Info("api listening", "addr", cfg.HTTPAddr)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
		}
	}()

	sigCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	select {
	case err := <-serveErr:
		return err
	case <-sigCtx.Done():
		slog.Info("shutdown signal received")
	}

	// Graceful shutdown, in order:
	//   1. Stop routing new traffic: readiness flips to 503, so the load
	//      balancer stops sending requests here.
	//   2. Optionally delay, simulating slow in-flight work (SHUTDOWN_DELAY) so
	//      Part 4 can observe connection draining and PodDisruptionBudgets.
	//   3. Drain in-flight requests (bounded by SHUTDOWN_GRACE_SECONDS).
	//   4. Close Redis and Postgres (via the deferred closes above).
	server.SetDraining(true)

	if cfg.ShutdownDelay > 0 {
		slog.Warn("draining: delaying shutdown to simulate slow in-flight work", "delay", cfg.ShutdownDelay.String())
		time.Sleep(cfg.ShutdownDelay)
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		slog.Error("graceful shutdown failed", "error", err)
		return err
	}

	slog.Info("shutdown complete")
	return nil
}
