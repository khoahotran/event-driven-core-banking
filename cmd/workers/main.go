package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/khoahotran/event-driven-core-banking/internal/application"
	"github.com/khoahotran/event-driven-core-banking/internal/config"
	"github.com/khoahotran/event-driven-core-banking/internal/infrastructure/postgres"
)

func main() {
	cfg := config.Load()

	// Setup Structured Logger
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	slog.SetDefault(logger)
	logger.Info("Starting Banking Workers", "env", "dev")

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("Unable to connect to database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	// Infrastructure
	eventStore := postgres.NewEventStore(pool)
	snapshotStore := postgres.NewSnapshotStore(pool)
	checkpointStore := postgres.NewCheckpointStore(pool)

	// Application Services
	accountService := application.NewAccountService(eventStore, snapshotStore)

	// Workers
	sagaManager := application.NewSagaManager(eventStore, accountService, checkpointStore)
	sagaManager.Start()

	// Projection Worker
	projectionWorker := application.NewProjectionWorker(eventStore, postgres.NewProjectionRepository(pool), checkpointStore)
	projectionWorker.Start()

	// Fraud Worker
	fraudWorker := application.NewFraudWorker(eventStore, accountService, checkpointStore)
	fraudWorker.Start()

	logger.Info("Workers running...")

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	sagaManager.Stop()
	projectionWorker.Stop()
	fraudWorker.Stop()
	logger.Info("Workers stopped")
}
