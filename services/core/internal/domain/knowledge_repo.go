package domain

import "context"

// CreateCollectionParams define os parâmetros para criação de uma coleção.
type CreateCollectionParams struct {
	WorkspaceID     string
	Name            string
	Description     string
	CreatedByUserID string
}

// UpdateCollectionParams define os parâmetros para atualização de uma coleção.
type UpdateCollectionParams struct {
	WorkspaceID  string
	CollectionID string
	Name         string
	Description  string
}

// CreateNotebookParams define os parâmetros para criação de um caderno.
type CreateNotebookParams struct {
	WorkspaceID     string
	CollectionID    string
	Name            string
	Description     string
	CreatedByUserID string
}

// UpdateNotebookParams define os parâmetros para atualização ou movimentação de um caderno.
type UpdateNotebookParams struct {
	WorkspaceID  string
	NotebookID   string
	CollectionID string
	Name         string
	Description  string
}

// UpsertPermissionParams define os parâmetros para concessão/sobrescrita de permissão.
type UpsertPermissionParams struct {
	WorkspaceID     string
	UserID          string
	ResourceType    string
	ResourceID      string
	AccessLevel     string
	GrantedByUserID string
}

// KnowledgeRepository define a persistência multi-tenant de coleções, cadernos e permissões.
type KnowledgeRepository interface {
	ListCollections(ctx context.Context, workspaceID string) ([]Collection, error)
	GetCollection(ctx context.Context, workspaceID, collectionID string) (*Collection, error)
	CreateCollection(ctx context.Context, params CreateCollectionParams) (*Collection, error)
	UpdateCollection(ctx context.Context, params UpdateCollectionParams) (*Collection, error)
	DeleteCollection(ctx context.Context, workspaceID, collectionID string, confirm bool) error

	ListNotebooks(ctx context.Context, workspaceID, collectionID string) ([]Notebook, error)
	GetNotebook(ctx context.Context, workspaceID, notebookID string) (*Notebook, error)
	CreateNotebook(ctx context.Context, params CreateNotebookParams) (*Notebook, error)
	UpdateNotebook(ctx context.Context, params UpdateNotebookParams) (*Notebook, error)
	DeleteNotebook(ctx context.Context, workspaceID, notebookID string) error

	UpsertPermission(ctx context.Context, params UpsertPermissionParams) (*Permission, error)
	ListPermissions(ctx context.Context, workspaceID, resourceType, resourceID string) ([]Permission, error)
	DeletePermission(ctx context.Context, workspaceID, resourceType, resourceID, targetUserID string) error
	GetExplicitPermission(ctx context.Context, workspaceID, userID, resourceType, resourceID string) (*Permission, error)
}
