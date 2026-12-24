package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/osknow/osknow/services/management-api/internal/domain"
)

// PostgresAdminRepository implementa domain.AdminRepository em PostgreSQL.
type PostgresAdminRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresAdminRepository instancia o repositório administrativo.
func NewPostgresAdminRepository(pool *pgxpool.Pool) *PostgresAdminRepository {
	return &PostgresAdminRepository{pool: pool}
}

// ListUsers lista usuários da plataforma com filtros opcionais e paginação.
func (r *PostgresAdminRepository) ListUsers(ctx context.Context, filter domain.ListUsersFilter) (*domain.AdminUserList, error) {
	conditions := make([]string, 0, 4)
	args := make([]any, 0, 6)
	argIdx := 1

	if q := strings.TrimSpace(filter.Query); q != "" {
		conditions = append(conditions, fmt.Sprintf("(u.name ILIKE $%d OR u.email ILIKE $%d)", argIdx, argIdx))
		args = append(args, "%"+q+"%")
		argIdx++
	}
	if p := strings.TrimSpace(filter.Provider); p != "" {
		conditions = append(conditions, fmt.Sprintf("u.auth_provider = $%d", argIdx))
		args = append(args, p)
		argIdx++
	}
	if role := strings.TrimSpace(filter.Role); role != "" {
		conditions = append(conditions, fmt.Sprintf("u.platform_role = $%d", argIdx))
		args = append(args, role)
		argIdx++
	}
	switch strings.TrimSpace(filter.Status) {
	case "active":
		conditions = append(conditions, "u.is_active = true")
	case "inactive":
		conditions = append(conditions, "u.is_active = false")
	}

	whereClause := ""
	if len(conditions) > 0 {
		whereClause = "WHERE " + strings.Join(conditions, " AND ")
	}

	var total int
	countSQL := fmt.Sprintf(`SELECT COUNT(*) FROM users u %s`, whereClause)
	if err := r.pool.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, fmt.Errorf("erro ao contar usuários: %w", err)
	}

	limit := filter.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	listSQL := fmt.Sprintf(`
		SELECT
			u.id::text,
			u.name,
			u.email,
			u.auth_provider,
			u.platform_role,
			u.is_active,
			COALESCE((SELECT COUNT(*) FROM workspace_members wm WHERE wm.user_id = u.id), 0) AS workspaces_count,
			u.last_login_at,
			u.created_at
		FROM users u
		%s
		ORDER BY u.created_at DESC
		LIMIT $%d OFFSET $%d
	`, whereClause, argIdx, argIdx+1)

	listArgs := append(append([]any{}, args...), limit, offset)
	rows, err := r.pool.Query(ctx, listSQL, listArgs...)
	if err != nil {
		return nil, fmt.Errorf("erro ao listar usuários: %w", err)
	}
	defer rows.Close()

	users := make([]domain.AdminUser, 0)
	for rows.Next() {
		var u domain.AdminUser
		if err := rows.Scan(
			&u.ID,
			&u.Name,
			&u.Email,
			&u.AuthProvider,
			&u.PlatformRole,
			&u.IsActive,
			&u.WorkspacesCount,
			&u.LastLoginAt,
			&u.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("erro ao ler usuário: %w", err)
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("erro ao iterar usuários: %w", err)
	}

	return &domain.AdminUserList{
		Users: users,
		Total: total,
	}, nil
}

