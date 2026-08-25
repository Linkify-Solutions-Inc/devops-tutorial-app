// Command worker is the async process that drains jobs from Redis and writes
// results back to Postgres. It shares internal/ with the API, differing only in
// the entrypoint.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Linkify-Solutions-Inc/devops-tutorial-app/internal/config"
	"github.com/Linkify-Solutions-Inc/devops-tutorial-app/internal/contacts"
	"github.com/Linkify-Solutions-Inc/devops-tutorial-app/internal/flags"
	"github.com/Linkify-Solutions-Inc/devops-tutorial-app/internal/storage"
	"github.com/Linkify-Solutions-Inc/devops-tutorial-app/internal/telemetry"
	"github.com/Linkify-Solutions-Inc/devops-tutorial-app/internal/worker"
	"github.com/Linkify-Solutions-Inc/devops-tutorial-app/migrations"
)

func main() {
	cfg := config.Load()
	slog.SetDefault(telemetry.NewLogger(slog.LevelInfo))

	if err := run(cfg); err != nil {
		slog.Error("worker exited with error", "error", err)
		os.Exit(1)
	}
}

func run(cfg config.Config) error {
	ctx := context.Background()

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

	// The worker migrates too (guarded by an advisory lock) so it is safe to
	// start before or alongside the API.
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

	w := worker.New(rdb, contacts.NewStore(pool), cfg.ServiceName)

	// SIGTERM cancels the consume loop; the worker finishes the job in flight
	// before the deferred closes run.
	sigCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	return w.Run(sigCtx)
}
