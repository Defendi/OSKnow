package domain

import (
	"context"
	"errors"
	"time"
)

var (
	// ErrUnauthorized indica sessão ausente, inválida, expirada ou revogada.
	ErrUnauthorized = errors.New("sessão inválida ou expirada")
	// ErrAuthUnavailable indica falha de comunicação ou indisponibilidade do serviço de autenticação.
	ErrAuthUnavailable = errors.New("serviço de autenticação indisponível")
)

// SessionUser representa a identidade autenticada retornada pelo serviço auth.
type SessionUser struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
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
