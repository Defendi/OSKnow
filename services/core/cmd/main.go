package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/osknow/osknow/services/core/internal/presentation"
	"github.com/osknow/osknow/services/shared/config"
	"github.com/osknow/osknow/services/shared/health"
	"github.com/osknow/osknow/services/shared/httpx"
	"github.com/osknow/osknow/services/shared/migrate"
)

var requiredEnv = []string{
	"DATABASE_URL",
}

func resolveMigrationsDir() string {
	if dir := strings.TrimSpace(os.Getenv("MIGRATIONS_DIR")); dir != "" {
		return dir
	}
	if info, err := os.Stat("/app/migrations"); err == nil && info.IsDir() {
		return "/app/migrations"
	}
	return "./migrations"
}

func main() {
	cfg, err := config.LoadServiceConfig("core", requiredEnv)
	if err != nil {
		fmt.Fprintf(os.Stderr, "startup failed: %v\n", err)
		os.Exit(1)
	}

	logger := httpx.NewLogger(cfg.ServiceName, cfg.LogLevel)

	migCtx, migCancel := context.WithTimeout(context.Background(), 30*time.Second)
	migRes, err := migrate.RunDir(migCtx, cfg.Require("DATABASE_URL"), resolveMigrationsDir())
	migCancel()
	if err != nil {
		logger.Error("database migration failed", "error", err)
		os.Exit(1)
	}
	logger.Info("database migrations verified", "applied", len(migRes.Applied), "skipped", len(migRes.Skipped))

	pgCheck, err := health.TCPCheckFromURL(cfg.Require("DATABASE_URL"), "5432")
	if err != nil {
		logger.Error("invalid database configuration", "error", err)
		os.Exit(1)
	}

	router := presentation.NewRouter(map[string]health.DependencyCheck{
		"postgres": pgCheck,
	})

	if err := httpx.ServeWithGracefulShutdown(cfg.Port, router, logger); err != nil {
		logger.Error("server exited with error", "error", err)
		os.Exit(1)
	}
}
