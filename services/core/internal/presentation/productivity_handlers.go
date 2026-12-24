package presentation

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/osknow/osknow/services/core/internal/application"
	"github.com/osknow/osknow/services/core/internal/domain"
)

// ProductivityUseCases define os casos de uso de Favoritos, Recentes, Lixeira e Backlinks.
type ProductivityUseCases interface {
	ListFavorites(ctx context.Context, userID, workspaceID string) ([]domain.FavoriteDocument, error)
	AddFavorite(ctx context.Context, userID, workspaceID, documentID string) error
	RemoveFavorite(ctx context.Context, userID, workspaceID, documentID string) error
	RecordRecentAccess(ctx context.Context, userID, workspaceID, documentID string) error
	ListRecents(ctx context.Context, userID, workspaceID string, limit int) ([]domain.RecentDocument, error)
	ListTrash(ctx context.Context, userID, workspaceID string) (*domain.TrashListResult, error)
	RestoreTrashDocument(ctx context.Context, userID, workspaceID, documentID string) (*domain.Document, error)
	HardDeleteTrashDocument(ctx context.Context, userID, workspaceID, documentID string) error
	GetDocumentBacklinks(ctx context.Context, userID, workspaceID, documentID string) (*domain.DocumentBacklinksResult, error)
}

// ProductivityHandler expõe os endpoints HTTP de produtividade no serviço core.
type ProductivityHandler struct {
	service ProductivityUseCases
	logger  *slog.Logger
}

// NewProductivityHandler instancia o handler HTTP de produtividade.
func NewProductivityHandler(service ProductivityUseCases, logger *slog.Logger) *ProductivityHandler {
	return &ProductivityHandler{
		service: service,
		logger:  logger,
	}
}

// ListFavorites processa GET /api/v1/workspaces/{workspaceID}/favorites.
func (h *ProductivityHandler) ListFavorites(w http.ResponseWriter, r *http.Request) {
	if h.service == nil {
		writeError(w, http.StatusNotImplemented, "serviço de produtividade indisponível")
		return
	}
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")

	items, err := h.service.ListFavorites(r.Context(), userID, workspaceID)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "list_favorites")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"favorites": items})
}

// AddFavorite processa PUT/POST /api/v1/workspaces/{workspaceID}/documents/{documentID}/favorite.
func (h *ProductivityHandler) AddFavorite(w http.ResponseWriter, r *http.Request) {
	if h.service == nil {
		writeError(w, http.StatusNotImplemented, "serviço de produtividade indisponível")
		return
	}
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	documentID := r.PathValue("documentID")

	if err := h.service.AddFavorite(r.Context(), userID, workspaceID, documentID); err != nil {
		handleDomainError(w, r, h.logger, err, "add_favorite")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// RemoveFavorite processa DELETE /api/v1/workspaces/{workspaceID}/documents/{documentID}/favorite.
func (h *ProductivityHandler) RemoveFavorite(w http.ResponseWriter, r *http.Request) {
	if h.service == nil {
		writeError(w, http.StatusNotImplemented, "serviço de produtividade indisponível")
		return
	}
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	documentID := r.PathValue("documentID")

	if err := h.service.RemoveFavorite(r.Context(), userID, workspaceID, documentID); err != nil {
		handleDomainError(w, r, h.logger, err, "remove_favorite")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// RecordRecentAccess processa POST /api/v1/workspaces/{workspaceID}/documents/{documentID}/recent.
func (h *ProductivityHandler) RecordRecentAccess(w http.ResponseWriter, r *http.Request) {
	if h.service == nil {
		writeError(w, http.StatusNotImplemented, "serviço de produtividade indisponível")
		return
	}
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	documentID := r.PathValue("documentID")

	if err := h.service.RecordRecentAccess(r.Context(), userID, workspaceID, documentID); err != nil {
		handleDomainError(w, r, h.logger, err, "record_recent_access")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListRecents processa GET /api/v1/workspaces/{workspaceID}/recents?limit=10.
func (h *ProductivityHandler) ListRecents(w http.ResponseWriter, r *http.Request) {
	if h.service == nil {
		writeError(w, http.StatusNotImplemented, "serviço de produtividade indisponível")
		return
	}
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")

	limit := application.DefaultRecentsLimit
	if rawLimit := strings.TrimSpace(r.URL.Query().Get("limit")); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed <= 0 {
			writeError(w, http.StatusBadRequest, "parâmetro limit deve ser um inteiro positivo")
			return
		}
		limit = parsed
	}

	items, err := h.service.ListRecents(r.Context(), userID, workspaceID, limit)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "list_recents")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"recents": items})
}

// ListTrash processa GET /api/v1/workspaces/{workspaceID}/trash.
func (h *ProductivityHandler) ListTrash(w http.ResponseWriter, r *http.Request) {
	if h.service == nil {
		writeError(w, http.StatusNotImplemented, "serviço de produtividade indisponível")
		return
	}
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")

	res, err := h.service.ListTrash(r.Context(), userID, workspaceID)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "list_trash")
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// RestoreTrashDocument processa POST /api/v1/workspaces/{workspaceID}/trash/{documentID}/restore.
func (h *ProductivityHandler) RestoreTrashDocument(w http.ResponseWriter, r *http.Request) {
	if h.service == nil {
		writeError(w, http.StatusNotImplemented, "serviço de produtividade indisponível")
		return
	}
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	documentID := r.PathValue("documentID")

	doc, err := h.service.RestoreTrashDocument(r.Context(), userID, workspaceID, documentID)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "restore_trash_document")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"document": doc})
}

// HardDeleteTrashDocument processa DELETE /api/v1/workspaces/{workspaceID}/trash/{documentID}.
func (h *ProductivityHandler) HardDeleteTrashDocument(w http.ResponseWriter, r *http.Request) {
	if h.service == nil {
		writeError(w, http.StatusNotImplemented, "serviço de produtividade indisponível")
		return
	}
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	documentID := r.PathValue("documentID")

	if err := h.service.HardDeleteTrashDocument(r.Context(), userID, workspaceID, documentID); err != nil {
		handleDomainError(w, r, h.logger, err, "hard_delete_trash_document")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// GetDocumentBacklinks processa GET /api/v1/workspaces/{workspaceID}/documents/{documentID}/backlinks.
func (h *ProductivityHandler) GetDocumentBacklinks(w http.ResponseWriter, r *http.Request) {
	if h.service == nil {
		writeError(w, http.StatusNotImplemented, "serviço de produtividade indisponível")
		return
	}
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	documentID := r.PathValue("documentID")

	res, err := h.service.GetDocumentBacklinks(r.Context(), userID, workspaceID, documentID)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "get_document_backlinks")
		return
	}
	writeJSON(w, http.StatusOK, res)
}
