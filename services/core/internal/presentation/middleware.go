package presentation

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	"github.com/osknow/osknow/services/core/internal/application"
)

const (
	HeaderUserID        = "X-User-ID"
	HeaderTenantID      = "X-Tenant-ID"
	HeaderCorrelationID = "X-Correlation-ID"
	HeaderPlatformRole  = "X-Platform-Role"
)

type contextKey string

const (
	userIDContextKey        contextKey = "core_user_id"
	tenantIDContextKey      contextKey = "core_tenant_id"
	correlationIDContextKey contextKey = "core_correlation_id"
	platformRoleContextKey  contextKey = "core_platform_role"
)

// UserIDFromContext retorna o user_id validado no contexto da requisição.
func UserIDFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(userIDContextKey).(string); ok {
		return v
	}
	return ""
}

// TenantIDFromContext retorna o tenant_id opcional presente no contexto da requisição.
func TenantIDFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(tenantIDContextKey).(string); ok {
		return v
	}
	return ""
}

// CorrelationIDFromContext retorna o correlation_id propagado pelo gateway.
func CorrelationIDFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(correlationIDContextKey).(string); ok {
		return v
	}
	return ""
}

// IsPlatformAdminFromContext informa se o usuário autenticado possui papel global admin.
func IsPlatformAdminFromContext(ctx context.Context) bool {
	if v, ok := ctx.Value(platformRoleContextKey).(string); ok {
		return strings.EqualFold(strings.TrimSpace(v), "admin")
	}
	return false
}

// RequireUserContext valida X-User-ID (fail-closed) e opcionalmente X-Tenant-ID.
func RequireUserContext(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		corrID := strings.TrimSpace(r.Header.Get(HeaderCorrelationID))
		userID := strings.TrimSpace(r.Header.Get(HeaderUserID))
		if !application.IsValidUUID(userID) {
			if logger != nil {
				logger.Warn("missing_or_invalid_user_context", "path", r.URL.Path, "correlation_id", corrID)
			}
			writeError(w, http.StatusUnauthorized, "contexto de usuário ausente ou inválido")
			return
		}

		tenantID := strings.TrimSpace(r.Header.Get(HeaderTenantID))
		if tenantID != "" && !application.IsValidUUID(tenantID) {
			if logger != nil {
				logger.Warn("invalid_tenant_context", "path", r.URL.Path, "correlation_id", corrID, "user_id", userID)
			}
			writeError(w, http.StatusUnauthorized, "contexto de tenant inválido")
			return
		}

		ctx := context.WithValue(r.Context(), userIDContextKey, userID)
		ctx = context.WithValue(ctx, tenantIDContextKey, tenantID)
		ctx = context.WithValue(ctx, correlationIDContextKey, corrID)
		ctx = context.WithValue(ctx, platformRoleContextKey, strings.TrimSpace(r.Header.Get(HeaderPlatformRole)))
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
