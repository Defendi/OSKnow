package domain

import (
	"context"
	"time"
)

// FavoriteDocument representa uma nota favoritada pelo usuário no workspace.
type FavoriteDocument struct {
	DocumentID  string    `json:"document_id"`
	NotebookID  string    `json:"notebook_id"`
	Title       string    `json:"title"`
	UpdatedAt   time.Time `json:"updated_at"`
	FavoritedAt time.Time `json:"favorited_at"`
}

// RecentDocument representa um acesso recente do usuário a um documento no workspace.
type RecentDocument struct {
	DocumentID string    `json:"document_id"`
	NotebookID string    `json:"notebook_id"`
	Title      string    `json:"title"`
	AccessedAt time.Time `json:"accessed_at"`
}

// TrashDocument representa um documento arquivado na Lixeira dentro da janela de retenção.
type TrashDocument struct {
	DocumentID    string    `json:"document_id"`
	NotebookID    string    `json:"notebook_id"`
	NotebookName  string    `json:"notebook_name"`
	Title         string    `json:"title"`
	DeletedAt     time.Time `json:"deleted_at"`
	ExpiresAt     time.Time `json:"expires_at"`
	DaysRemaining int       `json:"days_remaining"`
}

// TrashListResult encapsula os itens da Lixeira e o prazo de retenção configurado.
type TrashListResult struct {
	RetentionDays int             `json:"retention_days"`
	Items         []TrashDocument `json:"items"`
}

// DocumentBacklink representa uma nota que referencia o documento atual via [[Título]].
type DocumentBacklink struct {
	SourceDocumentID string    `json:"source_document_id"`
	SourceNotebookID string    `json:"source_notebook_id"`
	SourceTitle      string    `json:"source_title"`
	RawTarget        string    `json:"raw_target"`
	Snippet          string    `json:"snippet"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// OutgoingLink representa um link [[Título]] de saída a partir do documento atual.
type OutgoingLink struct {
	TargetDocumentID *string `json:"target_document_id"`
	RawTarget        string  `json:"raw_target"`
	Resolved         bool    `json:"resolved"`
}

// DocumentBacklinksResult agrega backlinks recebidos e links de saída de um documento.
type DocumentBacklinksResult struct {
	DocumentID string             `json:"document_id"`
	Backlinks  []DocumentBacklink `json:"backlinks"`
	Outgoing   []OutgoingLink     `json:"outgoing"`
}

// ProductivityRepository define a porta de persistência de Favoritos, Recentes, Lixeira e Backlinks.
type ProductivityRepository interface {
	ListFavorites(ctx context.Context, userID, workspaceID string) ([]FavoriteDocument, error)
	AddFavorite(ctx context.Context, userID, workspaceID, documentID string) error
	RemoveFavorite(ctx context.Context, userID, workspaceID, documentID string) error

	RecordRecentAccess(ctx context.Context, userID, workspaceID, documentID string) error
	ListRecents(ctx context.Context, userID, workspaceID string, limit int) ([]RecentDocument, error)

	ListTrash(ctx context.Context, workspaceID string, retentionDays int) ([]TrashDocument, error)
	GetTrashedDocument(ctx context.Context, workspaceID, documentID string) (*Document, error)
	RestoreTrashedDocument(ctx context.Context, workspaceID, documentID, fallbackNotebookID string) (*Document, error)
	HardDeleteTrashedDocument(ctx context.Context, workspaceID, documentID string) ([]string, error)
	PurgeExpiredTrash(ctx context.Context, retentionDays int) (int64, []string, error)

	SyncDocumentLinks(ctx context.Context, workspaceID, sourceDocumentID string, rawTargets []string) error
	ReconcilePendingBacklinks(ctx context.Context, workspaceID, documentID, title string) error
	GetDocumentBacklinks(ctx context.Context, workspaceID, documentID string) (*DocumentBacklinksResult, error)
}
