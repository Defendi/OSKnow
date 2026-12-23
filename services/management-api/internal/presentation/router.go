package presentation

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/osknow/osknow/services/management-api/internal/application"
	"github.com/osknow/osknow/services/management-api/internal/domain"
	"github.com/osknow/osknow/services/shared/health"
	"github.com/osknow/osknow/services/shared/metrics"
)

// AdminChecker valida se um usuário é Administrador em pelo menos um workspace.
type AdminChecker interface {
	IsWorkspaceAdmin(ctx context.Context, userID string) (bool, error)
}

// OpsRouterConfig agrupa as dependências opcionais das rotas administrativas /api/v1/ops/*.
type OpsRouterConfig struct {
	OpsService   *application.OpsService
	AdminChecker AdminChecker
}

// NewRouter configura as rotas HTTP da API de gerenciamento.
func NewRouter(checks map[string]health.DependencyCheck, aggregator *application.HealthAggregator, opsCfg ...OpsRouterConfig) http.Handler {
	reg := metrics.NewRegistry("management-api")
	mux := http.NewServeMux()
	mux.HandleFunc("/health", health.Handler("management-api", checks, 1500*time.Millisecond))
	mux.HandleFunc("/metrics", reg.Handler())

	if aggregator != nil {
		aggHandler := aggregatedHealthHandler(aggregator)
		mux.HandleFunc("/api/v1/services/health", aggHandler)
		mux.HandleFunc("/services/health", aggHandler)
	}

	if len(opsCfg) > 0 && opsCfg[0].OpsService != nil {
		cfg := opsCfg[0]
		mux.Handle("/api/v1/ops/overview", requireAdmin(cfg.AdminChecker, opsOverviewHandler(cfg.OpsService)))
		mux.Handle("/api/v1/ops/dlq", requireAdmin(cfg.AdminChecker, opsDLQPeekHandler(cfg.OpsService)))
		mux.Handle("/api/v1/ops/dlq/reprocess", requireAdmin(cfg.AdminChecker, opsDLQReprocessHandler(cfg.OpsService)))
	}

	return reg.Middleware(mux)
}

func requireAdmin(checker AdminChecker, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID := strings.TrimSpace(r.Header.Get("X-User-ID"))
		if userID == "" {
			writeJSONError(w, http.StatusUnauthorized, "usuário não autenticado")
			return
		}
		if checker == nil {
			writeJSONError(w, http.StatusServiceUnavailable, "verificação de administrador indisponível")
			return
		}

		isAdmin, err := checker.IsWorkspaceAdmin(r.Context(), userID)
		if err != nil {
			writeJSONError(w, http.StatusServiceUnavailable, "falha ao verificar permissões")
			return
		}
		if !isAdmin {
			writeJSONError(w, http.StatusForbidden, "acesso negado: restrito a administradores")
			return
		}

		next.ServeHTTP(w, r)
	})
}

func opsOverviewHandler(ops *application.OpsService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			writeJSONError(w, http.StatusMethodNotAllowed, "método não permitido")
			return
		}
		overview := ops.GetOverview(r.Context())
		writeJSON(w, http.StatusOK, overview)
	}
}

func opsDLQPeekHandler(ops *application.OpsService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			writeJSONError(w, http.StatusMethodNotAllowed, "método não permitido")
			return
		}

		queue := strings.TrimSpace(r.URL.Query().Get("queue"))
		limit := 20
		if rawLimit := strings.TrimSpace(r.URL.Query().Get("limit")); rawLimit != "" {
			v, err := strconv.Atoi(rawLimit)
			if err != nil || v <= 0 {
				writeJSONError(w, http.StatusBadRequest, "parâmetro limit inválido")
				return
			}
			limit = v
		}

		res, err := ops.PeekDLQ(r.Context(), queue, limit)
		if err != nil {
			if errors.Is(err, domain.ErrInvalidDLQ) {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSONError(w, http.StatusBadGateway, "falha ao consultar DLQ")
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func opsDLQReprocessHandler(ops *application.OpsService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			writeJSONError(w, http.StatusMethodNotAllowed, "método não permitido")
			return
		}

		var req domain.DLQReprocessRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "payload JSON inválido")
			return
		}

		res, err := ops.ReprocessDLQ(r.Context(), req.Queue, req.Count)
		if err != nil {
			if errors.Is(err, domain.ErrInvalidDLQ) {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSONError(w, http.StatusBadGateway, "falha ao reprocessar DLQ")
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func aggregatedHealthHandler(aggregator *application.HealthAggregator) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		report := aggregator.CheckAll(r.Context())
		writeJSON(w, http.StatusOK, report)
	}
}

func writeJSON(w http.ResponseWriter, code int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}
