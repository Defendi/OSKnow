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

// PostgresKnowledgeRepository implementa domain.KnowledgeRepository em PostgreSQL.
type PostgresKnowledgeRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresKnowledgeRepository instancia o repositório PostgreSQL de conhecimento e permissões.
func NewPostgresKnowledgeRepository(pool *pgxpool.Pool) *PostgresKnowledgeRepository {
	return &PostgresKnowledgeRepository{pool: pool}
}

func (r *PostgresKnowledgeRepository) ListCollections(ctx context.Context, workspaceID string) ([]domain.Collection, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id::text, workspace_id::text, name, description, created_by_user_id::text, created_at, updated_at
		FROM collections
		WHERE workspace_id = $1
		ORDER BY created_at ASC
	`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("erro ao listar coleções: %w", err)
	}
	defer rows.Close()

	out := make([]domain.Collection, 0)
	for rows.Next() {
		var c domain.Collection
		if err := rows.Scan(&c.ID, &c.WorkspaceID, &c.Name, &c.Description, &c.CreatedByUserID, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, fmt.Errorf("erro ao ler coleção: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *PostgresKnowledgeRepository) GetCollection(ctx context.Context, workspaceID, collectionID string) (*domain.Collection, error) {
	var c domain.Collection
	err := r.pool.QueryRow(ctx, `
		SELECT id::text, workspace_id::text, name, description, created_by_user_id::text, created_at, updated_at
		FROM collections
		WHERE id = $1 AND workspace_id = $2
	`, collectionID, workspaceID).Scan(&c.ID, &c.WorkspaceID, &c.Name, &c.Description, &c.CreatedByUserID, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("erro ao buscar coleção: %w", err)
	}
	return &c, nil
}

func (r *PostgresKnowledgeRepository) CreateCollection(ctx context.Context, params domain.CreateCollectionParams) (*domain.Collection, error) {
	var c domain.Collection
	err := r.pool.QueryRow(ctx, `
		INSERT INTO collections (workspace_id, name, description, created_by_user_id)
		VALUES ($1, $2, $3, $4)
		RETURNING id::text, workspace_id::text, name, description, created_by_user_id::text, created_at, updated_at
	`, params.WorkspaceID, params.Name, params.Description, params.CreatedByUserID).Scan(
		&c.ID, &c.WorkspaceID, &c.Name, &c.Description, &c.CreatedByUserID, &c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, fmt.Errorf("%w: já existe coleção com este nome no workspace", domain.ErrConflict)
		}
		return nil, fmt.Errorf("erro ao criar coleção: %w", err)
	}
	return &c, nil
}

func (r *PostgresKnowledgeRepository) UpdateCollection(ctx context.Context, params domain.UpdateCollectionParams) (*domain.Collection, error) {
	var c domain.Collection
	err := r.pool.QueryRow(ctx, `
		UPDATE collections
		SET name = $1, description = $2, updated_at = now()
		WHERE id = $3 AND workspace_id = $4
		RETURNING id::text, workspace_id::text, name, description, created_by_user_id::text, created_at, updated_at
	`, params.Name, params.Description, params.CollectionID, params.WorkspaceID).Scan(
		&c.ID, &c.WorkspaceID, &c.Name, &c.Description, &c.CreatedByUserID, &c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, fmt.Errorf("%w: já existe coleção com este nome no workspace", domain.ErrConflict)
		}
		return nil, fmt.Errorf("erro ao atualizar coleção: %w", err)
	}
	return &c, nil
}

func (r *PostgresKnowledgeRepository) DeleteCollection(ctx context.Context, workspaceID, collectionID string, confirm bool) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("erro ao iniciar transação: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var exists string
	err = tx.QueryRow(ctx, `
		SELECT id::text FROM collections WHERE id = $1 AND workspace_id = $2 FOR UPDATE
	`, collectionID, workspaceID).Scan(&exists)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrNotFound
		}
		return fmt.Errorf("erro ao bloquear coleção: %w", err)
	}

	var nbCount int
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(*) FROM notebooks WHERE collection_id = $1 AND workspace_id = $2
	`, collectionID, workspaceID).Scan(&nbCount); err != nil {
		return fmt.Errorf("erro ao contar cadernos da coleção: %w", err)
	}

	if nbCount > 0 && !confirm {
		return fmt.Errorf("%w: coleção possui %d caderno(s) ativo(s); confirme a exclusão com confirm=true", domain.ErrConflict, nbCount)
	}

	if nbCount > 0 && confirm {
		if _, err := tx.Exec(ctx, `
			DELETE FROM notebooks WHERE collection_id = $1 AND workspace_id = $2
		`, collectionID, workspaceID); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23503" {
				return fmt.Errorf("%w: coleção possui cadernos com documentos ativos", domain.ErrConflict)
			}
			return fmt.Errorf("erro ao excluir cadernos da coleção: %w", err)
		}
	}

	if _, err := tx.Exec(ctx, `
		DELETE FROM collections WHERE id = $1 AND workspace_id = $2
	`, collectionID, workspaceID); err != nil {
		return fmt.Errorf("erro ao excluir coleção: %w", err)
	}

	return tx.Commit(ctx)
}

