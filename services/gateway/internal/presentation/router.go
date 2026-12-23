package presentation

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"github.com/osknow/osknow/services/gateway/internal/domain"
	"github.com/osknow/osknow/services/shared/health"
)

const sessionInfoContextKey contextKey = "session_info"

// RouterConfig agrupa as dependências para inicialização do roteador HTTP do gateway.
type RouterConfig struct {
	HealthChecks     map[string]health.DependencyCheck
	AuthServiceURL   string
	CoreServiceURL   string
	SearchServiceURL string
	WebBackofficeURL string
	SessionValidator domain.SessionValidator
	Logger           *slog.Logger
}

// NewRouter configura as rotas HTTP, proxies reversos e middlewares de segurança do gateway.
func NewRouter(cfg RouterConfig) (http.Handler, error) {
	if cfg.SessionValidator == nil {
		return nil, errors.New("gateway: SessionValidator obrigatório")
	}

	authTarget, err := parseServiceURL("AUTH_SERVICE_URL", cfg.AuthServiceURL)
	if err != nil {
		return nil, err
	}
	coreTarget, err := parseServiceURL("CORE_SERVICE_URL", cfg.CoreServiceURL)
	if err != nil {
		return nil, err
	}

	var backofficePublicProxy http.Handler
	var backofficeProtectedProxy http.Handler
	if strings.TrimSpace(cfg.WebBackofficeURL) != "" {
		backofficeTarget, err := parseServiceURL("WEB_BACKOFFICE_URL", cfg.WebBackofficeURL)
		if err != nil {
			return nil, err
		}
		backofficePublicProxy = newReverseProxy(backofficeTarget, false, cfg.Logger)
		backofficeProtectedProxy = newReverseProxy(backofficeTarget, true, cfg.Logger)
	}

	logger := cfg.Logger
	if logger == nil {
		logger = slog.New(slog.NewJSONHandler(io.Discard, nil))
	}

	authProxy := newReverseProxy(authTarget, false, logger)
	authProtectedProxy := newReverseProxy(authTarget, true, logger)
	coreProxy := newReverseProxy(coreTarget, true, logger)
	var searchProxy http.Handler
	if strings.TrimSpace(cfg.SearchServiceURL) != "" {
		searchTarget, err := parseServiceURL("SEARCH_SERVICE_URL", cfg.SearchServiceURL)
		if err != nil {
			return nil, err
		}
		searchProxy = newReverseProxy(searchTarget, true, logger)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", health.Handler("gateway", cfg.HealthChecks, 1500*time.Millisecond))

	writeGuard := health.WriteGuard(cfg.HealthChecks["postgres"])

	// Rotas públicas de autenticação (/auth/*) preservando Set-Cookie, Location e status HTTP.
	guardedAuthProxy := writeGuard(authProxy)
	mux.Handle("/auth/", guardedAuthProxy)
	mux.Handle("/auth", guardedAuthProxy)

	// Bloqueia explicitamente rotas internas (/internal/*) de exposição pública via gateway.
	mux.HandleFunc("/internal/", func(w http.ResponseWriter, r *http.Request) {
		writeJSONError(w, http.StatusNotFound, "rota não encontrada")
	})

	// Rotas protegidas da API (/api/*) com validação fail-closed de sessão e bloqueio de escritas sem banco.
	apiUpstream := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isWorkspaceCredentialPath(r.URL.Path) {
			authProtectedProxy.ServeHTTP(w, r)
			return
		}
		if searchProxy != nil && isWorkspaceSearchPath(r.URL.Path) {
			searchProxy.ServeHTTP(w, r)
			return
		}
		coreProxy.ServeHTTP(w, r)
	})
	protectedAPI := writeGuard(requireSession(cfg.SessionValidator, logger, apiUpstream))
	mux.Handle("/api/", protectedAPI)
	mux.Handle("/api", protectedAPI)

	// Rotas de páginas/backoffice (opcionais nesta etapa).
	mux.Handle("/", backofficeOrFallbackHandler(cfg.SessionValidator, logger, backofficePublicProxy, backofficeProtectedProxy))

	return CorrelationAndLoggingMiddleware(logger, mux), nil
}

func backofficeOrFallbackHandler(validator domain.SessionValidator, logger *slog.Logger, publicProxy, protectedProxy http.Handler) http.Handler {
	protectedHandler := requireSession(validator, logger, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if protectedProxy != nil {
			protectedProxy.ServeHTTP(w, r)
			return
		}
		writeJSONError(w, http.StatusNotFound, "rota não encontrada")
	}))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isPublicBackofficePath(r.URL.Path) && publicProxy != nil {
			publicProxy.ServeHTTP(w, r)
			return
		}
		protectedHandler.ServeHTTP(w, r)
	})
}

