package infrastructure

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/osknow/osknow/services/core/internal/domain"
)

// PostgresTemplateRepository implementa domain.TemplateRepository e domain.AttachmentRepository em PostgreSQL.
type PostgresTemplateRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresTemplateRepository instancia o repositório de templates e anexos.
func NewPostgresTemplateRepository(pool *pgxpool.Pool) *PostgresTemplateRepository {
	return &PostgresTemplateRepository{pool: pool}
}

// ListTemplates lista os templates personalizados de um workspace ordenados do mais recente para o mais antigo.
func (r *PostgresTemplateRepository) ListTemplates(ctx context.Context, workspaceID string) ([]domain.NoteTemplate, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id::text, workspace_id::text, name, category, description, content, created_by::text, created_at
		FROM note_templates
		WHERE workspace_id = $1
		ORDER BY created_at DESC
	`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("erro ao listar templates do workspace: %w", err)
	}
	defer rows.Close()

	items := make([]domain.NoteTemplate, 0)
	for rows.Next() {
		var tpl domain.NoteTemplate
		if err := rows.Scan(
			&tpl.ID,
			&tpl.WorkspaceID,
			&tpl.Name,
			&tpl.Category,
			&tpl.Description,
			&tpl.Content,
			&tpl.CreatedBy,
			&tpl.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("erro ao ler template: %w", err)
		}
		tpl.IsBuiltin = false
		items = append(items, tpl)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("erro ao iterar templates: %w", err)
	}
	return items, nil
}

// CreateTemplate persiste um novo template personalizado no workspace.
func (r *PostgresTemplateRepository) CreateTemplate(ctx context.Context, params domain.CreateTemplateParams) (*domain.NoteTemplate, error) {
	var tpl domain.NoteTemplate
	err := r.pool.QueryRow(ctx, `
		INSERT INTO note_templates (workspace_id, name, category, description, content, created_by)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id::text, workspace_id::text, name, category, description, content, created_by::text, created_at
	`, params.WorkspaceID, params.Name, params.Category, params.Description, params.Content, params.CreatedBy).Scan(
		&tpl.ID,
		&tpl.WorkspaceID,
		&tpl.Name,
		&tpl.Category,
		&tpl.Description,
		&tpl.Content,
		&tpl.CreatedBy,
		&tpl.CreatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, fmt.Errorf("%w: já existe um template com este nome neste workspace", domain.ErrConflict)
		}
		return nil, fmt.Errorf("erro ao criar template: %w", err)
	}
	tpl.IsBuiltin = false
	return &tpl, nil
}

// DeleteTemplate remove um template personalizado do workspace.
func (r *PostgresTemplateRepository) DeleteTemplate(ctx context.Context, workspaceID, templateID string) error {
	tag, err := r.pool.Exec(ctx, `
		DELETE FROM note_templates
		WHERE id = $1 AND workspace_id = $2
	`, templateID, workspaceID)
	if err != nil {
		return fmt.Errorf("erro ao remover template: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// ListAttachments lista os anexos de um documento dentro do workspace.
func (r *PostgresTemplateRepository) ListAttachments(ctx context.Context, workspaceID, documentID string) ([]domain.DocumentAttachment, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id::text, workspace_id::text, document_id::text, filename, content_type, size_bytes, sha256, storage_key, created_by::text, created_at
		FROM document_attachments
		WHERE workspace_id = $1 AND document_id = $2
		ORDER BY created_at DESC
	`, workspaceID, documentID)
	if err != nil {
		return nil, fmt.Errorf("erro ao listar anexos do documento: %w", err)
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
			return nil, fmt.Errorf("erro ao ler anexo: %w", err)
		}
		items = append(items, att)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("erro ao iterar anexos: %w", err)
	}
	return items, nil
}

// CreateAttachment registra um anexo binário de documento no PostgreSQL.
func (r *PostgresTemplateRepository) CreateAttachment(ctx context.Context, params domain.CreateAttachmentParams) (*domain.DocumentAttachment, error) {
	var att domain.DocumentAttachment
	err := r.pool.QueryRow(ctx, `
		INSERT INTO document_attachments (id, workspace_id, document_id, filename, content_type, size_bytes, sha256, storage_key, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id::text, workspace_id::text, document_id::text, filename, content_type, size_bytes, sha256, storage_key, created_by::text, created_at
	`, params.ID, params.WorkspaceID, params.DocumentID, params.Filename, params.ContentType, params.SizeBytes, params.SHA256, params.StorageKey, params.CreatedBy).Scan(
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
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("erro ao registrar anexo: %w", err)
	}
	return &att, nil
}

// GetAttachment recupera os metadados de um anexo específico isolado por workspace e documento.
func (r *PostgresTemplateRepository) GetAttachment(ctx context.Context, workspaceID, documentID, attachmentID string) (*domain.DocumentAttachment, error) {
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
		return nil, fmt.Errorf("erro ao buscar anexo: %w", err)
	}
	return &att, nil
}

// DeleteAttachment remove o registro de um anexo do documento no workspace.
func (r *PostgresTemplateRepository) DeleteAttachment(ctx context.Context, workspaceID, documentID, attachmentID string) error {
	tag, err := r.pool.Exec(ctx, `
		DELETE FROM document_attachments
		WHERE id = $1 AND workspace_id = $2 AND document_id = $3
	`, attachmentID, workspaceID, documentID)
	if err != nil {
		return fmt.Errorf("erro ao remover anexo: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}
