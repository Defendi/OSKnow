package presentation

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/osknow/osknow/services/core/internal/application"
	"github.com/osknow/osknow/services/core/internal/domain"
)

// DocumentUseCases define os casos de uso de documentos e versionamento consumidos pelos handlers HTTP.
type DocumentUseCases interface {
	ListDocuments(ctx context.Context, userID, workspaceID, notebookID string) ([]domain.Document, error)
	GetDocument(ctx context.Context, userID, workspaceID, documentID string) (*domain.Document, error)
	CreateDocument(ctx context.Context, input application.CreateDocumentInput) (*domain.Document, error)
	UpdateDocument(ctx context.Context, input application.UpdateDocumentInput) (*domain.Document, error)
	DeleteDocument(ctx context.Context, userID, workspaceID, documentID string) error
	ListDocumentVersions(ctx context.Context, userID, workspaceID, documentID string) ([]domain.DocumentVersion, error)
	GetDocumentVersion(ctx context.Context, userID, workspaceID, documentID string, versionNumber int) (*domain.DocumentVersion, error)
}

// DocumentHandler expõe os endpoints REST de documentos e versões imutáveis.
type DocumentHandler struct {
	service DocumentUseCases
	logger  *slog.Logger
}

// NewDocumentHandler instancia o handler HTTP de documentos.
func NewDocumentHandler(service DocumentUseCases, logger *slog.Logger) *DocumentHandler {
	return &DocumentHandler{
		service: service,
		logger:  logger,
	}
}

type createDocumentRequest struct {
	Title         string   `json:"title"`
	Content       string   `json:"content"`
	ContentFormat string   `json:"content_format"`
	Origin        string   `json:"origin"`
	Categories    []string `json:"categories"`
	Tags          []string `json:"tags"`
}

type updateDocumentRequest struct {
	BaseVersion   int       `json:"base_version"`
	Title         string    `json:"title"`
	Content       string    `json:"content"`
	ContentFormat string    `json:"content_format"`
	Origin        string    `json:"origin"`
	Categories    []string  `json:"categories"`
	Tags          *[]string `json:"tags"`
}

// ListDocuments processa GET /api/v1/workspaces/{workspaceID}/notebooks/{notebookID}/documents.
func (h *DocumentHandler) ListDocuments(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	notebookID := r.PathValue("notebookID")

	docs, err := h.service.ListDocuments(r.Context(), userID, workspaceID, notebookID)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "list_documents")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"documents": docs})
}

// GetDocument processa GET /api/v1/workspaces/{workspaceID}/documents/{documentID}.
func (h *DocumentHandler) GetDocument(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	documentID := r.PathValue("documentID")

	doc, err := h.service.GetDocument(r.Context(), userID, workspaceID, documentID)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "get_document")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"document": doc})
}

// CreateDocument processa POST /api/v1/workspaces/{workspaceID}/notebooks/{notebookID}/documents.
func (h *DocumentHandler) CreateDocument(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	notebookID := r.PathValue("notebookID")

	var req createDocumentRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}

	doc, err := h.service.CreateDocument(r.Context(), application.CreateDocumentInput{
		WorkspaceID:   workspaceID,
		NotebookID:    notebookID,
		UserID:        userID,
		Title:         req.Title,
		Content:       req.Content,
		ContentFormat: req.ContentFormat,
		Origin:        req.Origin,
		Categories:    req.Categories,
		Tags:          req.Tags,
	})
	if err != nil {
		handleDomainError(w, r, h.logger, err, "create_document")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"document": doc})
}

// UpdateDocument processa PUT/PATCH /api/v1/workspaces/{workspaceID}/documents/{documentID} e POST .../versions.
func (h *DocumentHandler) UpdateDocument(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	documentID := r.PathValue("documentID")

	var req updateDocumentRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}

	doc, err := h.service.UpdateDocument(r.Context(), application.UpdateDocumentInput{
		WorkspaceID:   workspaceID,
		DocumentID:    documentID,
		UserID:        userID,
		BaseVersion:   req.BaseVersion,
		Title:         req.Title,
		Content:       req.Content,
		ContentFormat: req.ContentFormat,
		Origin:        req.Origin,
		Categories:    req.Categories,
		Tags:          req.Tags,
	})
	if err != nil {
		handleDomainError(w, r, h.logger, err, "update_document")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"document": doc})
}

// DeleteDocument processa DELETE /api/v1/workspaces/{workspaceID}/documents/{documentID}.
func (h *DocumentHandler) DeleteDocument(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	documentID := r.PathValue("documentID")

	if err := h.service.DeleteDocument(r.Context(), userID, workspaceID, documentID); err != nil {
		handleDomainError(w, r, h.logger, err, "delete_document")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListDocumentVersions processa GET /api/v1/workspaces/{workspaceID}/documents/{documentID}/versions.
func (h *DocumentHandler) ListDocumentVersions(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	documentID := r.PathValue("documentID")

	versions, err := h.service.ListDocumentVersions(r.Context(), userID, workspaceID, documentID)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "list_document_versions")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"versions": versions})
}

// GetDocumentVersion processa GET /api/v1/workspaces/{workspaceID}/documents/{documentID}/versions/{versionNumber}.
func (h *DocumentHandler) GetDocumentVersion(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	documentID := r.PathValue("documentID")
	verNum, err := strconv.Atoi(r.PathValue("versionNumber"))
	if err != nil || verNum < 1 {
		writeError(w, http.StatusBadRequest, "número de versão inválido")
		return
	}

	version, err := h.service.GetDocumentVersion(r.Context(), userID, workspaceID, documentID, verNum)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "get_document_version")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"version": version})
}
