package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/osknow/osknow/services/core/internal/application"
	"github.com/osknow/osknow/services/core/internal/domain"
)

// PostgresProductivityRepository implementa domain.ProductivityRepository em PostgreSQL.
type PostgresProductivityRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresProductivityRepository instancia o repositório PostgreSQL de produtividade.
func NewPostgresProductivityRepository(pool *pgxpool.Pool) *PostgresProductivityRepository {
	return &PostgresProductivityRepository{pool: pool}
}

func (r *PostgresProductivityRepository) ListFavorites(ctx context.Context, userID, workspaceID string) ([]domain.FavoriteDocument, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT d.id::text, d.notebook_id::text, d.title, d.updated_at, f.created_at
		FROM user_document_favorites f
		INNER JOIN documents d
			ON d.id = f.document_id AND d.workspace_id = f.workspace_id
		WHERE f.user_id = $1 AND f.workspace_id = $2 AND d.deleted_at IS NULL
		ORDER BY f.created_at DESC
	`, userID, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("erro ao listar favoritos: %w", err)
	}
	defer rows.Close()

	items := make([]domain.FavoriteDocument, 0)
	for rows.Next() {
		var item domain.FavoriteDocument
		if err := rows.Scan(&item.DocumentID, &item.NotebookID, &item.Title, &item.UpdatedAt, &item.FavoritedAt); err != nil {
			return nil, fmt.Errorf("erro ao ler favorito: %w", err)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *PostgresProductivityRepository) AddFavorite(ctx context.Context, userID, workspaceID, documentID string) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO user_document_favorites (user_id, workspace_id, document_id)
		VALUES ($1, $2, $3)
		ON CONFLICT (user_id, workspace_id, document_id) DO NOTHING
	`, userID, workspaceID, documentID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return domain.ErrNotFound
		}
		return fmt.Errorf("erro ao favoritar documento: %w", err)
	}
	return nil
}

func (r *PostgresProductivityRepository) RemoveFavorite(ctx context.Context, userID, workspaceID, documentID string) error {
	_, err := r.pool.Exec(ctx, `
		DELETE FROM user_document_favorites
		WHERE user_id = $1 AND workspace_id = $2 AND document_id = $3
	`, userID, workspaceID, documentID)
	if err != nil {
		return fmt.Errorf("erro ao remover favorito: %w", err)
	}
	return nil
}