func (r *PostgresKnowledgeRepository) ListNotebooks(ctx context.Context, workspaceID, collectionID string) ([]domain.Notebook, error) {
	var (
		rows pgx.Rows
		err  error
	)
	if collectionID != "" {
		rows, err = r.pool.Query(ctx, `
			SELECT id::text, workspace_id::text, collection_id::text, name, description, created_by_user_id::text, created_at, updated_at
			FROM notebooks
			WHERE workspace_id = $1 AND collection_id = $2
			ORDER BY created_at ASC
		`, workspaceID, collectionID)
	} else {
		rows, err = r.pool.Query(ctx, `
			SELECT id::text, workspace_id::text, collection_id::text, name, description, created_by_user_id::text, created_at, updated_at
			FROM notebooks
			WHERE workspace_id = $1
			ORDER BY created_at ASC
		`, workspaceID)
	}
	if err != nil {
		return nil, fmt.Errorf("erro ao listar cadernos: %w", err)
	}
	defer rows.Close()

	out := make([]domain.Notebook, 0)
	for rows.Next() {
		var nb domain.Notebook
		if err := rows.Scan(&nb.ID, &nb.WorkspaceID, &nb.CollectionID, &nb.Name, &nb.Description, &nb.CreatedByUserID, &nb.CreatedAt, &nb.UpdatedAt); err != nil {
			return nil, fmt.Errorf("erro ao ler caderno: %w", err)
		}
		out = append(out, nb)
	}
	return out, rows.Err()
}

func (r *PostgresKnowledgeRepository) GetNotebook(ctx context.Context, workspaceID, notebookID string) (*domain.Notebook, error) {
	var nb domain.Notebook
	err := r.pool.QueryRow(ctx, `
		SELECT id::text, workspace_id::text, collection_id::text, name, description, created_by_user_id::text, created_at, updated_at
		FROM notebooks
		WHERE id = $1 AND workspace_id = $2
	`, notebookID, workspaceID).Scan(&nb.ID, &nb.WorkspaceID, &nb.CollectionID, &nb.Name, &nb.Description, &nb.CreatedByUserID, &nb.CreatedAt, &nb.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("erro ao buscar caderno: %w", err)
	}
	return &nb, nil
}