// UpdateUserStatus ativa ou desativa uma conta; ao desativar, revoga imediatamente todas as sessões ativas.
func (r *PostgresAdminRepository) UpdateUserStatus(ctx context.Context, userID string, isActive bool) (*domain.AdminUser, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("erro ao iniciar transação: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var u domain.AdminUser
	err = tx.QueryRow(ctx, `
		UPDATE users
		SET is_active = $1, updated_at = now()
		WHERE id = $2
		RETURNING
			id::text,
			name,
			email,
			auth_provider,
			platform_role,
			is_active,
			(SELECT COUNT(*) FROM workspace_members wm WHERE wm.user_id = users.id),
			last_login_at,
			created_at
	`, isActive, userID).Scan(
		&u.ID,
		&u.Name,
		&u.Email,
		&u.AuthProvider,
		&u.PlatformRole,
		&u.IsActive,
		&u.WorkspacesCount,
		&u.LastLoginAt,
		&u.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("erro ao atualizar status do usuário: %w", err)
	}

	if !isActive {
		if _, err := tx.Exec(ctx, `
			UPDATE sessions
			SET revoked_at = now()
			WHERE user_id = $1 AND revoked_at IS NULL
		`, userID); err != nil {
			return nil, fmt.Errorf("erro ao revogar sessões do usuário: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("erro ao confirmar atualização de status: %w", err)
	}
	return &u, nil
}

// ListUserWorkspaces lista todos os vínculos de workspace de um usuário.
func (r *PostgresAdminRepository) ListUserWorkspaces(ctx context.Context, userID string) ([]domain.UserWorkspaceMembership, error) {
	var exists bool
	if err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id = $1)`, userID).Scan(&exists); err != nil {
		return nil, fmt.Errorf("erro ao verificar usuário: %w", err)
	}
	if !exists {
		return nil, domain.ErrNotFound
	}

	rows, err := r.pool.Query(ctx, `
		SELECT wm.workspace_id::text, w.name, w.slug, wm.role, wm.created_at
		FROM workspace_members wm
		INNER JOIN workspaces w ON w.id = wm.workspace_id
		WHERE wm.user_id = $1
		ORDER BY w.name ASC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("erro ao listar workspaces do usuário: %w", err)
	}
	defer rows.Close()

	memberships := make([]domain.UserWorkspaceMembership, 0)
	for rows.Next() {
		var m domain.UserWorkspaceMembership
		if err := rows.Scan(&m.WorkspaceID, &m.WorkspaceName, &m.WorkspaceSlug, &m.Role, &m.CreatedAt); err != nil {
			return nil, fmt.Errorf("erro ao ler vínculo do usuário: %w", err)
		}
		memberships = append(memberships, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("erro ao iterar vínculos do usuário: %w", err)
	}
	return memberships, nil
}

// AddUserToWorkspace vincula um usuário a um workspace com o papel informado.
func (r *PostgresAdminRepository) AddUserToWorkspace(ctx context.Context, userID, workspaceID, role string) (*domain.UserWorkspaceMembership, error) {
	var m domain.UserWorkspaceMembership
	err := r.pool.QueryRow(ctx, `
		INSERT INTO workspace_members (workspace_id, user_id, role)
		VALUES ($1, $2, $3)
		RETURNING
			workspace_id::text,
			(SELECT name FROM workspaces WHERE id = workspace_members.workspace_id),
			(SELECT slug FROM workspaces WHERE id = workspace_members.workspace_id),
			role,
			created_at
	`, workspaceID, userID, role).Scan(&m.WorkspaceID, &m.WorkspaceName, &m.WorkspaceSlug, &m.Role, &m.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			switch pgErr.Code {
			case "23505":
				return nil, fmt.Errorf("%w: usuário já vinculado a este workspace", domain.ErrConflict)
			case "23503":
				return nil, domain.ErrNotFound
			}
		}
		return nil, fmt.Errorf("erro ao adicionar usuário ao workspace: %w", err)
	}
	return &m, nil
}

// UpdateUserWorkspaceRole altera o papel de um usuário em um workspace.
func (r *PostgresAdminRepository) UpdateUserWorkspaceRole(ctx context.Context, userID, workspaceID, role string) (*domain.UserWorkspaceMembership, error) {
	var m domain.UserWorkspaceMembership
	err := r.pool.QueryRow(ctx, `
		UPDATE workspace_members
		SET role = $1, updated_at = now()
		WHERE workspace_id = $2 AND user_id = $3
		RETURNING
			workspace_id::text,
			(SELECT name FROM workspaces WHERE id = workspace_members.workspace_id),
			(SELECT slug FROM workspaces WHERE id = workspace_members.workspace_id),
			role,
			created_at
	`, role, workspaceID, userID).Scan(&m.WorkspaceID, &m.WorkspaceName, &m.WorkspaceSlug, &m.Role, &m.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("erro ao atualizar papel do usuário no workspace: %w", err)
	}
	return &m, nil
}

// RemoveUserFromWorkspace remove o vínculo de um usuário em um workspace, protegendo o último Administrador quando force=false.
func (r *PostgresAdminRepository) RemoveUserFromWorkspace(ctx context.Context, userID, workspaceID string, force bool) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("erro ao iniciar transação: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `
		SELECT user_id::text, role
		FROM workspace_members
		WHERE workspace_id = $1
		FOR UPDATE
	`, workspaceID)
	if err != nil {
		return fmt.Errorf("erro ao consultar membros do workspace: %w", err)
	}

	var targetRole string
	var adminCount int
	var found bool
	for rows.Next() {
		var uid, role string
		if err := rows.Scan(&uid, &role); err != nil {
			rows.Close()
			return fmt.Errorf("erro ao ler membro: %w", err)
		}
		if role == "Administrador" {
			adminCount++
		}
		if uid == userID {
			targetRole = role
			found = true
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("erro ao iterar membros: %w", err)
	}
	if !found {
		return domain.ErrNotFound
	}
	if targetRole == "Administrador" && adminCount <= 1 && !force {
		return domain.ErrLastWorkspaceAdmin
	}

	if _, err := tx.Exec(ctx, `
		DELETE FROM workspace_members
		WHERE workspace_id = $1 AND user_id = $2
	`, workspaceID, userID); err != nil {
		return fmt.Errorf("erro ao remover vínculo: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE sessions
		SET active_workspace_id = NULL
		WHERE user_id = $1 AND active_workspace_id = $2
	`, userID, workspaceID); err != nil {
		return fmt.Errorf("erro ao limpar workspace ativo da sessão: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("erro ao confirmar remoção de vínculo: %w", err)
	}
	return nil
}

// ListQuotas lista todos os workspaces com consumo atual, limites e status de saúde da cota.
func (r *PostgresAdminRepository) ListQuotas(ctx context.Context) ([]domain.AdminQuotaItem, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT
			w.id::text,
			w.name,
			w.slug,
			w.status,
			(SELECT COUNT(*) FROM documents d WHERE d.workspace_id = w.id AND d.deleted_at IS NULL) AS docs_count,
			COALESCE(wq.documents_limit, w.max_documents, 100) AS max_docs,
			(
				COALESCE((
					SELECT SUM(octet_length(dv.content))
					FROM document_versions dv
					INNER JOIN documents d ON d.id = dv.document_id AND d.workspace_id = dv.workspace_id
					WHERE dv.workspace_id = w.id AND d.deleted_at IS NULL
				), 0)
				+
				COALESCE((
					SELECT SUM(ij.size_bytes)
					FROM import_jobs ij
					LEFT JOIN documents d ON d.id = ij.document_id AND d.workspace_id = ij.workspace_id
					WHERE ij.workspace_id = w.id
					  AND (ij.document_id IS NULL OR d.deleted_at IS NULL)
					  AND ij.status <> 'erro'
				), 0)
			) AS storage_used_bytes,
			COALESCE(wq.storage_limit_bytes, 536870912) AS storage_limit_bytes
		FROM workspaces w
		LEFT JOIN workspace_quotas wq ON wq.workspace_id = w.id
		ORDER BY w.name ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("erro ao listar cotas: %w", err)
	}
	defer rows.Close()

	items := make([]domain.AdminQuotaItem, 0)
	for rows.Next() {
		var q domain.AdminQuotaItem
		if err := rows.Scan(
			&q.WorkspaceID,
			&q.WorkspaceName,
			&q.WorkspaceSlug,
			&q.Status,
			&q.DocumentsCount,
			&q.MaxDocuments,
			&q.StorageUsedBytes,
			&q.StorageLimitBytes,
		); err != nil {
			return nil, fmt.Errorf("erro ao ler cota: %w", err)
		}
		computeQuotaHealth(&q)
		items = append(items, q)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("erro ao iterar cotas: %w", err)
	}
	return items, nil
}

// UpdateQuota atualiza atomicamente workspaces.max_documents e workspace_quotas.documents_limit.
func (r *PostgresAdminRepository) UpdateQuota(ctx context.Context, workspaceID string, maxDocuments int64, storageLimitBytes *int64) (*domain.AdminQuotaItem, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("erro ao iniciar transação: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var currentStorageLimit int64 = domain.DefaultStorageLimitBytes
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(wq.storage_limit_bytes, $2)
		FROM workspaces w
		LEFT JOIN workspace_quotas wq ON wq.workspace_id = w.id
		WHERE w.id = $1
	`, workspaceID, domain.DefaultStorageLimitBytes).Scan(&currentStorageLimit); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("erro ao consultar workspace para cota: %w", err)
	}

	nextStorageLimit := currentStorageLimit
	if storageLimitBytes != nil && *storageLimitBytes > 0 {
		nextStorageLimit = *storageLimitBytes
	}

	if _, err := tx.Exec(ctx, `
		UPDATE workspaces
		SET max_documents = $1, updated_at = now()
		WHERE id = $2
	`, maxDocuments, workspaceID); err != nil {
		return nil, fmt.Errorf("erro ao atualizar max_documents do workspace: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO workspace_quotas (workspace_id, storage_limit_bytes, documents_limit)
		VALUES ($1, $2, $3)
		ON CONFLICT (workspace_id)
		DO UPDATE SET storage_limit_bytes = EXCLUDED.storage_limit_bytes,
		              documents_limit = EXCLUDED.documents_limit,
		              updated_at = now()
	`, workspaceID, nextStorageLimit, maxDocuments); err != nil {
		return nil, fmt.Errorf("erro ao sincronizar workspace_quotas: %w", err)
	}

	var q domain.AdminQuotaItem
	if err := tx.QueryRow(ctx, `
		SELECT
			w.id::text,
			w.name,
			w.slug,
			w.status,
			(SELECT COUNT(*) FROM documents d WHERE d.workspace_id = w.id AND d.deleted_at IS NULL),
			COALESCE(wq.documents_limit, w.max_documents, 100),
			(
				COALESCE((
					SELECT SUM(octet_length(dv.content))
					FROM document_versions dv
					INNER JOIN documents d ON d.id = dv.document_id AND d.workspace_id = dv.workspace_id
					WHERE dv.workspace_id = w.id AND d.deleted_at IS NULL
				), 0)
				+
				COALESCE((
					SELECT SUM(ij.size_bytes)
					FROM import_jobs ij
					LEFT JOIN documents d ON d.id = ij.document_id AND d.workspace_id = ij.workspace_id
					WHERE ij.workspace_id = w.id
					  AND (ij.document_id IS NULL OR d.deleted_at IS NULL)
					  AND ij.status <> 'erro'
				), 0)
			),
			COALESCE(wq.storage_limit_bytes, 536870912)
		FROM workspaces w
		LEFT JOIN workspace_quotas wq ON wq.workspace_id = w.id
		WHERE w.id = $1
	`, workspaceID).Scan(
		&q.WorkspaceID,
		&q.WorkspaceName,
		&q.WorkspaceSlug,
		&q.Status,
		&q.DocumentsCount,
		&q.MaxDocuments,
		&q.StorageUsedBytes,
		&q.StorageLimitBytes,
	); err != nil {
		return nil, fmt.Errorf("erro ao ler cota atualizada: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("erro ao confirmar atualização de cota: %w", err)
	}

	computeQuotaHealth(&q)
	return &q, nil
}

// ListWorkspaces lista todos os workspaces globais com filtros opcionais.
func (r *PostgresAdminRepository) ListWorkspaces(ctx context.Context, filter domain.ListWorkspacesFilter) ([]domain.AdminWorkspace, error) {
	conditions := make([]string, 0, 2)
	args := make([]any, 0, 2)
	argIdx := 1

	if q := strings.TrimSpace(filter.Query); q != "" {
		conditions = append(conditions, fmt.Sprintf("(w.name ILIKE $%d OR w.slug ILIKE $%d OR w.description ILIKE $%d)", argIdx, argIdx, argIdx))
		args = append(args, "%"+q+"%")
		argIdx++
	}
	if st := strings.TrimSpace(filter.Status); st != "" {
		conditions = append(conditions, fmt.Sprintf("w.status = $%d", argIdx))
		args = append(args, st)
		argIdx++
	}

	whereClause := ""
	if len(conditions) > 0 {
		whereClause = "WHERE " + strings.Join(conditions, " AND ")
	}

	query := fmt.Sprintf(`
		SELECT
			w.id::text,
			w.name,
			w.slug,
			w.description,
			w.status,
			w.owner_user_id::text,
			(SELECT COUNT(*) FROM workspace_members wm WHERE wm.workspace_id = w.id) AS members_count,
			(SELECT COUNT(*) FROM documents d WHERE d.workspace_id = w.id AND d.deleted_at IS NULL) AS documents_count,
			COALESCE(wq.documents_limit, w.max_documents, 100) AS max_documents,
			w.created_at
		FROM workspaces w
		LEFT JOIN workspace_quotas wq ON wq.workspace_id = w.id
		%s
		ORDER BY w.created_at DESC
	`, whereClause)

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("erro ao listar workspaces globais: %w", err)
	}
	defer rows.Close()

	list := make([]domain.AdminWorkspace, 0)
	for rows.Next() {
		var w domain.AdminWorkspace
		if err := rows.Scan(
			&w.ID,
			&w.Name,
			&w.Slug,
			&w.Description,
			&w.Status,
			&w.OwnerUserID,
			&w.MembersCount,
			&w.DocumentsCount,
			&w.MaxDocuments,
			&w.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("erro ao ler workspace global: %w", err)
		}
		list = append(list, w)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("erro ao iterar workspaces globais: %w", err)
	}
	return list, nil
}

