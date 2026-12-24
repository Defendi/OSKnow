package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/osknow/osknow/services/core/internal/domain"
)

// PostgresWorkspaceRepository implementa domain.WorkspaceRepository usando PostgreSQL.
type PostgresWorkspaceRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresWorkspaceRepository instancia o repositório PostgreSQL do core.
func NewPostgresWorkspaceRepository(pool *pgxpool.Pool) *PostgresWorkspaceRepository {
	return &PostgresWorkspaceRepository{pool: pool}
}

// ListWorkspacesByUser lista os workspaces dos quais o usuário é membro ativo.
func (r *PostgresWorkspaceRepository) ListWorkspacesByUser(ctx context.Context, userID string) ([]domain.Workspace, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT
			w.id::text,
			w.name,
			w.slug,
			w.description,
			w.status,
			COALESCE(wq.documents_limit, w.max_documents, 100),
			(SELECT COUNT(*) FROM documents d WHERE d.workspace_id = w.id AND d.deleted_at IS NULL),
			w.is_personal,
			w.owner_user_id::text,
			wm.role,
			w.created_at,
			w.updated_at
		FROM workspaces w
		INNER JOIN workspace_members wm ON wm.workspace_id = w.id
		LEFT JOIN workspace_quotas wq ON wq.workspace_id = w.id
		WHERE wm.user_id = $1
		ORDER BY w.created_at ASC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("erro ao listar workspaces: %w", err)
	}
	defer rows.Close()

	workspaces := make([]domain.Workspace, 0)
	for rows.Next() {
		var ws domain.Workspace
		if err := rows.Scan(
			&ws.ID,
			&ws.Name,
			&ws.Slug,
			&ws.Description,
			&ws.Status,
			&ws.MaxDocuments,
			&ws.DocumentsCount,
			&ws.IsPersonal,
			&ws.OwnerUserID,
			&ws.Role,
			&ws.CreatedAt,
			&ws.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("erro ao ler workspace: %w", err)
		}
		workspaces = append(workspaces, ws)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("erro ao iterar workspaces: %w", err)
	}
	return workspaces, nil
}

