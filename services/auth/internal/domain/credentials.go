package domain

import (
	"context"
	"errors"
	"time"
)

const (
	// APIKeyPrefix identifica credenciais programáticas do canal REST API.
	APIKeyPrefix = "osk_live_"
	// MCPTokenPrefix identifica credenciais programáticas do canal MCP.
	MCPTokenPrefix = "osk_mcp_"
	// LegacyAPIKeyPrefix identifica prefixo alternativo de API Key para rejeição cruzada.
	LegacyAPIKeyPrefix = "osk_api_"
)

var (
	// ErrForbidden indica que o usuário não possui permissão para a operação no workspace.
	ErrForbidden = errors.New("acesso negado")
	// ErrNotFound indica que o recurso solicitado não foi encontrado.
	ErrNotFound = errors.New("recurso não encontrado")
	// ErrChannelMismatch indica tentativa de uso de credencial em canal incompatível (REST vs MCP).
	ErrChannelMismatch = errors.New("credencial incompatível com este canal")
)

// APIKey representa os metadados públicos/administrativos de uma API Key (sem segredo bruto nem hash).
type APIKey struct {
	ID              string     `json:"id"`
	WorkspaceID     string     `json:"workspace_id"`
	CreatedByUserID string     `json:"created_by_user_id"`
	Name            string     `json:"name"`
	KeyPrefix       string     `json:"key_prefix"`
	Scopes          []string   `json:"scopes"`
	ReadOnly        bool       `json:"read_only"`
	ExpiresAt       *time.Time `json:"expires_at,omitempty"`
	RevokedAt       *time.Time `json:"revoked_at,omitempty"`
	LastUsedAt      *time.Time `json:"last_used_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
}

// APIKeyCreated contém o segredo completo retornado uma única vez na criação ou rotação.
type APIKeyCreated struct {
	APIKey APIKey `json:"api_key"`
	Secret string `json:"secret"`
}

// APIKeyValidation representa o contexto autorizado após validação de uma API Key REST.
type APIKeyValidation struct {
	Valid           bool     `json:"valid"`
	KeyID           string   `json:"key_id"`
	WorkspaceID     string   `json:"workspace_id"`
	CreatedByUserID string   `json:"created_by_user_id"`
	Scopes          []string `json:"scopes"`
	ReadOnly        bool     `json:"read_only"`
}

// MCPTokenScopes define os escopos declarados em um Token MCP.
type MCPTokenScopes struct {
	CollectionIDs []string `json:"collection_ids"`
	NotebookIDs   []string `json:"notebook_ids"`
}

// MCPToken representa os metadados de um Token MCP (sem segredo bruto nem hash).
type MCPToken struct {
	ID          string         `json:"id"`
	WorkspaceID string         `json:"workspace_id"`
	UserID      string         `json:"user_id"`
	Name        string         `json:"name"`
	TokenPrefix string         `json:"token_prefix"`
	Scopes      MCPTokenScopes `json:"scopes"`
	ReadOnly    bool           `json:"read_only"`
	ExpiresAt   *time.Time     `json:"expires_at,omitempty"`
	RevokedAt   *time.Time     `json:"revoked_at,omitempty"`
	LastUsedAt  *time.Time     `json:"last_used_at,omitempty"`
	CreatedAt   time.Time      `json:"created_at"`
}

// MCPTokenCreated contém o segredo completo retornado uma única vez na criação ou rotação.
type MCPTokenCreated struct {
	MCPToken MCPToken `json:"mcp_token"`
	Secret   string   `json:"secret"`
}

// MCPTokenValidation representa o contexto autorizado e a interseção dinâmica de escopos de um Token MCP.
type MCPTokenValidation struct {
	Valid           bool           `json:"valid"`
	TokenID         string         `json:"token_id"`
	WorkspaceID     string         `json:"workspace_id"`
	UserID          string         `json:"user_id"`
	Role            string         `json:"role"`
	ReadOnly        bool           `json:"read_only"`
	DeclaredScopes  MCPTokenScopes `json:"declared_scopes"`
	EffectiveScopes MCPTokenScopes `json:"effective_scopes"`
}

// CreateAPIKeyParams agrupa parâmetros persistidos ao criar uma API Key.
type CreateAPIKeyParams struct {
	WorkspaceID     string
	CreatedByUserID string
	Name            string
	KeyPrefix       string
	SecretHash      string
	Scopes          []string
	ReadOnly        bool
	ExpiresAt       *time.Time
}

// CreateMCPTokenParams agrupa parâmetros persistidos ao criar um Token MCP.
type CreateMCPTokenParams struct {
	WorkspaceID string
	UserID      string
	Name        string
	TokenPrefix string
	SecretHash  string
	Scopes      MCPTokenScopes
	ReadOnly    bool
	ExpiresAt   *time.Time
}

// CredentialsRepository define operações de persistência para API Keys e Tokens MCP.
type CredentialsRepository interface {
	GetWorkspaceMemberRole(ctx context.Context, workspaceID, userID string) (string, error)

	CreateAPIKey(ctx context.Context, params CreateAPIKeyParams) (*APIKey, error)
	ListAPIKeys(ctx context.Context, workspaceID string) ([]APIKey, error)
	RotateAPIKey(ctx context.Context, workspaceID, keyID, newPrefix, newHash string, rotatedAt time.Time) (*APIKey, error)
	RevokeAPIKey(ctx context.Context, workspaceID, keyID string, revokedAt time.Time) error
	ValidateAPIKey(ctx context.Context, secretHash string, now time.Time) (*APIKeyValidation, error)

	CreateMCPToken(ctx context.Context, params CreateMCPTokenParams) (*MCPToken, error)
	ListMCPTokens(ctx context.Context, workspaceID, userID string) ([]MCPToken, error)
	RotateMCPToken(ctx context.Context, workspaceID, userID, tokenID, newPrefix, newHash string, rotatedAt time.Time) (*MCPToken, error)
	RevokeMCPToken(ctx context.Context, workspaceID, userID, tokenID string, revokedAt time.Time) error
	ValidateMCPToken(ctx context.Context, secretHash string, now time.Time) (*MCPTokenValidation, error)
}
