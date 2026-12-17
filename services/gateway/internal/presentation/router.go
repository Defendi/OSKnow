package presentation

import (
	"net/http"
	"time"

	"github.com/osknow/osknow/services/shared/health"
)

// NewRouter configura as rotas HTTP iniciais do gateway.
func NewRouter(checks map[string]health.DependencyCheck) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", health.Handler("gateway", checks, 1500*time.Millisecond))
	return mux
}
