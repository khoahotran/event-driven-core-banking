package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/khoahotran/event-driven-core-banking/internal/application"
	"github.com/khoahotran/event-driven-core-banking/internal/config"
	"github.com/khoahotran/event-driven-core-banking/internal/infrastructure/firestore"
)

func main() {
	cfg := config.Load()

	// Setup Structured Logger
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	slog.SetDefault(logger)
	logger.Info("Starting Banking Workers", "env", "dev", "project_id", cfg.ProjectID)

	ctx := context.Background()

	// Firestore Client
	client, err := firestore.NewClient(ctx, cfg.ProjectID)
	if err != nil {
		logger.Error("Unable to create firestore client", "error", err)
		os.Exit(1)
	}
	defer client.Close()

	// Infrastructure
	eventStore := firestore.NewEventStore(client)
	snapshotStore := firestore.NewSnapshotStore(client)
	checkpointStore := firestore.NewCheckpointStore(client)
	projectionRepo := firestore.NewProjectionRepository(client)

	// Application Services
	accountService := application.NewAccountService(eventStore, snapshotStore)

	// Workers
	sagaManager := application.NewSagaManager(eventStore, accountService, checkpointStore)
	sagaManager.Start()

	// Projection Worker
	projectionWorker := application.NewProjectionWorker(eventStore, projectionRepo, checkpointStore)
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
