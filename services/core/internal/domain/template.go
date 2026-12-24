package domain

import (
	"bytes"
	"context"
	"io"
	"time"
)

var (
	pngSignature  = []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}
	jpegSignature = []byte{0xFF, 0xD8, 0xFF}
	riffSignature = []byte("RIFF")
	webpSignature = []byte("WEBP")
	pdfSignature  = []byte("%PDF-")
)

// DetectAllowedAttachmentMIME valida os magic bytes reais dos formatos aceitos (PNG, JPEG, WebP, PDF).
// Rejeita qualquer outro formato (incluindo SVG, HTML, scripts ou binários executáveis).
func DetectAllowedAttachmentMIME(header []byte) (string, bool) {
	if len(header) >= len(pngSignature) && bytes.Equal(header[:len(pngSignature)], pngSignature) {
		return "image/png", true
	}
	if len(header) >= len(jpegSignature) && bytes.Equal(header[:len(jpegSignature)], jpegSignature) {
		return "image/jpeg", true
	}
	if len(header) >= 12 &&
		bytes.Equal(header[0:4], riffSignature) &&
		bytes.Equal(header[8:12], webpSignature) {
		return "image/webp", true
	}
	if len(header) >= len(pdfSignature) && bytes.Equal(header[:len(pdfSignature)], pdfSignature) {
		return "application/pdf", true
	}
	return "", false
}

// IsImageMIME indica se o MIME validado corresponde a uma imagem renderizável inline.
func IsImageMIME(contentType string) bool {
	switch contentType {
	case "image/png", "image/jpeg", "image/webp":
		return true
	default:
		return false
	}
}

// NoteTemplate representa um template reutilizável (embutido ou personalizado por workspace).
type NoteTemplate struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspace_id"`
	Name        string    `json:"name"`
	Category    string    `json:"category"`
	Description string    `json:"description"`
	Content     string    `json:"content"`
	IsBuiltin   bool      `json:"is_builtin"`
	CreatedBy   string    `json:"created_by,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

// CreateTemplateParams encapsula os parâmetros validados para persistir um template personalizado.
type CreateTemplateParams struct {
	WorkspaceID string
	Name        string
	Category    string
	Description string
	Content     string
	CreatedBy   string
}

// TemplateRepository define as operações de persistência de templates personalizados.
type TemplateRepository interface {
	ListTemplates(ctx context.Context, workspaceID string) ([]NoteTemplate, error)
	CreateTemplate(ctx context.Context, params CreateTemplateParams) (*NoteTemplate, error)
	DeleteTemplate(ctx context.Context, workspaceID, templateID string) error
}

// DocumentAttachment representa um anexo binário vinculado a um documento no workspace.
type DocumentAttachment struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspace_id,omitempty"`
	DocumentID  string    `json:"document_id"`
	Filename    string    `json:"filename"`
	ContentType string    `json:"content_type"`
	SizeBytes   int64     `json:"size_bytes"`
	SHA256      string    `json:"sha256"`
	StorageKey  string    `json:"-"`
	URL         string    `json:"url"`
	IsImage     bool      `json:"is_image"`
	CreatedBy   string    `json:"created_by,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

// CreateAttachmentParams encapsula os parâmetros para registrar um anexo no banco.
type CreateAttachmentParams struct {
	ID          string
	WorkspaceID string
	DocumentID  string
	Filename    string
	ContentType string
	SizeBytes   int64
	SHA256      string
	StorageKey  string
	CreatedBy   string
}

// AttachmentUploadInput representa a entrada de upload de anexo via multipart.
type AttachmentUploadInput struct {
	UserID      string
	WorkspaceID string
	DocumentID  string
	Filename    string
	SizeBytes   int64
	Content     io.Reader
}

// AttachmentRepository define a persistência de anexos de documentos.
type AttachmentRepository interface {
	ListAttachments(ctx context.Context, workspaceID, documentID string) ([]DocumentAttachment, error)
	CreateAttachment(ctx context.Context, params CreateAttachmentParams) (*DocumentAttachment, error)
	GetAttachment(ctx context.Context, workspaceID, documentID, attachmentID string) (*DocumentAttachment, error)
	DeleteAttachment(ctx context.Context, workspaceID, documentID, attachmentID string) error
}
