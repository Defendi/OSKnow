package presentation

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/osknow/osknow/services/core/internal/application"
	"github.com/osknow/osknow/services/core/internal/domain"
)

// TemplateUseCases define os casos de uso de templates de notas.
type TemplateUseCases interface {
	ListTemplates(ctx context.Context, userID, workspaceID string) ([]domain.NoteTemplate, error)
	CreateTemplate(ctx context.Context, userID, workspaceID, name, category, description, content string) (*domain.NoteTemplate, error)
	DeleteTemplate(ctx context.Context, userID, workspaceID, templateID string) error
}

// AttachmentUseCases define os casos de uso de anexos de documentos.
type AttachmentUseCases interface {
	MaxAttachmentBytes() int64
	ListAttachments(ctx context.Context, userID, workspaceID, documentID string) ([]domain.DocumentAttachment, error)
	UploadAttachment(ctx context.Context, input domain.AttachmentUploadInput) (*domain.DocumentAttachment, error)
	DownloadAttachment(ctx context.Context, userID, workspaceID, documentID, attachmentID string) (io.ReadCloser, *domain.DocumentAttachment, error)
	DeleteAttachment(ctx context.Context, userID, workspaceID, documentID, attachmentID string) error
}

// TemplateHandler expõe os endpoints HTTP de templates de notas e anexos de documentos.
type TemplateHandler struct {
	templates   TemplateUseCases
	attachments AttachmentUseCases
	logger      *slog.Logger
}

// NewTemplateHandler instancia o handler HTTP de templates e anexos.
func NewTemplateHandler(templates TemplateUseCases, attachments AttachmentUseCases, logger *slog.Logger) *TemplateHandler {
	return &TemplateHandler{
		templates:   templates,
		attachments: attachments,
		logger:      logger,
	}
}

type createTemplateRequest struct {
	Name        string `json:"name"`
	Category    string `json:"category"`
	Description string `json:"description"`
	Content     string `json:"content"`
}

// ListTemplates processa GET /api/v1/workspaces/{workspaceID}/templates.
func (h *TemplateHandler) ListTemplates(w http.ResponseWriter, r *http.Request) {
	if h.templates == nil {
		writeError(w, http.StatusNotImplemented, "serviço de templates indisponível")
		return
	}
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")

	items, err := h.templates.ListTemplates(r.Context(), userID, workspaceID)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "list_templates")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"templates": items})
}

// CreateTemplate processa POST /api/v1/workspaces/{workspaceID}/templates.
func (h *TemplateHandler) CreateTemplate(w http.ResponseWriter, r *http.Request) {
	if h.templates == nil {
		writeError(w, http.StatusNotImplemented, "serviço de templates indisponível")
		return
	}
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")

	var req createTemplateRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}

	tpl, err := h.templates.CreateTemplate(r.Context(), userID, workspaceID, req.Name, req.Category, req.Description, req.Content)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "create_template")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"template": tpl})
}

// DeleteTemplate processa DELETE /api/v1/workspaces/{workspaceID}/templates/{templateID}.
func (h *TemplateHandler) DeleteTemplate(w http.ResponseWriter, r *http.Request) {
	if h.templates == nil {
		writeError(w, http.StatusNotImplemented, "serviço de templates indisponível")
		return
	}
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	templateID := r.PathValue("templateID")

	if err := h.templates.DeleteTemplate(r.Context(), userID, workspaceID, templateID); err != nil {
		handleDomainError(w, r, h.logger, err, "delete_template")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListAttachments processa GET /api/v1/workspaces/{workspaceID}/documents/{documentID}/attachments.
func (h *TemplateHandler) ListAttachments(w http.ResponseWriter, r *http.Request) {
	if h.attachments == nil {
		writeError(w, http.StatusNotImplemented, "serviço de anexos indisponível")
		return
	}
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	documentID := r.PathValue("documentID")

	items, err := h.attachments.ListAttachments(r.Context(), userID, workspaceID, documentID)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "list_attachments")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"attachments": items})
}

// UploadAttachment processa POST /api/v1/workspaces/{workspaceID}/documents/{documentID}/attachments.
func (h *TemplateHandler) UploadAttachment(w http.ResponseWriter, r *http.Request) {
	if h.attachments == nil {
		writeError(w, http.StatusNotImplemented, "serviço de anexos indisponível")
		return
	}
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	documentID := r.PathValue("documentID")

	maxBytes := h.attachments.MaxAttachmentBytes()
	if maxBytes <= 0 {
		maxBytes = application.DefaultMaxAttachmentBytes
	}

	// Limite do corpo multipart com margem para cabeçalhos do formulário.
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes+(1<<20))

	if err := r.ParseMultipartForm(16 << 20); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "arquivo excede o tamanho máximo permitido")
			return
		}
		writeError(w, http.StatusBadRequest, "formulário multipart inválido ou excede o limite")
		return
	}
	if r.MultipartForm != nil {
		defer func() { _ = r.MultipartForm.RemoveAll() }()
	}

	fileHeaders := r.MultipartForm.File["file"]
	if len(fileHeaders) == 0 {
		writeError(w, http.StatusBadRequest, "nenhum arquivo enviado no campo 'file'")
		return
	}
	fh := fileHeaders[0]
	if fh.Size > maxBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "arquivo excede o tamanho máximo permitido")
		return
	}

	f, err := fh.Open()
	if err != nil {
		writeError(w, http.StatusBadRequest, "falha ao ler arquivo enviado")
		return
	}
	defer func() { _ = f.Close() }()

	att, err := h.attachments.UploadAttachment(r.Context(), domain.AttachmentUploadInput{
		UserID:      userID,
		WorkspaceID: workspaceID,
		DocumentID:  documentID,
		Filename:    fh.Filename,
		SizeBytes:   fh.Size,
		Content:     f,
	})
	if err != nil {
		handleDomainError(w, r, h.logger, err, "upload_attachment")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"attachment": att})
}

// DownloadAttachment processa GET /api/v1/workspaces/{workspaceID}/documents/{documentID}/attachments/{attachmentID}.
func (h *TemplateHandler) DownloadAttachment(w http.ResponseWriter, r *http.Request) {
	if h.attachments == nil {
		writeError(w, http.StatusNotImplemented, "serviço de anexos indisponível")
		return
	}
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	documentID := r.PathValue("documentID")
	attachmentID := r.PathValue("attachmentID")

	rc, att, err := h.attachments.DownloadAttachment(r.Context(), userID, workspaceID, documentID, attachmentID)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "download_attachment")
		return
	}
	defer func() { _ = rc.Close() }()

	safeName := strings.ReplaceAll(filepath.Base(att.Filename), `"`, "")
	if safeName == "" || safeName == "." {
		safeName = "anexo"
	}

	disposition := "attachment"
	if att.IsImage {
		disposition = "inline"
	}

	w.Header().Set("Content-Type", att.ContentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`%s; filename="%s"`, disposition, safeName))
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, rc)
}

// DeleteAttachment processa DELETE /api/v1/workspaces/{workspaceID}/documents/{documentID}/attachments/{attachmentID}.
func (h *TemplateHandler) DeleteAttachment(w http.ResponseWriter, r *http.Request) {
	if h.attachments == nil {
		writeError(w, http.StatusNotImplemented, "serviço de anexos indisponível")
		return
	}
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	documentID := r.PathValue("documentID")
	attachmentID := r.PathValue("attachmentID")

	if err := h.attachments.DeleteAttachment(r.Context(), userID, workspaceID, documentID, attachmentID); err != nil {
		handleDomainError(w, r, h.logger, err, "delete_attachment")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
