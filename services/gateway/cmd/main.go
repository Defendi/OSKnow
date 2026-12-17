package main

import (
	"fmt"
	"os"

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
