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
	"strconv"
	"strings"
	"time"

	"github.com/osknow/osknow/services/gateway/internal/domain"
	"github.com/osknow/osknow/services/shared/audit"
	"github.com/osknow/osknow/services/shared/health"
	"github.com/osknow/osknow/services/shared/metrics"
)

const (
	sessionInfoContextKey  contextKey = "session_info"
	authIdentityContextKey contextKey = "auth_identity"
)

type authIdentity struct {
	userID           string
	tenantID         string
	authMethod       string
	platformRole     string
	credentialKey    string
	credentialPrefix string
}

// RouterConfig agrupa as dependências para inicialização do roteador HTTP do gateway.
type RouterConfig struct {
	HealthChecks     map[string]health.DependencyCheck
	AuthServiceURL   string
	CoreServiceURL   string
	SearchServiceURL string
	AuditServiceURL  string
	ManagementAPIURL string
	WebBackofficeURL string
	SessionValidator domain.SessionValidator
	APIKeyValidator  domain.APIKeyValidator
	RateLimiter      domain.RateLimiter
	AuditPublisher   audit.Publisher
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
	corePublicProxy := newReverseProxy(coreTarget, false, logger)
	coreProxy := newReverseProxy(coreTarget, true, logger)
	var searchProxy http.Handler
	if strings.TrimSpace(cfg.SearchServiceURL) != "" {
		searchTarget, err := parseServiceURL("SEARCH_SERVICE_URL", cfg.SearchServiceURL)
		if err != nil {
			return nil, err
		}
		searchProxy = newReverseProxy(searchTarget, true, logger)
	}
	var auditProxy http.Handler
	if strings.TrimSpace(cfg.AuditServiceURL) != "" {
		auditTarget, err := parseServiceURL("AUDIT_SERVICE_URL", cfg.AuditServiceURL)
		if err != nil {
			return nil, err
		}
		auditProxy = newReverseProxy(auditTarget, true, logger)
	}
	var managementProxy http.Handler
	if strings.TrimSpace(cfg.ManagementAPIURL) != "" {
		managementTarget, err := parseServiceURL("MANAGEMENT_API_URL", cfg.ManagementAPIURL)
		if err != nil {
			return nil, err
		}
		managementProxy = newReverseProxy(managementTarget, true, logger)
	}

	auditPub := cfg.AuditPublisher
	if auditPub == nil {
		auditPub = audit.NoopPublisher{}
	}

	reg := metrics.NewRegistry("gateway")
	mux := http.NewServeMux()
	mux.HandleFunc("/health", health.Handler("gateway", cfg.HealthChecks, 1500*time.Millisecond))
	mux.HandleFunc("/metrics", reg.Handler())

	writeGuard := health.WriteGuard(cfg.HealthChecks["postgres"])

	// Rotas públicas de autenticação (/auth/*) preservando Set-Cookie, Location e status HTTP.
	var authHandler http.Handler = authProxy
	if cfg.RateLimiter != nil {
		authHandler = authLoginRateLimitMiddleware(cfg.RateLimiter, authProxy)
	}
	guardedAuthProxy := writeGuard(authHandler)
	mux.Handle("/auth/", guardedAuthProxy)
	mux.Handle("/auth", guardedAuthProxy)

	// Bloqueia explicitamente rotas internas (/internal/*) de exposição pública via gateway.
	mux.HandleFunc("/internal/", func(w http.ResponseWriter, r *http.Request) {
		writeJSONError(w, http.StatusNotFound, "rota não encontrada")
	})

	apiKeyValidator := cfg.APIKeyValidator
	if apiKeyValidator == nil {
		if v, ok := cfg.SessionValidator.(domain.APIKeyValidator); ok {
			apiKeyValidator = v
		}
	}

	// Rota pública de configuração White-Label (GET /api/v1/config/public) sem exigir autenticação.
	mux.HandleFunc("/api/v1/config/public", NewPublicConfigHandler(nil))

	// Rotas públicas de compartilhamento somente-leitura (/api/v1/public/share/*) sem exigir sessão.
	var publicShareHandler http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			writeJSONError(w, http.StatusMethodNotAllowed, "método não permitido")
			return
		}
		corePublicProxy.ServeHTTP(w, r)
	})
	if cfg.RateLimiter != nil {
		publicShareHandler = publicShareRateLimitMiddleware(cfg.RateLimiter, publicShareHandler)
	}
	mux.Handle("/api/v1/public/share/", publicShareHandler)

	// Rotas protegidas da API (/api/*) com validação fail-closed (sessão humana ou API Key em rotas de workspace).
	apiUpstream := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isMePath(r.URL.Path) || isWorkspaceCredentialPath(r.URL.Path) {
			authProtectedProxy.ServeHTTP(w, r)
			return
		}
		if auditProxy != nil && isWorkspaceAuditPath(r.URL.Path) {
			auditProxy.ServeHTTP(w, r)
			return
		}
		if managementProxy != nil && isPlatformAdminPath(r.URL.Path) {
			managementProxy.ServeHTTP(w, r)
			return
		}
		if searchProxy != nil && isWorkspaceSearchPath(r.URL.Path) {
			if id, ok := r.Context().Value(authIdentityContextKey).(*authIdentity); ok && id != nil {
				actorType := audit.ActorHuman
				if id.authMethod == "api_key" {
					actorType = audit.ActorSystem
				}
				wsID, _ := extractWorkspaceIDFromPath(r.URL.Path)
				if wsID == "" {
					wsID = id.tenantID
				}
				auditPub.Publish(audit.AuditEvent{
					WorkspaceID:      wsID,
					ActorType:        actorType,
					ActorID:          id.userID,
					CredentialPrefix: id.credentialPrefix,
					ResourceType:     "search",
					Action:           "search.execute",
					Outcome:          audit.OutcomeSuccess,
					CorrelationID:    CorrelationIDFromContext(r.Context()),
				})
			}
			searchProxy.ServeHTTP(w, r)
			return
		}
		coreProxy.ServeHTTP(w, r)
	})
	var apiHandler http.Handler = requirePlatformAdmin(auditPub, apiUpstream)
	if cfg.RateLimiter != nil {
		apiHandler = rateLimitMiddleware(cfg.RateLimiter, auditPub, apiHandler)
	}
	protectedAPI := writeGuard(requireAPIAuth(cfg.SessionValidator, apiKeyValidator, auditPub, logger, apiHandler))
	mux.Handle("/api/", protectedAPI)
	mux.Handle("/api", protectedAPI)

	// Rotas de páginas/backoffice (opcionais nesta etapa).
	mux.Handle("/", backofficeOrFallbackHandler(cfg.SessionValidator, logger, backofficePublicProxy, backofficeProtectedProxy))

	return reg.Middleware(CorrelationAndLoggingMiddleware(logger, mux)), nil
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
			if isPublicSharePagePath(r.URL.Path) {
				w.Header().Set("X-Robots-Tag", "noindex, nofollow")
			}
			publicProxy.ServeHTTP(w, r)
			return
		}
		protectedHandler.ServeHTTP(w, r)
	})
}

