package domain

import (
	"context"
	"time"
)

// AuthRepository define as operações de persistência para autenticação, usuários, workspaces e sessões.
type AuthRepository interface {
	CreateUserWithPersonalWorkspace(ctx context.Context, params CreateUserWithWorkspaceParams) (*User, *Workspace, error)
	GetUserByEmail(ctx context.Context, email string) (*User, error)
	EnsurePersonalWorkspace(ctx context.Context, userID, workspaceName, workspaceSlug string) (*Workspace, error)
	RecordFailedLogin(ctx context.Context, userID string, attempts int, lastFailedAt time.Time, lockedUntil *time.Time) error
	ResetLoginFailures(ctx context.Context, userID string) error
	CreateSession(ctx context.Context, params CreateSessionParams) (*Session, error)
	GetSessionByTokenHash(ctx context.Context, tokenHash string, now time.Time) (*SessionInfo, error)
	RevokeSessionByTokenHash(ctx context.Context, tokenHash string, revokedAt time.Time) error
	RevokeUserSessions(ctx context.Context, userID, exceptTokenHash string, revokedAt time.Time) error
	FindOrCreateUserByOAuth(ctx context.Context, params OAuthIdentityParams) (*User, *Workspace, error)
	UpsertLLDAPUser(ctx context.Context, params LLDAPIdentityParams) (*User, *Workspace, error)
	UpdateLastLoginAt(ctx context.Context, userID string, loggedInAt time.Time) error
	GetUserByID(ctx context.Context, userID string) (*User, error)
	UpdateUserProfile(ctx context.Context, params UpdateUserProfileParams) (*User, error)
	UpdateUserAvatar(ctx context.Context, userID, avatarURL string) error
	UpdateUserPassword(ctx context.Context, userID, passwordHash string) error
}

// LLDAPProvider abstrai a autenticação via diretório LLDAP (LDAP v3) para permitir mocks herméticos e integração real.
type LLDAPProvider interface {
	Authenticate(ctx context.Context, username, password string) (*LLDAPUserInfo, error)
}

// OAuthProvider abstrai o fluxo OAuth 2.0 / OIDC para permitir mocks herméticos e integração real.
type OAuthProvider interface {
	AuthCodeURL(state, nonce string) string
	ExchangeAndFetchUserInfo(ctx context.Context, code string) (*OAuthUserInfo, error)
}

// PasswordHasher define operações de geração e verificação segura de hashes de senha.
type PasswordHasher interface {
	Hash(password string) (string, error)
	Verify(password, encodedHash string) (bool, error)
}

// TokenGenerator define geração de tokens opacos de alta entropia e derivação de hash SHA-256.
type TokenGenerator interface {
	Generate() (rawToken string, tokenHash string, err error)
	Hash(rawToken string) string
}
