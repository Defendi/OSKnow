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

// AdminChecker valida se um usuário é Administrador global ativo da plataforma.
type AdminChecker interface {
	IsPlatformAdmin(ctx context.Context, userID string) (bool, error)
}

// OpsRouterConfig agrupa as dependências das rotas de observabilidade e administração.
type OpsRouterConfig struct {
	OpsService   *application.OpsService
	AdminService *application.AdminService
	AdminChecker AdminChecker
}

// NewRouter configura as rotas HTTP da API de gerenciamento.
func NewRouter(checks map[string]health.DependencyCheck, aggregator *application.HealthAggregator, opsCfg ...OpsRouterConfig) http.Handler {
	reg := metrics.NewRegistry("management-api")
	mux := http.NewServeMux()
	mux.HandleFunc("/health", health.Handler("management-api", checks, 1500*time.Millisecond))
	mux.HandleFunc("/metrics", reg.Handler())

	var cfg OpsRouterConfig
	hasCfg := len(opsCfg) > 0
	if hasCfg {
		cfg = opsCfg[0]
	}

	if aggregator != nil {
		aggHandler := aggregatedHealthHandler(aggregator)
		mux.HandleFunc("/services/health", aggHandler)
		if hasCfg && cfg.AdminChecker != nil {
			mux.Handle("/api/v1/services/health", requirePlatformAdmin(cfg.AdminChecker, aggHandler))
		} else {
			mux.HandleFunc("/api/v1/services/health", aggHandler)
		}
	}

	if hasCfg && cfg.OpsService != nil {
		overviewH := requirePlatformAdmin(cfg.AdminChecker, opsOverviewHandler(cfg.OpsService))
		dlqPeekH := requirePlatformAdmin(cfg.AdminChecker, opsDLQPeekHandler(cfg.OpsService))
		dlqReprocH := requirePlatformAdmin(cfg.AdminChecker, opsDLQReprocessHandler(cfg.OpsService))

		mux.Handle("/api/v1/ops/overview", overviewH)
		mux.Handle("/api/v1/ops/dlq", dlqPeekH)
		mux.Handle("/api/v1/ops/dlq/reprocess", dlqReprocH)

		// Aliases /api/v1/observability/*
		mux.Handle("/api/v1/observability/overview", overviewH)
		mux.Handle("/api/v1/observability/dlq", dlqPeekH)
		mux.Handle("/api/v1/observability/dlq/reprocess", dlqReprocH)
	}

	if hasCfg && cfg.AdminService != nil {
		h := NewAdminHandler(cfg.AdminService)
		guard := func(fn http.HandlerFunc) http.Handler {
			return requirePlatformAdmin(cfg.AdminChecker, fn)
		}

		// Módulo 1: Administração de Usuários
		mux.Handle("GET /api/v1/admin/users", guard(h.ListUsers))
		mux.Handle("PATCH /api/v1/admin/users/{userID}/status", guard(h.UpdateUserStatus))
		mux.Handle("GET /api/v1/admin/users/{userID}/workspaces", guard(h.ListUserWorkspaces))
		mux.Handle("POST /api/v1/admin/users/{userID}/workspaces", guard(h.AddUserToWorkspace))
		mux.Handle("PATCH /api/v1/admin/users/{userID}/workspaces/{workspaceID}", guard(h.UpdateUserWorkspaceRole))
		mux.Handle("DELETE /api/v1/admin/users/{userID}/workspaces/{workspaceID}", guard(h.RemoveUserFromWorkspace))

		// Módulo 2: Gerenciamento de Cotas
		mux.Handle("GET /api/v1/admin/quotas", guard(h.ListQuotas))
		mux.Handle("PUT /api/v1/admin/quotas/{workspaceID}", guard(h.UpdateQuota))

		// Módulo 3: Controles Globais dos Workspaces
		mux.Handle("GET /api/v1/admin/workspaces", guard(h.ListWorkspaces))
		mux.Handle("POST /api/v1/admin/workspaces", guard(h.CreateWorkspace))
		mux.Handle("PATCH /api/v1/admin/workspaces/{workspaceID}", guard(h.UpdateWorkspace))
		mux.Handle("PATCH /api/v1/admin/workspaces/{workspaceID}/status", guard(h.UpdateWorkspaceStatus))
		mux.Handle("GET /api/v1/admin/workspaces/{workspaceID}/impact", guard(h.GetWorkspaceImpact))
		mux.Handle("GET /api/v1/admin/workspaces/{workspaceID}/members", guard(h.ListWorkspaceMembers))
		mux.Handle("DELETE /api/v1/admin/workspaces/{workspaceID}", guard(h.DeleteWorkspace))

		// Módulo 4: Conexões API/MCP
		mux.Handle("GET /api/v1/admin/connections", guard(h.ListConnections))
		mux.Handle("POST /api/v1/admin/connections", guard(h.CreateConnection))
		mux.Handle("POST /api/v1/admin/connections/{type}/{id}/revoke", guard(h.RevokeConnection))
		mux.Handle("DELETE /api/v1/admin/connections/{type}/{id}", guard(h.RevokeConnection))

		// Módulo 5: Usabilidade dos Clientes
		mux.Handle("GET /api/v1/admin/analytics/usability", guard(h.GetUsabilityAnalytics))

		// Módulo 6: Webhooks Globais
		mux.Handle("GET /api/v1/admin/webhooks", guard(h.ListWebhooks))
		mux.Handle("PATCH /api/v1/admin/webhooks/{webhookID}", guard(h.UpdateWebhook))
		mux.Handle("DELETE /api/v1/admin/webhooks/{webhookID}", guard(h.DeleteWebhook))
		mux.Handle("GET /api/v1/admin/webhooks/{webhookID}/deliveries", guard(h.ListWebhookDeliveries))

		// Módulo 7: Importações Globais
		mux.Handle("GET /api/v1/admin/imports", guard(h.ListImports))
		mux.Handle("POST /api/v1/admin/imports/{jobID}/cancel", guard(h.CancelImport))
		mux.Handle("DELETE /api/v1/admin/imports/{jobID}", guard(h.DeleteImport))
	}

	return reg.Middleware(mux)
}

func requirePlatformAdmin(checker AdminChecker, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID := strings.TrimSpace(r.Header.Get("X-User-ID"))
		if userID == "" {
			writeJSONError(w, http.StatusUnauthorized, "usuário não autenticado")
			return
		}
		if strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Auth-Method")), "api_key") {
			writeJSONError(w, http.StatusForbidden, "acesso negado: rotas administrativas exigem sessão humana de administrador")
			return
		}
		if checker == nil {
			writeJSONError(w, http.StatusServiceUnavailable, "verificação de administrador indisponível")
			return
		}

		isAdmin, err := checker.IsPlatformAdmin(r.Context(), userID)
		if err != nil {
			writeJSONError(w, http.StatusServiceUnavailable, "falha ao verificar permissões")
			return
		}
		if !isAdmin {
			writeJSONError(w, http.StatusForbidden, "acesso negado: restrito a administradores da plataforma")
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

const maxDLQReprocessBodyBytes = 64 << 10 // 64 KiB

func opsDLQReprocessHandler(ops *application.OpsService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			writeJSONError(w, http.StatusMethodNotAllowed, "método não permitido")
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, maxDLQReprocessBodyBytes)
		var req domain.DLQReprocessRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			var maxBytesErr *http.MaxBytesError
			if errors.As(err, &maxBytesErr) {
				writeJSONError(w, http.StatusRequestEntityTooLarge, "payload excede o tamanho máximo permitido")
				return
			}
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