// GetWorkspaceByID retorna os metadados administrativos de um workspace.
func (r *PostgresAdminRepository) GetWorkspaceByID(ctx context.Context, workspaceID string) (*domain.AdminWorkspace, error) {
	var w domain.AdminWorkspace
	err := r.pool.QueryRow(ctx, `
		SELECT
			w.id::text,
			w.name,
			w.slug,
			w.description,
			w.status,
			w.owner_user_id::text,
			(SELECT COUNT(*) FROM workspace_members wm WHERE wm.workspace_id = w.id),
			(SELECT COUNT(*) FROM documents d WHERE d.workspace_id = w.id AND d.deleted_at IS NULL),
			COALESCE(wq.documents_limit, w.max_documents, 100),
			w.created_at
		FROM workspaces w
		LEFT JOIN workspace_quotas wq ON wq.workspace_id = w.id
		WHERE w.id = $1
	`, workspaceID).Scan(
		&w.ID,
		&w.Name,
		&w.Slug,
		&w.Description,
		&w.Status,
		&w.OwnerUserID,
		&w.MembersCount,
		&w.DocumentsCount,
		&w.MaxDocuments,
		&w.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("erro ao consultar workspace: %w", err)
	}
	return &w, nil
}

// CreateWorkspace cria um novo workspace global, vincula o owner como Administrador e cria a linha de quota.
func (r *PostgresAdminRepository) CreateWorkspace(ctx context.Context, name, slug, description string, maxDocuments int64, ownerUserID string) (*domain.AdminWorkspace, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("erro ao iniciar transação: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var w domain.AdminWorkspace
	err = tx.QueryRow(ctx, `
		INSERT INTO workspaces (name, slug, description, max_documents, status, is_personal, owner_user_id)
		VALUES ($1, $2, $3, $4, 'active', false, $5)
		RETURNING id::text, name, slug, description, status, owner_user_id::text, max_documents, created_at
	`, name, slug, description, maxDocuments, ownerUserID).Scan(
		&w.ID,
		&w.Name,
		&w.Slug,
		&w.Description,
		&w.Status,
		&w.OwnerUserID,
		&w.MaxDocuments,
		&w.CreatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			switch pgErr.Code {
			case "23505":
				return nil, fmt.Errorf("%w: slug de workspace já em uso", domain.ErrConflict)
			case "23503":
				return nil, fmt.Errorf("%w: proprietário não encontrado", domain.ErrValidation)
			}
		}
		return nil, fmt.Errorf("erro ao criar workspace: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO workspace_members (workspace_id, user_id, role)
		VALUES ($1, $2, 'Administrador')
		ON CONFLICT (workspace_id, user_id) DO NOTHING
	`, w.ID, ownerUserID); err != nil {
		return nil, fmt.Errorf("erro ao vincular proprietário do workspace: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO workspace_quotas (workspace_id, documents_limit)
		VALUES ($1, $2)
		ON CONFLICT (workspace_id) DO UPDATE SET documents_limit = EXCLUDED.documents_limit, updated_at = now()
	`, w.ID, maxDocuments); err != nil {
		return nil, fmt.Errorf("erro ao inicializar quota do workspace: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("erro ao confirmar criação de workspace: %w", err)
	}

	w.MembersCount = 1
	w.DocumentsCount = 0
	return &w, nil
}

// UpdateWorkspace atualiza metadados, cota e status opcional de um workspace em transação.
func (r *PostgresAdminRepository) UpdateWorkspace(ctx context.Context, workspaceID string, input domain.UpdateAdminWorkspaceInput) (*domain.AdminWorkspace, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("erro ao iniciar transação: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var currentName, currentDesc, currentStatus string
	var currentMax int64
	if err := tx.QueryRow(ctx, `
		SELECT name, description, status, max_documents
		FROM workspaces
		WHERE id = $1
		FOR UPDATE
	`, workspaceID).Scan(&currentName, &currentDesc, &currentStatus, &currentMax); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("erro ao consultar workspace para edição: %w", err)
	}

	if input.Name != nil {
		currentName = strings.TrimSpace(*input.Name)
	}
	if input.Description != nil {
		currentDesc = strings.TrimSpace(*input.Description)
	}
	if input.Status != nil {
		currentStatus = strings.TrimSpace(*input.Status)
	}
	if input.MaxDocuments != nil {
		currentMax = *input.MaxDocuments
	}

	if _, err := tx.Exec(ctx, `
		UPDATE workspaces
		SET name = $1, description = $2, status = $3, max_documents = $4, updated_at = now()
		WHERE id = $5
	`, currentName, currentDesc, currentStatus, currentMax, workspaceID); err != nil {
		return nil, fmt.Errorf("erro ao atualizar workspace: %w", err)
	}

	if input.MaxDocuments != nil {
		if _, err := tx.Exec(ctx, `
			INSERT INTO workspace_quotas (workspace_id, documents_limit)
			VALUES ($1, $2)
			ON CONFLICT (workspace_id) DO UPDATE SET documents_limit = EXCLUDED.documents_limit, updated_at = now()
		`, workspaceID, currentMax); err != nil {
			return nil, fmt.Errorf("erro ao sincronizar cota do workspace: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("erro ao confirmar edição do workspace: %w", err)
	}
	return r.GetWorkspaceByID(ctx, workspaceID)
}

// UpdateWorkspaceStatus altera o status (active|suspended) de um workspace.
func (r *PostgresAdminRepository) UpdateWorkspaceStatus(ctx context.Context, workspaceID, status string) (*domain.AdminWorkspace, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE workspaces
		SET status = $1, updated_at = now()
		WHERE id = $2
	`, status, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("erro ao atualizar status do workspace: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return nil, domain.ErrNotFound
	}
	return r.GetWorkspaceByID(ctx, workspaceID)
}

// GetWorkspaceImpact retorna o resumo quantitativo de impacto antes da exclusão de um workspace.
func (r *PostgresAdminRepository) GetWorkspaceImpact(ctx context.Context, workspaceID string) (*domain.WorkspaceImpact, error) {
	var imp domain.WorkspaceImpact
	err := r.pool.QueryRow(ctx, `
		SELECT
			w.id::text,
			w.name,
			(SELECT COUNT(*) FROM documents d WHERE d.workspace_id = w.id AND d.deleted_at IS NULL),
			(SELECT COUNT(*) FROM workspace_members wm WHERE wm.workspace_id = w.id),
			(SELECT COUNT(*) FROM api_keys ak WHERE ak.workspace_id = w.id AND ak.revoked_at IS NULL AND (ak.expires_at IS NULL OR ak.expires_at > now())),
			(SELECT COUNT(*) FROM mcp_tokens mt WHERE mt.workspace_id = w.id AND mt.revoked_at IS NULL AND (mt.expires_at IS NULL OR mt.expires_at > now()))
		FROM workspaces w
		WHERE w.id = $1
	`, workspaceID).Scan(
		&imp.WorkspaceID,
		&imp.WorkspaceName,
		&imp.DocumentsCount,
		&imp.MembersCount,
		&imp.ActiveAPIKeysCount,
		&imp.ActiveMCPTokensCount,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("erro ao calcular impacto de exclusão do workspace: %w", err)
	}
	return &imp, nil
}

// ListWorkspaceMembers lista todos os usuários vinculados a um workspace específico.
func (r *PostgresAdminRepository) ListWorkspaceMembers(ctx context.Context, workspaceID string) ([]domain.WorkspaceMemberItem, error) {
	var exists bool
	if err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM workspaces WHERE id = $1)`, workspaceID).Scan(&exists); err != nil {
		return nil, fmt.Errorf("erro ao verificar workspace: %w", err)
	}
	if !exists {
		return nil, domain.ErrNotFound
	}

	rows, err := r.pool.Query(ctx, `
		SELECT wm.user_id::text, u.name, u.email, wm.role, wm.created_at
		FROM workspace_members wm
		INNER JOIN users u ON u.id = wm.user_id
		WHERE wm.workspace_id = $1
		ORDER BY wm.created_at ASC
	`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("erro ao listar membros do workspace: %w", err)
	}
	defer rows.Close()

	items := make([]domain.WorkspaceMemberItem, 0)
	for rows.Next() {
		var item domain.WorkspaceMemberItem
		if err := rows.Scan(&item.UserID, &item.Name, &item.Email, &item.Role, &item.CreatedAt); err != nil {
			return nil, fmt.Errorf("erro ao ler membro do workspace: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("erro ao iterar membros do workspace: %w", err)
	}
	return items, nil
}

// DeleteWorkspace exclui definitivamente o workspace (e suas dependências em cascata).
func (r *PostgresAdminRepository) DeleteWorkspace(ctx context.Context, workspaceID string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM workspaces WHERE id = $1`, workspaceID)
	if err != nil {
		return fmt.Errorf("erro ao excluir workspace: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// ListConnections consolida API Keys REST e Tokens MCP globais com prefixos mascarados.
func (r *PostgresAdminRepository) ListConnections(ctx context.Context, filter domain.ListConnectionsFilter) ([]domain.AdminConnection, error) {
	now := time.Now().UTC()
	results := make([]domain.AdminConnection, 0)

	wantAPIKey := filter.Type == "" || filter.Type == domain.ConnectionTypeAPIKey
	wantMCP := filter.Type == "" || filter.Type == domain.ConnectionTypeMCPToken

	if wantAPIKey {
		rows, err := r.pool.Query(ctx, `
			SELECT
				ak.id::text,
				ak.name,
				ak.key_prefix,
				ak.workspace_id::text,
				w.name,
				ak.scopes,
				ak.read_only,
				u.email,
				ak.created_at,
				ak.last_used_at,
				ak.expires_at,
				ak.revoked_at
			FROM api_keys ak
			INNER JOIN workspaces w ON w.id = ak.workspace_id
			INNER JOIN users u ON u.id = ak.created_by_user_id
			WHERE ($1 = '' OR ak.workspace_id::text = $1)
			ORDER BY ak.created_at DESC
		`, strings.TrimSpace(filter.WorkspaceID))
		if err != nil {
			return nil, fmt.Errorf("erro ao listar API Keys: %w", err)
		}
		for rows.Next() {
			var c domain.AdminConnection
			var prefix string
			var rawScopes []byte
			if err := rows.Scan(
				&c.ID, &c.Name, &prefix, &c.WorkspaceID, &c.WorkspaceName,
				&rawScopes, &c.ReadOnly, &c.CreatorEmail, &c.CreatedAt,
				&c.LastUsedAt, &c.ExpiresAt, &c.RevokedAt,
			); err != nil {
				rows.Close()
				return nil, fmt.Errorf("erro ao ler API Key: %w", err)
			}
			c.Type = domain.ConnectionTypeAPIKey
			c.PrefixMasked = maskPrefix(prefix)
			c.Scopes = parseScopesJSON(rawScopes)
			c.Status = computeConnectionStatus(c.RevokedAt, c.ExpiresAt, now)
			if matchesConnectionFilter(c, filter) {
				results = append(results, c)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("erro ao iterar API Keys: %w", err)
		}
	}

	if wantMCP {
		rows, err := r.pool.Query(ctx, `
			SELECT
				mt.id::text,
				mt.name,
				mt.token_prefix,
				mt.workspace_id::text,
				w.name,
				mt.scopes,
				mt.read_only,
				u.email,
				mt.created_at,
				mt.last_used_at,
				mt.expires_at,
				mt.revoked_at
			FROM mcp_tokens mt
			INNER JOIN workspaces w ON w.id = mt.workspace_id
			INNER JOIN users u ON u.id = mt.user_id
			WHERE ($1 = '' OR mt.workspace_id::text = $1)
			ORDER BY mt.created_at DESC
		`, strings.TrimSpace(filter.WorkspaceID))
		if err != nil {
			return nil, fmt.Errorf("erro ao listar Tokens MCP: %w", err)
		}
		for rows.Next() {
			var c domain.AdminConnection
			var prefix string
			var rawScopes []byte
			if err := rows.Scan(
				&c.ID, &c.Name, &prefix, &c.WorkspaceID, &c.WorkspaceName,
				&rawScopes, &c.ReadOnly, &c.CreatorEmail, &c.CreatedAt,
				&c.LastUsedAt, &c.ExpiresAt, &c.RevokedAt,
			); err != nil {
				rows.Close()
				return nil, fmt.Errorf("erro ao ler Token MCP: %w", err)
			}
			c.Type = domain.ConnectionTypeMCPToken
			c.PrefixMasked = maskPrefix(prefix)
			c.Scopes = parseScopesJSON(rawScopes)
			c.Status = computeConnectionStatus(c.RevokedAt, c.ExpiresAt, now)
			if matchesConnectionFilter(c, filter) {
				results = append(results, c)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("erro ao iterar Tokens MCP: %w", err)
		}
	}

	sort.Slice(results, func(i, j int) bool {
		return results[i].CreatedAt.After(results[j].CreatedAt)
	})
	return results, nil
}

// CreateConnection persiste uma nova API Key ou Token MCP (apenas hash SHA-256).
func (r *PostgresAdminRepository) CreateConnection(ctx context.Context, params domain.CreateConnectionParams) (*domain.AdminConnection, error) {
	now := time.Now().UTC()
	if params.Type == domain.ConnectionTypeAPIKey {
		scopesJSON, err := json.Marshal(params.Scopes)
		if err != nil {
			return nil, fmt.Errorf("erro ao serializar escopos: %w", err)
		}
		creatorID := params.UserID
		if creatorID == "" {
			creatorID = params.ActorUserID
		}
		var c domain.AdminConnection
		var prefix string
		err = r.pool.QueryRow(ctx, `
			INSERT INTO api_keys (workspace_id, created_by_user_id, name, key_prefix, secret_hash, scopes, read_only, expires_at)
			VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7, $8)
			RETURNING
				id::text,
				name,
				key_prefix,
				workspace_id::text,
				(SELECT name FROM workspaces WHERE id = api_keys.workspace_id),
				read_only,
				(SELECT email FROM users WHERE id = api_keys.created_by_user_id),
				created_at,
				last_used_at,
				expires_at,
				revoked_at
		`, params.WorkspaceID, creatorID, params.Name, params.Prefix, params.SecretHash, string(scopesJSON), params.ReadOnly, params.ExpiresAt).Scan(
			&c.ID, &c.Name, &prefix, &c.WorkspaceID, &c.WorkspaceName,
			&c.ReadOnly, &c.CreatorEmail, &c.CreatedAt, &c.LastUsedAt, &c.ExpiresAt, &c.RevokedAt,
		)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23503" {
				return nil, fmt.Errorf("%w: workspace ou usuário informado não encontrado", domain.ErrNotFound)
			}
			return nil, fmt.Errorf("erro ao criar API Key: %w", err)
		}
		c.Type = domain.ConnectionTypeAPIKey
		c.PrefixMasked = maskPrefix(prefix)
		c.Scopes = params.Scopes
		c.Status = computeConnectionStatus(c.RevokedAt, c.ExpiresAt, now)
		return &c, nil
	}

	// Token MCP: exige vínculo válido (workspace_id, user_id) em workspace_members.
	targetUserID := params.UserID
	if targetUserID == "" {
		// Usa o ator se for membro do workspace; caso contrário, usa o owner do workspace.
		var isMember bool
		_ = r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM workspace_members WHERE workspace_id = $1 AND user_id = $2)`, params.WorkspaceID, params.ActorUserID).Scan(&isMember)
		if isMember {
			targetUserID = params.ActorUserID
		} else {
			if err := r.pool.QueryRow(ctx, `SELECT owner_user_id::text FROM workspaces WHERE id = $1`, params.WorkspaceID).Scan(&targetUserID); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return nil, domain.ErrNotFound
				}
				return nil, fmt.Errorf("erro ao resolver usuário do token MCP: %w", err)
			}
		}
	}

	scopesObj := map[string]any{
		"permissions": params.Scopes,
	}
	scopesJSON, err := json.Marshal(scopesObj)
	if err != nil {
		return nil, fmt.Errorf("erro ao serializar escopos MCP: %w", err)
	}

	var c domain.AdminConnection
	var prefix string
	err = r.pool.QueryRow(ctx, `
		INSERT INTO mcp_tokens (workspace_id, user_id, name, token_prefix, secret_hash, scopes, read_only, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7, $8)
		RETURNING
			id::text,
			name,
			token_prefix,
			workspace_id::text,
			(SELECT name FROM workspaces WHERE id = mcp_tokens.workspace_id),
			read_only,
			(SELECT email FROM users WHERE id = mcp_tokens.user_id),
			created_at,
			last_used_at,
			expires_at,
			revoked_at
	`, params.WorkspaceID, targetUserID, params.Name, params.Prefix, params.SecretHash, string(scopesJSON), params.ReadOnly, params.ExpiresAt).Scan(
		&c.ID, &c.Name, &prefix, &c.WorkspaceID, &c.WorkspaceName,
		&c.ReadOnly, &c.CreatorEmail, &c.CreatedAt, &c.LastUsedAt, &c.ExpiresAt, &c.RevokedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return nil, fmt.Errorf("%w: usuário deve ser membro do workspace para emitir Token MCP", domain.ErrValidation)
		}
		return nil, fmt.Errorf("erro ao criar Token MCP: %w", err)
	}
	c.Type = domain.ConnectionTypeMCPToken
	c.PrefixMasked = maskPrefix(prefix)
	c.Scopes = params.Scopes
	c.Status = computeConnectionStatus(c.RevokedAt, c.ExpiresAt, now)
	return &c, nil
}

