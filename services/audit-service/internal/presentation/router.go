package presentation

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/osknow/osknow/services/audit-service/internal/application"
	"github.com/osknow/osknow/services/audit-service/internal/domain"
	"github.com/osknow/osknow/services/shared/health"
	"github.com/osknow/osknow/services/shared/metrics"
)

// NewRouter configura as rotas HTTP do audit-service.
func NewRouter(checks map[string]health.DependencyCheck, svc *application.Service, logger *slog.Logger) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}

	reg := metrics.NewRegistry("audit-service")
	mux := http.NewServeMux()
	mux.HandleFunc("/health", health.Handler("audit-service", checks, 1500*time.Millisecond))
	mux.HandleFunc("/metrics", reg.Handler())
	mux.HandleFunc("/api/v1/workspaces/", func(w http.ResponseWriter, r *http.Request) {
		handleWorkspaceAuditRoutes(w, r, svc, logger)
	})
	return reg.Middleware(mux)
}

func handleWorkspaceAuditRoutes(w http.ResponseWriter, r *http.Request, svc *application.Service, logger *slog.Logger) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeJSONError(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}

	path := strings.TrimPrefix(r.URL.Path, "/api/v1/workspaces/")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) < 2 || parts[1] != "audit-events" {
		writeJSONError(w, http.StatusNotFound, "rota não encontrada")
		return
	}

	workspaceID := strings.TrimSpace(parts[0])
	userID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	if userID == "" {
		writeJSONError(w, http.StatusUnauthorized, "usuário não autenticado")
		return
	}

	filter, err := parseAuditFilter(r, workspaceID)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	if len(parts) == 3 && parts[2] == "export" {
		format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
		if format == "" {
			format = "json"
		}
		switch format {
		case "json":
			data, exportErr := svc.ExportJSON(r.Context(), userID, filter)
			if exportErr != nil {
				handleServiceError(w, exportErr, logger)
				return
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Content-Disposition", `attachment; filename="audit-events.json"`)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(data)
		case "csv":
			data, exportErr := svc.ExportCSV(r.Context(), userID, filter)
			if exportErr != nil {
				handleServiceError(w, exportErr, logger)
				return
			}
			w.Header().Set("Content-Type", "text/csv; charset=utf-8")
			w.Header().Set("Content-Disposition", `attachment; filename="audit-events.csv"`)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(data)
		default:
			writeJSONError(w, http.StatusBadRequest, "formato de exportação inválido (use json ou csv)")
		}
		return
	}

	if len(parts) != 2 {
		writeJSONError(w, http.StatusNotFound, "rota não encontrada")
		return
	}

	page, err := svc.Query(r.Context(), userID, filter)
	if err != nil {
		handleServiceError(w, err, logger)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(page)
}

func parseAuditFilter(r *http.Request, workspaceID string) (domain.AuditFilter, error) {
	q := r.URL.Query()
	filter := domain.AuditFilter{
		WorkspaceID:   workspaceID,
		ActorType:     strings.TrimSpace(q.Get("actor_type")),
		Outcome:       strings.TrimSpace(q.Get("outcome")),
		Action:        strings.TrimSpace(q.Get("action")),
		ResourceType:  strings.TrimSpace(q.Get("resource_type")),
		CorrelationID: strings.TrimSpace(q.Get("correlation_id")),
	}

	if rawFrom := strings.TrimSpace(q.Get("from")); rawFrom != "" {
		parsed, err := time.Parse(time.RFC3339, rawFrom)
		if err != nil {
			return filter, errors.New("parâmetro 'from' inválido (esperado RFC3339)")
		}
		filter.From = &parsed
	}
	if rawTo := strings.TrimSpace(q.Get("to")); rawTo != "" {
		parsed, err := time.Parse(time.RFC3339, rawTo)
		if err != nil {
			return filter, errors.New("parâmetro 'to' inválido (esperado RFC3339)")
		}
		filter.To = &parsed
	}
	if rawLimit := strings.TrimSpace(q.Get("limit")); rawLimit != "" {
		v, err := strconv.Atoi(rawLimit)
		if err != nil || v <= 0 {
			return filter, errors.New("parâmetro 'limit' inválido")
		}
		filter.Limit = v
	}
	if rawOffset := strings.TrimSpace(q.Get("offset")); rawOffset != "" {
		v, err := strconv.Atoi(rawOffset)
		if err != nil || v < 0 {
			return filter, errors.New("parâmetro 'offset' inválido")
		}
		filter.Offset = v
	}
	return filter, nil
}

func handleServiceError(w http.ResponseWriter, err error, logger *slog.Logger) {
	switch {
	case errors.Is(err, domain.ErrForbidden):
		writeJSONError(w, http.StatusForbidden, "acesso negado: restrito a administradores")
	case errors.Is(err, domain.ErrInvalidInput):
		writeJSONError(w, http.StatusBadRequest, err.Error())
	default:
		logger.Error("audit query failed", "error", err)
		writeJSONError(w, http.StatusInternalServerError, "erro interno ao consultar auditoria")
	}
}

func writeJSONError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
