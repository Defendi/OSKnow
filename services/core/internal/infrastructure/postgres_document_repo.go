package infrastructure

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/osknow/osknow/services/core/internal/domain"
)

// PostgresDocumentRepository implementa domain.DocumentRepository em PostgreSQL.
type PostgresDocumentRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresDocumentRepository instancia o repositório PostgreSQL de documentos.
func NewPostgresDocumentRepository(pool *pgxpool.Pool) *PostgresDocumentRepository {
	return &PostgresDocumentRepository{pool: pool}
}

func (r *PostgresDocumentRepository) ListDocumentsByNotebook(ctx context.Context, workspaceID, notebookID string) ([]domain.Document, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT d.id::text, d.workspace_id::text, d.notebook_id::text, d.title, d.origin,
		       COALESCE(d.source_url, ''), d.categories, d.current_version, dv.content, dv.content_format,
		       d.author_user_id::text,
		       EXISTS (SELECT 1 FROM import_jobs ij WHERE ij.workspace_id = d.workspace_id AND ij.document_id = d.id) AS has_original,
		       d.created_at, d.updated_at
		FROM documents d
		INNER JOIN document_versions dv
		    ON dv.document_id = d.id AND dv.workspace_id = d.workspace_id AND dv.version_number = d.current_version
		WHERE d.workspace_id = $1 AND d.notebook_id = $2 AND d.deleted_at IS NULL
		ORDER BY d.updated_at DESC
	`, workspaceID, notebookID)
	if err != nil {
		return nil, fmt.Errorf("erro ao listar documentos: %w", err)
	}
	defer rows.Close()

	docs := make([]domain.Document, 0)
	for rows.Next() {
		var d domain.Document
		if err := rows.Scan(
			&d.ID, &d.WorkspaceID, &d.NotebookID, &d.Title, &d.Origin,
			&d.SourceURL, &d.Categories, &d.CurrentVersion, &d.Content, &d.ContentFormat,
			&d.AuthorUserID, &d.HasOriginal, &d.CreatedAt, &d.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("erro ao ler documento: %w", err)
		}
		if d.Categories == nil {
			d.Categories = []string{}
		}
		d.Tags = []string{}
		docs = append(docs, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range docs {
		tags, err := r.loadDocumentTags(ctx, r.pool, workspaceID, docs[i].ID)
		if err != nil {
			return nil, err
		}
		docs[i].Tags = tags
	}
	return docs, nil
}

func (r *PostgresDocumentRepository) GetDocument(ctx context.Context, workspaceID, documentID string) (*domain.Document, error) {
	var d domain.Document
	err := r.pool.QueryRow(ctx, `
		SELECT d.id::text, d.workspace_id::text, d.notebook_id::text, d.title, d.origin,
		       COALESCE(d.source_url, ''), d.categories, d.current_version, dv.content, dv.content_format,
		       d.author_user_id::text,
		       EXISTS (SELECT 1 FROM import_jobs ij WHERE ij.workspace_id = d.workspace_id AND ij.document_id = d.id) AS has_original,
		       d.created_at, d.updated_at
		FROM documents d
		INNER JOIN document_versions dv
		    ON dv.document_id = d.id AND dv.workspace_id = d.workspace_id AND dv.version_number = d.current_version
		WHERE d.id = $1 AND d.workspace_id = $2 AND d.deleted_at IS NULL
	`, documentID, workspaceID).Scan(
		&d.ID, &d.WorkspaceID, &d.NotebookID, &d.Title, &d.Origin,
		&d.SourceURL, &d.Categories, &d.CurrentVersion, &d.Content, &d.ContentFormat,
		&d.AuthorUserID, &d.HasOriginal, &d.CreatedAt, &d.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("erro ao buscar documento: %w", err)
	}
	if d.Categories == nil {
		d.Categories = []string{}
	}
	tags, err := r.loadDocumentTags(ctx, r.pool, workspaceID, d.ID)
	if err != nil {
		return nil, err
	}
	d.Tags = tags
	return &d, nil
}

func (r *PostgresDocumentRepository) CreateDocument(ctx context.Context, params domain.CreateDocumentParams) (*domain.Document, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("erro ao iniciar transação: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	cats := params.Categories
	if cats == nil {
		cats = []string{}
	}

	var d domain.Document
	err = tx.QueryRow(ctx, `
		INSERT INTO documents (workspace_id, notebook_id, title, origin, categories, current_version, author_user_id)
		VALUES ($1, $2, $3, $4, $5, 1, $6)
		RETURNING id::text, workspace_id::text, notebook_id::text, title, origin, categories, current_version, author_user_id::text, created_at, updated_at
	`, params.WorkspaceID, params.NotebookID, params.Title, params.Origin, cats, params.AuthorUserID).Scan(
		&d.ID, &d.WorkspaceID, &d.NotebookID, &d.Title, &d.Origin,
		&d.Categories, &d.CurrentVersion, &d.AuthorUserID, &d.CreatedAt, &d.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("erro ao criar documento: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO document_versions (workspace_id, document_id, version_number, title, content, content_format, origin, author_user_id)
		VALUES ($1, $2, 1, $3, $4, $5, $6, $7)
	`, params.WorkspaceID, d.ID, params.Title, params.Content, params.ContentFormat, params.Origin, params.AuthorUserID); err != nil {
		return nil, fmt.Errorf("erro ao criar versão v1 do documento: %w", err)
	}

	if err := replaceDocumentTagsTx(ctx, tx, params.WorkspaceID, d.ID, params.Tags); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("erro ao confirmar criação do documento: %w", err)
	}

	d.Content = params.Content
	d.ContentFormat = params.ContentFormat
	d.Tags = params.Tags
	if d.Tags == nil {
		d.Tags = []string{}
	}
	return &d, nil
}