func isOpsPath(path string) bool {
	trimmed := strings.TrimSuffix(path, "/")
	return trimmed == "/api/v1/ops" || strings.HasPrefix(trimmed, "/api/v1/ops/")
}

func isAdminPath(path string) bool {
	trimmed := strings.TrimSuffix(path, "/")
	return trimmed == "/api/v1/admin" || strings.HasPrefix(trimmed, "/api/v1/admin/")
}

func isObservabilityPath(path string) bool {
	trimmed := strings.TrimSuffix(path, "/")
	if isOpsPath(trimmed) {
		return true
	}
	if trimmed == "/api/v1/observability" || strings.HasPrefix(trimmed, "/api/v1/observability/") {
		return true
	}
	return trimmed == "/api/v1/services/health"
}

func isPlatformAdminPath(path string) bool {
	return isAdminPath(path) || isObservabilityPath(path)
}

func requirePlatformAdmin(auditPub audit.Publisher, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isPlatformAdminPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}

		id, ok := r.Context().Value(authIdentityContextKey).(*authIdentity)
		if !ok || id == nil {
			writeJSONError(w, http.StatusUnauthorized, "sessão inválida ou expirada")
			return
		}

		if id.authMethod == "api_key" || id.platformRole != "admin" {
			actorType := audit.ActorHuman
			if id.authMethod == "api_key" {
				actorType = audit.ActorSystem
			}
			auditPub.Publish(audit.AuditEvent{
				WorkspaceID:      id.tenantID,
				ActorType:        actorType,
				ActorID:          id.userID,
				CredentialPrefix: id.credentialPrefix,
				ResourceType:     "admin_rbac",
				Action:           r.Method + " " + r.URL.Path,
				Outcome:          audit.OutcomeDenied,
				CorrelationID:    CorrelationIDFromContext(r.Context()),
			})
			writeJSONError(w, http.StatusForbidden, "acesso restrito a administradores da plataforma")
			return
		}

		next.ServeHTTP(w, r)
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

