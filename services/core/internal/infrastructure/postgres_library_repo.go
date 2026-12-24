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

// PostgresLibraryRepository implementa domain.LibraryRepository em PostgreSQL.
type PostgresLibraryRepository struct {
	pool    *pgxpool.Pool
	docRepo *PostgresDocumentRepository
}

// NewPostgresLibraryRepository instancia o repositório avançado da OSKnow Library.
func NewPostgresLibraryRepository(pool *pgxpool.Pool, docRepo *PostgresDocumentRepository) *PostgresLibraryRepository {
	return &PostgresLibraryRepository{
		pool:    pool,
		docRepo: docRepo,
	}
}

// MoveDocuments move documentos para outro caderno do mesmo workspace preservando todo o histórico.
func (r *PostgresLibraryRepository) MoveDocuments(ctx context.Context, workspaceID string, documentIDs []string, targetNotebookID string) ([]domain.Document, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("erro ao iniciar transação: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	moved := make([]domain.Document, 0, len(documentIDs))
	for _, docID := range documentIDs {
		var d domain.Document
		err := tx.QueryRow(ctx, `
			UPDATE documents
			SET notebook_id = $1, updated_at = now()
			WHERE id = $2 AND workspace_id = $3 AND deleted_at IS NULL
			RETURNING id::text, workspace_id::text, notebook_id::text, title, origin, categories, current_version, author_user_id::text,
			          EXISTS (SELECT 1 FROM import_jobs ij WHERE ij.workspace_id = documents.workspace_id AND ij.document_id = documents.id),
			          created_at, updated_at
		`, targetNotebookID, docID, workspaceID).Scan(
			&d.ID, &d.WorkspaceID, &d.NotebookID, &d.Title, &d.Origin,
			&d.Categories, &d.CurrentVersion, &d.AuthorUserID, &d.HasOriginal, &d.CreatedAt, &d.UpdatedAt,
		)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, domain.ErrNotFound
			}
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23503" {
				return nil, fmt.Errorf("%w: caderno de destino não pertence ao workspace", domain.ErrForbidden)
			}
			return nil, fmt.Errorf("erro ao mover documento: %w", err)
		}

		err = tx.QueryRow(ctx, `
			SELECT content, content_format
			FROM document_versions
			WHERE workspace_id = $1 AND document_id = $2 AND version_number = $3
		`, workspaceID, d.ID, d.CurrentVersion).Scan(&d.Content, &d.ContentFormat)
		if err != nil {
			return nil, fmt.Errorf("erro ao ler versão atual do documento movido: %w", err)
		}

		tags, err := r.docRepo.loadDocumentTags(ctx, tx, workspaceID, d.ID)
		if err != nil {
			return nil, err
		}
		d.Tags = tags
		if d.Categories == nil {
			d.Categories = []string{}
		}
		moved = append(moved, d)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("erro ao confirmar movimentação de documentos: %w", err)
	}
	return moved, nil
}

