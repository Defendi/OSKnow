package presentation

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/osknow/osknow/services/management-api/internal/application"
	"github.com/osknow/osknow/services/shared/health"
	"github.com/osknow/osknow/services/shared/metrics"
)

// NewRouter configura as rotas HTTP da API de gerenciamento.
func NewRouter(checks map[string]health.DependencyCheck, aggregator *application.HealthAggregator) http.Handler {
	reg := metrics.NewRegistry("management-api")
	mux := http.NewServeMux()
	mux.HandleFunc("/health", health.Handler("management-api", checks, 1500*time.Millisecond))
	mux.HandleFunc("/metrics", reg.Handler())

	if aggregator != nil {
		aggHandler := aggregatedHealthHandler(aggregator)
		mux.HandleFunc("/api/v1/services/health", aggHandler)
		mux.HandleFunc("/services/health", aggHandler)
	}

	return reg.Middleware(mux)
}

func aggregatedHealthHandler(aggregator *application.HealthAggregator) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		report := aggregator.CheckAll(r.Context())
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(report)
	}
}
