package presentation

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/osknow/osknow/services/core/internal/domain"
)

// InternalImportsUseCases define os casos de uso internos de limpeza de artefatos de importação.
type InternalImportsUseCases interface {
	CleanupImportArtifacts(ctx context.Context, req domain.ImportCleanupRequest) (*domain.ImportCleanupResult, error)
}

// InternalImportsHandler expõe endpoints internos de manutenção de importações (rede interna apenas).
type InternalImportsHandler struct {
	service InternalImportsUseCases
	logger  *slog.Logger
}

// NewInternalImportsHandler instancia o handler interno de limpeza de importações.
func NewInternalImportsHandler(service InternalImportsUseCases, logger *slog.Logger) *InternalImportsHandler {
	if logger == nil {
		logger = slog.New(slog.NewJSONHandler(io.Discard, nil))
	}
	return &InternalImportsHandler{
		service: service,
		logger:  logger,
	}
}

// CleanupImport processa POST /internal/imports/cleanup.
func (h *InternalImportsHandler) CleanupImport(w http.ResponseWriter, r *http.Request) {
	var req domain.ImportCleanupRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}

	res, err := h.service.CleanupImportArtifacts(r.Context(), req)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "internal_import_cleanup")
		return
	}

	h.logger.Info("internal_import_cleanup_completed",
		"caller", strings.TrimSpace(r.Header.Get("X-Internal-Caller")),
		"actor_user_id", strings.TrimSpace(r.Header.Get("X-User-ID")),
		"correlation_id", strings.TrimSpace(r.Header.Get("X-Correlation-ID")),
		"workspace_id", req.WorkspaceID,
		"job_id", req.JobID,
		"storage_deleted", res.StorageDeleted,
		"document_deleted", res.DocumentDeleted,
	)

	writeJSON(w, http.StatusOK, res)
}
