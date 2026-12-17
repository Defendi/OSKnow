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
		SELECT w.id::text, w.name, w.slug, w.is_personal, w.owner_user_id::text, wm.role, w.created_at, w.updated_at
		FROM workspaces w
		INNER JOIN workspace_members wm ON wm.workspace_id = w.id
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

// CreateWorkspace cria um workspace compartilhado e vincula o criador como Administrador na mesma transação.
func (r *PostgresWorkspaceRepository) CreateWorkspace(ctx context.Context, params domain.CreateWorkspaceParams) (*domain.Workspace, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("erro ao iniciar transação: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var ws domain.Workspace
	err = tx.QueryRow(ctx, `
		INSERT INTO workspaces (name, slug, is_personal, owner_user_id)
		VALUES ($1, $2, false, $3)
		RETURNING id::text, name, slug, is_personal, owner_user_id::text, created_at, updated_at
	`, params.Name, params.Slug, params.OwnerUserID).Scan(
		&ws.ID,
		&ws.Name,
		&ws.Slug,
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
		SELECT w.id::text, w.name, w.slug, w.is_personal, w.owner_user_id::text, wm.role, w.created_at, w.updated_at
		FROM workspaces w
		INNER JOIN workspace_members wm ON wm.workspace_id = w.id
		WHERE w.id = $1 AND wm.user_id = $2
	`, workspaceID, userID).Scan(
		&ws.ID,
		&ws.Name,
		&ws.Slug,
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
