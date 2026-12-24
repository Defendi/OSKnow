package presentation

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	HeaderCorrelationID = "X-Correlation-ID"
	HeaderUserID        = "X-User-ID"
	HeaderTenantID      = "X-Tenant-ID"
	HeaderWorkspaceID   = "X-Workspace-ID"
	HeaderUserEmail     = "X-User-Email"
	HeaderAuthMethod    = "X-Auth-Method"
	HeaderPlatformRole  = "X-Platform-Role"
	HeaderUserIsAdmin   = "X-User-Is-Admin"
	HeaderAPIKey        = "X-API-Key"
	SessionCookieName   = "osknow_session"
)

var spoofedIdentityHeaders = []string{
	HeaderUserID,
	HeaderTenantID,
	HeaderWorkspaceID,
	HeaderUserEmail,
	HeaderAuthMethod,
	HeaderPlatformRole,
	HeaderUserIsAdmin,
}

type contextKey string

const (
	correlationIDContextKey contextKey = "correlation_id"
	auditInfoContextKey     contextKey = "audit_info"
)

type auditInfo struct {
	userID   string
	tenantID string
}

// StripSpoofedHeaders remove quaisquer headers de identidade enviados externamente pelo cliente.
func StripSpoofedHeaders(h http.Header) {
	for _, key := range spoofedIdentityHeaders {
		h.Del(key)
	}
}

// CorrelationIDFromContext retorna o correlation_id associado ao contexto da requisição.
func CorrelationIDFromContext(ctx context.Context) string {
	if val, ok := ctx.Value(correlationIDContextKey).(string); ok {
		return val
	}
	return ""
}

// SanitizeOrGenerateCorrelationID valida o header recebido ou gera um novo UUID v4 seguro.
func SanitizeOrGenerateCorrelationID(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if isValidCorrelationID(trimmed) {
		return trimmed
	}
	return generateUUIDv4()
}

func isValidCorrelationID(s string) bool {
	if len(s) < 8 || len(s) > 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		isAlphaNum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		if !isAlphaNum && c != '-' && c != '_' {
			return false
		}
	}
	return true
}

func generateUUIDv4() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("req-%d", time.Now().UnixNano())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// SanitizeReturnTo garante que o destino de redirecionamento pós-login seja apenas um caminho relativo interno seguro.
func SanitizeReturnTo(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || !strings.HasPrefix(trimmed, "/") {
		return "/"
	}
	if strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "/\\") {
		return "/"
	}
	for i := 0; i < len(trimmed); i++ {
		c := trimmed[i]
		if c == '\\' || c < 0x20 || c == 0x7f {
			return "/"
		}
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme != "" || u.Host != "" {
		return "/"
	}
	return trimmed
}

// IsHTMLNavigationRequest identifica requisições de navegação HTML fora das rotas /api/*.
func IsHTMLNavigationRequest(r *http.Request) bool {
	if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
		return false
	}
	accept := strings.ToLower(r.Header.Get("Accept"))
	return strings.Contains(accept, "text/html")
}

// CorrelationAndLoggingMiddleware gera/propaga X-Correlation-ID e registra logs JSON estruturados.
func CorrelationAndLoggingMiddleware(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		corrID := SanitizeOrGenerateCorrelationID(r.Header.Get(HeaderCorrelationID))
		audit := &auditInfo{}

		ctx := context.WithValue(r.Context(), correlationIDContextKey, corrID)
		ctx = context.WithValue(ctx, auditInfoContextKey, audit)

		w.Header().Set(HeaderCorrelationID, corrID)
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}

		next.ServeHTTP(rec, r.WithContext(ctx))

		if logger != nil {
			attrs := []any{
				"method", r.Method,
				"path", r.URL.Path,
				"status", rec.status,
				"duration_ms", time.Since(start).Milliseconds(),
				"correlation_id", corrID,
			}
			if audit.userID != "" {
				attrs = append(attrs, "user_id", audit.userID)
			}
			if audit.tenantID != "" {
				attrs = append(attrs, "tenant_id", audit.tenantID)
			}
			logger.Info("http_request", attrs...)
		}
	})
}

func setAuditContext(ctx context.Context, userID, tenantID string) {
	if audit, ok := ctx.Value(auditInfoContextKey).(*auditInfo); ok && audit != nil {
		audit.userID = userID
		audit.tenantID = tenantID
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (r *statusRecorder) WriteHeader(code int) {
	if !r.wroteHeader {
		r.status = code
		r.wroteHeader = true
		r.ResponseWriter.WriteHeader(code)
	}
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if !r.wroteHeader {
		r.wroteHeader = true
	}
	return r.ResponseWriter.Write(b)
}

func (r *statusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
