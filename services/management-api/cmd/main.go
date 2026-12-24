package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/osknow/osknow/services/management-api/internal/application"
	"github.com/osknow/osknow/services/management-api/internal/infrastructure"
	"github.com/osknow/osknow/services/management-api/internal/presentation"
	"github.com/osknow/osknow/services/shared/audit"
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

	var auditPub audit.Publisher = audit.NoopPublisher{}
	if rabbitURL := strings.TrimSpace(os.Getenv("RABBITMQ_URL")); rabbitURL != "" {
		pub, pubErr := audit.NewAsyncRabbitPublisher(rabbitURL, audit.DefaultQueueName, logger)
		if pubErr != nil {
			logger.Warn("audit_publisher_disabled", "error", pubErr)
		} else {
			defer func() { _ = pub.Close() }()
			auditPub = pub
		}
	}

	var adminChecker presentation.AdminChecker
	var adminService *application.AdminService
	if dbURL := strings.TrimSpace(os.Getenv("DATABASE_URL")); dbURL != "" {
		poolCtx, poolCancel := context.WithTimeout(context.Background(), 10*time.Second)
		pool, poolErr := pgxpool.New(poolCtx, dbURL)
		poolCancel()
		if poolErr != nil {
			logger.Error("failed to create postgres pool")
			os.Exit(1)
		}
		defer pool.Close()
		adminChecker = infrastructure.NewPostgresAdminChecker(pool)
		adminRepo := infrastructure.NewPostgresAdminRepository(pool)
		coreCleanupClient := infrastructure.NewCoreInternalClient(cfg.Require("CORE_SERVICE_URL"), nil)
		adminService = application.NewAdminService(adminRepo, auditPub).WithCoreCleanupClient(coreCleanupClient)
	}

	rabbitClient := infrastructure.NewRabbitMQClient(
		envOrDefault("RABBITMQ_MANAGEMENT_URL", "http://rabbitmq:15672"),
		envOrDefault("RABBITMQ_USER", "osknow"),
		envOrDefault("RABBITMQ_PASS", "osknow_dev_pass"),
		os.Getenv("RABBITMQ_URL"),
	)

	healthEndpoints := []application.ServiceEndpoint{
		{Name: "gateway", URL: cfg.Require("GATEWAY_SERVICE_URL")},
		{Name: "auth", URL: cfg.Require("AUTH_SERVICE_URL")},
		{Name: "core", URL: cfg.Require("CORE_SERVICE_URL")},
	}
	aggregator := application.NewHealthAggregator(healthEndpoints, 1000*time.Millisecond, 1500*time.Millisecond)

	allEndpoints := []application.ServiceEndpoint{
		{Name: "gateway", URL: cfg.Require("GATEWAY_SERVICE_URL")},
		{Name: "auth", URL: cfg.Require("AUTH_SERVICE_URL")},
		{Name: "core", URL: cfg.Require("CORE_SERVICE_URL")},
		{Name: "management-api", URL: envOrDefault("MANAGEMENT_SERVICE_URL", fmt.Sprintf("http://127.0.0.1:%d", cfg.Port))},
		{Name: "ingestion-workers", URL: envOrDefault("INGESTION_WORKERS_URL", "http://ingestion-workers:8084")},
		{Name: "search-service", URL: envOrDefault("SEARCH_SERVICE_URL", "http://search-service:8085")},
		{Name: "mcp-server", URL: envOrDefault("MCP_SERVER_URL", "http://mcp-server:8086")},
		{Name: "audit-service", URL: envOrDefault("AUDIT_SERVICE_URL", "http://audit-service:8087")},
	}
	opsService := application.NewOpsService(allEndpoints, rabbitClient)

	router := presentation.NewRouter(map[string]health.DependencyCheck{}, aggregator, presentation.OpsRouterConfig{
		OpsService:   opsService,
		AdminService: adminService,
		AdminChecker: adminChecker,
	})

	if err := httpx.ServeWithGracefulShutdown(cfg.Port, router, logger); err != nil {
		logger.Error("server exited with error", "error", err)
		os.Exit(1)
	}
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
