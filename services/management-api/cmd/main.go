package main

import (
	"fmt"
	"os"
	"time"

	"github.com/osknow/osknow/services/management-api/internal/application"
	"github.com/osknow/osknow/services/management-api/internal/presentation"
	"github.com/osknow/osknow/services/shared/config"
	"github.com/osknow/osknow/services/shared/health"
	"github.com/osknow/osknow/services/shared/httpx"
)

var requiredEnv = []string{
	"GATEWAY_SERVICE_URL",
	"AUTH_SERVICE_URL",
	"CORE_SERVICE_URL",
}

func main() {
	cfg, err := config.LoadServiceConfig("management-api", requiredEnv)
	if err != nil {
		fmt.Fprintf(os.Stderr, "startup failed: %v\n", err)
		os.Exit(1)
	}

	logger := httpx.NewLogger(cfg.ServiceName, cfg.LogLevel)

	aggregator := application.NewHealthAggregator([]application.ServiceEndpoint{
		{Name: "gateway", URL: cfg.Require("GATEWAY_SERVICE_URL")},
		{Name: "auth", URL: cfg.Require("AUTH_SERVICE_URL")},
		{Name: "core", URL: cfg.Require("CORE_SERVICE_URL")},
	}, 1000*time.Millisecond, 1500*time.Millisecond)

	router := presentation.NewRouter(map[string]health.DependencyCheck{}, aggregator)

	if err := httpx.ServeWithGracefulShutdown(cfg.Port, router, logger); err != nil {
		logger.Error("server exited with error", "error", err)
		os.Exit(1)
	}
}
