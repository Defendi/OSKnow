package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/osknow/osknow/services/gateway/internal/infrastructure"
	"github.com/osknow/osknow/services/gateway/internal/presentation"
	"github.com/osknow/osknow/services/shared/config"
	"github.com/osknow/osknow/services/shared/health"
	"github.com/osknow/osknow/services/shared/httpx"
)

var requiredEnv = []string{
	"DATABASE_URL",
	"AUTH_SERVICE_URL",
	"CORE_SERVICE_URL",
	"SESSION_SECRET",
}

func main() {
	cfg, err := config.LoadServiceConfig("gateway", requiredEnv)
	if err != nil {
		fmt.Fprintf(os.Stderr, "startup failed: %v\n", err)
		os.Exit(1)
	}

	logger := httpx.NewLogger(cfg.ServiceName, cfg.LogLevel)

	poolCtx, poolCancel := context.WithTimeout(context.Background(), 10*time.Second)
	pool, err := pgxpool.New(poolCtx, cfg.Require("DATABASE_URL"))
	poolCancel()
	if err != nil {
		logger.Error("failed to create postgres pool")
		os.Exit(1)
	}
	defer pool.Close()

	pgCheck := func(checkCtx context.Context) error {
		return pool.Ping(checkCtx)
	}

	authClient := infrastructure.NewAuthClient(cfg.Require("AUTH_SERVICE_URL"), 3*time.Second)

	router, err := presentation.NewRouter(presentation.RouterConfig{
		HealthChecks: map[string]health.DependencyCheck{
			"postgres": pgCheck,
		},
		AuthServiceURL:   cfg.Require("AUTH_SERVICE_URL"),
		CoreServiceURL:   cfg.Require("CORE_SERVICE_URL"),
		SearchServiceURL: os.Getenv("SEARCH_SERVICE_URL"),
		WebBackofficeURL: os.Getenv("WEB_BACKOFFICE_URL"),
		SessionValidator: authClient,
		APIKeyValidator:  authClient,
		Logger:           logger,
	})
	if err != nil {
		logger.Error("invalid gateway router configuration", "error", err)
		os.Exit(1)
	}

	if err := httpx.ServeWithGracefulShutdown(cfg.Port, router, logger); err != nil {
		logger.Error("server exited with error", "error", err)
		os.Exit(1)
	}
}
