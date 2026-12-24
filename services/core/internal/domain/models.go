package domain

import "time"

const (
	RoleAdministrator = "Administrador"
	RoleMember        = "Membro"

	InvitationStatusPending  = "pending"
	InvitationStatusAccepted = "accepted"
	InvitationStatusRevoked  = "revoked"
	InvitationStatusExpired  = "expired"
)

// IsValidRole verifica se o papel informado é permitido em workspace_members e invitations.
func IsValidRole(role string) bool {
	return role == RoleAdministrator || role == RoleMember
}

// Workspace representa um tenant isolado do sistema.
type Workspace struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Slug           string    `json:"slug"`
	Description    string    `json:"description,omitempty"`
	Status         string    `json:"status,omitempty"`
	MaxDocuments   int64     `json:"max_documents,omitempty"`
	DocumentsCount int64     `json:"documents_count"`
	IsPersonal     bool      `json:"is_personal"`
	OwnerUserID    string    `json:"owner_user_id"`
	Role           string    `json:"role,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// WorkspaceMember representa o vínculo ativo de um usuário em um workspace.
type WorkspaceMember struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspace_id"`
	UserID      string    `json:"user_id"`
	Email       string    `json:"email,omitempty"`
	Name        string    `json:"name,omitempty"`
	Role        string    `json:"role"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Invitation representa um convite de ingresso em um workspace (sem expor token_hash).
type Invitation struct {
	ID              string     `json:"id"`
	WorkspaceID     string     `json:"workspace_id"`
	Email           string     `json:"email"`
	Role            string     `json:"role"`
	InvitedByUserID string     `json:"invited_by_user_id"`
	Status          string     `json:"status"`
	ExpiresAt       time.Time  `json:"expires_at"`
	AcceptedAt      *time.Time `json:"accepted_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
}

// CreateInvitationResult contém o convite persistido e o token bruto retornado apenas na criação.
type CreateInvitationResult struct {
	Invitation Invitation `json:"invitation"`
	Token      string     `json:"token"`
}
