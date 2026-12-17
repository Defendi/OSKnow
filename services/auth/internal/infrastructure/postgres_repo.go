package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/osknow/osknow/services/auth/internal/domain"
)

// PostgresAuthRepository implementa AuthRepository utilizando PostgreSQL via pgxpool.
type PostgresAuthRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresAuthRepository instancia o repositório de autenticação para PostgreSQL.
func NewPostgresAuthRepository(pool *pgxpool.Pool) *PostgresAuthRepository {
	return &PostgresAuthRepository{pool: pool}
}

// CreateUserWithPersonalWorkspace cria o usuário, o workspace pessoal e o vínculo Administrador em transação única.
func (r *PostgresAuthRepository) CreateUserWithPersonalWorkspace(
	ctx context.Context,
	params domain.CreateUserWithWorkspaceParams,
) (*domain.User, *domain.Workspace, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, nil, fmt.Errorf("falha ao iniciar transação de cadastro: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var user domain.User
	err = tx.QueryRow(ctx, `
		INSERT INTO users (email, name, password_hash, email_verified, is_active)
		VALUES ($1, $2, $3, $4, true)
		RETURNING id::text, email, name, COALESCE(password_hash, ''), email_verified, is_active,
		          failed_login_attempts, last_failed_login_at, locked_until, created_at, updated_at
	`, params.Email, params.Name, params.PasswordHash, params.EmailVerified).Scan(
		&user.ID,
		&user.Email,
		&user.Name,
		&user.PasswordHash,
		&user.EmailVerified,
		&user.IsActive,
		&user.FailedLoginAttempts,
		&user.LastFailedLoginAt,
		&user.LockedUntil,
		&user.CreatedAt,
		&user.UpdatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, nil, domain.ErrEmailAlreadyExists
		}
		return nil, nil, fmt.Errorf("falha ao inserir usuário: %w", err)
	}

	ws, err := createPersonalWorkspaceTx(ctx, tx, user.ID, params.WorkspaceName, params.WorkspaceSlug)
	if err != nil {
		return nil, nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, nil, fmt.Errorf("falha ao confirmar transação de cadastro: %w", err)
	}

	return &user, ws, nil
}

// EnsurePersonalWorkspace retorna o workspace pessoal existente do usuário ou cria um novo como Administrador.
func (r *PostgresAuthRepository) EnsurePersonalWorkspace(
	ctx context.Context,
	userID, workspaceName, workspaceSlug string,
) (*domain.Workspace, error) {
	var existing domain.Workspace
	err := r.pool.QueryRow(ctx, `
		SELECT w.id::text, w.name, w.slug, w.is_personal, w.owner_user_id::text, wm.role, w.created_at
		FROM workspaces w
		JOIN workspace_members wm ON wm.workspace_id = w.id AND wm.user_id = $1::uuid
		WHERE w.owner_user_id = $1::uuid AND w.is_personal = true
		ORDER BY w.created_at ASC
		LIMIT 1
	`, userID).Scan(
		&existing.ID,
		&existing.Name,
		&existing.Slug,
		&existing.IsPersonal,
		&existing.OwnerUserID,
		&existing.Role,
		&existing.CreatedAt,
	)
	if err == nil {
		return &existing, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("falha ao consultar workspace pessoal: %w", err)
	}

	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("falha ao iniciar transação de workspace pessoal: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	ws, err := createPersonalWorkspaceTx(ctx, tx, userID, workspaceName, workspaceSlug)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("falha ao confirmar criação de workspace pessoal: %w", err)
	}

	return ws, nil
}

