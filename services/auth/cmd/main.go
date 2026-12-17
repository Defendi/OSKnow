package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/osknow/osknow/services/auth/internal/application"
	"github.com/osknow/osknow/services/auth/internal/infrastructure"
	"github.com/osknow/osknow/services/auth/internal/presentation"
	"github.com/osknow/osknow/services/shared/config"
	"github.com/osknow/osknow/services/shared/health"
	"github.com/osknow/osknow/services/shared/httpx"
)

var requiredEnv = []string{
	"DATABASE_URL",
	"GOOGLE_CLIENT_ID",
	"GOOGLE_CLIENT_SECRET",
	"GOOGLE_REDIRECT_URI",
	"SESSION_SECRET",
}

func main() {
	cfg, err := config.LoadServiceConfig("auth", requiredEnv)
	if err != nil {
		fmt.Fprintf(os.Stderr, "startup failed: %v\n", err)
		os.Exit(1)
	}

	logger := httpx.NewLogger(cfg.ServiceName, cfg.LogLevel)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, cfg.Require("DATABASE_URL"))
	if err != nil {
		logger.Error("failed to create postgres pool", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	repo := infrastructure.NewPostgresAuthRepository(pool)
	hasher := infrastructure.NewArgon2idPasswordHasher()
	tokens := infrastructure.NewSecureTokenGenerator()
	authService := application.NewAuthService(repo, hasher, tokens)

	cookieSecure := !strings.EqualFold(strings.TrimSpace(os.Getenv("COOKIE_SECURE")), "false")
	authHandler := presentation.NewAuthHandler(authService, cookieSecure, logger)

	checks := map[string]health.DependencyCheck{
		"postgres": func(checkCtx context.Context) error {
			return pool.Ping(checkCtx)
		},
	}

	router := presentation.NewRouter(checks, authHandler)

	if err := httpx.ServeWithGracefulShutdown(cfg.Port, router, logger); err != nil {
		logger.Error("server exited with error", "error", err)
		os.Exit(1)
	}
}
