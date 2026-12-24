package domain

import "context"

// CreateDocumentParams define os parâmetros para criação transacional de documento + versão v1.
type CreateDocumentParams struct {
	WorkspaceID   string
	NotebookID    string
	Title         string
	Content       string
	ContentFormat string
	Origin        string
	Categories    []string
	Tags          []string
	AuthorUserID  string
}

// UpdateDocumentParams define os parâmetros para criação de nova versão com controle otimista (base_version).
type UpdateDocumentParams struct {
	WorkspaceID   string
	DocumentID    string
	BaseVersion   int
	Title         string
	Content       string
	ContentFormat string
	Origin        string
	Categories    []string
	Tags          *[]string
	AuthorUserID  string
}

// DocumentRepository define a porta de persistência para documentos e versões imutáveis.
type DocumentRepository interface {
	ListDocumentsByNotebook(ctx context.Context, workspaceID, notebookID string) ([]Document, error)
	GetDocument(ctx context.Context, workspaceID, documentID string) (*Document, error)
	CreateDocument(ctx context.Context, params CreateDocumentParams) (*Document, error)
	UpdateDocumentVersion(ctx context.Context, params UpdateDocumentParams) (*Document, error)
	SoftDeleteDocument(ctx context.Context, workspaceID, documentID string) error
	ListDocumentVersions(ctx context.Context, workspaceID, documentID string) ([]DocumentVersion, error)
	GetDocumentVersion(ctx context.Context, workspaceID, documentID string, versionNumber int) (*DocumentVersion, error)
}

// DocumentHardDeleter define a exclusão definitiva de documentos (usada em limpezas administrativas).
type DocumentHardDeleter interface {
	HardDeleteDocument(ctx context.Context, workspaceID, documentID string) (bool, error)
}
