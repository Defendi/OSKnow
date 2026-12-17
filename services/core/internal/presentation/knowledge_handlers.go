package presentation

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/osknow/osknow/services/core/internal/domain"
)

// KnowledgeUseCases define os casos de uso de coleções, cadernos e permissões consumidos pelos handlers HTTP.
type KnowledgeUseCases interface {
	ListCollections(ctx context.Context, userID, workspaceID string) ([]domain.Collection, error)
	CreateCollection(ctx context.Context, userID, workspaceID, name, description string) (*domain.Collection, error)
	UpdateCollection(ctx context.Context, userID, workspaceID, collectionID, name, description string) (*domain.Collection, error)
	DeleteCollection(ctx context.Context, userID, workspaceID, collectionID string, confirm bool) error

	ListNotebooks(ctx context.Context, userID, workspaceID, collectionID string) ([]domain.Notebook, error)
	GetNotebook(ctx context.Context, userID, workspaceID, notebookID string) (*domain.Notebook, error)
	CreateNotebook(ctx context.Context, userID, workspaceID, collectionID, name, description string) (*domain.Notebook, error)
	UpdateNotebook(ctx context.Context, userID, workspaceID, notebookID, collectionID, name, description string) (*domain.Notebook, error)
	DeleteNotebook(ctx context.Context, userID, workspaceID, notebookID string) error

	SetPermission(ctx context.Context, actorUserID, workspaceID, resourceType, resourceID, targetUserID, accessLevel string) (*domain.Permission, error)
	ListPermissions(ctx context.Context, actorUserID, workspaceID, resourceType, resourceID string) ([]domain.Permission, error)
	RemovePermission(ctx context.Context, actorUserID, workspaceID, resourceType, resourceID, targetUserID string) error
}

// KnowledgeHandler expõe os endpoints REST de coleções, cadernos e permissões.
type KnowledgeHandler struct {
	service KnowledgeUseCases
	logger  *slog.Logger
}

// NewKnowledgeHandler instancia o handler HTTP de conhecimento e permissões.
func NewKnowledgeHandler(service KnowledgeUseCases, logger *slog.Logger) *KnowledgeHandler {
	return &KnowledgeHandler{
		service: service,
		logger:  logger,
	}
}

type collectionRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type notebookRequest struct {
	CollectionID string `json:"collection_id"`
	Name         string `json:"name"`
	Description  string `json:"description"`
}

type setPermissionRequest struct {
	UserID      string `json:"user_id"`
	AccessLevel string `json:"access_level"`
}

// ListCollections processa GET /api/v1/workspaces/{workspaceID}/collections.
func (h *KnowledgeHandler) ListCollections(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")

	cols, err := h.service.ListCollections(r.Context(), userID, workspaceID)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "list_collections")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"collections": cols})
}

// CreateCollection processa POST /api/v1/workspaces/{workspaceID}/collections.
func (h *KnowledgeHandler) CreateCollection(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")

	var req collectionRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}

	col, err := h.service.CreateCollection(r.Context(), userID, workspaceID, req.Name, req.Description)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "create_collection")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"collection": col})
}

// UpdateCollection processa PATCH /api/v1/workspaces/{workspaceID}/collections/{collectionID}.
func (h *KnowledgeHandler) UpdateCollection(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	collectionID := r.PathValue("collectionID")

	var req collectionRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}

	col, err := h.service.UpdateCollection(r.Context(), userID, workspaceID, collectionID, req.Name, req.Description)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "update_collection")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"collection": col})
}

// DeleteCollection processa DELETE /api/v1/workspaces/{workspaceID}/collections/{collectionID}.
func (h *KnowledgeHandler) DeleteCollection(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	collectionID := r.PathValue("collectionID")
	confirm, _ := strconv.ParseBool(r.URL.Query().Get("confirm"))

	if err := h.service.DeleteCollection(r.Context(), userID, workspaceID, collectionID, confirm); err != nil {
		handleDomainError(w, r, h.logger, err, "delete_collection")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListNotebooks processa GET /api/v1/workspaces/{workspaceID}/notebooks.
func (h *KnowledgeHandler) ListNotebooks(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	collectionID := r.URL.Query().Get("collection_id")

	notebooks, err := h.service.ListNotebooks(r.Context(), userID, workspaceID, collectionID)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "list_notebooks")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"notebooks": notebooks})
}

