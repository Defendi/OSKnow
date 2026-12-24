package domain

import (
	"context"
	"errors"
	"time"
)

var (
	// ErrUnauthorized indica sessão ou credencial ausente, inválida, expirada ou revogada.
	ErrUnauthorized = errors.New("sessão ou credencial inválida ou expirada")
	// ErrForbidden indica acesso negado por canal incompatível, cross-tenant ou escopo insuficiente.
	ErrForbidden = errors.New("acesso negado")
	// ErrAuthUnavailable indica falha de comunicação ou indisponibilidade do serviço de autenticação.
	ErrAuthUnavailable = errors.New("serviço de autenticação indisponível")
)

// SessionUser representa a identidade autenticada retornada pelo serviço auth.
type SessionUser struct {
	ID           string `json:"id"`
	Email        string `json:"email"`
	Name         string `json:"name"`
	AuthProvider string `json:"auth_provider,omitempty"`
	PlatformRole string `json:"platform_role,omitempty"`
}

// SessionWorkspace representa o workspace ativo validado para a sessão.
type SessionWorkspace struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Slug       string `json:"slug"`
	IsPersonal bool   `json:"is_personal"`
	Role       string `json:"role,omitempty"`
}

// SessionInfo representa o contexto autenticado da sessão corrente.
type SessionInfo struct {
	User      SessionUser       `json:"user"`
	Workspace *SessionWorkspace `json:"workspace,omitempty"`
	ExpiresAt time.Time         `json:"expires_at"`
}

// SessionValidator valida o cookie de sessão junto ao serviço de autenticação.
type SessionValidator interface {
	ValidateSession(ctx context.Context, sessionToken string, correlationID string) (*SessionInfo, error)
}

// APIKeyValidation representa o resultado da validação de uma API Key no serviço auth.
type APIKeyValidation struct {
	Valid           bool     `json:"valid"`
	KeyID           string   `json:"key_id"`
	WorkspaceID     string   `json:"workspace_id"`
	CreatedByUserID string   `json:"created_by_user_id"`
	Scopes          []string `json:"scopes"`
	ReadOnly        bool     `json:"read_only"`
}

// APIKeyValidator valida uma API Key junto ao serviço de autenticação.
type APIKeyValidator interface {
	ValidateAPIKey(ctx context.Context, rawToken string, correlationID string) (*APIKeyValidation, error)
}

// RateLimitDecision representa o resultado da verificação de rate limit por workspace e credencial.
type RateLimitDecision struct {
	Allowed           bool
	Limit             int
	Remaining         int
	RetryAfterSeconds int
	Scope             string
}

// RateLimiter aplica controle de taxa isolado por workspace e credencial/sessão.
type RateLimiter interface {
	Check(workspaceID, credentialKey string) RateLimitDecision
}