func (r *PostgresProductivityRepository) RecordRecentAccess(ctx context.Context, userID, workspaceID, documentID string) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO user_document_recents (user_id, workspace_id, document_id, accessed_at)
		VALUES ($1, $2, $3, now())
		ON CONFLICT (user_id, workspace_id, document_id)
		DO UPDATE SET accessed_at = EXCLUDED.accessed_at
	`, userID, workspaceID, documentID)
	if err != nil {
		return fmt.Errorf("erro ao registrar acesso recente: %w", err)
	}
	return nil
}

func (r *PostgresProductivityRepository) ListRecents(ctx context.Context, userID, workspaceID string, limit int) ([]domain.RecentDocument, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT d.id::text, d.notebook_id::text, d.title, r.accessed_at
		FROM user_document_recents r
		INNER JOIN documents d
			ON d.id = r.document_id AND d.workspace_id = r.workspace_id
		WHERE r.user_id = $1 AND r.workspace_id = $2 AND d.deleted_at IS NULL
		ORDER BY r.accessed_at DESC
		LIMIT $3
	`, userID, workspaceID, limit)
	if err != nil {
		return nil, fmt.Errorf("erro ao listar recentes: %w", err)
	}
	defer rows.Close()

	items := make([]domain.RecentDocument, 0)
	for rows.Next() {
		var item domain.RecentDocument
		if err := rows.Scan(&item.DocumentID, &item.NotebookID, &item.Title, &item.AccessedAt); err != nil {
			return nil, fmt.Errorf("erro ao ler acesso recente: %w", err)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *PostgresProductivityRepository) ListTrash(ctx context.Context, workspaceID string, retentionDays int) ([]domain.TrashDocument, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT d.id::text, d.notebook_id::text, COALESCE(n.name, ''), d.title, d.deleted_at
		FROM documents d
		LEFT JOIN notebooks n ON n.id = d.notebook_id AND n.workspace_id = d.workspace_id
		WHERE d.workspace_id = $1
		  AND d.deleted_at IS NOT NULL
		  AND d.deleted_at >= now() - ($2 * interval '1 day')
		ORDER BY d.deleted_at DESC
	`, workspaceID, retentionDays)
	if err != nil {
		return nil, fmt.Errorf("erro ao listar lixeira: %w", err)
	}
	defer rows.Close()

	now := time.Now().UTC()
	retentionDur := time.Duration(retentionDays) * 24 * time.Hour
	items := make([]domain.TrashDocument, 0)
	for rows.Next() {
		var item domain.TrashDocument
		if err := rows.Scan(&item.DocumentID, &item.NotebookID, &item.NotebookName, &item.Title, &item.DeletedAt); err != nil {
			return nil, fmt.Errorf("erro ao ler item da lixeira: %w", err)
		}
		item.ExpiresAt = item.DeletedAt.UTC().Add(retentionDur)
		rem := int(math.Ceil(item.ExpiresAt.Sub(now).Hours() / 24.0))
		if rem < 0 {
			rem = 0
		}
		item.DaysRemaining = rem
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *PostgresProductivityRepository) GetTrashedDocument(ctx context.Context, workspaceID, documentID string) (*domain.Document, error) {
	var d domain.Document
	err := r.pool.QueryRow(ctx, `
		SELECT d.id::text, d.workspace_id::text, d.notebook_id::text, d.title, d.origin,
		       d.categories, d.current_version, dv.content, dv.content_format,
		       d.author_user_id::text,
		       EXISTS (SELECT 1 FROM import_jobs ij WHERE ij.workspace_id = d.workspace_id AND ij.document_id = d.id) AS has_original,
		       d.created_at, d.updated_at, d.deleted_at
		FROM documents d
		INNER JOIN document_versions dv
		    ON dv.document_id = d.id AND dv.workspace_id = d.workspace_id AND dv.version_number = d.current_version
		WHERE d.id = $1 AND d.workspace_id = $2 AND d.deleted_at IS NOT NULL
	`, documentID, workspaceID).Scan(
		&d.ID, &d.WorkspaceID, &d.NotebookID, &d.Title, &d.Origin,
		&d.Categories, &d.CurrentVersion, &d.Content, &d.ContentFormat,
		&d.AuthorUserID, &d.HasOriginal, &d.CreatedAt, &d.UpdatedAt, &d.DeletedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("erro ao buscar documento na lixeira: %w", err)
	}
	if d.Categories == nil {
		d.Categories = []string{}
	}
	d.Tags = []string{}
	return &d, nil
}

func (r *PostgresProductivityRepository) RestoreTrashedDocument(ctx context.Context, workspaceID, documentID, fallbackNotebookID string) (*domain.Document, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("erro ao iniciar transação de restauração: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var notebookID string
	err = tx.QueryRow(ctx, `
		SELECT notebook_id::text
		FROM documents
		WHERE id = $1 AND workspace_id = $2 AND deleted_at IS NOT NULL
		FOR UPDATE
	`, documentID, workspaceID).Scan(&notebookID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("erro ao bloquear documento para restauração: %w", err)
	}

	targetNotebookID := notebookID
	if fallbackNotebookID != "" {
		var exists bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS(SELECT 1 FROM notebooks WHERE id = $1 AND workspace_id = $2)
		`, notebookID, workspaceID).Scan(&exists); err != nil {
			return nil, fmt.Errorf("erro ao verificar caderno original: %w", err)
		}
		if !exists {
			targetNotebookID = fallbackNotebookID
		}
	}

	var d domain.Document
	err = tx.QueryRow(ctx, `
		UPDATE documents
		SET deleted_at = NULL, notebook_id = $1, updated_at = now()
		WHERE id = $2 AND workspace_id = $3 AND deleted_at IS NOT NULL
		RETURNING id::text, workspace_id::text, notebook_id::text, title, origin, categories, current_version, author_user_id::text,
		          EXISTS (SELECT 1 FROM import_jobs ij WHERE ij.workspace_id = documents.workspace_id AND ij.document_id = documents.id),
		          created_at, updated_at
	`, targetNotebookID, documentID, workspaceID).Scan(
		&d.ID, &d.WorkspaceID, &d.NotebookID, &d.Title, &d.Origin,
		&d.Categories, &d.CurrentVersion, &d.AuthorUserID, &d.HasOriginal, &d.CreatedAt, &d.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("erro ao restaurar documento da lixeira: %w", err)
	}

	if err := tx.QueryRow(ctx, `
		SELECT content, content_format
		FROM document_versions
		WHERE workspace_id = $1 AND document_id = $2 AND version_number = $3
	`, workspaceID, d.ID, d.CurrentVersion).Scan(&d.Content, &d.ContentFormat); err != nil {
		return nil, fmt.Errorf("erro ao carregar conteúdo do documento restaurado: %w", err)
	}

	rows, err := tx.Query(ctx, `
		SELECT t.name
		FROM document_tags dt
		INNER JOIN tags t ON t.id = dt.tag_id AND t.workspace_id = dt.workspace_id
		WHERE dt.workspace_id = $1 AND dt.document_id = $2
		ORDER BY t.name ASC
	`, workspaceID, d.ID)
	if err != nil {
		return nil, fmt.Errorf("erro ao carregar tags do documento restaurado: %w", err)
	}
	tags := make([]string, 0)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return nil, err
		}
		tags = append(tags, name)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("erro ao confirmar restauração da lixeira: %w", err)
	}

	if d.Categories == nil {
		d.Categories = []string{}
	}
	d.Tags = tags
	return &d, nil
}

