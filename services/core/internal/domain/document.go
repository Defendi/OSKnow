package domain

import "time"

// Document representa um documento com sua versão atual e metadados.
type Document struct {
	ID              string     `json:"id"`
	WorkspaceID     string     `json:"workspace_id"`
	NotebookID      string     `json:"notebook_id"`
	Title           string     `json:"title"`
	Origin          string     `json:"origin"`
	SourceURL       string     `json:"source_url,omitempty"`
	Categories      []string   `json:"categories"`
	Tags            []string   `json:"tags"`
	CurrentVersion  int        `json:"current_version"`
	Content         string     `json:"content"`
	ContentFormat   string     `json:"content_format"`
	AuthorUserID    string     `json:"author_user_id"`
	EffectiveAccess string     `json:"effective_access,omitempty"`
	HasOriginal     bool       `json:"has_original"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	DeletedAt       *time.Time `json:"deleted_at,omitempty"`
}

// DocumentVersion representa um snapshot imutável (v1, v2, ...) de um documento.
type DocumentVersion struct {
	ID            string    `json:"id"`
	WorkspaceID   string    `json:"workspace_id"`
	DocumentID    string    `json:"document_id"`
	VersionNumber int       `json:"version_number"`
	Title         string    `json:"title"`
	Content       string    `json:"content"`
	ContentFormat string    `json:"content_format"`
	Origin        string    `json:"origin"`
	AuthorUserID  string    `json:"author_user_id"`
	CreatedAt     time.Time `json:"created_at"`
}