// RevokeConnection revoga imediatamente uma API Key ou Token MCP.
func (r *PostgresAdminRepository) RevokeConnection(ctx context.Context, connType, connID string, revokedAt time.Time) (*domain.RevokeConnectionResult, error) {
	var query string
	switch connType {
	case domain.ConnectionTypeAPIKey:
		query = `UPDATE api_keys SET revoked_at = COALESCE(revoked_at, $1) WHERE id = $2 RETURNING revoked_at`
	case domain.ConnectionTypeMCPToken:
		query = `UPDATE mcp_tokens SET revoked_at = COALESCE(revoked_at, $1) WHERE id = $2 RETURNING revoked_at`
	default:
		return nil, fmt.Errorf("%w: tipo de conexão inválido", domain.ErrValidation)
	}

	var ts time.Time
	if err := r.pool.QueryRow(ctx, query, revokedAt, connID).Scan(&ts); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("erro ao revogar credencial: %w", err)
	}

	return &domain.RevokeConnectionResult{
		ID:        connID,
		Type:      connType,
		Status:    "revoked",
		RevokedAt: ts,
	}, nil
}

// GetUsabilityAnalytics consulta séries temporais diárias, totais e ranking por workspace.
func (r *PostgresAdminRepository) GetUsabilityAnalytics(ctx context.Context, filter domain.UsabilityFilter) (*domain.UsabilityAnalytics, error) {
	fromStr := filter.From.Format("2006-01-02")
	toStr := filter.To.Format("2006-01-02")
	wsFilter := strings.TrimSpace(filter.WorkspaceID)

	type dayAgg struct {
		created     int64
		ingested    int64
		searches    int64
		restCalls   int64
		mcpCalls    int64
		activeUsers int64
	}
	dailyMap := make(map[string]*dayAgg)

	rows, err := r.pool.Query(ctx, `
		SELECT
			metric_date::text,
			SUM(documents_created)::bigint,
			SUM(documents_ingested)::bigint,
			SUM(searches_count)::bigint,
			SUM(rest_calls_count)::bigint,
			SUM(mcp_calls_count)::bigint,
			SUM(active_users_count)::bigint
		FROM v_workspace_usage_daily
		WHERE metric_date >= $1::date
		  AND metric_date <= $2::date
		  AND ($3 = '' OR workspace_id::text = $3)
		GROUP BY metric_date
		ORDER BY metric_date ASC
	`, fromStr, toStr, wsFilter)
	if err != nil {
		return nil, fmt.Errorf("erro ao consultar séries de usabilidade: %w", err)
	}
	for rows.Next() {
		var d string
		var agg dayAgg
		if err := rows.Scan(&d, &agg.created, &agg.ingested, &agg.searches, &agg.restCalls, &agg.mcpCalls, &agg.activeUsers); err != nil {
			rows.Close()
			return nil, fmt.Errorf("erro ao ler série diária: %w", err)
		}
		if len(d) >= 10 {
			d = d[:10]
		}
		cp := agg
		dailyMap[d] = &cp
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("erro ao iterar séries diárias: %w", err)
	}

	var distinctActiveUsers int64
	if err := r.pool.QueryRow(ctx, `
		SELECT COUNT(DISTINCT actor_id)
		FROM audit_events
		WHERE actor_type = 'humano'
		  AND occurred_at >= $1::date
		  AND occurred_at < ($2::date + interval '1 day')
		  AND ($3 = '' OR workspace_id::text = $3)
	`, fromStr, toStr, wsFilter).Scan(&distinctActiveUsers); err != nil {
		return nil, fmt.Errorf("erro ao calcular usuários ativos no período: %w", err)
	}

	rankingRows, err := r.pool.Query(ctx, `
		SELECT
			w.id::text,
			w.name,
			(SELECT COUNT(*) FROM documents d WHERE d.workspace_id = w.id AND d.deleted_at IS NULL)::bigint AS documents_count,
			COALESCE(wq.documents_limit, w.max_documents, 100)::bigint AS max_documents,
			COALESCE(SUM(v.searches_count), 0)::bigint AS searches_count,
			COALESCE(SUM(v.rest_calls_count), 0)::bigint AS rest_calls,
			COALESCE(SUM(v.mcp_calls_count), 0)::bigint AS mcp_calls
		FROM workspaces w
		LEFT JOIN workspace_quotas wq ON wq.workspace_id = w.id
		LEFT JOIN v_workspace_usage_daily v
		       ON v.workspace_id = w.id
		      AND v.metric_date >= $1::date
		      AND v.metric_date <= $2::date
		WHERE ($3 = '' OR w.id::text = $3)
		GROUP BY w.id, w.name, w.max_documents, wq.documents_limit
		ORDER BY (COALESCE(SUM(v.searches_count), 0) + COALESCE(SUM(v.rest_calls_count), 0) + COALESCE(SUM(v.mcp_calls_count), 0)) DESC, documents_count DESC
		LIMIT 20
	`, fromStr, toStr, wsFilter)
	if err != nil {
		return nil, fmt.Errorf("erro ao consultar ranking de workspaces: %w", err)
	}
	ranking := make([]domain.WorkspaceRankingItem, 0)
	for rankingRows.Next() {
		var item domain.WorkspaceRankingItem
		if err := rankingRows.Scan(
			&item.WorkspaceID,
			&item.WorkspaceName,
			&item.DocumentsCount,
			&item.MaxDocuments,
			&item.SearchesCount,
			&item.RESTCalls,
			&item.MCPCalls,
		); err != nil {
			rankingRows.Close()
			return nil, fmt.Errorf("erro ao ler ranking de workspace: %w", err)
		}
		ranking = append(ranking, item)
	}
	rankingRows.Close()
	if err := rankingRows.Err(); err != nil {
		return nil, fmt.Errorf("erro ao iterar ranking de workspaces: %w", err)
	}

	docsSeries := make([]domain.DocumentsDailyPoint, 0)
	searchesSeries := make([]domain.SearchesDailyPoint, 0)
	integrationsSeries := make([]domain.IntegrationsDailyPoint, 0)
	activeUsersSeries := make([]domain.ActiveUsersDailyPoint, 0)

	var summary domain.UsabilitySummary
	summary.ActiveUsers = distinctActiveUsers

	for cur := filter.From; !cur.After(filter.To); cur = cur.AddDate(0, 0, 1) {
		key := cur.Format("2006-01-02")
		agg := dailyMap[key]
		if agg == nil {
			agg = &dayAgg{}
		}
		docsSeries = append(docsSeries, domain.DocumentsDailyPoint{
			Date:     key,
			Created:  agg.created,
			Ingested: agg.ingested,
		})
		searchesSeries = append(searchesSeries, domain.SearchesDailyPoint{
			Date:  key,
			Count: agg.searches,
		})
		integrationsSeries = append(integrationsSeries, domain.IntegrationsDailyPoint{
			Date:      key,
			RESTCalls: agg.restCalls,
			MCPCalls:  agg.mcpCalls,
		})
		activeUsersSeries = append(activeUsersSeries, domain.ActiveUsersDailyPoint{
			Date:        key,
			ActiveUsers: agg.activeUsers,
		})

		summary.DocumentsCreated += agg.created
		summary.DocumentsIngested += agg.ingested
		summary.Searches += agg.searches
		summary.RESTCalls += agg.restCalls
		summary.MCPCalls += agg.mcpCalls
	}

	var wsPtr *string
	if wsFilter != "" {
		wsPtr = &wsFilter
	}

	return &domain.UsabilityAnalytics{
		From:        fromStr,
		To:          toStr,
		WorkspaceID: wsPtr,
		Summary:     summary,
		Series: domain.UsabilitySeries{
			DocumentsDaily:    docsSeries,
			SearchesDaily:     searchesSeries,
			IntegrationsDaily: integrationsSeries,
			ActiveUsersDaily:  activeUsersSeries,
		},
		WorkspaceRanking: ranking,
	}, nil
}

