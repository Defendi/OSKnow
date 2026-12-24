package presentation

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/osknow/osknow/services/core/internal/domain"
)

// ExportUseCases define os casos de uso de exportação multi-escopo.
type ExportUseCases interface {
	Export(ctx context.Context, userID, workspaceID string, req domain.ExportRequest) (*domain.ExportResult, error)
}

// ShareUseCases define os casos de uso de links públicos somente-leitura.
type ShareUseCases interface {
	ListShareLinks(ctx context.Context, userID, workspaceID, documentID string) ([]domain.ShareLink, error)
	CreateShareLink(ctx context.Context, userID, workspaceID, documentID string, input domain.CreateShareLinkInput) (*domain.CreateShareLinkResult, error)
	RevokeShareLink(ctx context.Context, userID, workspaceID, documentID, linkID string) error
	GetPublicSharedDocument(ctx context.Context, rawToken string) (*domain.PublicSharedDocument, error)
	DownloadPublicSharedAttachment(ctx context.Context, rawToken, attachmentID string) (io.ReadCloser, *domain.DocumentAttachment, error)
}

// PortabilityHandler expõe os endpoints HTTP de exportação e share links (autenticados e públicos).
type PortabilityHandler struct {
	exportSvc ExportUseCases
	shareSvc  ShareUseCases
	logger    *slog.Logger
}

// NewPortabilityHandler instancia o handler HTTP de portabilidade e compartilhamento.
func NewPortabilityHandler(exportSvc ExportUseCases, shareSvc ShareUseCases, logger *slog.Logger) *PortabilityHandler {
	if logger == nil {
		logger = slog.New(slog.NewJSONHandler(io.Discard, nil))
	}
	return &PortabilityHandler{
		exportSvc: exportSvc,
		shareSvc:  shareSvc,
		logger:    logger,
	}
}

// ExportDocuments processa POST /api/v1/workspaces/{workspaceID}/exports (e alias /export).
func (h *PortabilityHandler) ExportDocuments(w http.ResponseWriter, r *http.Request) {
	if h.exportSvc == nil {
		writeError(w, http.StatusNotImplemented, "serviço de exportação indisponível")
		return
	}
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")

	var req domain.ExportRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}

	res, err := h.exportSvc.Export(r.Context(), userID, workspaceID, req)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "export_documents")
		return
	}

	safeName := strings.ReplaceAll(res.Filename, `"`, "")
	w.Header().Set("Content-Type", res.ContentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, safeName))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(res.Data)
}

// ListShareLinks processa GET /api/v1/workspaces/{workspaceID}/documents/{documentID}/share-links.
func (h *PortabilityHandler) ListShareLinks(w http.ResponseWriter, r *http.Request) {
	if h.shareSvc == nil {
		writeError(w, http.StatusNotImplemented, "serviço de compartilhamento indisponível")
		return
	}
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	documentID := r.PathValue("documentID")

	links, err := h.shareSvc.ListShareLinks(r.Context(), userID, workspaceID, documentID)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "list_share_links")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"share_links": links})
}

// CreateShareLink processa POST /api/v1/workspaces/{workspaceID}/documents/{documentID}/share-links.
func (h *PortabilityHandler) CreateShareLink(w http.ResponseWriter, r *http.Request) {
	if h.shareSvc == nil {
		writeError(w, http.StatusNotImplemented, "serviço de compartilhamento indisponível")
		return
	}
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	documentID := r.PathValue("documentID")

	var req domain.CreateShareLinkInput
	if r.Body != nil && r.ContentLength != 0 {
		if err := decodeJSONBody(w, r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "payload JSON inválido")
			return
		}
	}

	res, err := h.shareSvc.CreateShareLink(r.Context(), userID, workspaceID, documentID, req)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "create_share_link")
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, res)
}

// RevokeShareLink processa DELETE /api/v1/workspaces/{workspaceID}/documents/{documentID}/share-links/{linkID}.
func (h *PortabilityHandler) RevokeShareLink(w http.ResponseWriter, r *http.Request) {
	if h.shareSvc == nil {
		writeError(w, http.StatusNotImplemented, "serviço de compartilhamento indisponível")
		return
	}
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	documentID := r.PathValue("documentID")
	linkID := r.PathValue("linkID")

	if err := h.shareSvc.RevokeShareLink(r.Context(), userID, workspaceID, documentID, linkID); err != nil {
		handleDomainError(w, r, h.logger, err, "revoke_share_link")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// GetPublicSharedDocument processa GET /api/v1/public/share/{token} sem exigir sessão.
func (h *PortabilityHandler) GetPublicSharedDocument(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")

	if h.shareSvc == nil {
		writeError(w, http.StatusNotFound, "link indisponível ou expirado")
		return
	}
	token := r.PathValue("token")
	doc, err := h.shareSvc.GetPublicSharedDocument(r.Context(), token)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "link indisponível ou expirado")
			return
		}
		h.logger.Error("public_share_lookup_error", "error", err)
		writeError(w, http.StatusInternalServerError, "erro interno ao carregar documento compartilhado")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"document": doc})
}

// DownloadPublicSharedAttachment processa GET /api/v1/public/share/{token}/attachments/{attachmentID} sem exigir sessão.
func (h *PortabilityHandler) DownloadPublicSharedAttachment(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")

	if h.shareSvc == nil {
		writeError(w, http.StatusNotFound, "recurso indisponível")
		return
	}
	token := r.PathValue("token")
	attachmentID := r.PathValue("attachmentID")

	rc, att, err := h.shareSvc.DownloadPublicSharedAttachment(r.Context(), token, attachmentID)
	if err != nil {
		writeError(w, http.StatusNotFound, "recurso indisponível")
		return
	}
	defer func() { _ = rc.Close() }()

	safeName := strings.ReplaceAll(att.Filename, `"`, "")
	disposition := "attachment"
	if domain.IsImageMIME(att.ContentType) {
		disposition = "inline"
	}
	w.Header().Set("Content-Type", att.ContentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`%s; filename="%s"`, disposition, safeName))
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, rc)
}
