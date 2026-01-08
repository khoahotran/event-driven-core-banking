package config

import (
	"log/slog"
	"os"
)

type Config struct {
	DatabaseURL string
	Port        string
	LogLevel    slog.Level
	ProjectID   string
}

func Load() *Config {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://user:password@localhost:5432/events_db"
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	logLevel := slog.LevelInfo
	if os.Getenv("LOG_LEVEL") == "debug" {
		logLevel = slog.LevelDebug
	}

	projectID := os.Getenv("PROJECT_ID")
	if projectID == "" {
		projectID = "event-driven-core-banking"
	}

	return &Config{
		DatabaseURL: dbURL,
		Port:        port,
		LogLevel:    logLevel,
		ProjectID:   projectID,
	}
}
