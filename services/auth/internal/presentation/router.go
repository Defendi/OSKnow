package presentation

import (
	"net/http"
	"time"

	"github.com/osknow/osknow/services/shared/health"
)

// NewRouter configura as rotas HTTP do serviço de autenticação.
func NewRouter(checks map[string]health.DependencyCheck, authHandler *AuthHandler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", health.Handler("auth", checks, 1500*time.Millisecond))

	if authHandler != nil {
		writeGuard := health.WriteGuard(checks["postgres"])
		mux.Handle("/auth/register", writeGuard(http.HandlerFunc(authHandler.Register)))
		mux.Handle("/auth/login", writeGuard(http.HandlerFunc(authHandler.Login)))
		mux.Handle("/auth/logout", writeGuard(http.HandlerFunc(authHandler.Logout)))
		mux.HandleFunc("/auth/me", authHandler.Me)
		mux.HandleFunc("/auth/session", authHandler.Me)
		mux.HandleFunc("/auth/google/login", authHandler.GoogleLogin)
		mux.HandleFunc("/auth/oauth/google/login", authHandler.GoogleLogin)
		mux.HandleFunc("/auth/google/callback", authHandler.GoogleCallback)
		mux.HandleFunc("/auth/oauth/google/callback", authHandler.GoogleCallback)
	}

	return mux
}
