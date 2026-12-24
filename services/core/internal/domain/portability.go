package domain

import (
	"context"
	"time"
)

// Escopos suportados pelo motor de exportação multi-escopo.
const (
	ExportScopeDocument  = "document"
	ExportScopeSelection = "selection"
	ExportScopeDocuments = "documents"
	ExportScopeNotebook  = "notebook"
	ExportScopeWorkspace = "workspace"
)

// Formatos suportados pelo motor de exportação.
const (
	ExportFormatMarkdown = "markdown"
	ExportFormatZip      = "zip"
	ExportFormatPDF      = "pdf"
	ExportFormatOneNote  = "onenote"
)

// ExportRequest representa os parâmetros de uma solicitação de exportação.
type ExportRequest struct {
	Scope       string   `json:"scope"`
	Format      string   `json:"format"`
	DocumentID  string   `json:"document_id,omitempty"`
	DocumentIDs []string `json:"document_ids,omitempty"`
	NotebookID  string   `json:"notebook_id,omitempty"`
}

// ExportAttachmentData contém os metadados e o payload binário de um anexo para empacotamento.
type ExportAttachmentData struct {
	ID          string
	Filename    string
	ContentType string
	Data        []byte
}

// ExportDocumentItem representa um documento enriquecido com sua hierarquia e anexos.
type ExportDocumentItem struct {
	Document       Document
	CollectionName string
	NotebookName   string
	Attachments    []ExportAttachmentData
}

// ExportDocumentBundle agrupa todos os documentos prontos para serialização no formato escolhido.
type ExportDocumentBundle struct {
	WorkspaceName string
	Scope         string
	GeneratedAt   time.Time
	Items         []ExportDocumentItem
}

// ExportResult representa o arquivo final pronto para resposta HTTP de download.
type ExportResult struct {
	Filename    string
	ContentType string
	Data        []byte
}

// ExportRenderer abstrai a geração binária dos formatos Markdown, ZIP, PDF e OneNote.
type ExportRenderer interface {
	RenderMarkdown(bundle *ExportDocumentBundle, forceZip bool) (*ExportResult, error)
	RenderPDF(bundle *ExportDocumentBundle) (*ExportResult, error)
	RenderOneNote(bundle *ExportDocumentBundle) (*ExportResult, error)
}

// ShareLink representa um link de compartilhamento público somente-leitura (sem expor token nem hash).
type ShareLink struct {
	ID             string     `json:"id"`
	DocumentID     string     `json:"document_id"`
	Label          string     `json:"label"`
	ExpiresAt      *time.Time `json:"expires_at"`
	RevokedAt      *time.Time `json:"revoked_at"`
	IsActive       bool       `json:"is_active"`
	CreatedAt      time.Time  `json:"created_at"`
	LastAccessedAt *time.Time `json:"last_accessed_at"`
}

// CreateShareLinkInput encapsula a entrada do usuário para gerar um novo link público.
type CreateShareLinkInput struct {
	Label          string     `json:"label"`
	ExpiresInHours *int       `json:"expires_in_hours,omitempty"`
	ExpiresAt      *time.Time `json:"expires_at,omitempty"`
}

// CreateShareLinkParams encapsula os dados validados para persistência do link (apenas hash SHA-256).
type CreateShareLinkParams struct {
	WorkspaceID string
	DocumentID  string
	Label       string
	TokenHash   string
	CreatedBy   string
	ExpiresAt   *time.Time
}

// CreateShareLinkResult retorna o registro criado e o token puro uma única vez.
type CreateShareLinkResult struct {
	ShareLink ShareLink `json:"share_link"`
	Token     string    `json:"token"`
	ShareURL  string    `json:"share_url"`
}

// PublicSharedAttachment representa um anexo acessível via link público de uma nota específica.
type PublicSharedAttachment struct {
	ID          string `json:"id"`
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	URL         string `json:"url"`
}

// PublicSharedDocument representa o payload público sanitizado de uma nota compartilhada.
// Nunca expõe workspace_id, notebook_id, author_user_id ou outras notas.
type PublicSharedDocument struct {
	Title       string                   `json:"title"`
	Content     string                   `json:"content"`
	UpdatedAt   time.Time                `json:"updated_at"`
	Attachments []PublicSharedAttachment `json:"attachments"`
}

// ShareLinkRecord contém os dados internos necessários para validar o acesso público a um share link.
type ShareLinkRecord struct {
	ID                string
	WorkspaceID       string
	DocumentID        string
	ExpiresAt         *time.Time
	RevokedAt         *time.Time
	WorkspaceStatus   string
	DocumentTitle     string
	DocumentContent   string
	DocumentUpdatedAt time.Time
	DocumentDeletedAt *time.Time
}

// ShareLinkRepository define a persistência de links públicos somente-leitura.
type ShareLinkRepository interface {
	ListShareLinks(ctx context.Context, workspaceID, documentID string) ([]ShareLink, error)
	CreateShareLink(ctx context.Context, params CreateShareLinkParams) (*ShareLink, error)
	RevokeShareLink(ctx context.Context, workspaceID, documentID, linkID string) error
	ResolvePublicShareLink(ctx context.Context, tokenHash string) (*ShareLinkRecord, error)
	TouchShareLinkAccess(ctx context.Context, linkID string) error
	ListPublicDocumentAttachments(ctx context.Context, workspaceID, documentID string) ([]DocumentAttachment, error)
	GetPublicDocumentAttachment(ctx context.Context, workspaceID, documentID, attachmentID string) (*DocumentAttachment, error)
}
