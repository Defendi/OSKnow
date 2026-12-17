package presentation

import (
	"net/http"
	"time"

	"github.com/osknow/osknow/services/shared/health"
)

// NewRouter configura as rotas HTTP iniciais da API de gerenciamento.
func NewRouter(checks map[string]health.DependencyCheck) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", health.Handler("management-api", checks, 1500*time.Millisecond))
	return mux
}