func (r *PostgresKnowledgeRepository) CreateNotebook(ctx context.Context, params domain.CreateNotebookParams) (*domain.Notebook, error) {
	var nb domain.Notebook
	err := r.pool.QueryRow(ctx, `
		INSERT INTO notebooks (workspace_id, collection_id, name, description, created_by_user_id)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id::text, workspace_id::text, collection_id::text, name, description, created_by_user_id::text, created_at, updated_at
	`, params.WorkspaceID, params.CollectionID, params.Name, params.Description, params.CreatedByUserID).Scan(
		&nb.ID, &nb.WorkspaceID, &nb.CollectionID, &nb.Name, &nb.Description, &nb.CreatedByUserID, &nb.CreatedAt, &nb.UpdatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			switch pgErr.Code {
			case "23505":
				return nil, fmt.Errorf("%w: já existe caderno com este nome na coleção", domain.ErrConflict)
			case "23503":
				return nil, fmt.Errorf("%w: coleção não pertence ao workspace informado", domain.ErrForbidden)
			}
		}
		return nil, fmt.Errorf("erro ao criar caderno: %w", err)
	}
	return &nb, nil
}

func (r *PostgresKnowledgeRepository) UpdateNotebook(ctx context.Context, params domain.UpdateNotebookParams) (*domain.Notebook, error) {
	var nb domain.Notebook
	err := r.pool.QueryRow(ctx, `
		UPDATE notebooks
		SET collection_id = $1, name = $2, description = $3, updated_at = now()
		WHERE id = $4 AND workspace_id = $5
		RETURNING id::text, workspace_id::text, collection_id::text, name, description, created_by_user_id::text, created_at, updated_at
	`, params.CollectionID, params.Name, params.Description, params.NotebookID, params.WorkspaceID).Scan(
		&nb.ID, &nb.WorkspaceID, &nb.CollectionID, &nb.Name, &nb.Description, &nb.CreatedByUserID, &nb.CreatedAt, &nb.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			switch pgErr.Code {
			case "23505":
				return nil, fmt.Errorf("%w: já existe caderno com este nome na coleção", domain.ErrConflict)
			case "23503":
				return nil, fmt.Errorf("%w: coleção de destino não pertence ao workspace informado", domain.ErrForbidden)
			}
		}
		return nil, fmt.Errorf("erro ao atualizar caderno: %w", err)
	}
	return &nb, nil
}

