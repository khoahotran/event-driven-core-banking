package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/khoahotran/event-driven-core-banking/internal/api"
	"github.com/khoahotran/event-driven-core-banking/internal/application"
	"github.com/khoahotran/event-driven-core-banking/internal/config"
	"github.com/khoahotran/event-driven-core-banking/internal/infrastructure/firestore"
	"github.com/khoahotran/event-driven-core-banking/internal/infrastructure/monitoring"

	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/playground"
	"github.com/khoahotran/event-driven-core-banking/internal/api/graphql"
)

func main() {
	cfg := config.Load()

	// Setup Structured Logger
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	slog.SetDefault(logger)
	logger.Info("Starting Banking Server", "port", cfg.Port, "env", "dev", "project_id", cfg.ProjectID)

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
	projectionRepo := firestore.NewProjectionRepository(client)

	// Application
	accountService := application.NewAccountService(eventStore, snapshotStore)

	// API
	router := api.NewRouter(accountService, projectionRepo)
	engine := gin.Default()

	// Monitoring Middleware
	engine.Use(monitoring.PrometheusMiddleware())

	router.SetupRoutes(engine)

	// Metrics Endpoint
	engine.GET("/metrics", gin.WrapH(promhttp.Handler()))

	// GraphQL
	gqlConfig := graphql.Config{Resolvers: &graphql.Resolver{
		AccountService: accountService,
		ProjectionRepo: projectionRepo,
	}}
	gqlSrv := handler.NewDefaultServer(graphql.NewExecutableSchema(gqlConfig))

	engine.POST("/graphql", func(c *gin.Context) {
		gqlSrv.ServeHTTP(c.Writer, c.Request)
	})
	engine.GET("/playground", func(c *gin.Context) {
		playground.Handler("GraphQL", "/graphql").ServeHTTP(c.Writer, c.Request)
	})

	srv := &http.Server{
		Addr:    ":" + cfg.Port,
		Handler: engine,
	}

	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("listen failed", "error", err)
			os.Exit(1)
		}
	}()
	logger.Info("Server exited properly")

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		logger.Error("Server forced to shutdown", "error", err)
		os.Exit(1)
	}
}
