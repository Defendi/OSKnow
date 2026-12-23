package main

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/osknow/osknow/services/audit-service/internal/application"
	"github.com/osknow/osknow/services/audit-service/internal/infrastructure"
	"github.com/osknow/osknow/services/audit-service/internal/presentation"
	"github.com/osknow/osknow/services/shared/audit"
	"github.com/osknow/osknow/services/shared/config"
	"github.com/osknow/osknow/services/shared/health"
	"github.com/osknow/osknow/services/shared/httpx"
)

var requiredEnv = []string{
	"DATABASE_URL",
	"RABBITMQ_URL",
}

func main() {
	cfg, err := config.LoadServiceConfig("audit-service", requiredEnv)
	if err != nil {
		fmt.Fprintf(os.Stderr, "startup failed: %v\n", err)
		os.Exit(1)
	}

	logger := httpx.NewLogger(cfg.ServiceName, cfg.LogLevel)

	retentionDays := application.DefaultRetentionDays
	if raw := strings.TrimSpace(os.Getenv("AUDIT_RETENTION_DAYS")); raw != "" {
		parsed, parseErr := strconv.Atoi(raw)
		if parseErr != nil || parsed <= 0 {
			logger.Error("invalid AUDIT_RETENTION_DAYS", "value", raw)
			os.Exit(1)
		}
		retentionDays = parsed
	}

	poolCtx, poolCancel := context.WithTimeout(context.Background(), 10*time.Second)
	pool, err := pgxpool.New(poolCtx, cfg.Require("DATABASE_URL"))
	poolCancel()
	if err != nil {
		logger.Error("failed to create postgres pool", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	repo := infrastructure.NewPostgresAuditRepository(pool)
	svc := application.NewService(repo, retentionDays)

	queueName := strings.TrimSpace(os.Getenv("AUDIT_QUEUE_NAME"))
	if queueName == "" {
		queueName = audit.DefaultQueueName
	}
	consumer, err := infrastructure.NewRabbitMQConsumer(cfg.Require("RABBITMQ_URL"), queueName, svc, logger)
	if err != nil {
		logger.Error("failed to initialize rabbitmq audit consumer", "error", err)
		os.Exit(1)
	}
	defer func() { _ = consumer.Close() }()

	consumerCtx, consumerCancel := context.WithCancel(context.Background())
	defer consumerCancel()
	go consumer.Start(consumerCtx)
	logger.Info("audit consumer started", "queue", queueName, "retention_days", retentionDays)

	checks := map[string]health.DependencyCheck{
		"postgres": func(checkCtx context.Context) error {
			return pool.Ping(checkCtx)
		},
		"rabbitmq": func(checkCtx context.Context) error {
			return consumer.Ping(checkCtx)
		},
	}

	router := presentation.NewRouter(checks, svc, logger)
	if err := httpx.ServeWithGracefulShutdown(cfg.Port, router, logger); err != nil {
		logger.Error("server exited with error", "error", err)
		os.Exit(1)
	}
}