func (r *PostgresDocumentRepository) UpdateDocumentVersion(ctx context.Context, params domain.UpdateDocumentParams) (*domain.Document, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("erro ao iniciar transação: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var currentVersion int
	var notebookID, authorUserID string
	err = tx.QueryRow(ctx, `
		SELECT current_version, notebook_id::text, author_user_id::text
		FROM documents
		WHERE id = $1 AND workspace_id = $2 AND deleted_at IS NULL
		FOR UPDATE
	`, params.DocumentID, params.WorkspaceID).Scan(&currentVersion, &notebookID, &authorUserID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("erro ao bloquear documento para atualização: %w", err)
	}

	if params.BaseVersion != currentVersion {
		return nil, fmt.Errorf("%w: base_version %d difere da versão atual %d", domain.ErrConflict, params.BaseVersion, currentVersion)
	}

	nextVersion := currentVersion + 1
	cats := params.Categories
	if cats == nil {
		cats = []string{}
	}

	var d domain.Document
	err = tx.QueryRow(ctx, `
		UPDATE documents
		SET title = $1, origin = $2, categories = $3, current_version = $4, updated_at = now()
		WHERE id = $5 AND workspace_id = $6 AND deleted_at IS NULL
		RETURNING id::text, workspace_id::text, notebook_id::text, title, origin, categories, current_version, author_user_id::text,
		          EXISTS (SELECT 1 FROM import_jobs ij WHERE ij.workspace_id = documents.workspace_id AND ij.document_id = documents.id),
		          created_at, updated_at
	`, params.Title, params.Origin, cats, nextVersion, params.DocumentID, params.WorkspaceID).Scan(
		&d.ID, &d.WorkspaceID, &d.NotebookID, &d.Title, &d.Origin,
		&d.Categories, &d.CurrentVersion, &d.AuthorUserID, &d.HasOriginal, &d.CreatedAt, &d.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("erro ao atualizar documento: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO document_versions (workspace_id, document_id, version_number, title, content, content_format, origin, author_user_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, params.WorkspaceID, d.ID, nextVersion, params.Title, params.Content, params.ContentFormat, params.Origin, params.AuthorUserID); err != nil {
		return nil, fmt.Errorf("erro ao inserir nova versão imutável: %w", err)
	}

	if params.Tags != nil {
		if err := replaceDocumentTagsTx(ctx, tx, params.WorkspaceID, d.ID, *params.Tags); err != nil {
			return nil, err
		}
	}

	tags, err := r.loadDocumentTags(ctx, tx, params.WorkspaceID, d.ID)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("erro ao confirmar atualização do documento: %w", err)
	}

	d.Content = params.Content
	d.ContentFormat = params.ContentFormat
	d.Tags = tags
	return &d, nil
}

func (r *PostgresDocumentRepository) SoftDeleteDocument(ctx context.Context, workspaceID, documentID string) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE documents
		SET deleted_at = now(), updated_at = now()
		WHERE id = $1 AND workspace_id = $2 AND deleted_at IS NULL
	`, documentID, workspaceID)
	if err != nil {
		return fmt.Errorf("erro ao arquivar documento: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// HardDeleteDocument remove definitivamente o documento (e suas versões via cascata autorizada).
// Retorna true se o documento existia e foi excluído, ou false caso já não exista.
func (r *PostgresDocumentRepository) HardDeleteDocument(ctx context.Context, workspaceID, documentID string) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("erro ao iniciar transação de exclusão definitiva: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SET LOCAL osknow.allow_hard_delete = 'true'`); err != nil {
		return false, fmt.Errorf("erro ao habilitar permissão de hard-delete na transação: %w", err)
	}

	tag, err := tx.Exec(ctx, `
		DELETE FROM documents
		WHERE id = $1 AND workspace_id = $2
	`, documentID, workspaceID)
	if err != nil {
		return false, fmt.Errorf("erro ao excluir documento definitivamente: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("erro ao confirmar exclusão definitiva do documento: %w", err)
	}

	return tag.RowsAffected() > 0, nil
}