// CountWorkspacesByUser retorna quantos workspaces ativos o usuário possui vínculo em workspace_members.
func (r *PostgresWorkspaceRepository) CountWorkspacesByUser(ctx context.Context, userID string) (int, error) {
	var count int
	err := r.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM workspace_members
		WHERE user_id = $1
	`, userID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("erro ao contar workspaces do usuário: %w", err)
	}
	return count, nil
}

// UpdateWorkspace atualiza nome e descrição de um workspace existente.
func (r *PostgresWorkspaceRepository) UpdateWorkspace(ctx context.Context, params domain.UpdateWorkspaceParams) (*domain.Workspace, error) {
	var ws domain.Workspace
	err := r.pool.QueryRow(ctx, `
		UPDATE workspaces
		SET name = $2,
		    description = $3,
		    updated_at = now()
		WHERE id = $1
		RETURNING id::text, name, slug, description, status, max_documents, is_personal, owner_user_id::text, created_at, updated_at
	`, params.WorkspaceID, params.Name, params.Description).Scan(
		&ws.ID,
		&ws.Name,
		&ws.Slug,
		&ws.Description,
		&ws.Status,
		&ws.MaxDocuments,
		&ws.IsPersonal,
		&ws.OwnerUserID,
		&ws.CreatedAt,
		&ws.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("erro ao atualizar workspace: %w", err)
	}
	return &ws, nil
}

// DeleteWorkspace remove um workspace em transação protegendo contra exclusão do único workspace do usuário.
func (r *PostgresWorkspaceRepository) DeleteWorkspace(ctx context.Context, workspaceID, userID string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("erro ao iniciar transação de exclusão de workspace: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var count int
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM workspace_members
		WHERE user_id = $1
	`, userID).Scan(&count); err != nil {
		return fmt.Errorf("erro ao contar workspaces do usuário: %w", err)
	}
	if count <= 1 {
		return fmt.Errorf("%w: não é possível excluir o único workspace disponível", domain.ErrConflict)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE sessions
		SET active_workspace_id = NULL
		WHERE active_workspace_id = $1
	`, workspaceID); err != nil {
		return fmt.Errorf("erro ao desvincular sessões do workspace: %w", err)
	}

	tag, err := tx.Exec(ctx, `
		DELETE FROM workspaces
		WHERE id = $1
	`, workspaceID)
	if err != nil {
		return fmt.Errorf("erro ao excluir workspace: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("erro ao confirmar exclusão de workspace: %w", err)
	}
	return nil
}

// CreateWorkspace cria um workspace compartilhado e vincula o criador como Administrador na mesma transação.
func (r *PostgresWorkspaceRepository) CreateWorkspace(ctx context.Context, params domain.CreateWorkspaceParams) (*domain.Workspace, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("erro ao iniciar transação: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var ws domain.Workspace
	err = tx.QueryRow(ctx, `
		INSERT INTO workspaces (name, slug, description, is_personal, owner_user_id)
		VALUES ($1, $2, $3, false, $4)
		RETURNING id::text, name, slug, description, status, max_documents, is_personal, owner_user_id::text, created_at, updated_at
	`, params.Name, params.Slug, params.Description, params.OwnerUserID).Scan(
		&ws.ID,
		&ws.Name,
		&ws.Slug,
		&ws.Description,
		&ws.Status,
		&ws.MaxDocuments,
		&ws.IsPersonal,
		&ws.OwnerUserID,
		&ws.CreatedAt,
		&ws.UpdatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			switch pgErr.Code {
			case "23505":
				return nil, fmt.Errorf("%w: slug de workspace já em uso", domain.ErrConflict)
			case "23503":
				return nil, fmt.Errorf("%w: usuário proprietário inválido", domain.ErrUnauthorized)
			}
		}
		return nil, fmt.Errorf("erro ao criar workspace: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO workspace_members (workspace_id, user_id, role)
		VALUES ($1, $2, $3)
	`, ws.ID, params.OwnerUserID, domain.RoleAdministrator); err != nil {
		return nil, fmt.Errorf("erro ao vincular administrador inicial: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("erro ao confirmar criação de workspace: %w", err)
	}

	ws.Role = domain.RoleAdministrator
	return &ws, nil
}

// GetWorkspaceForMember retorna os detalhes do workspace apenas se o usuário for membro ativo.
func (r *PostgresWorkspaceRepository) GetWorkspaceForMember(ctx context.Context, workspaceID, userID string) (*domain.Workspace, error) {
	var ws domain.Workspace
	err := r.pool.QueryRow(ctx, `
		SELECT
			w.id::text,
			w.name,
			w.slug,
			w.description,
			w.status,
			COALESCE(wq.documents_limit, w.max_documents, 100),
			(SELECT COUNT(*) FROM documents d WHERE d.workspace_id = w.id AND d.deleted_at IS NULL),
			w.is_personal,
			w.owner_user_id::text,
			wm.role,
			w.created_at,
			w.updated_at
		FROM workspaces w
		INNER JOIN workspace_members wm ON wm.workspace_id = w.id
		LEFT JOIN workspace_quotas wq ON wq.workspace_id = w.id
		WHERE w.id = $1 AND wm.user_id = $2
	`, workspaceID, userID).Scan(
		&ws.ID,
		&ws.Name,
		&ws.Slug,
		&ws.Description,
		&ws.Status,
		&ws.MaxDocuments,
		&ws.DocumentsCount,
		&ws.IsPersonal,
		&ws.OwnerUserID,
		&ws.Role,
		&ws.CreatedAt,
		&ws.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrForbidden
		}
		return nil, fmt.Errorf("erro ao consultar workspace: %w", err)
	}
	return &ws, nil
}