// GetNotebook processa GET /api/v1/workspaces/{workspaceID}/notebooks/{notebookID}.
func (h *KnowledgeHandler) GetNotebook(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	notebookID := r.PathValue("notebookID")

	nb, err := h.service.GetNotebook(r.Context(), userID, workspaceID, notebookID)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "get_notebook")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"notebook": nb})
}

// CreateNotebook processa POST /api/v1/workspaces/{workspaceID}/notebooks.
func (h *KnowledgeHandler) CreateNotebook(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")

	var req notebookRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}

	nb, err := h.service.CreateNotebook(r.Context(), userID, workspaceID, req.CollectionID, req.Name, req.Description)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "create_notebook")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"notebook": nb})
}

// UpdateNotebook processa PATCH /api/v1/workspaces/{workspaceID}/notebooks/{notebookID}.
func (h *KnowledgeHandler) UpdateNotebook(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	notebookID := r.PathValue("notebookID")

	var req notebookRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}

	nb, err := h.service.UpdateNotebook(r.Context(), userID, workspaceID, notebookID, req.CollectionID, req.Name, req.Description)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "update_notebook")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"notebook": nb})
}

// DeleteNotebook processa DELETE /api/v1/workspaces/{workspaceID}/notebooks/{notebookID}.
func (h *KnowledgeHandler) DeleteNotebook(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	notebookID := r.PathValue("notebookID")

	if err := h.service.DeleteNotebook(r.Context(), userID, workspaceID, notebookID); err != nil {
		handleDomainError(w, r, h.logger, err, "delete_notebook")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListCollectionPermissions lista permissões explícitas de uma coleção.
func (h *KnowledgeHandler) ListCollectionPermissions(w http.ResponseWriter, r *http.Request) {
	h.listPermissions(w, r, domain.ResourceTypeCollection, r.PathValue("collectionID"))
}

// SetCollectionPermission define permissão explícita em uma coleção.
func (h *KnowledgeHandler) SetCollectionPermission(w http.ResponseWriter, r *http.Request) {
	h.setPermission(w, r, domain.ResourceTypeCollection, r.PathValue("collectionID"))
}

// RemoveCollectionPermission remove permissão explícita de uma coleção.
func (h *KnowledgeHandler) RemoveCollectionPermission(w http.ResponseWriter, r *http.Request) {
	h.removePermission(w, r, domain.ResourceTypeCollection, r.PathValue("collectionID"))
}

// ListNotebookPermissions lista permissões explícitas de um caderno.
func (h *KnowledgeHandler) ListNotebookPermissions(w http.ResponseWriter, r *http.Request) {
	h.listPermissions(w, r, domain.ResourceTypeNotebook, r.PathValue("notebookID"))
}

// SetNotebookPermission define permissão explícita em um caderno.
func (h *KnowledgeHandler) SetNotebookPermission(w http.ResponseWriter, r *http.Request) {
	h.setPermission(w, r, domain.ResourceTypeNotebook, r.PathValue("notebookID"))
}

// RemoveNotebookPermission remove permissão explícita de um caderno.
func (h *KnowledgeHandler) RemoveNotebookPermission(w http.ResponseWriter, r *http.Request) {
	h.removePermission(w, r, domain.ResourceTypeNotebook, r.PathValue("notebookID"))
}

func (h *KnowledgeHandler) listPermissions(w http.ResponseWriter, r *http.Request, resourceType, resourceID string) {
	actorUserID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")

	perms, err := h.service.ListPermissions(r.Context(), actorUserID, workspaceID, resourceType, resourceID)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "list_permissions")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"permissions": perms})
}

func (h *KnowledgeHandler) setPermission(w http.ResponseWriter, r *http.Request, resourceType, resourceID string) {
	actorUserID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")

	var req setPermissionRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}

	perm, err := h.service.SetPermission(r.Context(), actorUserID, workspaceID, resourceType, resourceID, req.UserID, req.AccessLevel)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "set_permission")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"permission": perm})
}

func (h *KnowledgeHandler) removePermission(w http.ResponseWriter, r *http.Request, resourceType, resourceID string) {
	actorUserID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	targetUserID := r.PathValue("targetUserID")

	if err := h.service.RemovePermission(r.Context(), actorUserID, workspaceID, resourceType, resourceID, targetUserID); err != nil {
		handleDomainError(w, r, h.logger, err, "remove_permission")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