func (r *PostgresProductivityRepository) HardDeleteTrashedDocument(ctx context.Context, workspaceID, documentID string) ([]string, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("erro ao iniciar transação de exclusão definitiva: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Autoriza exclusão em cascata de document_versions exclusivamente nesta transação.
	if _, err := tx.Exec(ctx, `SET LOCAL osknow.allow_hard_delete = 'true'`); err != nil {
		return nil, fmt.Errorf("erro ao habilitar permissão de hard-delete na transação: %w", err)
	}

	// Coleta storage_keys dos anexos associados antes da remoção em cascata.
	storageKeys := make([]string, 0)
	attRows, err := tx.Query(ctx, `
		SELECT storage_key
		FROM document_attachments
		WHERE workspace_id = $1 AND document_id = $2
	`, workspaceID, documentID)
	if err != nil {
		return nil, fmt.Errorf("erro ao consultar anexos para limpeza: %w", err)
	}
	for attRows.Next() {
		var key string
		if err := attRows.Scan(&key); err != nil {
			attRows.Close()
			return nil, err
		}
		if strings.TrimSpace(key) != "" {
			storageKeys = append(storageKeys, key)
		}
	}
	attRows.Close()
	if err := attRows.Err(); err != nil {
		return nil, err
	}

	tag, err := tx.Exec(ctx, `
		DELETE FROM documents
		WHERE id = $1 AND workspace_id = $2 AND deleted_at IS NOT NULL
	`, documentID, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("erro ao excluir documento permanentemente: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return nil, domain.ErrNotFound
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("erro ao confirmar exclusão definitiva: %w", err)
	}
	return storageKeys, nil
}

func (r *PostgresProductivityRepository) PurgeExpiredTrash(ctx context.Context, retentionDays int) (int64, []string, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, nil, fmt.Errorf("erro ao iniciar transação de expurgo da lixeira: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SET LOCAL osknow.allow_hard_delete = 'true'`); err != nil {
		return 0, nil, fmt.Errorf("erro ao habilitar hard-delete no expurgo: %w", err)
	}

	storageKeys := make([]string, 0)
	attRows, err := tx.Query(ctx, `
		SELECT da.storage_key
		FROM document_attachments da
		INNER JOIN documents d ON d.id = da.document_id AND d.workspace_id = da.workspace_id
		WHERE d.deleted_at IS NOT NULL
		  AND d.deleted_at < now() - ($1 * interval '1 day')
	`, retentionDays)
	if err != nil {
		return 0, nil, fmt.Errorf("erro ao listar anexos expirados: %w", err)
	}
	for attRows.Next() {
		var key string
		if err := attRows.Scan(&key); err != nil {
			attRows.Close()
			return 0, nil, err
		}
		if strings.TrimSpace(key) != "" {
			storageKeys = append(storageKeys, key)
		}
	}
	attRows.Close()
	if err := attRows.Err(); err != nil {
		return 0, nil, err
	}

	tag, err := tx.Exec(ctx, `
		DELETE FROM documents
		WHERE deleted_at IS NOT NULL
		  AND deleted_at < now() - ($1 * interval '1 day')
	`, retentionDays)
	if err != nil {
		return 0, nil, fmt.Errorf("erro ao expurgar documentos expirados da lixeira: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, nil, fmt.Errorf("erro ao confirmar expurgo da lixeira: %w", err)
	}
	return tag.RowsAffected(), storageKeys, nil
}

func (r *PostgresProductivityRepository) SyncDocumentLinks(ctx context.Context, workspaceID, sourceDocumentID string, rawTargets []string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("erro ao iniciar transação de backlinks: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		DELETE FROM document_links
		WHERE workspace_id = $1 AND source_document_id = $2
	`, workspaceID, sourceDocumentID); err != nil {
		return fmt.Errorf("erro ao limpar links antigos do documento: %w", err)
	}

	for _, rawTarget := range rawTargets {
		trimmed := strings.TrimSpace(rawTarget)
		if trimmed == "" {
			continue
		}

		// Resolve o título de forma case-insensitive no mesmo workspace, ignorando auto-link e itens na lixeira.
		var targetID *string
		var resolvedID string
		err := tx.QueryRow(ctx, `
			SELECT id::text
			FROM documents
			WHERE workspace_id = $1
			  AND deleted_at IS NULL
			  AND id <> $2
			  AND LOWER(trim(title)) = LOWER(trim($3))
			ORDER BY updated_at DESC
			LIMIT 1
		`, workspaceID, sourceDocumentID, trimmed).Scan(&resolvedID)
		if err == nil {
			targetID = &resolvedID
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("erro ao resolver destino do backlink %q: %w", trimmed, err)
		}

		// Verifica se o link aponta para o próprio título do documento (auto-link) — ignora.
		if targetID == nil {
			var isSelf bool
			if err := tx.QueryRow(ctx, `
				SELECT EXISTS(
					SELECT 1 FROM documents
					WHERE id = $1 AND workspace_id = $2 AND LOWER(trim(title)) = LOWER(trim($3))
				)
			`, sourceDocumentID, workspaceID, trimmed).Scan(&isSelf); err == nil && isSelf {
				continue
			}
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO document_links (workspace_id, source_document_id, target_document_id, raw_target)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (workspace_id, source_document_id, LOWER(trim(raw_target))) DO UPDATE
			SET target_document_id = EXCLUDED.target_document_id
		`, workspaceID, sourceDocumentID, targetID, trimmed); err != nil {
			return fmt.Errorf("erro ao salvar backlink %q: %w", trimmed, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("erro ao confirmar sincronização de backlinks: %w", err)
	}
	return nil
}

func (r *PostgresProductivityRepository) ReconcilePendingBacklinks(ctx context.Context, workspaceID, documentID, title string) error {
	trimmed := strings.TrimSpace(title)
	if trimmed == "" {
		return nil
	}
	_, err := r.pool.Exec(ctx, `
		UPDATE document_links
		SET target_document_id = $1
		WHERE workspace_id = $2
		  AND target_document_id IS NULL
		  AND source_document_id <> $1
		  AND LOWER(trim(raw_target)) = LOWER(trim($3))
	`, documentID, workspaceID, trimmed)
	if err != nil {
		return fmt.Errorf("erro ao reconciliar backlinks pendentes: %w", err)
	}
	return nil
}

func (r *PostgresProductivityRepository) GetDocumentBacklinks(ctx context.Context, workspaceID, documentID string) (*domain.DocumentBacklinksResult, error) {
	result := &domain.DocumentBacklinksResult{
		DocumentID: documentID,
		Backlinks:  make([]domain.DocumentBacklink, 0),
		Outgoing:   make([]domain.OutgoingLink, 0),
	}

	inRows, err := r.pool.Query(ctx, `
		SELECT d.id::text, d.notebook_id::text, d.title, dl.raw_target, COALESCE(dv.content, ''), d.updated_at
		FROM document_links dl
		INNER JOIN documents d
			ON d.id = dl.source_document_id AND d.workspace_id = dl.workspace_id
		LEFT JOIN document_versions dv
			ON dv.document_id = d.id AND dv.workspace_id = d.workspace_id AND dv.version_number = d.current_version
		WHERE dl.workspace_id = $1
		  AND dl.target_document_id = $2
		  AND d.deleted_at IS NULL
		ORDER BY d.updated_at DESC
	`, workspaceID, documentID)
	if err != nil {
		return nil, fmt.Errorf("erro ao listar backlinks recebidos: %w", err)
	}
	defer inRows.Close()

	for inRows.Next() {
		var bl domain.DocumentBacklink
		var content string
		if err := inRows.Scan(&bl.SourceDocumentID, &bl.SourceNotebookID, &bl.SourceTitle, &bl.RawTarget, &content, &bl.UpdatedAt); err != nil {
			return nil, fmt.Errorf("erro ao ler backlink: %w", err)
		}
		bl.Snippet = application.BuildBacklinkSnippet(content, bl.RawTarget)
		result.Backlinks = append(result.Backlinks, bl)
	}
	if err := inRows.Err(); err != nil {
		return nil, err
	}

	outRows, err := r.pool.Query(ctx, `
		SELECT dl.target_document_id::text, dl.raw_target, (t.id IS NOT NULL AND t.deleted_at IS NULL) AS resolved
		FROM document_links dl
		LEFT JOIN documents t
			ON t.id = dl.target_document_id AND t.workspace_id = dl.workspace_id
		WHERE dl.workspace_id = $1
		  AND dl.source_document_id = $2
		ORDER BY dl.created_at ASC
	`, workspaceID, documentID)
	if err != nil {
		return nil, fmt.Errorf("erro ao listar links de saída: %w", err)
	}
	defer outRows.Close()

	for outRows.Next() {
		var out domain.OutgoingLink
		var targetID *string
		if err := outRows.Scan(&targetID, &out.RawTarget, &out.Resolved); err != nil {
			return nil, fmt.Errorf("erro ao ler link de saída: %w", err)
		}
		if out.Resolved {
			out.TargetDocumentID = targetID
		} else {
			out.TargetDocumentID = nil
		}
		result.Outgoing = append(result.Outgoing, out)
	}
	if err := outRows.Err(); err != nil {
		return nil, err
	}

	return result, nil
}
