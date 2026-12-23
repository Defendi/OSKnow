package domain

import (
	"context"
	"errors"
	"time"

	"github.com/osknow/osknow/services/shared/audit"
)

var (
	ErrForbidden    = errors.New("acesso restrito a administradores do workspace")
	ErrInvalidInput = errors.New("parâmetros de auditoria inválidos")
)

// StoredAuditEvent representa um evento persistido na tabela audit_events.
type StoredAuditEvent struct {
	ID               string         `json:"id"`
	WorkspaceID      string         `json:"workspace_id"`
	ActorType        string         `json:"actor_type"`
	ActorID          string         `json:"actor_id"`
	CredentialPrefix string         `json:"credential_prefix,omitempty"`
	ResourceType     string         `json:"resource_type"`
	ResourceID       string         `json:"resource_id,omitempty"`
	Action           string         `json:"action"`
	Outcome          string         `json:"outcome"`
	CorrelationID    string         `json:"correlation_id"`
	Metadata         map[string]any `json:"metadata,omitempty"`
	RetainUntil      *time.Time     `json:"retain_until,omitempty"`
	OccurredAt       time.Time      `json:"occurred_at"`
}

// AuditFilter define os filtros de consulta da trilha de auditoria.
type AuditFilter struct {
	WorkspaceID   string
	ActorType     string
	Outcome       string
	Action        string
	ResourceType  string
	CorrelationID string
	From          *time.Time
	To            *time.Time
	Limit         int
	Offset        int
}

// AuditPage representa uma página de eventos de auditoria.
type AuditPage struct {
	Items  []StoredAuditEvent `json:"items"`
	Total  int64              `json:"total"`
	Limit  int                `json:"limit"`
	Offset int                `json:"offset"`
}

// AuditRepository abstrai persistência e consulta de eventos de auditoria.
type AuditRepository interface {
	Insert(ctx context.Context, ev audit.AuditEvent, retainUntil *time.Time) error
	IsWorkspaceAdmin(ctx context.Context, workspaceID, userID string) (bool, error)
	List(ctx context.Context, filter AuditFilter) (*AuditPage, error)
}
