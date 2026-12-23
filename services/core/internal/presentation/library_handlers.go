package presentation

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/osknow/osknow/services/core/internal/domain"
)

// LibraryUseCases define os casos de uso avançados da OSKnow Library consumidos pelos handlers HTTP.
type LibraryUseCases interface {
	MoveDocuments(ctx context.Context, userID, workspaceID string, documentIDs []string, targetNotebookID, correlationID string) (*domain.MoveDocumentsResult, error)
	DiffDocumentVersions(ctx context.Context, userID, workspaceID, documentID string, fromVersion, toVersion int) (*domain.DocumentDiffResult, error)
	RestoreDocumentVersion(ctx context.Context, userID, workspaceID, documentID string, targetVersion int, correlationID string) (*domain.RestoreDocumentResult, error)
	CreateRelation(ctx context.Context, userID, workspaceID, sourceDocID, targetDocID, relationType string) (*domain.DocumentRelation, error)
	ListRelations(ctx context.Context, userID, workspaceID, documentID string) ([]domain.DocumentRelation, error)
	DeleteRelation(ctx context.Context, userID, workspaceID, documentID, relationID string) error
	DownloadOriginal(ctx context.Context, userID, workspaceID, documentID string) (io.ReadCloser, *domain.DocumentOriginalInfo, error)
}

// LibraryHandler expõe os endpoints REST de movimentação, relacionamentos, diff, restauração e original.
type LibraryHandler struct {
	service LibraryUseCases
	logger  *slog.Logger
}

// NewLibraryHandler instancia o handler HTTP avançado da Library.
func NewLibraryHandler(service LibraryUseCases, logger *slog.Logger) *LibraryHandler {
	return &LibraryHandler{
		service: service,
		logger:  logger,
	}
}

type moveSingleDocumentRequest struct {
	TargetNotebookID string `json:"target_notebook_id"`
}

type moveBatchDocumentsRequest struct {
	DocumentIDs      []string `json:"document_ids"`
	TargetNotebookID string   `json:"target_notebook_id"`
}

type createRelationRequest struct {
	TargetDocumentID string `json:"target_document_id"`
	RelationType     string `json:"relation_type"`
}

// MoveDocument processa POST /api/v1/workspaces/{workspaceID}/documents/{documentID}/move.
func (h *LibraryHandler) MoveDocument(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	documentID := r.PathValue("documentID")

	var req moveSingleDocumentRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}

	res, err := h.service.MoveDocuments(r.Context(), userID, workspaceID, []string{documentID}, req.TargetNotebookID, CorrelationIDFromContext(r.Context()))
	if err != nil {
		handleDomainError(w, r, h.logger, err, "move_document")
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// MoveDocumentsBatch processa POST /api/v1/workspaces/{workspaceID}/documents/move.
func (h *LibraryHandler) MoveDocumentsBatch(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")

	var req moveBatchDocumentsRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}

	res, err := h.service.MoveDocuments(r.Context(), userID, workspaceID, req.DocumentIDs, req.TargetNotebookID, CorrelationIDFromContext(r.Context()))
	if err != nil {
		handleDomainError(w, r, h.logger, err, "move_documents_batch")
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// DiffDocumentVersions processa GET /api/v1/workspaces/{workspaceID}/documents/{documentID}/versions/diff?from=1&to=3.
func (h *LibraryHandler) DiffDocumentVersions(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	documentID := r.PathValue("documentID")

	fromVer, err := parseVersionParam(r.URL.Query().Get("from"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "parâmetro 'from' inválido")
		return
	}
	toVer, err := parseVersionParam(r.URL.Query().Get("to"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "parâmetro 'to' inválido")
		return
	}

	diff, err := h.service.DiffDocumentVersions(r.Context(), userID, workspaceID, documentID, fromVer, toVer)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "diff_document_versions")
		return
	}
	writeJSON(w, http.StatusOK, diff)
}

// RestoreDocumentVersion processa POST /api/v1/workspaces/{workspaceID}/documents/{documentID}/versions/{versionNumber}/restore.
func (h *LibraryHandler) RestoreDocumentVersion(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	documentID := r.PathValue("documentID")

	targetVer, err := parseVersionParam(r.PathValue("versionNumber"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "número de versão inválido")
		return
	}

	res, err := h.service.RestoreDocumentVersion(r.Context(), userID, workspaceID, documentID, targetVer, CorrelationIDFromContext(r.Context()))
	if err != nil {
		handleDomainError(w, r, h.logger, err, "restore_document_version")
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

// ListRelations processa GET /api/v1/workspaces/{workspaceID}/documents/{documentID}/relations.
func (h *LibraryHandler) ListRelations(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	documentID := r.PathValue("documentID")

	rels, err := h.service.ListRelations(r.Context(), userID, workspaceID, documentID)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "list_relations")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"relations": rels})
}

// CreateRelation processa POST /api/v1/workspaces/{workspaceID}/documents/{documentID}/relations.
func (h *LibraryHandler) CreateRelation(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	documentID := r.PathValue("documentID")

	var req createRelationRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}

	rel, err := h.service.CreateRelation(r.Context(), userID, workspaceID, documentID, req.TargetDocumentID, req.RelationType)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "create_relation")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"relation": rel})
}

// DeleteRelation processa DELETE /api/v1/workspaces/{workspaceID}/documents/{documentID}/relations/{relationID}.
func (h *LibraryHandler) DeleteRelation(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	documentID := r.PathValue("documentID")
	relationID := r.PathValue("relationID")

	if err := h.service.DeleteRelation(r.Context(), userID, workspaceID, documentID, relationID); err != nil {
		handleDomainError(w, r, h.logger, err, "delete_relation")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// DownloadOriginal processa GET /api/v1/workspaces/{workspaceID}/documents/{documentID}/original.
func (h *LibraryHandler) DownloadOriginal(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	documentID := r.PathValue("documentID")

	rc, info, err := h.service.DownloadOriginal(r.Context(), userID, workspaceID, documentID)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "download_original")
		return
	}
	defer func() { _ = rc.Close() }()

	safeName := strings.ReplaceAll(filepath.Base(info.Filename), `"`, "")
	if safeName == "" || safeName == "." {
		safeName = "original"
	}
	ct := strings.TrimSpace(info.ContentType)
	if ct == "" {
		ct = "application/octet-stream"
	}

	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, safeName))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, rc)
}

func parseVersionParam(raw string) (int, error) {
	trimmed := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(raw)), "v")
	ver, err := strconv.Atoi(trimmed)
	if err != nil || ver < 1 {
		return 0, fmt.Errorf("versão inválida")
	}
	return ver, nil
}
