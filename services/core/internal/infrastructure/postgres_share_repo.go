package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/osknow/osknow/services/core/internal/domain"
)

// PostgresShareRepository implementa domain.ShareLinkRepository em PostgreSQL.
type PostgresShareRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresShareRepository instancia o repositório de links públicos somente-leitura.
func NewPostgresShareRepository(pool *pgxpool.Pool) *PostgresShareRepository {
	return &PostgresShareRepository{pool: pool}
}

// ListShareLinks lista todos os links de compartilhamento de um documento (sem expor token_hash).
func (r *PostgresShareRepository) ListShareLinks(ctx context.Context, workspaceID, documentID string) ([]domain.ShareLink, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id::text, document_id::text, label, expires_at, revoked_at, created_at, last_accessed_at
		FROM document_share_links
		WHERE workspace_id = $1 AND document_id = $2
		ORDER BY created_at DESC
	`, workspaceID, documentID)
	if err != nil {
		return nil, fmt.Errorf("erro ao listar links de compartilhamento: %w", err)
	}
	defer rows.Close()

	now := time.Now().UTC()
	items := make([]domain.ShareLink, 0)
	for rows.Next() {
		var link domain.ShareLink
		if err := rows.Scan(
			&link.ID,
			&link.DocumentID,
			&link.Label,
			&link.ExpiresAt,
			&link.RevokedAt,
			&link.CreatedAt,
			&link.LastAccessedAt,
		); err != nil {
			return nil, fmt.Errorf("erro ao ler link de compartilhamento: %w", err)
		}
		link.IsActive = link.RevokedAt == nil && (link.ExpiresAt == nil || link.ExpiresAt.After(now))
		items = append(items, link)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("erro ao iterar links de compartilhamento: %w", err)
	}
	return items, nil
}

// CreateShareLink persiste um novo link de compartilhamento armazenando exclusivamente o hash SHA-256.
func (r *PostgresShareRepository) CreateShareLink(ctx context.Context, params domain.CreateShareLinkParams) (*domain.ShareLink, error) {
	var link domain.ShareLink
	err := r.pool.QueryRow(ctx, `
		INSERT INTO document_share_links (workspace_id, document_id, label, token_hash, created_by, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id::text, document_id::text, label, expires_at, revoked_at, created_at, last_accessed_at
	`, params.WorkspaceID, params.DocumentID, params.Label, params.TokenHash, params.CreatedBy, params.ExpiresAt).Scan(
		&link.ID,
		&link.DocumentID,
		&link.Label,
		&link.ExpiresAt,
		&link.RevokedAt,
		&link.CreatedAt,
		&link.LastAccessedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("erro ao criar link de compartilhamento: %w", err)
	}
	now := time.Now().UTC()
	link.IsActive = link.RevokedAt == nil && (link.ExpiresAt == nil || link.ExpiresAt.After(now))
	return &link, nil
}

// RevokeShareLink define revoked_at = now() imediatamente para o link especificado.
func (r *PostgresShareRepository) RevokeShareLink(ctx context.Context, workspaceID, documentID, linkID string) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE document_share_links
		SET revoked_at = COALESCE(revoked_at, now())
		WHERE id = $1 AND workspace_id = $2 AND document_id = $3
	`, linkID, workspaceID, documentID)
	if err != nil {
		return fmt.Errorf("erro ao revogar link de compartilhamento: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// ResolvePublicShareLink busca um share link pelo hash SHA-256 do token juntamente com o estado do documento e workspace.
func (r *PostgresShareRepository) ResolvePublicShareLink(ctx context.Context, tokenHash string) (*domain.ShareLinkRecord, error) {
	var rec domain.ShareLinkRecord
	err := r.pool.QueryRow(ctx, `
		SELECT sl.id::text, sl.workspace_id::text, sl.document_id::text,
		       sl.expires_at, sl.revoked_at,
		       w.status,
		       d.title, dv.content, d.updated_at, d.deleted_at
		FROM document_share_links sl
		INNER JOIN workspaces w ON w.id = sl.workspace_id
		INNER JOIN documents d ON d.id = sl.document_id AND d.workspace_id = sl.workspace_id
		INNER JOIN document_versions dv
		    ON dv.document_id = d.id AND dv.workspace_id = d.workspace_id AND dv.version_number = d.current_version
		WHERE sl.token_hash = $1
	`, tokenHash).Scan(
		&rec.ID,
		&rec.WorkspaceID,
		&rec.DocumentID,
		&rec.ExpiresAt,
		&rec.RevokedAt,
		&rec.WorkspaceStatus,
		&rec.DocumentTitle,
		&rec.DocumentContent,
		&rec.DocumentUpdatedAt,
		&rec.DocumentDeletedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("erro ao resolver link público: %w", err)
	}
	return &rec, nil
}

// TouchShareLinkAccess registra o timestamp do último acesso público bem-sucedido.
func (r *PostgresShareRepository) TouchShareLinkAccess(ctx context.Context, linkID string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE document_share_links
		SET last_accessed_at = now()
		WHERE id = $1
	`, linkID)
	return err
}

// ListPublicDocumentAttachments lista apenas os anexos vinculados ao documento compartilhado.
func (r *PostgresShareRepository) ListPublicDocumentAttachments(ctx context.Context, workspaceID, documentID string) ([]domain.DocumentAttachment, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id::text, workspace_id::text, document_id::text, filename, content_type, size_bytes, sha256, storage_key, created_by::text, created_at
		FROM document_attachments
		WHERE workspace_id = $1 AND document_id = $2
		ORDER BY created_at DESC
	`, workspaceID, documentID)
	if err != nil {
		return nil, fmt.Errorf("erro ao listar anexos públicos: %w", err)
	}
	defer rows.Close()

	items := make([]domain.DocumentAttachment, 0)
	for rows.Next() {
		var att domain.DocumentAttachment
		if err := rows.Scan(
			&att.ID,
			&att.WorkspaceID,
			&att.DocumentID,
			&att.Filename,
			&att.ContentType,
			&att.SizeBytes,
			&att.SHA256,
			&att.StorageKey,
			&att.CreatedBy,
			&att.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("erro ao ler anexo público: %w", err)
		}
		items = append(items, att)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

// GetPublicDocumentAttachment recupera um anexo específico garantindo que pertence exatamente ao documento do share link.
func (r *PostgresShareRepository) GetPublicDocumentAttachment(ctx context.Context, workspaceID, documentID, attachmentID string) (*domain.DocumentAttachment, error) {
	var att domain.DocumentAttachment
	err := r.pool.QueryRow(ctx, `
		SELECT id::text, workspace_id::text, document_id::text, filename, content_type, size_bytes, sha256, storage_key, created_by::text, created_at
		FROM document_attachments
		WHERE id = $1 AND workspace_id = $2 AND document_id = $3
	`, attachmentID, workspaceID, documentID).Scan(
		&att.ID,
		&att.WorkspaceID,
		&att.DocumentID,
		&att.Filename,
		&att.ContentType,
		&att.SizeBytes,
		&att.SHA256,
		&att.StorageKey,
		&att.CreatedBy,
		&att.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("erro ao buscar anexo público: %w", err)
	}
	return &att, nil
}
