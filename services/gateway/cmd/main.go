package main

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/osknow/osknow/services/gateway/internal/infrastructure"
	"github.com/osknow/osknow/services/gateway/internal/presentation"
	"github.com/osknow/osknow/services/shared/audit"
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

	var auditPub audit.Publisher = audit.NoopPublisher{}
	if rabbitURL := strings.TrimSpace(os.Getenv("RABBITMQ_URL")); rabbitURL != "" {
		pub, pubErr := audit.NewAsyncRabbitPublisher(rabbitURL, audit.DefaultQueueName, logger)
		if pubErr != nil {
			logger.Warn("audit publisher disabled", "error", pubErr)
		} else {
			auditPub = pub
			defer func() { _ = pub.Close() }()
		}
	}

	rateLimiter := infrastructure.NewTokenBucketLimiter(infrastructure.RateLimitConfig{
		WorkspaceRPM:    parsePositiveIntEnv("RATE_LIMIT_WORKSPACE_RPM", infrastructure.DefaultWorkspaceRPM),
		WorkspaceBurst:  parsePositiveIntEnv("RATE_LIMIT_WORKSPACE_BURST", infrastructure.DefaultWorkspaceBurst),
		CredentialRPM:   parsePositiveIntEnv("RATE_LIMIT_CREDENTIAL_RPM", infrastructure.DefaultCredentialRPM),
		CredentialBurst: parsePositiveIntEnv("RATE_LIMIT_CREDENTIAL_BURST", infrastructure.DefaultCredentialBurst),
	})

	router, err := presentation.NewRouter(presentation.RouterConfig{
		HealthChecks: map[string]health.DependencyCheck{
			"postgres": pgCheck,
		},
		AuthServiceURL:   cfg.Require("AUTH_SERVICE_URL"),
		CoreServiceURL:   cfg.Require("CORE_SERVICE_URL"),
		SearchServiceURL: os.Getenv("SEARCH_SERVICE_URL"),
		AuditServiceURL:  os.Getenv("AUDIT_SERVICE_URL"),
		ManagementAPIURL: os.Getenv("MANAGEMENT_API_URL"),
		WebBackofficeURL: os.Getenv("WEB_BACKOFFICE_URL"),
		SessionValidator: authClient,
		APIKeyValidator:  authClient,
		RateLimiter:      rateLimiter,
		AuditPublisher:   auditPub,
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

func parsePositiveIntEnv(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v <= 0 {
		return fallback
	}
	return v
}