func isWorkspaceSearchPath(path string) bool {
	trimmed := strings.TrimSuffix(path, "/")
	const prefix = "/api/v1/workspaces/"
	if !strings.HasPrefix(trimmed, prefix) {
		return false
	}
	rest := strings.TrimPrefix(trimmed, prefix)
	parts := strings.Split(rest, "/")
	return len(parts) == 2 && parts[0] != "" && parts[1] == "search"
}

func isWorkspaceCredentialPath(path string) bool {
	trimmed := strings.TrimSuffix(path, "/")
	const prefix = "/api/v1/workspaces/"
	if !strings.HasPrefix(trimmed, prefix) {
		return false
	}
	rest := strings.TrimPrefix(trimmed, prefix)
	parts := strings.Split(rest, "/")
	if len(parts) < 2 || parts[0] == "" {
		return false
	}
	return parts[1] == "api-keys" || parts[1] == "mcp-tokens"
}

func isPublicBackofficePath(path string) bool {
	if path == "/login" || path == "/login/" {
		return true
	}
	if strings.HasPrefix(path, "/assets/") || strings.HasPrefix(path, "/images/") {
		return true
	}
	return path == "/favicon.ico" || path == "/favicon.svg" || path == "/apple-touch-icon.png"
}

func requireSession(validator domain.SessionValidator, logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		corrID := CorrelationIDFromContext(r.Context())

		cookie, err := r.Cookie(SessionCookieName)
		if err != nil || strings.TrimSpace(cookie.Value) == "" {
			handleUnauthorized(w, r)
			return
		}

		info, err := validator.ValidateSession(r.Context(), cookie.Value, corrID)
		if err != nil {
			if errors.Is(err, domain.ErrUnauthorized) {
				handleUnauthorized(w, r)
				return
			}
			logger.Error("session_validation_failed", "correlation_id", corrID, "error", err)
			writeJSONError(w, http.StatusServiceUnavailable, "serviço de autenticação indisponível")
			return
		}

		if info == nil || strings.TrimSpace(info.User.ID) == "" || info.Workspace == nil || strings.TrimSpace(info.Workspace.ID) == "" {
			handleUnauthorized(w, r)
			return
		}

		setAuditContext(r.Context(), info.User.ID, info.Workspace.ID)
		ctx := context.WithValue(r.Context(), sessionInfoContextKey, info)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func handleUnauthorized(w http.ResponseWriter, r *http.Request) {
	if IsHTMLNavigationRequest(r) {
		returnTo := SanitizeReturnTo(r.URL.RequestURI())
		loginURL := "/login?return_to=" + url.QueryEscape(returnTo)
		http.Redirect(w, r, loginURL, http.StatusFound)
		return
	}
	writeJSONError(w, http.StatusUnauthorized, "sessão inválida ou expirada")
}

func newReverseProxy(target *url.URL, injectIdentity bool, logger *slog.Logger) http.Handler {
	proxy := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.SetXForwarded()

			// Regra crítica de segurança: remover quaisquer headers de identidade enviados pelo cliente.
			StripSpoofedHeaders(pr.Out.Header)

			if corrID := CorrelationIDFromContext(pr.In.Context()); corrID != "" {
				pr.Out.Header.Set(HeaderCorrelationID, corrID)
			}

			if injectIdentity {
				if info, ok := pr.In.Context().Value(sessionInfoContextKey).(*domain.SessionInfo); ok && info != nil {
					pr.Out.Header.Set(HeaderUserID, info.User.ID)
					if info.Workspace != nil {
						pr.Out.Header.Set(HeaderTenantID, info.Workspace.ID)
					}
				}
			}
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			corrID := CorrelationIDFromContext(r.Context())
			if logger != nil {
				logger.Error("upstream_proxy_error",
					"correlation_id", corrID,
					"target", target.Host,
					"path", r.URL.Path,
					"error", err,
				)
			}
			writeJSONError(w, http.StatusBadGateway, "serviço downstream indisponível")
		},
	}
	return proxy
}

func parseServiceURL(name, raw string) (*url.URL, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, fmt.Errorf("gateway: %s obrigatório", name)
	}
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("gateway: %s inválida (%q)", name, raw)
	}
	return u, nil
}
