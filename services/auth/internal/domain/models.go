package domain

import "time"

// User representa um usuário registrado no OSKnow.
type User struct {
	ID                  string     `json:"id"`
	Email               string     `json:"email"`
	Name                string     `json:"name"`
	PasswordHash        string     `json:"-"`
	EmailVerified       bool       `json:"email_verified"`
	IsActive            bool       `json:"is_active"`
	FailedLoginAttempts int        `json:"-"`
	LastFailedLoginAt   *time.Time `json:"-"`
	LockedUntil         *time.Time `json:"-"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

// Workspace representa um tenant do OSKnow.
type Workspace struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Slug        string    `json:"slug"`
	IsPersonal  bool      `json:"is_personal"`
	OwnerUserID string    `json:"owner_user_id"`
	Role        string    `json:"role,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

// Session representa uma sessão persistida com token armazenado apenas como hash SHA-256.
type Session struct {
	ID                string     `json:"id"`
	UserID            string     `json:"user_id"`
	ActiveWorkspaceID string     `json:"active_workspace_id"`
	TokenHash         string     `json:"-"`
	UserAgent         string     `json:"-"`
	IPAddress         string     `json:"-"`
	ExpiresAt         time.Time  `json:"expires_at"`
	RevokedAt         *time.Time `json:"-"`
	CreatedAt         time.Time  `json:"created_at"`
}

// AuthResult representa o resultado de um cadastro ou login bem-sucedido.
type AuthResult struct {
	User      User      `json:"user"`
	Workspace Workspace `json:"workspace"`
	RawToken  string    `json:"-"`
	ExpiresAt time.Time `json:"-"`
}

// SessionInfo representa os dados públicos de uma sessão autenticada.
type SessionInfo struct {
	User      User       `json:"user"`
	Workspace *Workspace `json:"workspace,omitempty"`
	ExpiresAt time.Time  `json:"expires_at"`
}

// CreateUserWithWorkspaceParams agrupa os dados para criação atômica de usuário e workspace pessoal.
type CreateUserWithWorkspaceParams struct {
	Email         string
	Name          string
	PasswordHash  string
	EmailVerified bool
	WorkspaceName string
	WorkspaceSlug string
}

// CreateSessionParams agrupa os dados para emissão de sessão persistida.
type CreateSessionParams struct {
	UserID            string
	ActiveWorkspaceID string
	TokenHash         string
	UserAgent         string
	IPAddress         string
	ExpiresAt         time.Time
}

// OAuthUserInfo representa as claims mínimas retornadas pelo provedor OIDC.
type OAuthUserInfo struct {
	Sub           string
	Email         string
	EmailVerified bool
	Name          string
}

// OAuthIdentityParams agrupa os dados para vincular ou criar conta via SSO OAuth.
type OAuthIdentityParams struct {
	Provider       string
	ProviderUserID string
	Email          string
	Name           string
	EmailVerified  bool
	WorkspaceName  string
	WorkspaceSlug  string
}
