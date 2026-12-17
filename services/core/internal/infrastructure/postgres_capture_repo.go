package infrastructure

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/osknow/osknow/services/core/internal/domain"
)

// PostgresCaptureRepository implementa domain.CaptureRepository em PostgreSQL.
type PostgresCaptureRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresCaptureRepository instancia o repositório PostgreSQL de capturas e importações.
func NewPostgresCaptureRepository(pool *pgxpool.Pool) *PostgresCaptureRepository {
	return &PostgresCaptureRepository{pool: pool}
}

// UpsertClipperCapture cria documento v1 ou gera vN+1 quando já existe captura ativa com a mesma source_url no caderno.
func (r *PostgresCaptureRepository) UpsertClipperCapture(ctx context.Context, params domain.ClipperCaptureParams) (*domain.ClipperCaptureResult, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("erro ao iniciar transação: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	cats := params.Categories
	if cats == nil {
		cats = []string{}
	}

	var existingID string
	var currentVersion int
	err = tx.QueryRow(ctx, `
		SELECT id::text, current_version
		FROM documents
		WHERE workspace_id = $1 AND notebook_id = $2 AND source_url = $3 AND deleted_at IS NULL
		FOR UPDATE
	`, params.WorkspaceID, params.NotebookID, params.SourceURL).Scan(&existingID, &currentVersion)

	isRecapture := false
	var doc domain.Document

	if err == nil {
		isRecapture = true
		nextVersion := currentVersion + 1
		err = tx.QueryRow(ctx, `
			UPDATE documents
			SET title = $1, origin = $2, categories = $3, current_version = $4, updated_at = now()
			WHERE id = $5 AND workspace_id = $6 AND deleted_at IS NULL
			RETURNING id::text, workspace_id::text, notebook_id::text, title, origin, categories, current_version, author_user_id::text, created_at, updated_at
		`, params.Title, params.Origin, cats, nextVersion, existingID, params.WorkspaceID).Scan(
			&doc.ID, &doc.WorkspaceID, &doc.NotebookID, &doc.Title, &doc.Origin,
			&doc.Categories, &doc.CurrentVersion, &doc.AuthorUserID, &doc.CreatedAt, &doc.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("erro ao atualizar documento recapturado: %w", err)
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO document_versions (workspace_id, document_id, version_number, title, content, content_format, origin, author_user_id)
			VALUES ($1, $2, $3, $4, $5, 'markdown', $6, $7)
		`, params.WorkspaceID, doc.ID, nextVersion, params.Title, params.Content, params.Origin, params.AuthorUserID); err != nil {
			return nil, fmt.Errorf("erro ao inserir versão recapturada: %w", err)
		}
	} else if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `
			INSERT INTO documents (workspace_id, notebook_id, title, origin, categories, current_version, author_user_id, source_url)
			VALUES ($1, $2, $3, $4, $5, 1, $6, $7)
			RETURNING id::text, workspace_id::text, notebook_id::text, title, origin, categories, current_version, author_user_id::text, created_at, updated_at
		`, params.WorkspaceID, params.NotebookID, params.Title, params.Origin, cats, params.AuthorUserID, params.SourceURL).Scan(
			&doc.ID, &doc.WorkspaceID, &doc.NotebookID, &doc.Title, &doc.Origin,
			&doc.Categories, &doc.CurrentVersion, &doc.AuthorUserID, &doc.CreatedAt, &doc.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("erro ao inserir documento capturado: %w", err)
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO document_versions (workspace_id, document_id, version_number, title, content, content_format, origin, author_user_id)
			VALUES ($1, $2, 1, $3, $4, 'markdown', $5, $6)
		`, params.WorkspaceID, doc.ID, params.Title, params.Content, params.Origin, params.AuthorUserID); err != nil {
			return nil, fmt.Errorf("erro ao inserir versão v1 da captura: %w", err)
		}
	} else {
		return nil, fmt.Errorf("erro ao verificar recaptura por source_url: %w", err)
	}

	if err := replaceDocumentTagsTx(ctx, tx, params.WorkspaceID, doc.ID, params.Tags); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("erro ao confirmar captura: %w", err)
	}

	doc.Content = params.Content
	doc.ContentFormat = "markdown"
	doc.Tags = params.Tags
	if doc.Tags == nil {
		doc.Tags = []string{}
	}
	return &domain.ClipperCaptureResult{
		Document:    doc,
		IsRecapture: isRecapture,
	}, nil
}