// GetMembership verifica se o usuário é membro ativo do workspace.
func (r *PostgresWorkspaceRepository) GetMembership(ctx context.Context, workspaceID, userID string) (*domain.WorkspaceMember, error) {
	var m domain.WorkspaceMember
	err := r.pool.QueryRow(ctx, `
		SELECT wm.id::text, wm.workspace_id::text, wm.user_id::text, u.email, u.name, wm.role, wm.created_at, wm.updated_at
		FROM workspace_members wm
		INNER JOIN users u ON u.id = wm.user_id
		WHERE wm.workspace_id = $1 AND wm.user_id = $2
	`, workspaceID, userID).Scan(
		&m.ID,
		&m.WorkspaceID,
		&m.UserID,
		&m.Email,
		&m.Name,
		&m.Role,
		&m.CreatedAt,
		&m.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrForbidden
		}
		return nil, fmt.Errorf("erro ao verificar vínculo no workspace: %w", err)
	}
	return &m, nil
}

// ListMembers lista todos os membros ativos de um workspace.
func (r *PostgresWorkspaceRepository) ListMembers(ctx context.Context, workspaceID string) ([]domain.WorkspaceMember, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT wm.id::text, wm.workspace_id::text, wm.user_id::text, u.email, u.name, wm.role, wm.created_at, wm.updated_at
		FROM workspace_members wm
		INNER JOIN users u ON u.id = wm.user_id
		WHERE wm.workspace_id = $1
		ORDER BY wm.created_at ASC
	`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("erro ao listar membros: %w", err)
	}
	defer rows.Close()

	members := make([]domain.WorkspaceMember, 0)
	for rows.Next() {
		var m domain.WorkspaceMember
		if err := rows.Scan(
			&m.ID,
			&m.WorkspaceID,
			&m.UserID,
			&m.Email,
			&m.Name,
			&m.Role,
			&m.CreatedAt,
			&m.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("erro ao ler membro: %w", err)
		}
		members = append(members, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("erro ao iterar membros: %w", err)
	}
	return members, nil
}

// AddMemberByEmailOrID vincula um usuário existente (por e-mail ou ID) ao workspace.
func (r *PostgresWorkspaceRepository) AddMemberByEmailOrID(ctx context.Context, workspaceID, email, targetUserID, role string) (*domain.WorkspaceMember, error) {
	var uid, uEmail, uName string
	var err error
	if strings.TrimSpace(targetUserID) != "" {
		err = r.pool.QueryRow(ctx, `
			SELECT id::text, email, name
			FROM users
			WHERE id = $1
		`, strings.TrimSpace(targetUserID)).Scan(&uid, &uEmail, &uName)
	} else {
		err = r.pool.QueryRow(ctx, `
			SELECT id::text, email, name
			FROM users
			WHERE LOWER(email) = LOWER($1)
		`, strings.TrimSpace(email)).Scan(&uid, &uEmail, &uName)
	}
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%w: usuário não encontrado", domain.ErrNotFound)
		}
		return nil, fmt.Errorf("erro ao localizar usuário: %w", err)
	}

	var m domain.WorkspaceMember
	err = r.pool.QueryRow(ctx, `
		INSERT INTO workspace_members (workspace_id, user_id, role)
		VALUES ($1, $2, $3)
		RETURNING id::text, workspace_id::text, user_id::text, role, created_at, updated_at
	`, workspaceID, uid, role).Scan(
		&m.ID,
		&m.WorkspaceID,
		&m.UserID,
		&m.Role,
		&m.CreatedAt,
		&m.UpdatedAt,
	)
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
		return nil, fmt.Errorf("erro ao adicionar membro ao workspace: %w", err)
	}
	m.Email = uEmail
	m.Name = uName
	return &m, nil
}

// UpdateMemberRole altera o papel de um membro usando lock transacional para proteger o último Administrador.
func (r *PostgresWorkspaceRepository) UpdateMemberRole(ctx context.Context, workspaceID, targetUserID, newRole string) (*domain.WorkspaceMember, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("erro ao iniciar transação: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	targetRole, adminCount, found, err := lockWorkspaceMembers(ctx, tx, workspaceID, targetUserID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, domain.ErrNotFound
	}
	if targetRole == domain.RoleAdministrator && newRole != domain.RoleAdministrator && adminCount <= 1 {
		return nil, domain.ErrLastAdmin
	}

	if _, err := tx.Exec(ctx, `
		UPDATE workspace_members
		SET role = $1, updated_at = now()
		WHERE workspace_id = $2 AND user_id = $3
	`, newRole, workspaceID, targetUserID); err != nil {
		return nil, fmt.Errorf("erro ao atualizar papel do membro: %w", err)
	}

	var updated domain.WorkspaceMember
	err = tx.QueryRow(ctx, `
		SELECT wm.id::text, wm.workspace_id::text, wm.user_id::text, u.email, u.name, wm.role, wm.created_at, wm.updated_at
		FROM workspace_members wm
		INNER JOIN users u ON u.id = wm.user_id
		WHERE wm.workspace_id = $1 AND wm.user_id = $2
	`, workspaceID, targetUserID).Scan(
		&updated.ID,
		&updated.WorkspaceID,
		&updated.UserID,
		&updated.Email,
		&updated.Name,
		&updated.Role,
		&updated.CreatedAt,
		&updated.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("erro ao carregar membro atualizado: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("erro ao confirmar alteração de papel: %w", err)
	}
	return &updated, nil
}

// RemoveMember remove um membro do workspace usando lock transacional para proteger o último Administrador.
func (r *PostgresWorkspaceRepository) RemoveMember(ctx context.Context, workspaceID, targetUserID string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("erro ao iniciar transação: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	targetRole, adminCount, found, err := lockWorkspaceMembers(ctx, tx, workspaceID, targetUserID)
	if err != nil {
		return err
	}
	if !found {
		return domain.ErrNotFound
	}
	if targetRole == domain.RoleAdministrator && adminCount <= 1 {
		return domain.ErrLastAdmin
	}

	if _, err := tx.Exec(ctx, `
		DELETE FROM workspace_members
		WHERE workspace_id = $1 AND user_id = $2
	`, workspaceID, targetUserID); err != nil {
		return fmt.Errorf("erro ao remover membro: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE sessions
		SET active_workspace_id = NULL
		WHERE user_id = $1 AND active_workspace_id = $2
	`, targetUserID, workspaceID); err != nil {
		return fmt.Errorf("erro ao limpar workspace ativo da sessão: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("erro ao confirmar remoção de membro: %w", err)
	}
	return nil
}