func createPersonalWorkspaceTx(
	ctx context.Context,
	tx pgx.Tx,
	userID, workspaceName, workspaceSlug string,
) (*domain.Workspace, error) {
	var ws domain.Workspace
	err := tx.QueryRow(ctx, `
		INSERT INTO workspaces (name, slug, is_personal, owner_user_id)
		VALUES ($1, $2, true, $3::uuid)
		RETURNING id::text, name, slug, is_personal, owner_user_id::text, created_at
	`, workspaceName, workspaceSlug, userID).Scan(
		&ws.ID,
		&ws.Name,
		&ws.Slug,
		&ws.IsPersonal,
		&ws.OwnerUserID,
		&ws.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("falha ao criar workspace pessoal: %w", err)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO workspace_members (workspace_id, user_id, role)
		VALUES ($1::uuid, $2::uuid, 'Administrador')
		ON CONFLICT (workspace_id, user_id) DO NOTHING
	`, ws.ID, userID)
	if err != nil {
		return nil, fmt.Errorf("falha ao vincular administrador no workspace pessoal: %w", err)
	}

	ws.Role = "Administrador"
	return &ws, nil
}

// GetUserByEmail busca um usuário pelo e-mail normalizado (case-insensitive).
func (r *PostgresAuthRepository) GetUserByEmail(ctx context.Context, email string) (*domain.User, error) {
	var user domain.User
	err := r.pool.QueryRow(ctx, `
		SELECT id::text, email, name, COALESCE(password_hash, ''), email_verified, is_active,
		       failed_login_attempts, last_failed_login_at, locked_until, created_at, updated_at
		FROM users
		WHERE LOWER(email) = LOWER($1)
		LIMIT 1
	`, email).Scan(
		&user.ID,
		&user.Email,
		&user.Name,
		&user.PasswordHash,
		&user.EmailVerified,
		&user.IsActive,
		&user.FailedLoginAttempts,
		&user.LastFailedLoginAt,
		&user.LockedUntil,
		&user.CreatedAt,
		&user.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("falha ao consultar usuário por e-mail: %w", err)
	}
	return &user, nil
}

// RecordFailedLogin persiste a contagem de falhas de login e o bloqueio temporário na tabela users.
func (r *PostgresAuthRepository) RecordFailedLogin(
	ctx context.Context,
	userID string,
	attempts int,
	lastFailedAt time.Time,
	lockedUntil *time.Time,
) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE users
		SET failed_login_attempts = $2,
		    last_failed_login_at = $3,
		    locked_until = $4,
		    updated_at = now()
		WHERE id = $1::uuid
	`, userID, attempts, lastFailedAt, lockedUntil)
	if err != nil {
		return fmt.Errorf("falha ao registrar tentativa de login inválida: %w", err)
	}
	return nil
}

// ResetLoginFailures limpa o contador de falhas e eventual bloqueio após login bem-sucedido.
func (r *PostgresAuthRepository) ResetLoginFailures(ctx context.Context, userID string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE users
		SET failed_login_attempts = 0,
		    last_failed_login_at = NULL,
		    locked_until = NULL,
		    updated_at = now()
		WHERE id = $1::uuid
	`, userID)
	if err != nil {
		return fmt.Errorf("falha ao resetar tentativas de login: %w", err)
	}
	return nil
}

// CreateSession persiste uma nova sessão utilizando apenas o hash SHA-256 do token.
func (r *PostgresAuthRepository) CreateSession(ctx context.Context, params domain.CreateSessionParams) (*domain.Session, error) {
	var session domain.Session
	err := r.pool.QueryRow(ctx, `
		INSERT INTO sessions (user_id, active_workspace_id, token_hash, user_agent, ip_address, expires_at)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6)
		RETURNING id::text, user_id::text, COALESCE(active_workspace_id::text, ''), token_hash,
		          user_agent, ip_address, expires_at, revoked_at, created_at
	`, params.UserID, params.ActiveWorkspaceID, params.TokenHash, params.UserAgent, params.IPAddress, params.ExpiresAt).Scan(
		&session.ID,
		&session.UserID,
		&session.ActiveWorkspaceID,
		&session.TokenHash,
		&session.UserAgent,
		&session.IPAddress,
		&session.ExpiresAt,
		&session.RevokedAt,
		&session.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("falha ao persistir sessão: %w", err)
	}
	return &session, nil
}

// GetSessionByTokenHash busca uma sessão ativa, não revogada e não expirada pelo hash SHA-256 do token.
func (r *PostgresAuthRepository) GetSessionByTokenHash(
	ctx context.Context,
	tokenHash string,
	now time.Time,
) (*domain.SessionInfo, error) {
	var (
		user        domain.User
		wsID        *string
		wsName      *string
		wsSlug      *string
		wsPersonal  *bool
		wsOwnerID   *string
		wsRole      *string
		wsCreatedAt *time.Time
		expiresAt   time.Time
	)

	err := r.pool.QueryRow(ctx, `
		SELECT u.id::text, u.email, u.name, u.email_verified, u.is_active, u.created_at, u.updated_at,
		       s.expires_at,
		       w.id::text, w.name, w.slug, w.is_personal, w.owner_user_id::text, wm.role, w.created_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		LEFT JOIN workspaces w ON w.id = s.active_workspace_id
		LEFT JOIN workspace_members wm ON wm.workspace_id = w.id AND wm.user_id = u.id
		WHERE s.token_hash = $1
		  AND s.revoked_at IS NULL
		  AND s.expires_at > $2
		  AND u.is_active = true
		LIMIT 1
	`, tokenHash, now).Scan(
		&user.ID,
		&user.Email,
		&user.Name,
		&user.EmailVerified,
		&user.IsActive,
		&user.CreatedAt,
		&user.UpdatedAt,
		&expiresAt,
		&wsID,
		&wsName,
		&wsSlug,
		&wsPersonal,
		&wsOwnerID,
		&wsRole,
		&wsCreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("falha ao consultar sessão ativa: %w", err)
	}

	info := &domain.SessionInfo{
		User:      user,
		ExpiresAt: expiresAt,
	}
	if wsID != nil && wsName != nil && wsSlug != nil && wsPersonal != nil && wsOwnerID != nil && wsCreatedAt != nil {
		ws := &domain.Workspace{
			ID:          *wsID,
			Name:        *wsName,
			Slug:        *wsSlug,
			IsPersonal:  *wsPersonal,
			OwnerUserID: *wsOwnerID,
			CreatedAt:   *wsCreatedAt,
		}
		if wsRole != nil {
			ws.Role = *wsRole
		}
		info.Workspace = ws
	}

	return info, nil
}

// RevokeSessionByTokenHash revoga imediatamente a sessão identificada pelo hash do token.
func (r *PostgresAuthRepository) RevokeSessionByTokenHash(ctx context.Context, tokenHash string, revokedAt time.Time) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE sessions
		SET revoked_at = $2
		WHERE token_hash = $1
		  AND revoked_at IS NULL
	`, tokenHash, revokedAt)
	if err != nil {
		return fmt.Errorf("falha ao revogar sessão: %w", err)
	}
	return nil
}

