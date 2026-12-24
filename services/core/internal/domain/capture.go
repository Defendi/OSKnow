package domain

import (
	"context"
	"strings"
	"time"
)

const (
	ImportStatusPending          = "pendente"
	ImportStatusProcessing       = "processando"
	ImportStatusCompleted        = "concluído"
	ImportStatusCompletedPartial = "concluído_com_erros"
	ImportStatusError            = "erro"
	ImportStatusCancelled        = "cancelado"
)

var supportedImportExtensions = map[string]struct{}{
	".enex": {},
	".pdf":  {},
	".docx": {},
	".doc":  {},
	".md":   {},
	".txt":  {},
	".html": {},
}

// IsSupportedImportExtension verifica se a extensão do arquivo é suportada para importação.
func IsSupportedImportExtension(ext string) bool {
	_, ok := supportedImportExtensions[strings.ToLower(strings.TrimSpace(ext))]
	return ok
}

// ImportBatch representa um lote de importação de arquivos para um caderno.
type ImportBatch struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspace_id"`
	NotebookID  string    `json:"notebook_id"`
	CreatedBy   string    `json:"created_by"`
	Status      string    `json:"status"`
	TotalItems  int       `json:"total_items"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// ImportJob representa um item individual de importação dentro de um lote.
type ImportJob struct {
	ID            string    `json:"id"`
	BatchID       string    `json:"batch_id"`
	WorkspaceID   string    `json:"workspace_id"`
	NotebookID    string    `json:"notebook_id"`
	DocumentID    *string   `json:"document_id,omitempty"`
	Filename      string    `json:"filename"`
	ContentType   string    `json:"content_type"`
	Extension     string    `json:"extension"`
	SizeBytes     int64     `json:"size_bytes"`
	SHA256        string    `json:"sha256"`
	StorageKey    string    `json:"storage_key"`
	Status        string    `json:"status"`
	ErrorMessage  string    `json:"error_message,omitempty"`
	Attempts      int       `json:"attempts"`
	CorrelationID string    `json:"correlation_id,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// IngestionJobMessage define o contrato JSON publicado na fila RabbitMQ para os workers Python.
type IngestionJobMessage struct {
	JobID         string `json:"job_id"`
	BatchID       string `json:"batch_id"`
	WorkspaceID   string `json:"workspace_id"`
	NotebookID    string `json:"notebook_id"`
	UserID        string `json:"user_id"`
	Filename      string `json:"filename"`
	ContentType   string `json:"content_type"`
	Extension     string `json:"extension"`
	SizeBytes     int64  `json:"size_bytes"`
	SHA256        string `json:"sha256"`
	StorageKey    string `json:"storage_key"`
	CorrelationID string `json:"correlation_id"`
}

// ClipperCaptureResult retorna o documento criado ou versionado por uma captura do Clipper.
type ClipperCaptureResult struct {
	Document    Document `json:"document"`
	IsRecapture bool     `json:"is_recapture"`
	StorageKey  string   `json:"storage_key"`
}

// BatchImportResult retorna o lote e os jobs criados em um upload de importação.
type BatchImportResult struct {
	Batch ImportBatch `json:"batch"`
	Jobs  []ImportJob `json:"jobs"`
}

// RetryJobResult retorna o estado do job e se ele foi efetivamente reenfileirado.
type RetryJobResult struct {
	Job      ImportJob `json:"job"`
	Requeued bool      `json:"requeued"`
}

// ImportCleanupRequest define o payload interno para remoção de artefatos de importação.
type ImportCleanupRequest struct {
	WorkspaceID    string `json:"workspace_id"`
	JobID          string `json:"job_id"`
	StorageKey     string `json:"storage_key"`
	DocumentID     string `json:"document_id,omitempty"`
	DeleteDocument bool   `json:"delete_document"`
}

// ImportCleanupResult informa os artefatos removidos durante a limpeza interna.
type ImportCleanupResult struct {
	StorageDeleted  bool `json:"storage_deleted"`
	DocumentDeleted bool `json:"document_deleted"`
}

// ClipperCaptureParams define os parâmetros de persistência transacional de uma captura web.
type ClipperCaptureParams struct {
	WorkspaceID  string
	NotebookID   string
	AuthorUserID string
	Title        string
	Content      string
	SourceURL    string
	Origin       string
	Categories   []string
	Tags         []string
}

// CreateImportBatchParams define os parâmetros para criação de um lote.
type CreateImportBatchParams struct {
	WorkspaceID string
	NotebookID  string
	CreatedBy   string
	TotalItems  int
}

// CreateImportJobParams define os parâmetros para criação de um job de importação.
type CreateImportJobParams struct {
	WorkspaceID   string
	NotebookID    string
	Filename      string
	ContentType   string
	Extension     string
	SizeBytes     int64
	SHA256        string
	StorageKey    string
	CorrelationID string
}

// CaptureRepository define a persistência de capturas web e lotes/jobs de importação.
type CaptureRepository interface {
	UpsertClipperCapture(ctx context.Context, params ClipperCaptureParams) (*ClipperCaptureResult, error)
	CreateImportBatchAndJobs(ctx context.Context, batch CreateImportBatchParams, jobs []CreateImportJobParams) (*ImportBatch, []ImportJob, error)
	ListImportBatches(ctx context.Context, workspaceID string, limit int) ([]BatchImportResult, error)
	GetImportBatch(ctx context.Context, workspaceID, batchID string) (*ImportBatch, []ImportJob, error)
	RetryImportJob(ctx context.Context, workspaceID, batchID, jobID string) (*RetryJobResult, error)
}

// JobPublisher abstrai a publicação de jobs de ingestão na mensageria assíncrona.
type JobPublisher interface {
	PublishIngestionJob(ctx context.Context, msg IngestionJobMessage) error
}