func lockWorkspaceMembers(ctx context.Context, tx pgx.Tx, workspaceID, targetUserID string) (targetRole string, adminCount int, found bool, err error) {
	rows, err := tx.Query(ctx, `
		SELECT user_id::text, role
		FROM workspace_members
		WHERE workspace_id = $1
		FOR UPDATE
	`, workspaceID)
	if err != nil {
		return "", 0, false, fmt.Errorf("erro ao bloquear membros do workspace: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var uid, role string
		if err := rows.Scan(&uid, &role); err != nil {
			return "", 0, false, fmt.Errorf("erro ao ler membro bloqueado: %w", err)
		}
		if role == domain.RoleAdministrator {
			adminCount++
		}
		if uid == targetUserID {
			targetRole = role
			found = true
		}
	}
	if err := rows.Err(); err != nil {
		return "", 0, false, fmt.Errorf("erro ao iterar membros bloqueados: %w", err)
	}
	return targetRole, adminCount, found, nil
}

// CreateInvitation persiste um novo convite com hash SHA-256 do token e expiração de 7 dias.
func (r *PostgresWorkspaceRepository) CreateInvitation(ctx context.Context, params domain.CreateInvitationParams) (*domain.Invitation, error) {
	var inv domain.Invitation
	err := r.pool.QueryRow(ctx, `
		INSERT INTO invitations (workspace_id, email, role, token_hash, invited_by_user_id, status, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id::text, workspace_id::text, email, role, invited_by_user_id::text, status, expires_at, accepted_at, created_at
	`, params.WorkspaceID, params.Email, params.Role, params.TokenHash, params.InvitedByUserID, domain.InvitationStatusPending, params.ExpiresAt).Scan(
		&inv.ID,
		&inv.WorkspaceID,
		&inv.Email,
		&inv.Role,
		&inv.InvitedByUserID,
		&inv.Status,
		&inv.ExpiresAt,
		&inv.AcceptedAt,
		&inv.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("erro ao criar convite: %w", err)
	}
	return &inv, nil
}

// AcceptInvitation valida hash, expiração, status e compatibilidade de e-mail em transação e insere o membro.
func (r *PostgresWorkspaceRepository) AcceptInvitation(ctx context.Context, tokenHash, userID string) (*domain.WorkspaceMember, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("erro ao iniciar transação: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var userEmail, userName string
	var isActive bool
	err = tx.QueryRow(ctx, `
		SELECT email, name, is_active
		FROM users
		WHERE id = $1
	`, userID).Scan(&userEmail, &userName, &isActive)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrUnauthorized
		}
		return nil, fmt.Errorf("erro ao consultar usuário autenticado: %w", err)
	}
	if !isActive {
		return nil, domain.ErrUnauthorized
	}

	var invID, workspaceID, invEmail, invRole, status string
	var expiresAt time.Time
	var acceptedAt *time.Time
	err = tx.QueryRow(ctx, `
		SELECT id::text, workspace_id::text, email, role, status, expires_at, accepted_at
		FROM invitations
		WHERE token_hash = $1
		FOR UPDATE
	`, tokenHash).Scan(&invID, &workspaceID, &invEmail, &invRole, &status, &expiresAt, &acceptedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrInvalidToken
		}
		return nil, fmt.Errorf("erro ao consultar convite: %w", err)
	}

	if acceptedAt != nil || status == domain.InvitationStatusAccepted {
		return nil, fmt.Errorf("%w: convite já utilizado", domain.ErrConflict)
	}
	if status == domain.InvitationStatusRevoked {
		return nil, fmt.Errorf("%w: convite revogado", domain.ErrConflict)
	}
	if status == domain.InvitationStatusExpired || !expiresAt.After(time.Now().UTC()) {
		_, _ = tx.Exec(ctx, `UPDATE invitations SET status = 'expired' WHERE id = $1`, invID)
		_ = tx.Commit(ctx)
		return nil, domain.ErrInvitationExpired
	}

	if !strings.EqualFold(strings.TrimSpace(userEmail), strings.TrimSpace(invEmail)) {
		return nil, fmt.Errorf("%w: convite emitido para outro endereço de e-mail", domain.ErrForbidden)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE invitations
		SET status = 'accepted', accepted_at = now()
		WHERE id = $1
	`, invID); err != nil {
		return nil, fmt.Errorf("erro ao marcar convite como aceito: %w", err)
	}

	var member domain.WorkspaceMember
	err = tx.QueryRow(ctx, `
		INSERT INTO workspace_members (workspace_id, user_id, role)
		VALUES ($1, $2, $3)
		ON CONFLICT (workspace_id, user_id)
		DO UPDATE SET updated_at = now()
		RETURNING id::text, workspace_id::text, user_id::text, role, created_at, updated_at
	`, workspaceID, userID, invRole).Scan(
		&member.ID,
		&member.WorkspaceID,
		&member.UserID,
		&member.Role,
		&member.CreatedAt,
		&member.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("erro ao adicionar membro do convite: %w", err)
	}
	member.Email = userEmail
	member.Name = userName

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("erro ao confirmar aceite do convite: %w", err)
	}
	return &member, nil
}
