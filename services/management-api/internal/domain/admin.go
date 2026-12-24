package domain

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound           = errors.New("recurso não encontrado")
	ErrValidation         = errors.New("dados inválidos")
	ErrConflict           = errors.New("conflito de estado")
	ErrForbidden          = errors.New("acesso negado")
	ErrUpstream           = errors.New("falha ao comunicar com serviço interno")
	ErrSelfDeactivate     = errors.New("não é permitido desativar a própria conta administrativa")
	ErrLastWorkspaceAdmin = errors.New("usuário é o único administrador do workspace; confirme com force=true ou promova outro responsável")
)

const (
	WorkspaceStatusActive    = "active"
	WorkspaceStatusSuspended = "suspended"

	ConnectionTypeAPIKey   = "api_key"
	ConnectionTypeMCPToken = "mcp_token"

	APIKeyPrefix   = "osk_live_"
	MCPTokenPrefix = "osk_mcp_"

	DefaultMaxDocuments      = 100
	DefaultStorageLimitBytes = int64(536870912)

	ImportStatusPending                  = "pendente"
	ImportStatusProcessing               = "processando"
	ImportStatusCompleted                = "concluído"
	ImportStatusError                    = "erro"
	ImportStatusCancelled                = "cancelado"
	ImportBatchStatusCompletedWithErrors = "concluído_com_erros"
	ImportCancelledByAdminMsg            = "Cancelado pelo administrador"
)