// RestoreDocumentVersion restaura uma versão anterior criando vN+1 sem apagar versões intermediárias.
func (r *PostgresLibraryRepository) RestoreDocumentVersion(ctx context.Context, workspaceID, documentID string, targetVersion int, authorUserID string) (*domain.Document, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("erro ao iniciar transação: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var currentVersion int
	err = tx.QueryRow(ctx, `
		SELECT current_version
		FROM documents
		WHERE id = $1 AND workspace_id = $2 AND deleted_at IS NULL
		FOR UPDATE
	`, documentID, workspaceID).Scan(&currentVersion)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("erro ao bloquear documento para restauração: %w", err)
	}

	var targetTitle, targetContent, targetFormat string
	err = tx.QueryRow(ctx, `
		SELECT title, content, content_format
		FROM document_versions
		WHERE workspace_id = $1 AND document_id = $2 AND version_number = $3
	`, workspaceID, documentID, targetVersion).Scan(&targetTitle, &targetContent, &targetFormat)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("erro ao ler versão alvo para restauração: %w", err)
	}

	nextVersion := currentVersion + 1
	var d domain.Document
	err = tx.QueryRow(ctx, `
		UPDATE documents
		SET title = $1, current_version = $2, updated_at = now()
		WHERE id = $3 AND workspace_id = $4 AND deleted_at IS NULL
		RETURNING id::text, workspace_id::text, notebook_id::text, title, origin, categories, current_version, author_user_id::text,
		          EXISTS (SELECT 1 FROM import_jobs ij WHERE ij.workspace_id = documents.workspace_id AND ij.document_id = documents.id),
		          created_at, updated_at
	`, targetTitle, nextVersion, documentID, workspaceID).Scan(
		&d.ID, &d.WorkspaceID, &d.NotebookID, &d.Title, &d.Origin,
		&d.Categories, &d.CurrentVersion, &d.AuthorUserID, &d.HasOriginal, &d.CreatedAt, &d.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("erro ao atualizar documento restaurado: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO document_versions (workspace_id, document_id, version_number, title, content, content_format, origin, author_user_id)
		VALUES ($1, $2, $3, $4, $5, $6, 'restore', $7)
	`, workspaceID, documentID, nextVersion, targetTitle, targetContent, targetFormat, authorUserID); err != nil {
		return nil, fmt.Errorf("erro ao inserir versão restaurada: %w", err)
	}

	tags, err := r.docRepo.loadDocumentTags(ctx, tx, workspaceID, d.ID)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("erro ao confirmar restauração: %w", err)
	}

	d.Content = targetContent
	d.ContentFormat = targetFormat
	d.Tags = tags
	if d.Categories == nil {
		d.Categories = []string{}
	}
	return &d, nil
}

// CreateRelation cria um relacionamento cruzado entre dois documentos do mesmo workspace.
func (r *PostgresLibraryRepository) CreateRelation(ctx context.Context, params domain.CreateRelationParams) (*domain.DocumentRelation, error) {
	var rel domain.DocumentRelation
	err := r.pool.QueryRow(ctx, `
		INSERT INTO document_relations (workspace_id, source_document_id, target_document_id, relation_type, created_by_user_id)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id::text, workspace_id::text, source_document_id::text, target_document_id::text, relation_type, created_by_user_id::text, created_at
	`, params.WorkspaceID, params.SourceDocumentID, params.TargetDocumentID, params.RelationType, params.CreatedByUserID).Scan(
		&rel.ID, &rel.WorkspaceID, &rel.SourceDocumentID, &rel.TargetDocumentID,
		&rel.RelationType, &rel.CreatedByUserID, &rel.CreatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			switch pgErr.Code {
			case "23505":
				return nil, fmt.Errorf("%w: relacionamento já existe entre estes documentos", domain.ErrConflict)
			case "23503":
				return nil, fmt.Errorf("%w: documento destino inválido ou de outro workspace", domain.ErrForbidden)
			case "23514":
				return nil, fmt.Errorf("%w: relacionamento inválido", domain.ErrValidation)
			}
		}
		return nil, fmt.Errorf("erro ao criar relacionamento: %w", err)
	}

	err = r.pool.QueryRow(ctx, `
		SELECT id::text, title, notebook_id::text
		FROM documents
		WHERE id = $1 AND workspace_id = $2
	`, params.TargetDocumentID, params.WorkspaceID).Scan(&rel.RelatedDocumentID, &rel.RelatedTitle, &rel.RelatedNotebookID)
	if err != nil {
		return nil, fmt.Errorf("erro ao carregar metadados do documento relacionado: %w", err)
	}
	return &rel, nil
}

// ListRelations lista todos os relacionamentos ativos de um documento dentro do workspace.
func (r *PostgresLibraryRepository) ListRelations(ctx context.Context, workspaceID, documentID string) ([]domain.DocumentRelation, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT dr.id::text, dr.workspace_id::text, dr.source_document_id::text, dr.target_document_id::text,
		       dr.relation_type,
		       CASE WHEN dr.source_document_id = $2 THEN td.id::text ELSE sd.id::text END AS related_doc_id,
		       CASE WHEN dr.source_document_id = $2 THEN td.title ELSE sd.title END AS related_title,
		       CASE WHEN dr.source_document_id = $2 THEN td.notebook_id::text ELSE sd.notebook_id::text END AS related_notebook_id,
		       dr.created_by_user_id::text, dr.created_at
		FROM document_relations dr
		INNER JOIN documents sd ON sd.id = dr.source_document_id AND sd.workspace_id = dr.workspace_id AND sd.deleted_at IS NULL
		INNER JOIN documents td ON td.id = dr.target_document_id AND td.workspace_id = dr.workspace_id AND td.deleted_at IS NULL
		WHERE dr.workspace_id = $1 AND (dr.source_document_id = $2 OR dr.target_document_id = $2)
		ORDER BY dr.created_at DESC
	`, workspaceID, documentID)
	if err != nil {
		return nil, fmt.Errorf("erro ao listar relacionamentos: %w", err)
	}
	defer rows.Close()

	out := make([]domain.DocumentRelation, 0)
	for rows.Next() {
		var rel domain.DocumentRelation
		if err := rows.Scan(
			&rel.ID, &rel.WorkspaceID, &rel.SourceDocumentID, &rel.TargetDocumentID,
			&rel.RelationType, &rel.RelatedDocumentID, &rel.RelatedTitle, &rel.RelatedNotebookID,
			&rel.CreatedByUserID, &rel.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("erro ao ler relacionamento: %w", err)
		}
		out = append(out, rel)
	}
	return out, rows.Err()
}

// DeleteRelation remove um relacionamento cruzado dentro do workspace.
func (r *PostgresLibraryRepository) DeleteRelation(ctx context.Context, workspaceID, documentID, relationID string) error {
	tag, err := r.pool.Exec(ctx, `
		DELETE FROM document_relations
		WHERE id = $1 AND workspace_id = $2 AND (source_document_id = $3 OR target_document_id = $3)
	`, relationID, workspaceID, documentID)
	if err != nil {
		return fmt.Errorf("erro ao remover relacionamento: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// GetDocumentOriginalInfo retorna os metadados de storage do arquivo original vinculado ao documento.
func (r *PostgresLibraryRepository) GetDocumentOriginalInfo(ctx context.Context, workspaceID, documentID string) (*domain.DocumentOriginalInfo, error) {
	var info domain.DocumentOriginalInfo
	err := r.pool.QueryRow(ctx, `
		SELECT document_id::text, workspace_id::text, filename, content_type, size_bytes, storage_key
		FROM import_jobs
		WHERE workspace_id = $1 AND document_id = $2
		ORDER BY created_at DESC
		LIMIT 1
	`, workspaceID, documentID).Scan(
		&info.DocumentID, &info.WorkspaceID, &info.Filename, &info.ContentType, &info.SizeBytes, &info.StorageKey,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("erro ao consultar arquivo original do documento: %w", err)
	}
	return &info, nil
}
