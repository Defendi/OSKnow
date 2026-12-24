package domain

import (
	"context"
	"time"
)

// CreateWorkspaceParams define os dados para criação transacional de workspace + membro Administrador.
type CreateWorkspaceParams struct {
	Name        string
	Slug        string
	Description string
	OwnerUserID string
}

// UpdateWorkspaceParams define os campos editáveis de um workspace.
type UpdateWorkspaceParams struct {
	WorkspaceID string
	Name        string
	Description string
}

// CreateInvitationParams define os dados para persistência de um convite com hash SHA-256.
type CreateInvitationParams struct {
	WorkspaceID     string
	Email           string
	Role            string
	TokenHash       string
	InvitedByUserID string
	ExpiresAt       time.Time
}

// WorkspaceRepository define a porta de persistência multi-tenant para workspaces, membros e convites.
type WorkspaceRepository interface {
	ListWorkspacesByUser(ctx context.Context, userID string) ([]Workspace, error)
	CountWorkspacesByUser(ctx context.Context, userID string) (int, error)
	CreateWorkspace(ctx context.Context, params CreateWorkspaceParams) (*Workspace, error)
	UpdateWorkspace(ctx context.Context, params UpdateWorkspaceParams) (*Workspace, error)
	DeleteWorkspace(ctx context.Context, workspaceID, userID string) error
	GetWorkspaceForMember(ctx context.Context, workspaceID, userID string) (*Workspace, error)
	GetMembership(ctx context.Context, workspaceID, userID string) (*WorkspaceMember, error)
	ListMembers(ctx context.Context, workspaceID string) ([]WorkspaceMember, error)
	AddMemberByEmailOrID(ctx context.Context, workspaceID, email, targetUserID, role string) (*WorkspaceMember, error)
	UpdateMemberRole(ctx context.Context, workspaceID, targetUserID, newRole string) (*WorkspaceMember, error)
	RemoveMember(ctx context.Context, workspaceID, targetUserID string) error
	CreateInvitation(ctx context.Context, params CreateInvitationParams) (*Invitation, error)
	AcceptInvitation(ctx context.Context, tokenHash, userID string) (*WorkspaceMember, error)
}

// TokenGenerator abstrai a geração e o hashing criptográfico de tokens de convite.
type TokenGenerator interface {
	Generate() (rawToken string, tokenHash string, err error)
	Hash(rawToken string) string
}