// AdminUser representa a visão administrativa de um usuário da plataforma.
type AdminUser struct {
	ID              string     `json:"id"`
	Name            string     `json:"name"`
	Email           string     `json:"email"`
	AuthProvider    string     `json:"auth_provider"`
	PlatformRole    string     `json:"platform_role"`
	IsActive        bool       `json:"is_active"`
	WorkspacesCount int        `json:"workspaces_count"`
	LastLoginAt     *time.Time `json:"last_login_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
}

// ListUsersFilter define os filtros de consulta de usuários administrativos.
type ListUsersFilter struct {
	Query    string
	Provider string
	Role     string
	Status   string
	Limit    int
	Offset   int
}

// AdminUserList representa a listagem paginada de usuários.
type AdminUserList struct {
	Users []AdminUser `json:"users"`
	Total int         `json:"total"`
}

// UserWorkspaceMembership representa o vínculo de um usuário em um workspace.
type UserWorkspaceMembership struct {
	WorkspaceID   string    `json:"workspace_id"`
	WorkspaceName string    `json:"workspace_name"`
	WorkspaceSlug string    `json:"workspace_slug"`
	Role          string    `json:"role"`
	CreatedAt     time.Time `json:"created_at"`
}

// AdminQuotaItem representa o consumo e limite de cota de um workspace na visão global.
type AdminQuotaItem struct {
	WorkspaceID       string  `json:"workspace_id"`
	WorkspaceName     string  `json:"workspace_name"`
	WorkspaceSlug     string  `json:"workspace_slug"`
	Status            string  `json:"status"`
	DocumentsCount    int64   `json:"documents_count"`
	MaxDocuments      int64   `json:"max_documents"`
	DocumentsPercent  float64 `json:"documents_percent"`
	StorageUsedBytes  int64   `json:"storage_used_bytes"`
	StorageLimitBytes int64   `json:"storage_limit_bytes"`
	HealthStatus      string  `json:"health_status"`
}

// UpdateQuotaInput representa os novos limites de cota de um workspace.
type UpdateQuotaInput struct {
	MaxDocuments      int64  `json:"max_documents"`
	StorageLimitBytes *int64 `json:"storage_limit_bytes,omitempty"`
}

// UpdateQuotaResult representa o resultado da atualização de cota de um workspace.
type UpdateQuotaResult struct {
	Quota   AdminQuotaItem `json:"quota"`
	Warning *string        `json:"warning"`
}

// AdminWorkspace representa a visão administrativa global de um workspace.
type AdminWorkspace struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Slug           string    `json:"slug"`
	Description    string    `json:"description"`
	Status         string    `json:"status"`
	OwnerUserID    string    `json:"owner_user_id"`
	MembersCount   int       `json:"members_count"`
	DocumentsCount int64     `json:"documents_count"`
	MaxDocuments   int64     `json:"max_documents"`
	CreatedAt      time.Time `json:"created_at"`
}

// ListWorkspacesFilter define filtros para listagem global de workspaces.
type ListWorkspacesFilter struct {
	Query  string
	Status string
}

// CreateAdminWorkspaceInput define os dados para criação administrativa de workspace.
type CreateAdminWorkspaceInput struct {
	Name         string `json:"name"`
	Description  string `json:"description"`
	MaxDocuments int64  `json:"max_documents"`
	OwnerUserID  string `json:"owner_user_id"`
}

// UpdateAdminWorkspaceInput define os dados para edição administrativa de workspace.
type UpdateAdminWorkspaceInput struct {
	Name         *string `json:"name,omitempty"`
	Description  *string `json:"description,omitempty"`
	MaxDocuments *int64  `json:"max_documents,omitempty"`
	Status       *string `json:"status,omitempty"`
}

// WorkspaceMemberItem representa um usuário vinculado a um workspace na visão administrativa.
type WorkspaceMemberItem struct {
	UserID    string    `json:"user_id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

// WorkspaceImpact resume o impacto da exclusão de um workspace.
type WorkspaceImpact struct {
	WorkspaceID          string `json:"workspace_id"`
	WorkspaceName        string `json:"workspace_name"`
	DocumentsCount       int64  `json:"documents_count"`
	MembersCount         int    `json:"members_count"`
	ActiveAPIKeysCount   int    `json:"active_api_keys_count"`
	ActiveMCPTokensCount int    `json:"active_mcp_tokens_count"`
}

// AdminConnection representa uma credencial API Key REST ou Token MCP na visão global.
type AdminConnection struct {
	ID            string     `json:"id"`
	Type          string     `json:"type"`
	Name          string     `json:"name"`
	PrefixMasked  string     `json:"prefix_masked"`
	WorkspaceID   string     `json:"workspace_id"`
	WorkspaceName string     `json:"workspace_name"`
	Scopes        []string   `json:"scopes"`
	ReadOnly      bool       `json:"read_only"`
	CreatorEmail  string     `json:"creator_email"`
	CreatedAt     time.Time  `json:"created_at"`
	LastUsedAt    *time.Time `json:"last_used_at,omitempty"`
	ExpiresAt     *time.Time `json:"expires_at,omitempty"`
	RevokedAt     *time.Time `json:"revoked_at,omitempty"`
	Status        string     `json:"status"`
}

// ListConnectionsFilter define os filtros de listagem de conexões API/MCP.
type ListConnectionsFilter struct {
	Type        string
	WorkspaceID string
	Status      string
	Scope       string
}

// CreateConnectionInput define os parâmetros de emissão de nova conexão API/MCP.
type CreateConnectionInput struct {
	Type        string     `json:"type"`
	WorkspaceID string     `json:"workspace_id"`
	UserID      string     `json:"user_id,omitempty"`
	Name        string     `json:"name"`
	Scopes      []string   `json:"scopes"`
	ReadOnly    bool       `json:"read_only"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
}

// CreateConnectionParams são os parâmetros persistidos no banco (já com prefixo e hash).
type CreateConnectionParams struct {
	Type         string
	WorkspaceID  string
	UserID       string
	Name         string
	Prefix       string
	SecretHash   string
	Scopes       []string
	ReadOnly     bool
	ExpiresAt    *time.Time
	ActorUserID  string
}

// CreateConnectionResult retorna os metadados da conexão e o segredo exibido uma única vez.
type CreateConnectionResult struct {
	Connection AdminConnection `json:"connection"`
	Secret     string          `json:"secret"`
}

// RevokeConnectionResult retorna o estado revogado da conexão.
type RevokeConnectionResult struct {
	ID        string    `json:"id"`
	Type      string    `json:"type"`
	Status    string    `json:"status"`
	RevokedAt time.Time `json:"revoked_at"`
}

// UsabilityFilter define o recorte de datas e workspace opcional para o dashboard de usabilidade.
type UsabilityFilter struct {
	From        time.Time
	To          time.Time
	WorkspaceID string
}

// UsabilitySummary agrupa os totais consolidados do período.
type UsabilitySummary struct {
	DocumentsCreated  int64 `json:"documents_created"`
	DocumentsIngested int64 `json:"documents_ingested"`
	Searches          int64 `json:"searches"`
	RESTCalls         int64 `json:"rest_calls"`
	MCPCalls          int64 `json:"mcp_calls"`
	ActiveUsers       int64 `json:"active_users"`
}

// DocumentsDailyPoint representa um ponto diário de documentos criados e ingeridos.
type DocumentsDailyPoint struct {
	Date     string `json:"date"`
	Created  int64  `json:"created"`
	Ingested int64  `json:"ingested"`
}

// SearchesDailyPoint representa um ponto diário de buscas executadas.
type SearchesDailyPoint struct {
	Date  string `json:"date"`
	Count int64  `json:"count"`
}

// IntegrationsDailyPoint representa um ponto diário de chamadas REST e MCP.
type IntegrationsDailyPoint struct {
	Date      string `json:"date"`
	RESTCalls int64  `json:"rest_calls"`
	MCPCalls  int64  `json:"mcp_calls"`
}

// ActiveUsersDailyPoint representa um ponto diário de usuários ativos.
type ActiveUsersDailyPoint struct {
	Date        string `json:"date"`
	ActiveUsers int64  `json:"active_users"`
}

// UsabilitySeries agrupa as séries temporais diárias.
type UsabilitySeries struct {
	DocumentsDaily    []DocumentsDailyPoint    `json:"documents_daily"`
	SearchesDaily     []SearchesDailyPoint     `json:"searches_daily"`
	IntegrationsDaily []IntegrationsDailyPoint `json:"integrations_daily"`
	ActiveUsersDaily  []ActiveUsersDailyPoint  `json:"active_users_daily"`
}

// WorkspaceRankingItem representa o consumo consolidado de um workspace no período.
type WorkspaceRankingItem struct {
	WorkspaceID    string `json:"workspace_id"`
	WorkspaceName  string `json:"workspace_name"`
	DocumentsCount int64  `json:"documents_count"`
	MaxDocuments   int64  `json:"max_documents"`
	SearchesCount  int64  `json:"searches_count"`
	RESTCalls      int64  `json:"rest_calls"`
	MCPCalls       int64  `json:"mcp_calls"`
}

// AdminWebhook representa a visão global de um webhook sem expor segredos.
type AdminWebhook struct {
	ID                 string     `json:"id"`
	WorkspaceID        string     `json:"workspace_id"`
	WorkspaceName      string     `json:"workspace_name"`
	Name               string     `json:"name"`
	TargetURL          string     `json:"target_url"`
	SecretPrefix       string     `json:"secret_prefix"`
	Events             []string   `json:"events"`
	IsActive           bool       `json:"is_active"`
	LastDeliveryStatus *int       `json:"last_delivery_status,omitempty"`
	LastDeliveredAt    *time.Time `json:"last_delivered_at,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
}

// AdminWebhookDelivery representa uma entrada do histórico de entregas na visão administrativa.
type AdminWebhookDelivery struct {
	ID           string    `json:"id"`
	WebhookID    string    `json:"webhook_id"`
	WorkspaceID  string    `json:"workspace_id"`
	EventType    string    `json:"event_type"`
	StatusCode   int       `json:"status_code"`
	Attempt      int       `json:"attempt"`
	DurationMs   int       `json:"duration_ms"`
	ErrorMessage string    `json:"error_message"`
	DeliveredAt  time.Time `json:"delivered_at"`
}

// ListAdminWebhooksFilter define filtros da listagem global de webhooks.
type ListAdminWebhooksFilter struct {
	WorkspaceID string
	Active      *bool
}

// UpdateAdminWebhookInput define campos editáveis de um webhook na visão administrativa.
type UpdateAdminWebhookInput struct {
	Name     *string `json:"name,omitempty"`
	IsActive *bool   `json:"is_active,omitempty"`
}

// UsabilityAnalytics é o payload completo do dashboard de usabilidade dos clientes.
type UsabilityAnalytics struct {
	From             string                 `json:"from"`
	To               string                 `json:"to"`
	WorkspaceID      *string                `json:"workspace_id"`
	Summary          UsabilitySummary       `json:"summary"`
	Series           UsabilitySeries        `json:"series"`
	WorkspaceRanking []WorkspaceRankingItem `json:"workspace_ranking"`
}

// AdminImportJob representa a visão administrativa global de um job de importação.
type AdminImportJob struct {
	ID            string    `json:"id"`
	BatchID       string    `json:"batch_id"`
	WorkspaceID   string    `json:"workspace_id"`
	WorkspaceName string    `json:"workspace_name"`
	NotebookID    string    `json:"notebook_id"`
	NotebookName  string    `json:"notebook_name"`
	OwnerID       string    `json:"owner_id"`
	OwnerName     string    `json:"owner_name"`
	OwnerEmail    string    `json:"owner_email"`
	DocumentID    *string   `json:"document_id,omitempty"`
	Filename      string    `json:"filename"`
	Extension     string    `json:"extension"`
	SizeBytes     int64     `json:"size_bytes"`
	StorageKey    string    `json:"-"`
	Status        string    `json:"status"`
	ErrorMessage  string    `json:"error_message,omitempty"`
	Attempts      int       `json:"attempts"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// ListAdminImportsFilter define filtros e paginação da listagem global de importações.
type ListAdminImportsFilter struct {
	WorkspaceID string
	Status      string
	Query       string
	Limit       int
	Offset      int
}

// AdminImportList representa a listagem paginada de importações administrativas.
type AdminImportList struct {
	Imports []AdminImportJob `json:"imports"`
	Total   int              `json:"total"`
}

// CancelAdminImportResult representa o resultado do cancelamento administrativo de um job.
type CancelAdminImportResult struct {
	Job         AdminImportJob `json:"job"`
	BatchStatus string         `json:"batch_status"`
}

// DeleteAdminImportResult representa o resultado da exclusão administrativa de um job.
type DeleteAdminImportResult struct {
	Deleted         bool   `json:"deleted"`
	JobID           string `json:"job_id"`
	StorageDeleted  bool   `json:"storage_deleted"`
	DocumentDeleted bool   `json:"document_deleted"`
}

// CoreImportCleanupClient aciona o endpoint interno do serviço core para limpeza de artefatos de importação.
type CoreImportCleanupClient interface {
	CleanupImportArtifacts(ctx context.Context, actorUserID, correlationID, workspaceID, jobID, storageKey, documentID string, deleteDocument bool) (storageDeleted bool, documentDeleted bool, err error)
}

// AdminRepository define o contrato de persistência dos 5 módulos administrativos.
type AdminRepository interface {
	// Módulo 1: Usuários
	ListUsers(ctx context.Context, filter ListUsersFilter) (*AdminUserList, error)
	UpdateUserStatus(ctx context.Context, userID string, isActive bool) (*AdminUser, error)
	ListUserWorkspaces(ctx context.Context, userID string) ([]UserWorkspaceMembership, error)
	AddUserToWorkspace(ctx context.Context, userID, workspaceID, role string) (*UserWorkspaceMembership, error)
	UpdateUserWorkspaceRole(ctx context.Context, userID, workspaceID, role string) (*UserWorkspaceMembership, error)
	RemoveUserFromWorkspace(ctx context.Context, userID, workspaceID string, force bool) error

	// Módulo 2: Cotas
	ListQuotas(ctx context.Context) ([]AdminQuotaItem, error)
	UpdateQuota(ctx context.Context, workspaceID string, maxDocuments int64, storageLimitBytes *int64) (*AdminQuotaItem, error)

	// Módulo 3: Workspaces Globais
	ListWorkspaces(ctx context.Context, filter ListWorkspacesFilter) ([]AdminWorkspace, error)
	GetWorkspaceByID(ctx context.Context, workspaceID string) (*AdminWorkspace, error)
	CreateWorkspace(ctx context.Context, name, slug, description string, maxDocuments int64, ownerUserID string) (*AdminWorkspace, error)
	UpdateWorkspace(ctx context.Context, workspaceID string, input UpdateAdminWorkspaceInput) (*AdminWorkspace, error)
	UpdateWorkspaceStatus(ctx context.Context, workspaceID, status string) (*AdminWorkspace, error)
	GetWorkspaceImpact(ctx context.Context, workspaceID string) (*WorkspaceImpact, error)
	ListWorkspaceMembers(ctx context.Context, workspaceID string) ([]WorkspaceMemberItem, error)
	DeleteWorkspace(ctx context.Context, workspaceID string) error

	// Módulo 4: Conexões API/MCP
	ListConnections(ctx context.Context, filter ListConnectionsFilter) ([]AdminConnection, error)
	CreateConnection(ctx context.Context, params CreateConnectionParams) (*AdminConnection, error)
	RevokeConnection(ctx context.Context, connType, connID string, revokedAt time.Time) (*RevokeConnectionResult, error)

	// Módulo 5: Usabilidade dos Clientes
	GetUsabilityAnalytics(ctx context.Context, filter UsabilityFilter) (*UsabilityAnalytics, error)

	// Módulo 6: Webhooks Globais
	ListWebhooks(ctx context.Context, filter ListAdminWebhooksFilter) ([]AdminWebhook, error)
	UpdateWebhook(ctx context.Context, webhookID string, input UpdateAdminWebhookInput) (*AdminWebhook, error)
	DeleteWebhook(ctx context.Context, webhookID string) error
	ListWebhookDeliveries(ctx context.Context, webhookID string, limit int) ([]AdminWebhookDelivery, error)

	// Módulo 7: Importações Globais
	ListAdminImports(ctx context.Context, filter ListAdminImportsFilter) (*AdminImportList, error)
	GetAdminImportJob(ctx context.Context, jobID string) (*AdminImportJob, error)
	CancelAdminImportJob(ctx context.Context, jobID string) (*CancelAdminImportResult, error)
	DeleteAdminImportJob(ctx context.Context, jobID string) error
}
