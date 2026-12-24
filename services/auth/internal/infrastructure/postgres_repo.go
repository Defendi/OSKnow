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
		INSERT INTO users (email, name, password_hash, auth_provider, platform_role, email_verified, is_active)
		VALUES ($1, $2, $3, 'local', 'user', $4, true)
		RETURNING id::text, email, name, COALESCE(password_hash, ''), auth_provider, COALESCE(external_id, ''),
		          platform_role, email_verified, is_active, avatar_url, contact_email, job_title, bio, last_login_at,
		          failed_login_attempts, last_failed_login_at, locked_until, created_at, updated_at
	`, params.Email, params.Name, params.PasswordHash, params.EmailVerified).Scan(
		&user.ID,
		&user.Email,
		&user.Name,
		&user.PasswordHash,
		&user.AuthProvider,
		&user.ExternalID,
		&user.PlatformRole,
		&user.EmailVerified,
		&user.IsActive,
		&user.AvatarURL,
		&user.ContactEmail,
		&user.JobTitle,
		&user.Bio,
		&user.LastLoginAt,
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
		SELECT id::text, email, name, COALESCE(password_hash, ''), auth_provider, COALESCE(external_id, ''),
		       platform_role, email_verified, is_active, avatar_url, contact_email, job_title, bio, last_login_at,
		       failed_login_attempts, last_failed_login_at, locked_until, created_at, updated_at
		FROM users
		WHERE LOWER(email) = LOWER($1)
		LIMIT 1
	`, email).Scan(
		&user.ID,
		&user.Email,
		&user.Name,
		&user.PasswordHash,
		&user.AuthProvider,
		&user.ExternalID,
		&user.PlatformRole,
		&user.EmailVerified,
		&user.IsActive,
		&user.AvatarURL,
		&user.ContactEmail,
		&user.JobTitle,
		&user.Bio,
		&user.LastLoginAt,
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
		SELECT u.id::text, u.email, u.name, u.auth_provider, COALESCE(u.external_id, ''), u.platform_role,
		       u.email_verified, u.is_active, u.avatar_url, u.contact_email, u.job_title, u.bio, u.last_login_at,
		       u.created_at, u.updated_at,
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
		&user.AuthProvider,
		&user.ExternalID,
		&user.PlatformRole,
		&user.EmailVerified,
		&user.IsActive,
		&user.AvatarURL,
		&user.ContactEmail,
		&user.JobTitle,
		&user.Bio,
		&user.LastLoginAt,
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

// RevokeUserSessions revoga todas as sessões ativas do usuário, preservando opcionalmente exceptTokenHash.
func (r *PostgresAuthRepository) RevokeUserSessions(ctx context.Context, userID, exceptTokenHash string, revokedAt time.Time) error {
	var err error
	if exceptTokenHash == "" {
		_, err = r.pool.Exec(ctx, `
			UPDATE sessions
			SET revoked_at = $2
			WHERE user_id = $1::uuid
			  AND revoked_at IS NULL
		`, userID, revokedAt)
	} else {
		_, err = r.pool.Exec(ctx, `
			UPDATE sessions
			SET revoked_at = $3
			WHERE user_id = $1::uuid
			  AND token_hash <> $2
			  AND revoked_at IS NULL
		`, userID, exceptTokenHash, revokedAt)
	}
	if err != nil {
		return fmt.Errorf("falha ao revogar sessões do usuário: %w", err)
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
		SELECT u.id::text, u.email, u.name, COALESCE(u.password_hash, ''), u.auth_provider, COALESCE(u.external_id, ''),
		       u.platform_role, u.email_verified, u.is_active, u.avatar_url, u.contact_email, u.job_title, u.bio, u.last_login_at,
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
		&user.AuthProvider,
		&user.ExternalID,
		&user.PlatformRole,
		&user.EmailVerified,
		&user.IsActive,
		&user.AvatarURL,
		&user.ContactEmail,
		&user.JobTitle,
		&user.Bio,
		&user.LastLoginAt,
		&user.FailedLoginAttempts,
		&user.LastFailedLoginAt,
		&user.LockedUntil,
		&user.CreatedAt,
		&user.UpdatedAt,
	)

	if err == nil {
		if !user.IsActive {
			return nil, nil, domain.ErrAccountInactive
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
		SELECT id::text, email, name, COALESCE(password_hash, ''), auth_provider, COALESCE(external_id, ''),
		       platform_role, email_verified, is_active, avatar_url, contact_email, job_title, bio, last_login_at,
		       failed_login_attempts, last_failed_login_at, locked_until, created_at, updated_at
		FROM users
		WHERE LOWER(email) = LOWER($1)
		LIMIT 1
	`, params.Email).Scan(
		&user.ID,
		&user.Email,
		&user.Name,
		&user.PasswordHash,
		&user.AuthProvider,
		&user.ExternalID,
		&user.PlatformRole,
		&user.EmailVerified,
		&user.IsActive,
		&user.AvatarURL,
		&user.ContactEmail,
		&user.JobTitle,
		&user.Bio,
		&user.LastLoginAt,
		&user.FailedLoginAttempts,
		&user.LastFailedLoginAt,
		&user.LockedUntil,
		&user.CreatedAt,
		&user.UpdatedAt,
	)

	var ws *domain.Workspace
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `
			INSERT INTO users (email, name, password_hash, auth_provider, external_id, platform_role, email_verified, is_active)
			VALUES ($1, $2, NULL, 'google', $3, 'user', $4, true)
			RETURNING id::text, email, name, COALESCE(password_hash, ''), auth_provider, COALESCE(external_id, ''),
			          platform_role, email_verified, is_active, avatar_url, contact_email, job_title, bio, last_login_at,
			          failed_login_attempts, last_failed_login_at, locked_until, created_at, updated_at
		`, params.Email, params.Name, params.ProviderUserID, params.EmailVerified).Scan(
			&user.ID,
			&user.Email,
			&user.Name,
			&user.PasswordHash,
			&user.AuthProvider,
			&user.ExternalID,
			&user.PlatformRole,
			&user.EmailVerified,
			&user.IsActive,
			&user.AvatarURL,
			&user.ContactEmail,
			&user.JobTitle,
			&user.Bio,
			&user.LastLoginAt,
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
			return nil, nil, domain.ErrAccountInactive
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

// UpsertLLDAPUser executa provisionamento JIT ou sincronização de platform_role e vínculo LLDAP em transação única.
func (r *PostgresAuthRepository) UpsertLLDAPUser(
	ctx context.Context,
	params domain.LLDAPIdentityParams,
) (*domain.User, *domain.Workspace, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, nil, fmt.Errorf("falha ao iniciar transação LLDAP: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var user domain.User
	err = tx.QueryRow(ctx, `
		SELECT id::text, email, name, COALESCE(password_hash, ''), auth_provider, COALESCE(external_id, ''),
		       platform_role, email_verified, is_active, avatar_url, contact_email, job_title, bio, last_login_at,
		       failed_login_attempts, last_failed_login_at, locked_until, created_at, updated_at
		FROM users
		WHERE (auth_provider = 'lldap' AND external_id = $1)
		   OR LOWER(email) = LOWER($2)
		ORDER BY CASE WHEN auth_provider = 'lldap' AND external_id = $1 THEN 0 ELSE 1 END
		LIMIT 1
	`, params.ExternalID, params.Email).Scan(
		&user.ID,
		&user.Email,
		&user.Name,
		&user.PasswordHash,
		&user.AuthProvider,
		&user.ExternalID,
		&user.PlatformRole,
		&user.EmailVerified,
		&user.IsActive,
		&user.AvatarURL,
		&user.ContactEmail,
		&user.JobTitle,
		&user.Bio,
		&user.LastLoginAt,
		&user.FailedLoginAttempts,
		&user.LastFailedLoginAt,
		&user.LockedUntil,
		&user.CreatedAt,
		&user.UpdatedAt,
	)

	var ws *domain.Workspace
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `
			INSERT INTO users (email, name, password_hash, auth_provider, external_id, platform_role, email_verified, is_active, last_login_at)
			VALUES ($1, $2, NULL, 'lldap', $3, $4, true, true, now())
			RETURNING id::text, email, name, COALESCE(password_hash, ''), auth_provider, COALESCE(external_id, ''),
			          platform_role, email_verified, is_active, avatar_url, contact_email, job_title, bio, last_login_at,
			          failed_login_attempts, last_failed_login_at, locked_until, created_at, updated_at
		`, params.Email, params.Name, params.ExternalID, params.PlatformRole).Scan(
			&user.ID,
			&user.Email,
			&user.Name,
			&user.PasswordHash,
			&user.AuthProvider,
			&user.ExternalID,
			&user.PlatformRole,
			&user.EmailVerified,
			&user.IsActive,
			&user.AvatarURL,
			&user.ContactEmail,
			&user.JobTitle,
			&user.Bio,
			&user.LastLoginAt,
			&user.FailedLoginAttempts,
			&user.LastFailedLoginAt,
			&user.LockedUntil,
			&user.CreatedAt,
			&user.UpdatedAt,
		)
		if err != nil {
			return nil, nil, fmt.Errorf("falha ao criar usuário via LLDAP: %w", err)
		}

		ws, err = createPersonalWorkspaceTx(ctx, tx, user.ID, params.WorkspaceName, params.WorkspaceSlug)
		if err != nil {
			return nil, nil, err
		}
	} else if err != nil {
		return nil, nil, fmt.Errorf("falha ao consultar usuário para LLDAP: %w", err)
	} else {
		if !user.IsActive {
			return nil, nil, domain.ErrAccountInactive
		}

		err = tx.QueryRow(ctx, `
			UPDATE users
			SET auth_provider = 'lldap',
			    external_id = $2,
			    platform_role = $3,
			    email_verified = true,
			    name = CASE WHEN char_length(trim(name)) = 0 THEN $4 ELSE name END,
			    last_login_at = now(),
			    updated_at = now()
			WHERE id = $1::uuid
			RETURNING id::text, email, name, COALESCE(password_hash, ''), auth_provider, COALESCE(external_id, ''),
			          platform_role, email_verified, is_active, avatar_url, contact_email, job_title, bio, last_login_at,
			          failed_login_attempts, last_failed_login_at, locked_until, created_at, updated_at
		`, user.ID, params.ExternalID, params.PlatformRole, params.Name).Scan(
			&user.ID,
			&user.Email,
			&user.Name,
			&user.PasswordHash,
			&user.AuthProvider,
			&user.ExternalID,
			&user.PlatformRole,
			&user.EmailVerified,
			&user.IsActive,
			&user.AvatarURL,
			&user.ContactEmail,
			&user.JobTitle,
			&user.Bio,
			&user.LastLoginAt,
			&user.FailedLoginAttempts,
			&user.LastFailedLoginAt,
			&user.LockedUntil,
			&user.CreatedAt,
			&user.UpdatedAt,
		)
		if err != nil {
			return nil, nil, fmt.Errorf("falha ao sincronizar usuário LLDAP: %w", err)
		}

		ws, err = ensureAnyOrPersonalWorkspaceTx(ctx, tx, user.ID, params.WorkspaceName, params.WorkspaceSlug)
		if err != nil {
			return nil, nil, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, nil, fmt.Errorf("falha ao confirmar transação LLDAP: %w", err)
	}
	return &user, ws, nil
}

func ensureAnyOrPersonalWorkspaceTx(
	ctx context.Context,
	tx pgx.Tx,
	userID, workspaceName, workspaceSlug string,
) (*domain.Workspace, error) {
	var existing domain.Workspace
	err := tx.QueryRow(ctx, `
		SELECT w.id::text, w.name, w.slug, w.is_personal, w.owner_user_id::text, wm.role, w.created_at
		FROM workspaces w
		JOIN workspace_members wm ON wm.workspace_id = w.id AND wm.user_id = $1::uuid
		ORDER BY w.is_personal DESC, w.created_at ASC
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
		return nil, fmt.Errorf("falha ao consultar workspaces do usuário: %w", err)
	}
	return createPersonalWorkspaceTx(ctx, tx, userID, workspaceName, workspaceSlug)
}

// UpdateLastLoginAt registra o instante do último login bem-sucedido do usuário.
func (r *PostgresAuthRepository) UpdateLastLoginAt(ctx context.Context, userID string, loggedInAt time.Time) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE users
		SET last_login_at = $2,
		    updated_at = now()
		WHERE id = $1::uuid
	`, userID, loggedInAt)
	if err != nil {
		return fmt.Errorf("falha ao atualizar last_login_at: %w", err)
	}
	return nil
}

// GetUserByID busca um usuário ativo ou inativo pelo identificador UUID.
func (r *PostgresAuthRepository) GetUserByID(ctx context.Context, userID string) (*domain.User, error) {
	var user domain.User
	err := r.pool.QueryRow(ctx, `
		SELECT id::text, email, name, COALESCE(password_hash, ''), auth_provider, COALESCE(external_id, ''),
		       platform_role, email_verified, is_active, avatar_url, contact_email, job_title, bio, last_login_at,
		       failed_login_attempts, last_failed_login_at, locked_until, created_at, updated_at
		FROM users
		WHERE id = $1::uuid
		LIMIT 1
	`, userID).Scan(
		&user.ID,
		&user.Email,
		&user.Name,
		&user.PasswordHash,
		&user.AuthProvider,
		&user.ExternalID,
		&user.PlatformRole,
		&user.EmailVerified,
		&user.IsActive,
		&user.AvatarURL,
		&user.ContactEmail,
		&user.JobTitle,
		&user.Bio,
		&user.LastLoginAt,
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
		return nil, fmt.Errorf("falha ao consultar usuário por ID: %w", err)
	}
	return &user, nil
}

// UpdateUserProfile atualiza os campos de perfil pessoal do usuário autenticado.
func (r *PostgresAuthRepository) UpdateUserProfile(ctx context.Context, params domain.UpdateUserProfileParams) (*domain.User, error) {
	var user domain.User
	err := r.pool.QueryRow(ctx, `
		UPDATE users
		SET name = $2,
		    avatar_url = COALESCE($3, avatar_url),
		    contact_email = $4,
		    job_title = $5,
		    bio = $6,
		    updated_at = now()
		WHERE id = $1::uuid
		RETURNING id::text, email, name, COALESCE(password_hash, ''), auth_provider, COALESCE(external_id, ''),
		          platform_role, email_verified, is_active, avatar_url, contact_email, job_title, bio, last_login_at,
		          failed_login_attempts, last_failed_login_at, locked_until, created_at, updated_at
	`, params.UserID, params.Name, params.AvatarURL, params.ContactEmail, params.JobTitle, params.Bio).Scan(
		&user.ID,
		&user.Email,
		&user.Name,
		&user.PasswordHash,
		&user.AuthProvider,
		&user.ExternalID,
		&user.PlatformRole,
		&user.EmailVerified,
		&user.IsActive,
		&user.AvatarURL,
		&user.ContactEmail,
		&user.JobTitle,
		&user.Bio,
		&user.LastLoginAt,
		&user.FailedLoginAttempts,
		&user.LastFailedLoginAt,
		&user.LockedUntil,
		&user.CreatedAt,
		&user.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("falha ao atualizar perfil do usuário: %w", err)
	}
	return &user, nil
}

// UpdateUserAvatar atualiza exclusivamente o avatar_url do usuário.
func (r *PostgresAuthRepository) UpdateUserAvatar(ctx context.Context, userID, avatarURL string) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE users
		SET avatar_url = $2,
		    updated_at = now()
		WHERE id = $1::uuid
	`, userID, avatarURL)
	if err != nil {
		return fmt.Errorf("falha ao atualizar avatar do usuário: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrUserNotFound
	}
	return nil
}

// UpdateUserPassword atualiza o hash Argon2id da senha de um usuário local.
func (r *PostgresAuthRepository) UpdateUserPassword(ctx context.Context, userID, passwordHash string) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE users
		SET password_hash = $2,
		    updated_at = now()
		WHERE id = $1::uuid
	`, userID, passwordHash)
	if err != nil {
		return fmt.Errorf("falha ao atualizar senha do usuário: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrUserNotFound
	}
	return nil
}