func computeQuotaHealth(q *domain.AdminQuotaItem) {
	if q.MaxDocuments > 0 {
		q.DocumentsPercent = math.Round((float64(q.DocumentsCount)/float64(q.MaxDocuments))*10000) / 100
	}
	switch {
	case q.MaxDocuments > 0 && q.DocumentsCount >= q.MaxDocuments:
		q.HealthStatus = "blocked"
	case q.DocumentsPercent >= 80.0:
		q.HealthStatus = "warning"
	default:
		q.HealthStatus = "normal"
	}
}

func maskPrefix(prefix string) string {
	trimmed := strings.TrimSpace(prefix)
	if trimmed == "" {
		return ""
	}
	if strings.HasSuffix(trimmed, "...") {
		return trimmed
	}
	return trimmed + "..."
}

func computeConnectionStatus(revokedAt, expiresAt *time.Time, now time.Time) string {
	if revokedAt != nil {
		return "revoked"
	}
	if expiresAt != nil && !expiresAt.After(now) {
		return "expired"
	}
	return "active"
}

func parseScopesJSON(raw []byte) []string {
	if len(raw) == 0 {
		return []string{}
	}
	var arr []string
	if err := json.Unmarshal(raw, &arr); err == nil {
		if arr == nil {
			return []string{}
		}
		return arr
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err == nil {
		if perms, ok := obj["permissions"].([]any); ok {
			out := make([]string, 0, len(perms))
			for _, p := range perms {
				if s, ok := p.(string); ok && strings.TrimSpace(s) != "" {
					out = append(out, strings.TrimSpace(s))
				}
			}
			return out
		}
		out := make([]string, 0, len(obj))
		for k := range obj {
			out = append(out, k)
		}
		sort.Strings(out)
		return out
	}
	return []string{}
}

func matchesConnectionFilter(c domain.AdminConnection, f domain.ListConnectionsFilter) bool {
	if st := strings.TrimSpace(f.Status); st != "" && c.Status != st {
		return false
	}
	if sc := strings.TrimSpace(f.Scope); sc != "" {
		found := false
		for _, item := range c.Scopes {
			if strings.EqualFold(item, sc) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func (r *PostgresAdminRepository) ListWebhooks(ctx context.Context, filter domain.ListAdminWebhooksFilter) ([]domain.AdminWebhook, error) {
	where := make([]string, 0, 2)
	args := make([]any, 0, 2)
	idx := 1

	if wsID := strings.TrimSpace(filter.WorkspaceID); wsID != "" {
		where = append(where, fmt.Sprintf("w.workspace_id = $%d::uuid", idx))
		args = append(args, wsID)
		idx++
	}
	if filter.Active != nil {
		where = append(where, fmt.Sprintf("w.is_active = $%d", idx))
		args = append(args, *filter.Active)
		idx++
	}

	clause := ""
	if len(where) > 0 {
		clause = "WHERE " + strings.Join(where, " AND ")
	}

	query := fmt.Sprintf(`
		SELECT w.id::text, w.workspace_id::text, ws.name, w.name, w.target_url,
		       w.secret_prefix, w.events, w.is_active,
		       ld.status_code, ld.delivered_at, w.created_at
		FROM webhooks w
		INNER JOIN workspaces ws ON ws.id = w.workspace_id
		LEFT JOIN LATERAL (
			SELECT status_code, delivered_at
			FROM webhook_deliveries
			WHERE webhook_id = w.id
			ORDER BY delivered_at DESC
			LIMIT 1
		) ld ON true
		%s
		ORDER BY w.created_at DESC
	`, clause)

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("erro ao listar webhooks globais: %w", err)
	}
	defer rows.Close()

	out := make([]domain.AdminWebhook, 0)
	for rows.Next() {
		var item domain.AdminWebhook
		if err := rows.Scan(
			&item.ID, &item.WorkspaceID, &item.WorkspaceName, &item.Name, &item.TargetURL,
			&item.SecretPrefix, &item.Events, &item.IsActive,
			&item.LastDeliveryStatus, &item.LastDeliveredAt, &item.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("erro ao ler webhook global: %w", err)
		}
		if item.Events == nil {
			item.Events = []string{}
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (r *PostgresAdminRepository) UpdateWebhook(ctx context.Context, webhookID string, input domain.UpdateAdminWebhookInput) (*domain.AdminWebhook, error) {
	sets := make([]string, 0, 2)
	args := make([]any, 0, 3)
	idx := 1

	if input.Name != nil {
		sets = append(sets, fmt.Sprintf("name = $%d", idx))
		args = append(args, strings.TrimSpace(*input.Name))
		idx++
	}
	if input.IsActive != nil {
		sets = append(sets, fmt.Sprintf("is_active = $%d", idx))
		args = append(args, *input.IsActive)
		idx++
	}
	if len(sets) == 0 {
		return nil, fmt.Errorf("%w: nenhum campo para atualizar", domain.ErrValidation)
	}

	args = append(args, webhookID)
	query := fmt.Sprintf(`
		UPDATE webhooks w
		SET %s
		FROM workspaces ws
		WHERE w.id = $%d::uuid AND ws.id = w.workspace_id
		RETURNING w.id::text, w.workspace_id::text, ws.name, w.name, w.target_url,
		          w.secret_prefix, w.events, w.is_active, w.created_at
	`, strings.Join(sets, ", "), idx)

	var item domain.AdminWebhook
	err := r.pool.QueryRow(ctx, query, args...).Scan(
		&item.ID, &item.WorkspaceID, &item.WorkspaceName, &item.Name, &item.TargetURL,
		&item.SecretPrefix, &item.Events, &item.IsActive, &item.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("erro ao atualizar webhook global: %w", err)
	}
	if item.Events == nil {
		item.Events = []string{}
	}
	return &item, nil
}

func (r *PostgresAdminRepository) DeleteWebhook(ctx context.Context, webhookID string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM webhooks WHERE id = $1::uuid`, webhookID)
	if err != nil {
		return fmt.Errorf("erro ao remover webhook global: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *PostgresAdminRepository) ListWebhookDeliveries(ctx context.Context, webhookID string, limit int) ([]domain.AdminWebhookDelivery, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id::text, webhook_id::text, workspace_id::text, event_type, status_code, attempt, duration_ms, error_message, delivered_at
		FROM webhook_deliveries
		WHERE webhook_id = $1::uuid
		ORDER BY delivered_at DESC
		LIMIT $2
	`, webhookID, limit)
	if err != nil {
		return nil, fmt.Errorf("erro ao listar entregas de webhook global: %w", err)
	}
	defer rows.Close()

	out := make([]domain.AdminWebhookDelivery, 0)
	for rows.Next() {
		var d domain.AdminWebhookDelivery
		if err := rows.Scan(&d.ID, &d.WebhookID, &d.WorkspaceID, &d.EventType, &d.StatusCode, &d.Attempt, &d.DurationMs, &d.ErrorMessage, &d.DeliveredAt); err != nil {
			return nil, fmt.Errorf("erro ao ler entrega de webhook: %w", err)
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// computeImportBatchStatus calcula o status consolidado do lote seguindo a tabela de decisão única.
func computeImportBatchStatus(statuses []string) string {
	if len(statuses) == 0 {
		return domain.ImportStatusCompleted
	}

	allCompleted := true
	allError := true
	allCancelled := true

	for _, st := range statuses {
		if st == domain.ImportStatusPending || st == domain.ImportStatusProcessing {
			return domain.ImportStatusProcessing
		}
		if st != domain.ImportStatusCompleted {
			allCompleted = false
		}
		if st != domain.ImportStatusError {
			allError = false
		}
		if st != domain.ImportStatusCancelled {
			allCancelled = false
		}
	}

	switch {
	case allCompleted:
		return domain.ImportStatusCompleted
	case allError:
		return domain.ImportStatusError
	case allCancelled:
		return domain.ImportStatusCancelled
	default:
		return domain.ImportBatchStatusCompletedWithErrors
	}
}

const adminImportSelectColumns = `
	ij.id::text,
	ij.batch_id::text,
	ij.workspace_id::text,
	w.name,
	ij.notebook_id::text,
	n.name,
	ib.created_by::text,
	u.name,
	u.email,
	ij.document_id::text,
	ij.filename,
	ij.extension,
	ij.size_bytes,
	ij.storage_key,
	ij.status,
	ij.error_message,
	ij.attempts,
	ij.created_at,
	ij.updated_at
`

const adminImportFromJoins = `
	FROM import_jobs ij
	INNER JOIN import_batches ib ON ib.id = ij.batch_id AND ib.workspace_id = ij.workspace_id
	INNER JOIN users u ON u.id = ib.created_by
	INNER JOIN workspaces w ON w.id = ij.workspace_id
	INNER JOIN notebooks n ON n.id = ij.notebook_id AND n.workspace_id = ij.workspace_id
`

func scanAdminImportJob(row pgx.Row) (domain.AdminImportJob, error) {
	var job domain.AdminImportJob
	err := row.Scan(
		&job.ID,
		&job.BatchID,
		&job.WorkspaceID,
		&job.WorkspaceName,
		&job.NotebookID,
		&job.NotebookName,
		&job.OwnerID,
		&job.OwnerName,
		&job.OwnerEmail,
		&job.DocumentID,
		&job.Filename,
		&job.Extension,
		&job.SizeBytes,
		&job.StorageKey,
		&job.Status,
		&job.ErrorMessage,
		&job.Attempts,
		&job.CreatedAt,
		&job.UpdatedAt,
	)
	return job, err
}

// ListAdminImports lista jobs de importação de todos os workspaces com dados do dono, filtros e paginação.
func (r *PostgresAdminRepository) ListAdminImports(ctx context.Context, filter domain.ListAdminImportsFilter) (*domain.AdminImportList, error) {
	conditions := make([]string, 0, 3)
	args := make([]any, 0, 5)
	argIdx := 1

	if wsID := strings.TrimSpace(filter.WorkspaceID); wsID != "" {
		conditions = append(conditions, fmt.Sprintf("ij.workspace_id = $%d::uuid", argIdx))
		args = append(args, wsID)
		argIdx++
	}
	if st := strings.TrimSpace(filter.Status); st != "" {
		conditions = append(conditions, fmt.Sprintf("ij.status = $%d", argIdx))
		args = append(args, st)
		argIdx++
	}
	if q := strings.TrimSpace(filter.Query); q != "" {
		conditions = append(conditions, fmt.Sprintf("(ij.filename ILIKE $%d OR u.name ILIKE $%d OR u.email ILIKE $%d)", argIdx, argIdx, argIdx))
		args = append(args, "%"+q+"%")
		argIdx++
	}

	whereClause := ""
	if len(conditions) > 0 {
		whereClause = "WHERE " + strings.Join(conditions, " AND ")
	}

	var total int
	countSQL := fmt.Sprintf(`SELECT COUNT(*) %s %s`, adminImportFromJoins, whereClause)
	if err := r.pool.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, fmt.Errorf("erro ao contar importações globais: %w", err)
	}

	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	} else if limit > 200 {
		limit = 200
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	listSQL := fmt.Sprintf(`
		SELECT %s
		%s
		%s
		ORDER BY ij.created_at DESC, ij.id DESC
		LIMIT $%d OFFSET $%d
	`, adminImportSelectColumns, adminImportFromJoins, whereClause, argIdx, argIdx+1)

	listArgs := append(append([]any{}, args...), limit, offset)
	rows, err := r.pool.Query(ctx, listSQL, listArgs...)
	if err != nil {
		return nil, fmt.Errorf("erro ao listar importações globais: %w", err)
	}
	defer rows.Close()

	items := make([]domain.AdminImportJob, 0)
	for rows.Next() {
		job, err := scanAdminImportJob(rows)
		if err != nil {
			return nil, fmt.Errorf("erro ao ler importação global: %w", err)
		}
		items = append(items, job)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("erro ao iterar importações globais: %w", err)
	}

	return &domain.AdminImportList{
		Imports: items,
		Total:   total,
	}, nil
}

// GetAdminImportJob retorna os detalhes completos de um job de importação pelo ID.
func (r *PostgresAdminRepository) GetAdminImportJob(ctx context.Context, jobID string) (*domain.AdminImportJob, error) {
	query := fmt.Sprintf(`
		SELECT %s
		%s
		WHERE ij.id = $1::uuid
	`, adminImportSelectColumns, adminImportFromJoins)

	job, err := scanAdminImportJob(r.pool.QueryRow(ctx, query, jobID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("erro ao consultar importação: %w", err)
	}
	return &job, nil
}

// CancelAdminImportJob cancela um job pendente ou em processamento e recalcula o status do lote na mesma transação.
func (r *PostgresAdminRepository) CancelAdminImportJob(ctx context.Context, jobID string) (*domain.CancelAdminImportResult, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("erro ao iniciar transação de cancelamento: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var currentStatus, batchID, workspaceID string
	err = tx.QueryRow(ctx, `
		SELECT status, batch_id::text, workspace_id::text
		FROM import_jobs
		WHERE id = $1::uuid
		FOR UPDATE
	`, jobID).Scan(&currentStatus, &batchID, &workspaceID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("erro ao bloquear job de importação: %w", err)
	}

	if currentStatus != domain.ImportStatusPending && currentStatus != domain.ImportStatusProcessing {
		return nil, fmt.Errorf("%w: somente importações pendentes ou em processamento podem ser canceladas", domain.ErrConflict)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE import_jobs
		SET status = $1, error_message = $2, updated_at = now()
		WHERE id = $3::uuid
	`, domain.ImportStatusCancelled, domain.ImportCancelledByAdminMsg, jobID); err != nil {
		return nil, fmt.Errorf("erro ao cancelar job de importação: %w", err)
	}

	statuses, err := listBatchJobStatusesTx(ctx, tx, batchID, workspaceID)
	if err != nil {
		return nil, err
	}
	batchStatus := computeImportBatchStatus(statuses)

	if _, err := tx.Exec(ctx, `
		UPDATE import_batches
		SET status = $1, total_items = $2, updated_at = now()
		WHERE id = $3::uuid AND workspace_id = $4::uuid
	`, batchStatus, len(statuses), batchID, workspaceID); err != nil {
		return nil, fmt.Errorf("erro ao recalcular status do lote de importação: %w", err)
	}

	selectJobSQL := fmt.Sprintf(`
		SELECT %s
		%s
		WHERE ij.id = $1::uuid
	`, adminImportSelectColumns, adminImportFromJoins)
	job, err := scanAdminImportJob(tx.QueryRow(ctx, selectJobSQL, jobID))
	if err != nil {
		return nil, fmt.Errorf("erro ao recarregar job cancelado: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("erro ao confirmar cancelamento da importação: %w", err)
	}

	return &domain.CancelAdminImportResult{
		Job:         job,
		BatchStatus: batchStatus,
	}, nil
}

// DeleteAdminImportJob remove o job de importação e recalcula ou remove o lote pai na mesma transação.
func (r *PostgresAdminRepository) DeleteAdminImportJob(ctx context.Context, jobID string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("erro ao iniciar transação de exclusão: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var currentStatus, batchID, workspaceID string
	err = tx.QueryRow(ctx, `
		SELECT status, batch_id::text, workspace_id::text
		FROM import_jobs
		WHERE id = $1::uuid
		FOR UPDATE
	`, jobID).Scan(&currentStatus, &batchID, &workspaceID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrNotFound
		}
		return fmt.Errorf("erro ao bloquear job de importação para exclusão: %w", err)
	}

	if currentStatus == domain.ImportStatusProcessing {
		return fmt.Errorf("%w: cancele a importação antes de excluí-la enquanto estiver em processamento", domain.ErrConflict)
	}

	if _, err := tx.Exec(ctx, `DELETE FROM import_jobs WHERE id = $1::uuid`, jobID); err != nil {
		return fmt.Errorf("erro ao excluir job de importação: %w", err)
	}

	statuses, err := listBatchJobStatusesTx(ctx, tx, batchID, workspaceID)
	if err != nil {
		return err
	}

	if len(statuses) == 0 {
		if _, err := tx.Exec(ctx, `
			DELETE FROM import_batches
			WHERE id = $1::uuid AND workspace_id = $2::uuid
		`, batchID, workspaceID); err != nil {
			return fmt.Errorf("erro ao remover lote de importação vazio: %w", err)
		}
	} else {
		batchStatus := computeImportBatchStatus(statuses)
		if _, err := tx.Exec(ctx, `
			UPDATE import_batches
			SET status = $1, total_items = $2, updated_at = now()
			WHERE id = $3::uuid AND workspace_id = $4::uuid
		`, batchStatus, len(statuses), batchID, workspaceID); err != nil {
			return fmt.Errorf("erro ao recalcular lote após exclusão de job: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("erro ao confirmar exclusão da importação: %w", err)
	}
	return nil
}

func listBatchJobStatusesTx(ctx context.Context, tx pgx.Tx, batchID, workspaceID string) ([]string, error) {
	rows, err := tx.Query(ctx, `
		SELECT status
		FROM import_jobs
		WHERE batch_id = $1::uuid AND workspace_id = $2::uuid
	`, batchID, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("erro ao consultar jobs do lote: %w", err)
	}
	defer rows.Close()

	statuses := make([]string, 0)
	for rows.Next() {
		var st string
		if err := rows.Scan(&st); err != nil {
			return nil, fmt.Errorf("erro ao ler status do job do lote: %w", err)
		}
		statuses = append(statuses, st)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("erro ao iterar jobs do lote: %w", err)
	}
	return statuses, nil
}
