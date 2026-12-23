package presentation

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/osknow/osknow/services/core/internal/domain"
)

// QuotaUseCases define os casos de uso de quota consumidos pelos handlers HTTP.
type QuotaUseCases interface {
	GetQuota(ctx context.Context, userID, workspaceID string) (*domain.WorkspaceQuota, error)
	UpdateQuota(ctx context.Context, actorUserID, workspaceID string, storageLimitBytes, documentsLimit int64) (*domain.WorkspaceQuota, error)
}

// QuotaHandler expõe os endpoints REST de consulta e atualização de quotas por Workspace.
type QuotaHandler struct {
	service QuotaUseCases
	logger  *slog.Logger
}

// NewQuotaHandler instancia o handler HTTP de quotas.
func NewQuotaHandler(service QuotaUseCases, logger *slog.Logger) *QuotaHandler {
	return &QuotaHandler{
		service: service,
		logger:  logger,
	}
}

type updateQuotaRequest struct {
	StorageLimitBytes int64 `json:"storage_limit_bytes"`
	DocumentsLimit    int64 `json:"documents_limit"`
}

// GetQuota processa GET /api/v1/workspaces/{workspaceID}/quota.
func (h *QuotaHandler) GetQuota(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")

	q, err := h.service.GetQuota(r.Context(), userID, workspaceID)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "get_quota")
		return
	}
	writeJSON(w, http.StatusOK, q)
}

// UpdateQuota processa PUT /api/v1/workspaces/{workspaceID}/quota (apenas Administrador).
func (h *QuotaHandler) UpdateQuota(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")

	var req updateQuotaRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}

	q, err := h.service.UpdateQuota(r.Context(), userID, workspaceID, req.StorageLimitBytes, req.DocumentsLimit)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "update_quota")
		return
	}
	writeJSON(w, http.StatusOK, q)
}
