package domain

import (
	"context"
	"time"
)

var validRelationTypes = map[string]struct{}{
	"related":      {},
	"references":   {},
	"derived_from": {},
	"supersedes":   {},
}

// IsValidRelationType verifica se o tipo de relacionamento é suportado pelo schema.
func IsValidRelationType(t string) bool {
	_, ok := validRelationTypes[t]
	return ok
}

// DocumentRelation representa um vínculo entre dois documentos do mesmo workspace.
type DocumentRelation struct {
	ID                string    `json:"id"`
	WorkspaceID       string    `json:"workspace_id"`
	SourceDocumentID  string    `json:"source_document_id"`
	TargetDocumentID  string    `json:"target_document_id"`
	RelationType      string    `json:"relation_type"`
	RelatedDocumentID string    `json:"related_document_id"`
	RelatedTitle      string    `json:"related_title"`
	RelatedNotebookID string    `json:"related_notebook_id"`
	CreatedByUserID   string    `json:"created_by_user_id"`
	CreatedAt         time.Time `json:"created_at"`
}

// DiffLine representa uma linha no comparador textual entre duas versões.
type DiffLine struct {
	Type           string `json:"type"` // context | added | removed
	LineNumberFrom *int   `json:"line_number_from,omitempty"`
	LineNumberTo   *int   `json:"line_number_to,omitempty"`
	Content        string `json:"content"`
}

// DiffSummary contabiliza alterações entre duas versões.
type DiffSummary struct {
	Added     int `json:"added"`
	Removed   int `json:"removed"`
	Unchanged int `json:"unchanged"`
}

// DocumentDiffResult retorna a comparação textual completa entre duas versões.
type DocumentDiffResult struct {
	DocumentID       string      `json:"document_id"`
	FromVersion      int         `json:"from_version"`
	ToVersion        int         `json:"to_version"`
	FromTitle        string      `json:"from_title"`
	ToTitle          string      `json:"to_title"`
	TitleChanged     bool        `json:"title_changed"`
	FromCreatedAt    time.Time   `json:"from_created_at"`
	ToCreatedAt      time.Time   `json:"to_created_at"`
	FromOrigin       string      `json:"from_origin"`
	ToOrigin         string      `json:"to_origin"`
	FromAuthorUserID string      `json:"from_author_user_id"`
	ToAuthorUserID   string      `json:"to_author_user_id"`
	Summary          DiffSummary `json:"summary"`
	Lines            []DiffLine  `json:"lines"`
}

// RestoreDocumentResult retorna o documento atualizado após restauração não destrutiva.
type RestoreDocumentResult struct {
	Document            Document `json:"document"`
	RestoredFromVersion int      `json:"restored_from_version"`
}

// MoveDocumentsResult retorna os documentos movidos para o caderno destino.
type MoveDocumentsResult struct {
	TargetNotebookID string     `json:"target_notebook_id"`
	MovedCount       int        `json:"moved_count"`
	Documents        []Document `json:"documents"`
}

// DocumentOriginalInfo descreve o arquivo original armazenado associado a um documento.
type DocumentOriginalInfo struct {
	DocumentID  string `json:"document_id"`
	WorkspaceID string `json:"workspace_id"`
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
	StorageKey  string `json:"storage_key"`
}

// IndexingJobMessage define o evento publicado no RabbitMQ para indexação FTS + pgvector.
type IndexingJobMessage struct {
	DocumentID    string `json:"document_id"`
	WorkspaceID   string `json:"workspace_id"`
	NotebookID    string `json:"notebook_id"`
	VersionNumber int    `json:"version_number"`
	Title         string `json:"title"`
	Content       string `json:"content"`
	CorrelationID string `json:"correlation_id,omitempty"`
}

// IndexingPublisher abstrai a publicação de eventos de indexação assíncrona.
type IndexingPublisher interface {
	PublishIndexingJob(ctx context.Context, msg IndexingJobMessage) error
}

// CreateRelationParams define os dados para criação de relacionamento cruzado.
type CreateRelationParams struct {
	WorkspaceID      string
	SourceDocumentID string
	TargetDocumentID string
	RelationType     string
	CreatedByUserID  string
}

// LibraryRepository define as operações avançadas da OSKnow Library.
type LibraryRepository interface {
	MoveDocuments(ctx context.Context, workspaceID string, documentIDs []string, targetNotebookID string) ([]Document, error)
	RestoreDocumentVersion(ctx context.Context, workspaceID, documentID string, targetVersion int, authorUserID string) (*Document, error)
	CreateRelation(ctx context.Context, params CreateRelationParams) (*DocumentRelation, error)
	ListRelations(ctx context.Context, workspaceID, documentID string) ([]DocumentRelation, error)
	DeleteRelation(ctx context.Context, workspaceID, documentID, relationID string) error
	GetDocumentOriginalInfo(ctx context.Context, workspaceID, documentID string) (*DocumentOriginalInfo, error)
}