func isWorkspaceAuditPath(path string) bool {
	trimmed := strings.TrimSuffix(path, "/")
	const prefix = "/api/v1/workspaces/"
	if !strings.HasPrefix(trimmed, prefix) {
		return false
	}
	rest := strings.TrimPrefix(trimmed, prefix)
	parts := strings.Split(rest, "/")
	return len(parts) >= 2 && parts[0] != "" && parts[1] == "audit-events"
}

func isMePath(path string) bool {
	trimmed := strings.TrimSuffix(path, "/")
	return trimmed == "/api/v1/me" || strings.HasPrefix(trimmed, "/api/v1/me/")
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

func isPublicSharePagePath(path string) bool {
	return path == "/share" || strings.HasPrefix(path, "/share/")
}

func isPublicBackofficePath(path string) bool {
	if path == "/login" || path == "/login/" {
		return true
	}
	if isPublicSharePagePath(path) {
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

		platformRole := strings.TrimSpace(info.User.PlatformRole)
		if platformRole == "" {
			platformRole = "user"
		}
		setAuditContext(r.Context(), info.User.ID, info.Workspace.ID)
		ctx := context.WithValue(r.Context(), sessionInfoContextKey, info)
		ctx = context.WithValue(ctx, authIdentityContextKey, &authIdentity{
			userID:        info.User.ID,
			tenantID:      info.Workspace.ID,
			platformRole:  platformRole,
			credentialKey: "user:" + info.User.ID,
		})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func requireAPIAuth(sessionValidator domain.SessionValidator, apiKeyValidator domain.APIKeyValidator, auditPub audit.Publisher, logger *slog.Logger, next http.Handler) http.Handler {
	sessionHandler := requireSession(sessionValidator, logger, next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Rotas administrativas e de observabilidade exigem estritamente sessão humana de administrador global.
		if isPlatformAdminPath(r.URL.Path) {
			if rawAPIKey, hasAPIKey := extractAPIKey(r); hasAPIKey {
				if _, cookieErr := r.Cookie(SessionCookieName); cookieErr != nil {
					auditPub.Publish(audit.AuditEvent{
						WorkspaceID:      "platform",
						ActorType:        audit.ActorSystem,
						ActorID:          "api_key",
						CredentialPrefix: rawAPIKey,
						ResourceType:     "admin_rbac",
						Action:           r.Method + " " + r.URL.Path,
						Outcome:          audit.OutcomeDenied,
						CorrelationID:    CorrelationIDFromContext(r.Context()),
					})
					writeJSONError(w, http.StatusForbidden, "rotas administrativas exigem sessão humana de administrador")
					return
				}
			}
			sessionHandler.ServeHTTP(w, r)
			return
		}

		// Perfil pessoal (/api/v1/me*), gestão de api-keys, mcp-tokens e consulta de audit-events exigem estritamente sessão humana.
		if isMePath(r.URL.Path) || isWorkspaceCredentialPath(r.URL.Path) || isWorkspaceAuditPath(r.URL.Path) {
			sessionHandler.ServeHTTP(w, r)
			return
		}

		rawAPIKey, hasAPIKey := extractAPIKey(r)
		if !hasAPIKey {
			sessionHandler.ServeHTTP(w, r)
			return
		}

		if apiKeyValidator == nil {
			writeJSONError(w, http.StatusServiceUnavailable, "validação de API Key indisponível")
			return
		}

		corrID := CorrelationIDFromContext(r.Context())
		wsID, ok := extractWorkspaceIDFromPath(r.URL.Path)
		if !ok {
			writeJSONError(w, http.StatusForbidden, "API Key permitida apenas em rotas de workspace")
			return
		}

		val, err := apiKeyValidator.ValidateAPIKey(r.Context(), rawAPIKey, corrID)
		if err != nil {
			auditPub.Publish(audit.AuditEvent{
				WorkspaceID:      wsID,
				ActorType:        audit.ActorSystem,
				ActorID:          "api_key",
				CredentialPrefix: rawAPIKey,
				ResourceType:     "rest_api",
				Action:           r.Method + " " + r.URL.Path,
				Outcome:          audit.OutcomeDenied,
				CorrelationID:    corrID,
			})
			switch {
			case errors.Is(err, domain.ErrUnauthorized):
				writeJSONError(w, http.StatusUnauthorized, "API Key inválida, revogada ou expirada")
			case errors.Is(err, domain.ErrForbidden):
				writeJSONError(w, http.StatusForbidden, "credencial não permitida no canal REST")
			default:
				logger.Error("api_key_validation_failed", "correlation_id", corrID, "error", err)
				writeJSONError(w, http.StatusServiceUnavailable, "serviço de autenticação indisponível")
			}
			return
		}

		if val == nil || !val.Valid || strings.TrimSpace(val.WorkspaceID) == "" || strings.TrimSpace(val.CreatedByUserID) == "" {
			auditPub.Publish(audit.AuditEvent{
				WorkspaceID:      wsID,
				ActorType:        audit.ActorSystem,
				ActorID:          "api_key",
				CredentialPrefix: rawAPIKey,
				ResourceType:     "rest_api",
				Action:           r.Method + " " + r.URL.Path,
				Outcome:          audit.OutcomeDenied,
				CorrelationID:    corrID,
			})
			writeJSONError(w, http.StatusUnauthorized, "API Key inválida, revogada ou expirada")
			return
		}

		if val.WorkspaceID != wsID {
			auditPub.Publish(audit.AuditEvent{
				WorkspaceID:      wsID,
				ActorType:        audit.ActorSystem,
				ActorID:          val.CreatedByUserID,
				CredentialPrefix: rawAPIKey,
				ResourceType:     "rest_api",
				Action:           r.Method + " " + r.URL.Path,
				Outcome:          audit.OutcomeDenied,
				CorrelationID:    corrID,
			})
			writeJSONError(w, http.StatusForbidden, "API Key não pertence ao workspace solicitado")
			return
		}

		if errMsg := authorizeAPIKeyRequest(r.Method, r.URL.Path, val); errMsg != "" {
			auditPub.Publish(audit.AuditEvent{
				WorkspaceID:      wsID,
				ActorType:        audit.ActorSystem,
				ActorID:          val.CreatedByUserID,
				CredentialPrefix: rawAPIKey,
				ResourceType:     "rest_api",
				Action:           r.Method + " " + r.URL.Path,
				Outcome:          audit.OutcomeDenied,
				CorrelationID:    corrID,
			})
			writeJSONError(w, http.StatusForbidden, errMsg)
			return
		}

		auditPub.Publish(audit.AuditEvent{
			WorkspaceID:      val.WorkspaceID,
			ActorType:        audit.ActorSystem,
			ActorID:          val.CreatedByUserID,
			CredentialPrefix: rawAPIKey,
			ResourceType:     "rest_api",
			Action:           r.Method + " " + r.URL.Path,
			Outcome:          audit.OutcomeSuccess,
			CorrelationID:    corrID,
		})

		credID := strings.TrimSpace(val.KeyID)
		if credID == "" {
			if len(rawAPIKey) > 16 {
				credID = rawAPIKey[:16]
			} else {
				credID = rawAPIKey
			}
		}

		setAuditContext(r.Context(), val.CreatedByUserID, val.WorkspaceID)
		ctx := context.WithValue(r.Context(), authIdentityContextKey, &authIdentity{
			userID:           val.CreatedByUserID,
			tenantID:         val.WorkspaceID,
			authMethod:       "api_key",
			credentialKey:    "apikey:" + credID,
			credentialPrefix: rawAPIKey,
		})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func rateLimitMiddleware(limiter domain.RateLimiter, auditPub audit.Publisher, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := r.Context().Value(authIdentityContextKey).(*authIdentity)
		if !ok || id == nil {
			next.ServeHTTP(w, r)
			return
		}

		decision := limiter.Check(id.tenantID, id.credentialKey)
		w.Header().Set("X-RateLimit-Limit", strconv.Itoa(decision.Limit))
		w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(decision.Remaining))

		if !decision.Allowed {
			retryAfter := decision.RetryAfterSeconds
			if retryAfter < 1 {
				retryAfter = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(retryAfter))

			actorType := audit.ActorHuman
			if id.authMethod == "api_key" {
				actorType = audit.ActorSystem
			}
			auditPub.Publish(audit.AuditEvent{
				WorkspaceID:      id.tenantID,
				ActorType:        actorType,
				ActorID:          id.userID,
				CredentialPrefix: id.credentialPrefix,
				ResourceType:     "rate_limit",
				Action:           "rate_limit_exceeded",
				Outcome:          audit.OutcomeDenied,
				CorrelationID:    CorrelationIDFromContext(r.Context()),
			})

			writeJSONError(w, http.StatusTooManyRequests, "limite de requisições excedido; tente novamente em instantes")
			return
		}

		next.ServeHTTP(w, r)
	})
}

func extractAPIKey(r *http.Request) (string, bool) {
	if apiKey := strings.TrimSpace(r.Header.Get(HeaderAPIKey)); apiKey != "" {
		return apiKey, true
	}
	if authz := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(strings.ToLower(authz), "bearer ") {
		if tok := strings.TrimSpace(authz[7:]); tok != "" {
			return tok, true
		}
	}
	return "", false
}

func extractWorkspaceIDFromPath(path string) (string, bool) {
	trimmed := strings.TrimSuffix(path, "/")
	const prefix = "/api/v1/workspaces/"
	if !strings.HasPrefix(trimmed, prefix) {
		return "", false
	}
	rest := strings.TrimPrefix(trimmed, prefix)
	parts := strings.Split(rest, "/")
	if len(parts) < 1 || strings.TrimSpace(parts[0]) == "" {
		return "", false
	}
	return parts[0], true
}

func isWorkspaceIngestPath(path string) bool {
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
	return parts[1] == "imports" || parts[1] == "clipper"
}

func isWorkspaceExportPath(path string) bool {
	trimmed := strings.TrimSuffix(path, "/")
	const prefix = "/api/v1/workspaces/"
	if !strings.HasPrefix(trimmed, prefix) {
		return false
	}
	rest := strings.TrimPrefix(trimmed, prefix)
	parts := strings.Split(rest, "/")
	return len(parts) == 2 && parts[0] != "" && (parts[1] == "exports" || parts[1] == "export")
}

func authorizeAPIKeyRequest(method, path string, val *domain.APIKeyValidation) string {
	isSearch := method == http.MethodPost && isWorkspaceSearchPath(path)
	isExport := method == http.MethodPost && isWorkspaceExportPath(path)
	isReadMethod := method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions || isSearch || isExport

	if isReadMethod {
		if !hasScope(val.Scopes, "read") {
			return "API Key sem escopo read para esta operação"
		}
		return ""
	}

	if val.ReadOnly {
		return "API Key somente leitura não permite operações de escrita"
	}

	if isWorkspaceIngestPath(path) {
		if !hasScope(val.Scopes, "ingest") && !hasScope(val.Scopes, "write") {
			return "API Key sem escopo ingest ou write para esta operação"
		}
		return ""
	}

	if !hasScope(val.Scopes, "write") {
		return "API Key sem escopo write para esta operação"
	}
	return ""
}

func hasScope(scopes []string, target string) bool {
	for _, s := range scopes {
		if strings.EqualFold(strings.TrimSpace(s), target) {
			return true
		}
	}
	return false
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
			if tp := metrics.TraceparentFromContext(pr.In.Context()); tp != "" {
				pr.Out.Header.Set(metrics.HeaderTraceparent, tp)
			}

			if injectIdentity {
				if id, ok := pr.In.Context().Value(authIdentityContextKey).(*authIdentity); ok && id != nil {
					pr.Out.Header.Set(HeaderUserID, id.userID)
					pr.Out.Header.Set(HeaderTenantID, id.tenantID)
					if id.authMethod != "" {
						pr.Out.Header.Set(HeaderAuthMethod, id.authMethod)
					}
					role := id.platformRole
					if role == "" || id.authMethod == "api_key" {
						role = "user"
					}
					pr.Out.Header.Set(HeaderPlatformRole, role)
					pr.Out.Header.Set(HeaderUserIsAdmin, strconv.FormatBool(role == "admin"))
				} else if info, ok := pr.In.Context().Value(sessionInfoContextKey).(*domain.SessionInfo); ok && info != nil {
					pr.Out.Header.Set(HeaderUserID, info.User.ID)
					if info.Workspace != nil {
						pr.Out.Header.Set(HeaderTenantID, info.Workspace.ID)
					}
					role := strings.TrimSpace(info.User.PlatformRole)
					if role == "" {
						role = "user"
					}
					pr.Out.Header.Set(HeaderPlatformRole, role)
					pr.Out.Header.Set(HeaderUserIsAdmin, strconv.FormatBool(role == "admin"))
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

func publicShareRateLimitMiddleware(limiter domain.RateLimiter, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		clientKey := strings.TrimSpace(r.Header.Get("X-Forwarded-For"))
		if idx := strings.Index(clientKey, ","); idx > 0 {
			clientKey = strings.TrimSpace(clientKey[:idx])
		}
		if clientKey == "" {
			clientKey = strings.TrimSpace(r.RemoteAddr)
		}
		decision := limiter.Check("public-share", "ip:"+clientKey)
		w.Header().Set("X-RateLimit-Limit", strconv.Itoa(decision.Limit))
		w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(decision.Remaining))
		if !decision.Allowed {
			retryAfter := decision.RetryAfterSeconds
			if retryAfter < 1 {
				retryAfter = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
			w.Header().Set("X-Robots-Tag", "noindex, nofollow")
			writeJSONError(w, http.StatusTooManyRequests, "limite de requisições excedido; tente novamente em instantes")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func authLoginRateLimitMiddleware(limiter domain.RateLimiter, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && (r.URL.Path == "/auth/lldap/login" || r.URL.Path == "/auth/login") {
			clientKey := strings.TrimSpace(r.Header.Get("X-Forwarded-For"))
			if idx := strings.Index(clientKey, ","); idx > 0 {
				clientKey = strings.TrimSpace(clientKey[:idx])
			}
			if clientKey == "" {
				clientKey = strings.TrimSpace(r.RemoteAddr)
			}
			decision := limiter.Check("auth-public", "ip:"+clientKey)
			w.Header().Set("X-RateLimit-Limit", strconv.Itoa(decision.Limit))
			w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(decision.Remaining))
			if !decision.Allowed {
				retryAfter := decision.RetryAfterSeconds
				if retryAfter < 1 {
					retryAfter = 1
				}
				w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
				writeJSONError(w, http.StatusTooManyRequests, "limite de tentativas de login excedido; tente novamente em instantes")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
