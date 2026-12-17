package domain

import "time"

const (
	AccessLevelRead  = "Leitura"
	AccessLevelWrite = "Leitura e Edição"

	ResourceTypeCollection = "collection"
	ResourceTypeNotebook   = "notebook"
)

// IsValidAccessLevel verifica se o nível de acesso granular é válido.
func IsValidAccessLevel(level string) bool {
	return level == AccessLevelRead || level == AccessLevelWrite
}

// HasWriteAccess retorna true quando o nível efetivo permite escrita/edição.
func HasWriteAccess(level string) bool {
	return level == AccessLevelWrite
}

// Collection representa uma coleção de cadernos isolada por workspace.
type Collection struct {
	ID              string    `json:"id"`
	WorkspaceID     string    `json:"workspace_id"`
	Name            string    `json:"name"`
	Description     string    `json:"description"`
	CreatedByUserID string    `json:"created_by_user_id"`
	EffectiveAccess string    `json:"effective_access,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// Notebook representa um caderno pertencente a uma coleção do mesmo workspace.
type Notebook struct {
	ID              string    `json:"id"`
	WorkspaceID     string    `json:"workspace_id"`
	CollectionID    string    `json:"collection_id"`
	Name            string    `json:"name"`
	Description     string    `json:"description"`
	CreatedByUserID string    `json:"created_by_user_id"`
	EffectiveAccess string    `json:"effective_access,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// Permission representa uma permissão granular explícita em Coleção ou Caderno.
type Permission struct {
	ID              string    `json:"id"`
	WorkspaceID     string    `json:"workspace_id"`
	UserID          string    `json:"user_id"`
	UserEmail       string    `json:"user_email,omitempty"`
	UserName        string    `json:"user_name,omitempty"`
	ResourceType    string    `json:"resource_type"`
	CollectionID    *string   `json:"collection_id,omitempty"`
	NotebookID      *string   `json:"notebook_id,omitempty"`
	AccessLevel     string    `json:"access_level"`
	GrantedByUserID string    `json:"granted_by_user_id"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}