func (r *PostgresKnowledgeRepository) DeleteNotebook(ctx context.Context, workspaceID, notebookID string) error {
	tag, err := r.pool.Exec(ctx, `
		DELETE FROM notebooks WHERE id = $1 AND workspace_id = $2
	`, notebookID, workspaceID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return fmt.Errorf("%w: caderno possui documentos ativos", domain.ErrConflict)
		}
		return fmt.Errorf("erro ao excluir caderno: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *PostgresKnowledgeRepository) UpsertPermission(ctx context.Context, params domain.UpsertPermissionParams) (*domain.Permission, error) {
	var p domain.Permission
	var query string
	if params.ResourceType == domain.ResourceTypeCollection {
		query = `
			INSERT INTO permissions (workspace_id, user_id, resource_type, collection_id, notebook_id, access_level, granted_by_user_id)
			VALUES ($1, $2, 'collection', $3, NULL, $4, $5)
			ON CONFLICT (workspace_id, user_id, collection_id) WHERE collection_id IS NOT NULL
			DO UPDATE SET access_level = EXCLUDED.access_level, granted_by_user_id = EXCLUDED.granted_by_user_id, updated_at = now()
			RETURNING id::text, workspace_id::text, user_id::text, resource_type, collection_id::text, notebook_id::text, access_level, granted_by_user_id::text, created_at, updated_at
		`
	} else {
		query = `
			INSERT INTO permissions (workspace_id, user_id, resource_type, collection_id, notebook_id, access_level, granted_by_user_id)
			VALUES ($1, $2, 'notebook', NULL, $3, $4, $5)
			ON CONFLICT (workspace_id, user_id, notebook_id) WHERE notebook_id IS NOT NULL
			DO UPDATE SET access_level = EXCLUDED.access_level, granted_by_user_id = EXCLUDED.granted_by_user_id, updated_at = now()
			RETURNING id::text, workspace_id::text, user_id::text, resource_type, collection_id::text, notebook_id::text, access_level, granted_by_user_id::text, created_at, updated_at
		`
	}

	err := r.pool.QueryRow(ctx, query,
		params.WorkspaceID,
		params.UserID,
		params.ResourceID,
		params.AccessLevel,
		params.GrantedByUserID,
	).Scan(
		&p.ID, &p.WorkspaceID, &p.UserID, &p.ResourceType,
		&p.CollectionID, &p.NotebookID, &p.AccessLevel,
		&p.GrantedByUserID, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("erro ao salvar permissão: %w", err)
	}
	return &p, nil
}

func (r *PostgresKnowledgeRepository) ListPermissions(ctx context.Context, workspaceID, resourceType, resourceID string) ([]domain.Permission, error) {
	colFilter := "p.notebook_id = $2"
	if resourceType == domain.ResourceTypeCollection {
		colFilter = "p.collection_id = $2"
	}

	query := fmt.Sprintf(`
		SELECT p.id::text, p.workspace_id::text, p.user_id::text, u.email, u.name, p.resource_type,
		       p.collection_id::text, p.notebook_id::text, p.access_level, p.granted_by_user_id::text, p.created_at, p.updated_at
		FROM permissions p
		INNER JOIN users u ON u.id = p.user_id
		WHERE p.workspace_id = $1 AND p.resource_type = $3 AND %s
		ORDER BY p.created_at ASC
	`, colFilter)

	rows, err := r.pool.Query(ctx, query, workspaceID, resourceID, resourceType)
	if err != nil {
		return nil, fmt.Errorf("erro ao listar permissões: %w", err)
	}
	defer rows.Close()

	out := make([]domain.Permission, 0)
	for rows.Next() {
		var p domain.Permission
		if err := rows.Scan(
			&p.ID, &p.WorkspaceID, &p.UserID, &p.UserEmail, &p.UserName, &p.ResourceType,
			&p.CollectionID, &p.NotebookID, &p.AccessLevel, &p.GrantedByUserID, &p.CreatedAt, &p.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("erro ao ler permissão: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *PostgresKnowledgeRepository) DeletePermission(ctx context.Context, workspaceID, resourceType, resourceID, targetUserID string) error {
	var query string
	if resourceType == domain.ResourceTypeCollection {
		query = `DELETE FROM permissions WHERE workspace_id = $1 AND user_id = $2 AND resource_type = 'collection' AND collection_id = $3`
	} else {
		query = `DELETE FROM permissions WHERE workspace_id = $1 AND user_id = $2 AND resource_type = 'notebook' AND notebook_id = $3`
	}
	tag, err := r.pool.Exec(ctx, query, workspaceID, targetUserID, resourceID)
	if err != nil {
		return fmt.Errorf("erro ao remover permissão: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *PostgresKnowledgeRepository) GetExplicitPermission(ctx context.Context, workspaceID, userID, resourceType, resourceID string) (*domain.Permission, error) {
	var query string
	if resourceType == domain.ResourceTypeCollection {
		query = `
			SELECT id::text, workspace_id::text, user_id::text, resource_type, collection_id::text, notebook_id::text, access_level, granted_by_user_id::text, created_at, updated_at
			FROM permissions
			WHERE workspace_id = $1 AND user_id = $2 AND resource_type = 'collection' AND collection_id = $3
		`
	} else {
		query = `
			SELECT id::text, workspace_id::text, user_id::text, resource_type, collection_id::text, notebook_id::text, access_level, granted_by_user_id::text, created_at, updated_at
			FROM permissions
			WHERE workspace_id = $1 AND user_id = $2 AND resource_type = 'notebook' AND notebook_id = $3
		`
	}

	var p domain.Permission
	err := r.pool.QueryRow(ctx, query, workspaceID, userID, resourceID).Scan(
		&p.ID, &p.WorkspaceID, &p.UserID, &p.ResourceType,
		&p.CollectionID, &p.NotebookID, &p.AccessLevel,
		&p.GrantedByUserID, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("erro ao consultar permissão explícita: %w", err)
	}
	return &p, nil
}
