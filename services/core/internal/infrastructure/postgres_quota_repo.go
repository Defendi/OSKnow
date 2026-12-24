package infrastructure

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/osknow/osknow/services/core/internal/domain"
)

// PostgresQuotaRepository implementa domain.QuotaRepository em PostgreSQL.
type PostgresQuotaRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresQuotaRepository instancia o repositório de quotas por workspace.
func NewPostgresQuotaRepository(pool *pgxpool.Pool) *PostgresQuotaRepository {
	return &PostgresQuotaRepository{pool: pool}
}

// GetQuotaUsage consulta os limites, status do workspace e o consumo ativo (documentos não deletados e arquivos ativos).
func (r *PostgresQuotaRepository) GetQuotaUsage(ctx context.Context, workspaceID string, defaultStorageLimitBytes, defaultDocumentsLimit int64) (*domain.WorkspaceQuota, error) {
	storageLimit := defaultStorageLimitBytes
	docsLimit := defaultDocumentsLimit
	wsStatus := "active"

	err := r.pool.QueryRow(ctx, `
		SELECT
			COALESCE(wq.storage_limit_bytes, $2),
			COALESCE(wq.documents_limit, w.max_documents, $3),
			COALESCE(w.status, 'active')
		FROM workspaces w
		LEFT JOIN workspace_quotas wq ON wq.workspace_id = w.id
		WHERE w.id = $1
	`, workspaceID, defaultStorageLimitBytes, defaultDocumentsLimit).Scan(&storageLimit, &docsLimit, &wsStatus)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("erro ao consultar limites de quota: %w", err)
	}

	var docsCount, storageUsed int64
	err = r.pool.QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*) FROM documents WHERE workspace_id = $1 AND deleted_at IS NULL) AS docs_count,
			(
				COALESCE((
					SELECT SUM(octet_length(dv.content))
					FROM document_versions dv
					INNER JOIN documents d ON d.id = dv.document_id AND d.workspace_id = dv.workspace_id
					WHERE dv.workspace_id = $1 AND d.deleted_at IS NULL
				), 0)
				+
				COALESCE((
					SELECT SUM(ij.size_bytes)
					FROM import_jobs ij
					LEFT JOIN documents d ON d.id = ij.document_id AND d.workspace_id = ij.workspace_id
					WHERE ij.workspace_id = $1
					  AND (ij.document_id IS NULL OR d.deleted_at IS NULL)
					  AND ij.status <> 'erro'
				), 0)
			) AS storage_used_bytes
	`, workspaceID).Scan(&docsCount, &storageUsed)
	if err != nil {
		return nil, fmt.Errorf("erro ao calcular consumo de quota: %w", err)
	}

	return &domain.WorkspaceQuota{
		WorkspaceID:       workspaceID,
		WorkspaceStatus:   wsStatus,
		StorageUsedBytes:  storageUsed,
		StorageLimitBytes: storageLimit,
		DocumentsCount:    docsCount,
		DocumentsLimit:    docsLimit,
	}, nil
}

// UpdateQuotaLimits sincroniza atomicamente workspaces.max_documents e workspace_quotas.documents_limit na mesma transação.
func (r *PostgresQuotaRepository) UpdateQuotaLimits(ctx context.Context, workspaceID string, storageLimitBytes, documentsLimit int64) (*domain.WorkspaceQuota, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("erro ao iniciar transação de quota: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		UPDATE workspaces
		SET max_documents = $1, updated_at = now()
		WHERE id = $2
	`, documentsLimit, workspaceID); err != nil {
		return nil, fmt.Errorf("erro ao atualizar max_documents do workspace: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO workspace_quotas (workspace_id, storage_limit_bytes, documents_limit)
		VALUES ($1, $2, $3)
		ON CONFLICT (workspace_id)
		DO UPDATE SET storage_limit_bytes = EXCLUDED.storage_limit_bytes,
		              documents_limit = EXCLUDED.documents_limit,
		              updated_at = now()
	`, workspaceID, storageLimitBytes, documentsLimit); err != nil {
		return nil, fmt.Errorf("erro ao atualizar limites de quota: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("erro ao confirmar atualização de quota: %w", err)
	}
	return r.GetQuotaUsage(ctx, workspaceID, storageLimitBytes, documentsLimit)
}
