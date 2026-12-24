package presentation

import (
	"net/http"
	"time"

	"github.com/osknow/osknow/services/shared/health"
	"github.com/osknow/osknow/services/shared/metrics"
)

// NewRouter configura as rotas HTTP do serviço de autenticação.
func NewRouter(checks map[string]health.DependencyCheck, authHandler *AuthHandler, credentialsHandlers ...*CredentialsHandler) http.Handler {
	reg := metrics.NewRegistry("auth")
	mux := http.NewServeMux()
	mux.HandleFunc("/health", health.Handler("auth", checks, 1500*time.Millisecond))
	mux.HandleFunc("/metrics", reg.Handler())

	writeGuard := health.WriteGuard(checks["postgres"])

	if authHandler != nil {
		mux.Handle("/auth/register", writeGuard(http.HandlerFunc(authHandler.Register)))
		mux.Handle("/auth/login", writeGuard(http.HandlerFunc(authHandler.Login)))
		mux.Handle("/auth/lldap/login", writeGuard(http.HandlerFunc(authHandler.LLDAPLogin)))
		mux.Handle("/auth/logout", writeGuard(http.HandlerFunc(authHandler.Logout)))
		mux.HandleFunc("/auth/providers", authHandler.Providers)
		mux.HandleFunc("/auth/me", authHandler.Me)
		mux.HandleFunc("/auth/session", authHandler.Me)
		mux.HandleFunc("/auth/google/login", authHandler.GoogleLogin)
		mux.HandleFunc("/auth/oauth/google/login", authHandler.GoogleLogin)
		mux.HandleFunc("/auth/google/callback", authHandler.GoogleCallback)
		mux.HandleFunc("/auth/oauth/google/callback", authHandler.GoogleCallback)

		if ph := authHandler.ProfileHandler(); ph != nil {
			mux.HandleFunc("GET /api/v1/me", ph.GetMe)
			mux.Handle("PATCH /api/v1/me", writeGuard(http.HandlerFunc(ph.UpdateMe)))
			mux.Handle("POST /api/v1/me/avatar", writeGuard(http.HandlerFunc(ph.UploadAvatar)))
			mux.Handle("POST /api/v1/me/password", writeGuard(http.HandlerFunc(ph.ChangePassword)))
		}
	}

	if len(credentialsHandlers) > 0 && credentialsHandlers[0] != nil {
		cred := credentialsHandlers[0]
		mux.Handle("POST /api/v1/workspaces/{ws}/api-keys", writeGuard(http.HandlerFunc(cred.CreateAPIKey)))
		mux.HandleFunc("GET /api/v1/workspaces/{ws}/api-keys", cred.ListAPIKeys)
		mux.Handle("POST /api/v1/workspaces/{ws}/api-keys/{id}/rotate", writeGuard(http.HandlerFunc(cred.RotateAPIKey)))
		mux.Handle("POST /api/v1/workspaces/{ws}/api-keys/{id}/revoke", writeGuard(http.HandlerFunc(cred.RevokeAPIKey)))
		mux.Handle("DELETE /api/v1/workspaces/{ws}/api-keys/{id}", writeGuard(http.HandlerFunc(cred.RevokeAPIKey)))

		mux.Handle("POST /api/v1/workspaces/{ws}/mcp-tokens", writeGuard(http.HandlerFunc(cred.CreateMCPToken)))
		mux.HandleFunc("GET /api/v1/workspaces/{ws}/mcp-tokens", cred.ListMCPTokens)
		mux.Handle("POST /api/v1/workspaces/{ws}/mcp-tokens/{id}/rotate", writeGuard(http.HandlerFunc(cred.RotateMCPToken)))
		mux.Handle("POST /api/v1/workspaces/{ws}/mcp-tokens/{id}/revoke", writeGuard(http.HandlerFunc(cred.RevokeMCPToken)))
		mux.Handle("DELETE /api/v1/workspaces/{ws}/mcp-tokens/{id}", writeGuard(http.HandlerFunc(cred.RevokeMCPToken)))

		mux.HandleFunc("POST /internal/api-keys/validate", cred.ValidateAPIKey)
		mux.HandleFunc("POST /internal/mcp-tokens/validate", cred.ValidateMCPToken)
	}

	return reg.Middleware(mux)
}