// FindOrCreateUserByOAuth busca a identidade OAuth ou vincula/cria usuário e workspace pessoal atomicamente.
func (r *PostgresAuthRepository) FindOrCreateUserByOAuth(
	ctx context.Context,
	params domain.OAuthIdentityParams,
) (*domain.User, *domain.Workspace, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, nil, fmt.Errorf("falha ao iniciar transação OAuth: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var user domain.User
	err = tx.QueryRow(ctx, `
		SELECT u.id::text, u.email, u.name, COALESCE(u.password_hash, ''), u.email_verified, u.is_active,
		       u.failed_login_attempts, u.last_failed_login_at, u.locked_until, u.created_at, u.updated_at
		FROM oauth_identities oi
		JOIN users u ON u.id = oi.user_id
		WHERE oi.provider = $1 AND oi.provider_user_id = $2
		LIMIT 1
	`, params.Provider, params.ProviderUserID).Scan(
		&user.ID,
		&user.Email,
		&user.Name,
		&user.PasswordHash,
		&user.EmailVerified,
		&user.IsActive,
		&user.FailedLoginAttempts,
		&user.LastFailedLoginAt,
		&user.LockedUntil,
		&user.CreatedAt,
		&user.UpdatedAt,
	)

	if err == nil {
		if !user.IsActive {
			return nil, nil, domain.ErrInvalidCredentials
		}
		_, err = tx.Exec(ctx, `
			UPDATE oauth_identities
			SET email = $3, email_verified = $4, updated_at = now()
			WHERE provider = $1 AND provider_user_id = $2
		`, params.Provider, params.ProviderUserID, params.Email, params.EmailVerified)
		if err != nil {
			return nil, nil, fmt.Errorf("falha ao atualizar identidade OAuth: %w", err)
		}

		ws, err := ensurePersonalWorkspaceTx(ctx, tx, user.ID, params.WorkspaceName, params.WorkspaceSlug)
		if err != nil {
			return nil, nil, err
		}
		if err := tx.Commit(ctx); err != nil {
			return nil, nil, fmt.Errorf("falha ao confirmar transação OAuth: %w", err)
		}
		return &user, ws, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, fmt.Errorf("falha ao consultar identidade OAuth: %w", err)
	}

	// Identidade OAuth ainda não existe: tenta localizar usuário existente pelo mesmo e-mail.
	err = tx.QueryRow(ctx, `
		SELECT id::text, email, name, COALESCE(password_hash, ''), email_verified, is_active,
		       failed_login_attempts, last_failed_login_at, locked_until, created_at, updated_at
		FROM users
		WHERE LOWER(email) = LOWER($1)
		LIMIT 1
	`, params.Email).Scan(
		&user.ID,
		&user.Email,
		&user.Name,
		&user.PasswordHash,
		&user.EmailVerified,
		&user.IsActive,
		&user.FailedLoginAttempts,
		&user.LastFailedLoginAt,
		&user.LockedUntil,
		&user.CreatedAt,
		&user.UpdatedAt,
	)

	var ws *domain.Workspace
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `
			INSERT INTO users (email, name, password_hash, email_verified, is_active)
			VALUES ($1, $2, NULL, $3, true)
			RETURNING id::text, email, name, COALESCE(password_hash, ''), email_verified, is_active,
			          failed_login_attempts, last_failed_login_at, locked_until, created_at, updated_at
		`, params.Email, params.Name, params.EmailVerified).Scan(
			&user.ID,
			&user.Email,
			&user.Name,
			&user.PasswordHash,
			&user.EmailVerified,
			&user.IsActive,
			&user.FailedLoginAttempts,
			&user.LastFailedLoginAt,
			&user.LockedUntil,
			&user.CreatedAt,
			&user.UpdatedAt,
		)
		if err != nil {
			return nil, nil, fmt.Errorf("falha ao criar usuário via OAuth: %w", err)
		}

		ws, err = createPersonalWorkspaceTx(ctx, tx, user.ID, params.WorkspaceName, params.WorkspaceSlug)
		if err != nil {
			return nil, nil, err
		}
	} else if err != nil {
		return nil, nil, fmt.Errorf("falha ao consultar usuário por e-mail no OAuth: %w", err)
	} else {
		if !user.IsActive {
			return nil, nil, domain.ErrInvalidCredentials
		}
		if params.EmailVerified && !user.EmailVerified {
			_, err = tx.Exec(ctx, `
				UPDATE users SET email_verified = true, updated_at = now() WHERE id = $1::uuid
			`, user.ID)
			if err != nil {
				return nil, nil, fmt.Errorf("falha ao atualizar email_verified: %w", err)
			}
			user.EmailVerified = true
		}
		ws, err = ensurePersonalWorkspaceTx(ctx, tx, user.ID, params.WorkspaceName, params.WorkspaceSlug)
		if err != nil {
			return nil, nil, err
		}
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO oauth_identities (user_id, provider, provider_user_id, email, email_verified)
		VALUES ($1::uuid, $2, $3, $4, $5)
		ON CONFLICT (provider, provider_user_id) DO NOTHING
	`, user.ID, params.Provider, params.ProviderUserID, params.Email, params.EmailVerified)
	if err != nil {
		return nil, nil, fmt.Errorf("falha ao vincular identidade OAuth: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, nil, fmt.Errorf("falha ao confirmar vínculo OAuth: %w", err)
	}
	return &user, ws, nil
}

func ensurePersonalWorkspaceTx(
	ctx context.Context,
	tx pgx.Tx,
	userID, workspaceName, workspaceSlug string,
) (*domain.Workspace, error) {
	var existing domain.Workspace
	err := tx.QueryRow(ctx, `
		SELECT w.id::text, w.name, w.slug, w.is_personal, w.owner_user_id::text, wm.role, w.created_at
		FROM workspaces w
		JOIN workspace_members wm ON wm.workspace_id = w.id AND wm.user_id = $1::uuid
		WHERE w.owner_user_id = $1::uuid AND w.is_personal = true
		ORDER BY w.created_at ASC
		LIMIT 1
	`, userID).Scan(
		&existing.ID,
		&existing.Name,
		&existing.Slug,
		&existing.IsPersonal,
		&existing.OwnerUserID,
		&existing.Role,
		&existing.CreatedAt,
	)
	if err == nil {
		return &existing, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("falha ao consultar workspace pessoal em transação: %w", err)
	}
	return createPersonalWorkspaceTx(ctx, tx, userID, workspaceName, workspaceSlug)
}
