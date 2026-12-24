package main

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/osknow/osknow/services/auth/internal/application"
	"github.com/osknow/osknow/services/auth/internal/infrastructure"
	"github.com/osknow/osknow/services/auth/internal/presentation"
	"github.com/osknow/osknow/services/shared/audit"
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
	googleProvider := infrastructure.NewGoogleOAuthProvider(infrastructure.GoogleOAuthConfig{
		ClientID:     cfg.Require("GOOGLE_CLIENT_ID"),
		ClientSecret: cfg.Require("GOOGLE_CLIENT_SECRET"),
		RedirectURI:  cfg.Require("GOOGLE_REDIRECT_URI"),
		AuthURL:      os.Getenv("GOOGLE_AUTH_URL"),
		TokenURL:     os.Getenv("GOOGLE_TOKEN_URL"),
		UserInfoURL:  os.Getenv("GOOGLE_USERINFO_URL"),
	})
	authService := application.NewAuthService(repo, hasher, tokens).WithOAuth(googleProvider, cfg.Require("SESSION_SECRET"))

	localAuthEnabled := parseBoolEnv("LOCAL_AUTH_ENABLED", true)
	localRegEnabled := parseBoolEnv("LOCAL_REGISTRATION_ENABLED", true)
	googleAuthEnabled := parseBoolEnv("GOOGLE_AUTH_ENABLED", strings.TrimSpace(os.Getenv("GOOGLE_CLIENT_ID")) != "")
	authService.WithAuthFlags(localAuthEnabled, localRegEnabled, googleAuthEnabled)

	lldapURL := strings.TrimSpace(os.Getenv("LLDAP_URL"))
	lldapEnabledEnv := strings.TrimSpace(os.Getenv("LLDAP_ENABLED"))
	lldapEnabled := strings.EqualFold(lldapEnabledEnv, "true") || (lldapEnabledEnv == "" && lldapURL != "")
	if lldapEnabled {
		timeoutSec := 5
		if rawTimeout := strings.TrimSpace(os.Getenv("LLDAP_TIMEOUT_SECONDS")); rawTimeout != "" {
			if parsed, parseErr := strconv.Atoi(rawTimeout); parseErr == nil && parsed > 0 {
				timeoutSec = parsed
			}
		}
		lldapProvider, lldapErr := infrastructure.NewLLDAPProvider(infrastructure.LLDAPConfig{
			URL:             lldapURL,
			BaseDN:          os.Getenv("LLDAP_BASE_DN"),
			BindDN:          os.Getenv("LLDAP_BIND_DN"),
			BindPassword:    os.Getenv("LLDAP_BIND_PASSWORD"),
			UserSearchBase:  os.Getenv("LLDAP_USER_SEARCH_BASE"),
			GroupSearchBase: os.Getenv("LLDAP_GROUP_SEARCH_BASE"),
			AdminGroup:      os.Getenv("LLDAP_ADMIN_GROUP"),
			Timeout:         time.Duration(timeoutSec) * time.Second,
		})
		if lldapErr != nil {
			logger.Error("lldap_provider_init_failed", "error", lldapErr)
			os.Exit(1)
		}
		authService.WithLLDAP(lldapProvider, true)
		logger.Info("lldap_provider_enabled", "url", lldapURL, "admin_group", strings.TrimSpace(os.Getenv("LLDAP_ADMIN_GROUP")))
	}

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

	cookieSecure := !strings.EqualFold(strings.TrimSpace(os.Getenv("COOKIE_SECURE")), "false")
	profileHandler := presentation.NewProfileHandler(authService, logger).WithAuditPublisher(auditPub)
	authHandler := presentation.NewAuthHandler(authService, cookieSecure, logger).
		WithAuditPublisher(auditPub).
		WithProfileHandler(profileHandler)

	credRepo := infrastructure.NewPostgresCredentialsRepository(pool)
	credService := application.NewCredentialsService(credRepo, tokens)
	credHandler := presentation.NewCredentialsHandler(credService, logger).WithAuditPublisher(auditPub)

	checks := map[string]health.DependencyCheck{
		"postgres": func(checkCtx context.Context) error {
			return pool.Ping(checkCtx)
		},
	}

	router := presentation.NewRouter(checks, authHandler, credHandler)

	if err := httpx.ServeWithGracefulShutdown(cfg.Port, router, logger); err != nil {
		logger.Error("server exited with error", "error", err)
		os.Exit(1)
	}
}

func parseBoolEnv(key string, fallback bool) bool {
	raw := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	switch raw {
	case "true", "1", "yes", "on":
		return true
	case "false", "0", "no", "off":
		return false
	default:
		return fallback
	}
}
