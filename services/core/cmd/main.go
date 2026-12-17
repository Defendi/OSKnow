package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/osknow/osknow/services/core/internal/application"
	"github.com/osknow/osknow/services/core/internal/infrastructure"
	"github.com/osknow/osknow/services/core/internal/presentation"
	"github.com/osknow/osknow/services/shared/config"
	"github.com/osknow/osknow/services/shared/health"
	"github.com/osknow/osknow/services/shared/httpx"
	"github.com/osknow/osknow/services/shared/migrate"
	"github.com/osknow/osknow/services/shared/storage"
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

	poolCtx, poolCancel := context.WithTimeout(context.Background(), 10*time.Second)
	pool, err := pgxpool.New(poolCtx, cfg.Require("DATABASE_URL"))
	poolCancel()
	if err != nil {
		logger.Error("failed to create postgres pool", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	storageCfg := storage.LoadConfigFromEnv()
	if _, err := storage.NewStorageAdapter(storageCfg); err != nil {
		logger.Error("failed to initialize storage adapter", "driver", storageCfg.Driver, "error", err)
		os.Exit(1)
	}
	logger.Info("storage adapter initialized", "driver", storageCfg.Driver)

	wsRepo := infrastructure.NewPostgresWorkspaceRepository(pool)
	kRepo := infrastructure.NewPostgresKnowledgeRepository(pool)
	docRepo := infrastructure.NewPostgresDocumentRepository(pool)
	tokens := infrastructure.NewSecureTokenGenerator()

	wsSvc := application.NewWorkspaceService(wsRepo, tokens)
	kSvc := application.NewKnowledgeService(wsRepo, kRepo)
	docSvc := application.NewDocumentService(kSvc, docRepo)

	wsHandler := presentation.NewWorkspaceHandler(wsSvc, logger)
	kHandler := presentation.NewKnowledgeHandler(kSvc, logger)
	docHandler := presentation.NewDocumentHandler(docSvc, logger)

	checks := map[string]health.DependencyCheck{
		"postgres": func(checkCtx context.Context) error {
			return pool.Ping(checkCtx)
		},
	}

	router := presentation.NewRouter(checks, presentation.RouterHandlers{
		Workspace: wsHandler,
		Knowledge: kHandler,
		Document:  docHandler,
	}, logger)

	if err := httpx.ServeWithGracefulShutdown(cfg.Port, router, logger); err != nil {
		logger.Error("server exited with error", "error", err)
		os.Exit(1)
	}
}