// CreateImportBatchAndJobs cria o lote e todos os seus jobs pendentes em transação única.
func (r *PostgresCaptureRepository) CreateImportBatchAndJobs(ctx context.Context, batch domain.CreateImportBatchParams, jobs []domain.CreateImportJobParams) (*domain.ImportBatch, []domain.ImportJob, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("erro ao iniciar transação: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var b domain.ImportBatch
	err = tx.QueryRow(ctx, `
		INSERT INTO import_batches (workspace_id, notebook_id, created_by, status, total_items)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id::text, workspace_id::text, notebook_id::text, created_by::text, status, total_items, created_at, updated_at
	`, batch.WorkspaceID, batch.NotebookID, batch.CreatedBy, domain.ImportStatusPending, batch.TotalItems).Scan(
		&b.ID, &b.WorkspaceID, &b.NotebookID, &b.CreatedBy, &b.Status, &b.TotalItems, &b.CreatedAt, &b.UpdatedAt,
	)
	if err != nil {
		return nil, nil, fmt.Errorf("erro ao criar lote de importação: %w", err)
	}

	createdJobs := make([]domain.ImportJob, 0, len(jobs))
	for _, jp := range jobs {
		var j domain.ImportJob
		err = tx.QueryRow(ctx, `
			INSERT INTO import_jobs (batch_id, workspace_id, notebook_id, filename, content_type, extension, size_bytes, sha256, storage_key, status, correlation_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
			RETURNING id::text, batch_id::text, workspace_id::text, notebook_id::text, document_id::text, filename, content_type, extension, size_bytes, sha256, storage_key, status, error_message, attempts, correlation_id, created_at, updated_at
		`, b.ID, jp.WorkspaceID, jp.NotebookID, jp.Filename, jp.ContentType, jp.Extension, jp.SizeBytes, jp.SHA256, jp.StorageKey, domain.ImportStatusPending, jp.CorrelationID).Scan(
			&j.ID, &j.BatchID, &j.WorkspaceID, &j.NotebookID, &j.DocumentID,
			&j.Filename, &j.ContentType, &j.Extension, &j.SizeBytes, &j.SHA256,
			&j.StorageKey, &j.Status, &j.ErrorMessage, &j.Attempts, &j.CorrelationID,
			&j.CreatedAt, &j.UpdatedAt,
		)
		if err != nil {
			return nil, nil, fmt.Errorf("erro ao criar job de importação: %w", err)
		}
		createdJobs = append(createdJobs, j)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, nil, fmt.Errorf("erro ao confirmar lote de importação: %w", err)
	}
	return &b, createdJobs, nil
}

// ListImportBatches lista os lotes de importação mais recentes de um workspace.
func (r *PostgresCaptureRepository) ListImportBatches(ctx context.Context, workspaceID string, limit int) ([]domain.BatchImportResult, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}

	rows, err := r.pool.Query(ctx, `
		SELECT id::text, workspace_id::text, notebook_id::text, created_by::text, status, total_items, created_at, updated_at
		FROM import_batches
		WHERE workspace_id = $1
		ORDER BY created_at DESC
		LIMIT $2
	`, workspaceID, limit)
	if err != nil {
		return nil, fmt.Errorf("erro ao listar lotes de importação: %w", err)
	}
	defer rows.Close()

	batches := make([]domain.ImportBatch, 0)
	for rows.Next() {
		var b domain.ImportBatch
		if err := rows.Scan(&b.ID, &b.WorkspaceID, &b.NotebookID, &b.CreatedBy, &b.Status, &b.TotalItems, &b.CreatedAt, &b.UpdatedAt); err != nil {
			return nil, fmt.Errorf("erro ao ler lote de importação: %w", err)
		}
		batches = append(batches, b)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	results := make([]domain.BatchImportResult, 0, len(batches))
	for _, b := range batches {
		_, jobs, err := r.GetImportBatch(ctx, workspaceID, b.ID)
		if err != nil {
			return nil, err
		}
		results = append(results, domain.BatchImportResult{
			Batch: b,
			Jobs:  jobs,
		})
	}
	return results, nil
}

// GetImportBatch consulta um lote e seus jobs dentro do workspace.
func (r *PostgresCaptureRepository) GetImportBatch(ctx context.Context, workspaceID, batchID string) (*domain.ImportBatch, []domain.ImportJob, error) {
	var b domain.ImportBatch
	err := r.pool.QueryRow(ctx, `
		SELECT id::text, workspace_id::text, notebook_id::text, created_by::text, status, total_items, created_at, updated_at
		FROM import_batches
		WHERE id = $1 AND workspace_id = $2
	`, batchID, workspaceID).Scan(
		&b.ID, &b.WorkspaceID, &b.NotebookID, &b.CreatedBy, &b.Status, &b.TotalItems, &b.CreatedAt, &b.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, domain.ErrNotFound
		}
		return nil, nil, fmt.Errorf("erro ao buscar lote de importação: %w", err)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT id::text, batch_id::text, workspace_id::text, notebook_id::text, document_id::text, filename, content_type, extension, size_bytes, sha256, storage_key, status, error_message, attempts, correlation_id, created_at, updated_at
		FROM import_jobs
		WHERE batch_id = $1 AND workspace_id = $2
		ORDER BY created_at ASC
	`, batchID, workspaceID)
	if err != nil {
		return nil, nil, fmt.Errorf("erro ao listar jobs do lote: %w", err)
	}
	defer rows.Close()

	jobs := make([]domain.ImportJob, 0)
	for rows.Next() {
		var j domain.ImportJob
		if err := rows.Scan(
			&j.ID, &j.BatchID, &j.WorkspaceID, &j.NotebookID, &j.DocumentID,
			&j.Filename, &j.ContentType, &j.Extension, &j.SizeBytes, &j.SHA256,
			&j.StorageKey, &j.Status, &j.ErrorMessage, &j.Attempts, &j.CorrelationID,
			&j.CreatedAt, &j.UpdatedAt,
		); err != nil {
			return nil, nil, err
		}
		jobs = append(jobs, j)
	}
	return &b, jobs, rows.Err()
}

// RetryImportJob reseta um job em estado 'erro' para 'pendente' de forma idempotente com lock transacional.
func (r *PostgresCaptureRepository) RetryImportJob(ctx context.Context, workspaceID, batchID, jobID string) (*domain.RetryJobResult, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("erro ao iniciar transação: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var j domain.ImportJob
	err = tx.QueryRow(ctx, `
		SELECT id::text, batch_id::text, workspace_id::text, notebook_id::text, document_id::text,
		       filename, content_type, extension, size_bytes, sha256, storage_key, status, error_message, attempts, correlation_id, created_at, updated_at
		FROM import_jobs
		WHERE id = $1 AND batch_id = $2 AND workspace_id = $3
		FOR UPDATE
	`, jobID, batchID, workspaceID).Scan(
		&j.ID, &j.BatchID, &j.WorkspaceID, &j.NotebookID, &j.DocumentID,
		&j.Filename, &j.ContentType, &j.Extension, &j.SizeBytes, &j.SHA256,
		&j.StorageKey, &j.Status, &j.ErrorMessage, &j.Attempts, &j.CorrelationID,
		&j.CreatedAt, &j.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("erro ao bloquear job para reprocessamento: %w", err)
	}

	if j.Status != domain.ImportStatusError {
		return &domain.RetryJobResult{
			Job:      j,
			Requeued: false,
		}, nil
	}

	err = tx.QueryRow(ctx, `
		UPDATE import_jobs
		SET status = $1, error_message = '', updated_at = now()
		WHERE id = $2 AND batch_id = $3 AND workspace_id = $4
		RETURNING status, error_message, updated_at
	`, domain.ImportStatusPending, jobID, batchID, workspaceID).Scan(&j.Status, &j.ErrorMessage, &j.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("erro ao resetar status do job: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE import_batches
		SET status = $1, updated_at = now()
		WHERE id = $2 AND workspace_id = $3
	`, domain.ImportStatusPending, batchID, workspaceID); err != nil {
		return nil, fmt.Errorf("erro ao atualizar status do lote: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("erro ao confirmar reprocessamento: %w", err)
	}

	return &domain.RetryJobResult{
		Job:      j,
		Requeued: true,
	}, nil
}