func (r *PostgresDocumentRepository) ListDocumentVersions(ctx context.Context, workspaceID, documentID string) ([]domain.DocumentVersion, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT dv.id::text, dv.workspace_id::text, dv.document_id::text, dv.version_number,
		       dv.title, dv.content, dv.content_format, dv.origin, dv.author_user_id::text, dv.created_at
		FROM document_versions dv
		INNER JOIN documents d ON d.id = dv.document_id AND d.workspace_id = dv.workspace_id
		WHERE dv.workspace_id = $1 AND dv.document_id = $2 AND d.deleted_at IS NULL
		ORDER BY dv.version_number ASC
	`, workspaceID, documentID)
	if err != nil {
		return nil, fmt.Errorf("erro ao listar versões do documento: %w", err)
	}
	defer rows.Close()

	versions := make([]domain.DocumentVersion, 0)
	for rows.Next() {
		var v domain.DocumentVersion
		if err := rows.Scan(
			&v.ID, &v.WorkspaceID, &v.DocumentID, &v.VersionNumber,
			&v.Title, &v.Content, &v.ContentFormat, &v.Origin, &v.AuthorUserID, &v.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("erro ao ler versão do documento: %w", err)
		}
		versions = append(versions, v)
	}
	return versions, rows.Err()
}

func (r *PostgresDocumentRepository) GetDocumentVersion(ctx context.Context, workspaceID, documentID string, versionNumber int) (*domain.DocumentVersion, error) {
	var v domain.DocumentVersion
	err := r.pool.QueryRow(ctx, `
		SELECT dv.id::text, dv.workspace_id::text, dv.document_id::text, dv.version_number,
		       dv.title, dv.content, dv.content_format, dv.origin, dv.author_user_id::text, dv.created_at
		FROM document_versions dv
		INNER JOIN documents d ON d.id = dv.document_id AND d.workspace_id = dv.workspace_id
		WHERE dv.workspace_id = $1 AND dv.document_id = $2 AND dv.version_number = $3 AND d.deleted_at IS NULL
	`, workspaceID, documentID, versionNumber).Scan(
		&v.ID, &v.WorkspaceID, &v.DocumentID, &v.VersionNumber,
		&v.Title, &v.Content, &v.ContentFormat, &v.Origin, &v.AuthorUserID, &v.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("erro ao buscar versão do documento: %w", err)
	}
	return &v, nil
}

type queryRunner interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func (r *PostgresDocumentRepository) loadDocumentTags(ctx context.Context, q queryRunner, workspaceID, documentID string) ([]string, error) {
	rows, err := q.Query(ctx, `
		SELECT t.name
		FROM document_tags dt
		INNER JOIN tags t ON t.id = dt.tag_id AND t.workspace_id = dt.workspace_id
		WHERE dt.workspace_id = $1 AND dt.document_id = $2
		ORDER BY t.name ASC
	`, workspaceID, documentID)
	if err != nil {
		return nil, fmt.Errorf("erro ao carregar tags do documento: %w", err)
	}
	defer rows.Close()

	tags := make([]string, 0)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		tags = append(tags, name)
	}
	return tags, rows.Err()
}

func replaceDocumentTagsTx(ctx context.Context, tx pgx.Tx, workspaceID, documentID string, tags []string) error {
	if _, err := tx.Exec(ctx, `
		DELETE FROM document_tags WHERE workspace_id = $1 AND document_id = $2
	`, workspaceID, documentID); err != nil {
		return fmt.Errorf("erro ao limpar tags do documento: %w", err)
	}

	for _, tagName := range tags {
		var tagID string
		if err := tx.QueryRow(ctx, `
			INSERT INTO tags (workspace_id, name)
			VALUES ($1, $2)
			ON CONFLICT (workspace_id, name) DO UPDATE SET name = EXCLUDED.name
			RETURNING id::text
		`, workspaceID, tagName).Scan(&tagID); err != nil {
			return fmt.Errorf("erro ao persistir tag %q: %w", tagName, err)
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO document_tags (workspace_id, document_id, tag_id)
			VALUES ($1, $2, $3)
			ON CONFLICT DO NOTHING
		`, workspaceID, documentID, tagID); err != nil {
			return fmt.Errorf("erro ao vincular tag ao documento: %w", err)
		}
	}
	return nil
}
