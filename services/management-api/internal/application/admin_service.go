package application

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/osknow/osknow/services/management-api/internal/domain"
	"github.com/osknow/osknow/services/shared/audit"
)

const (
	maxWorkspaceNameLen  = 120
	maxCredentialNameLen = 120
	credentialPrefixLen  = 16
	credentialRandBytes  = 32
)

// AdminService implementa as regras de governança dos módulos do Painel Administrativo.
type AdminService struct {
	repo        domain.AdminRepository
	auditPub    audit.Publisher
	coreCleanup domain.CoreImportCleanupClient
	now         func() time.Time
}

// NewAdminService instancia o serviço administrativo global.
func NewAdminService(repo domain.AdminRepository, auditPub audit.Publisher) *AdminService {
	if auditPub == nil {
		auditPub = audit.NoopPublisher{}
	}
	return &AdminService{
		repo:     repo,
		auditPub: auditPub,
		now:      func() time.Time { return time.Now().UTC() },
	}
}

// WithCoreCleanupClient configura o cliente interno para limpeza de artefatos de importação no serviço core.
func (s *AdminService) WithCoreCleanupClient(client domain.CoreImportCleanupClient) *AdminService {
	s.coreCleanup = client
	return s
}

// WithClock sobrescreve o relógio para testes determinísticos.
func (s *AdminService) WithClock(now func() time.Time) *AdminService {
	if now != nil {
		s.now = now
	}
	return s
}

// ListUsers lista usuários com filtros de busca, provedor, papel e status.
func (s *AdminService) ListUsers(ctx context.Context, filter domain.ListUsersFilter) (*domain.AdminUserList, error) {
	if filter.Provider != "" && filter.Provider != "local" && filter.Provider != "google" && filter.Provider != "lldap" {
		return nil, fmt.Errorf("%w: provedor inválido", domain.ErrValidation)
	}
	if filter.Role != "" && filter.Role != "admin" && filter.Role != "user" {
		return nil, fmt.Errorf("%w: papel de plataforma inválido", domain.ErrValidation)
	}
	if filter.Status != "" && filter.Status != "active" && filter.Status != "inactive" {
		return nil, fmt.Errorf("%w: status inválido", domain.ErrValidation)
	}
	return s.repo.ListUsers(ctx, filter)
}

// UpdateUserStatus ativa ou desativa um usuário, bloqueando auto-desativação e registrando auditoria.
func (s *AdminService) UpdateUserStatus(ctx context.Context, actorUserID, correlationID, targetUserID string, isActive bool) (*domain.AdminUser, error) {
	if !isUUID(targetUserID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrValidation)
	}
	if targetUserID == actorUserID && !isActive {
		return nil, domain.ErrSelfDeactivate
	}

	user, err := s.repo.UpdateUserStatus(ctx, targetUserID, isActive)
	if err != nil {
		return nil, err
	}

	action := "admin.user.activate"
	if !isActive {
		action = "admin.user.deactivate"
	}
	s.publishAudit(actorUserID, correlationID, "platform", "admin_user", targetUserID, action, map[string]any{
		"is_active": isActive,
	})
	return user, nil
}

// ListUserWorkspaces lista os workspaces vinculados a um usuário.
func (s *AdminService) ListUserWorkspaces(ctx context.Context, userID string) ([]domain.UserWorkspaceMembership, error) {
	if !isUUID(userID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrValidation)
	}
	return s.repo.ListUserWorkspaces(ctx, userID)
}

// AddUserToWorkspace adiciona um usuário a um workspace com papel Administrador ou Membro.
func (s *AdminService) AddUserToWorkspace(ctx context.Context, actorUserID, correlationID, userID, workspaceID, role string) (*domain.UserWorkspaceMembership, error) {
	if !isUUID(userID) || !isUUID(workspaceID) {
		return nil, fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}
	if !isValidWorkspaceRole(role) {
		return nil, fmt.Errorf("%w: papel deve ser Administrador ou Membro", domain.ErrValidation)
	}
	m, err := s.repo.AddUserToWorkspace(ctx, userID, workspaceID, role)
	if err != nil {
		return nil, err
	}
	s.publishAudit(actorUserID, correlationID, workspaceID, "workspace_member", userID, "admin.user.workspace.add", map[string]any{
		"role": role,
	})
	return m, nil
}

// UpdateUserWorkspaceRole atualiza o papel do usuário em um workspace.
func (s *AdminService) UpdateUserWorkspaceRole(ctx context.Context, actorUserID, correlationID, userID, workspaceID, role string) (*domain.UserWorkspaceMembership, error) {
	if !isUUID(userID) || !isUUID(workspaceID) {
		return nil, fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}
	if !isValidWorkspaceRole(role) {
		return nil, fmt.Errorf("%w: papel deve ser Administrador ou Membro", domain.ErrValidation)
	}
	m, err := s.repo.UpdateUserWorkspaceRole(ctx, userID, workspaceID, role)
	if err != nil {
		return nil, err
	}
	s.publishAudit(actorUserID, correlationID, workspaceID, "workspace_member", userID, "admin.user.workspace.update_role", map[string]any{
		"role": role,
	})
	return m, nil
}

// RemoveUserFromWorkspace remove o usuário de um workspace (com proteção de último administrador).
func (s *AdminService) RemoveUserFromWorkspace(ctx context.Context, actorUserID, correlationID, userID, workspaceID string, force bool) error {
	if !isUUID(userID) || !isUUID(workspaceID) {
		return fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}
	if err := s.repo.RemoveUserFromWorkspace(ctx, userID, workspaceID, force); err != nil {
		return err
	}
	s.publishAudit(actorUserID, correlationID, workspaceID, "workspace_member", userID, "admin.user.workspace.remove", map[string]any{
		"force": force,
	})
	return nil
}

// ListQuotas lista todas as cotas de workspaces da plataforma.
func (s *AdminService) ListQuotas(ctx context.Context) ([]domain.AdminQuotaItem, error) {
	return s.repo.ListQuotas(ctx)
}

// UpdateQuota valida e atualiza atomicamente a cota de um workspace.
func (s *AdminService) UpdateQuota(ctx context.Context, actorUserID, correlationID, workspaceID string, input domain.UpdateQuotaInput) (*domain.UpdateQuotaResult, error) {
	if !isUUID(workspaceID) {
		return nil, fmt.Errorf("%w: workspace_id inválido", domain.ErrValidation)
	}
	if input.MaxDocuments <= 0 {
		return nil, fmt.Errorf("%w: max_documents deve ser um inteiro positivo", domain.ErrValidation)
	}
	if input.StorageLimitBytes != nil && *input.StorageLimitBytes <= 0 {
		return nil, fmt.Errorf("%w: storage_limit_bytes deve ser maior que zero", domain.ErrValidation)
	}

	q, err := s.repo.UpdateQuota(ctx, workspaceID, input.MaxDocuments, input.StorageLimitBytes)
	if err != nil {
		return nil, err
	}

	var warning *string
	if q.DocumentsCount >= q.MaxDocuments {
		msg := "workspace ficou acima de 100% da cota (somente leitura/exclusão)"
		warning = &msg
	}

	s.publishAudit(actorUserID, correlationID, workspaceID, "workspace_quota", workspaceID, "admin.quota.update", map[string]any{
		"max_documents":       q.MaxDocuments,
		"storage_limit_bytes": q.StorageLimitBytes,
	})

	return &domain.UpdateQuotaResult{
		Quota:   *q,
		Warning: warning,
	}, nil
}

// ListWorkspaces lista todos os workspaces globais.
func (s *AdminService) ListWorkspaces(ctx context.Context, filter domain.ListWorkspacesFilter) ([]domain.AdminWorkspace, error) {
	if filter.Status != "" && filter.Status != domain.WorkspaceStatusActive && filter.Status != domain.WorkspaceStatusSuspended {
		return nil, fmt.Errorf("%w: status de workspace inválido", domain.ErrValidation)
	}
	return s.repo.ListWorkspaces(ctx, filter)
}

// CreateWorkspace cria um novo workspace global.
func (s *AdminService) CreateWorkspace(ctx context.Context, actorUserID, correlationID string, input domain.CreateAdminWorkspaceInput) (*domain.AdminWorkspace, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" || len([]rune(name)) > maxWorkspaceNameLen {
		return nil, fmt.Errorf("%w: nome do workspace é obrigatório (máx %d caracteres)", domain.ErrValidation, maxWorkspaceNameLen)
	}
	maxDocs := input.MaxDocuments
	if maxDocs == 0 {
		maxDocs = domain.DefaultMaxDocuments
	}
	if maxDocs < 0 {
		return nil, fmt.Errorf("%w: max_documents deve ser maior que zero", domain.ErrValidation)
	}
	ownerID := strings.TrimSpace(input.OwnerUserID)
	if ownerID == "" {
		ownerID = actorUserID
	}
	if !isUUID(ownerID) {
		return nil, fmt.Errorf("%w: owner_user_id inválido", domain.ErrValidation)
	}

	slug, err := buildSlug(name)
	if err != nil {
		return nil, fmt.Errorf("falha ao gerar slug: %w", err)
	}

	ws, err := s.repo.CreateWorkspace(ctx, name, slug, strings.TrimSpace(input.Description), maxDocs, ownerID)
	if err != nil {
		return nil, err
	}

	s.publishAudit(actorUserID, correlationID, ws.ID, "workspace", ws.ID, "admin.workspace.create", map[string]any{
		"name":          ws.Name,
		"max_documents": ws.MaxDocuments,
	})
	return ws, nil
}

// UpdateWorkspace atualiza metadados, cota ou status de um workspace global.
func (s *AdminService) UpdateWorkspace(ctx context.Context, actorUserID, correlationID, workspaceID string, input domain.UpdateAdminWorkspaceInput) (*domain.AdminWorkspace, error) {
	if !isUUID(workspaceID) {
		return nil, fmt.Errorf("%w: workspace_id inválido", domain.ErrValidation)
	}
	if input.Name != nil {
		trimmed := strings.TrimSpace(*input.Name)
		if trimmed == "" || len([]rune(trimmed)) > maxWorkspaceNameLen {
			return nil, fmt.Errorf("%w: nome do workspace inválido", domain.ErrValidation)
		}
	}
	if input.MaxDocuments != nil && *input.MaxDocuments <= 0 {
		return nil, fmt.Errorf("%w: max_documents deve ser maior que zero", domain.ErrValidation)
	}
	if input.Status != nil {
		st := strings.TrimSpace(*input.Status)
		if st != domain.WorkspaceStatusActive && st != domain.WorkspaceStatusSuspended {
			return nil, fmt.Errorf("%w: status deve ser active ou suspended", domain.ErrValidation)
		}
	}

	ws, err := s.repo.UpdateWorkspace(ctx, workspaceID, input)
	if err != nil {
		return nil, err
	}

	s.publishAudit(actorUserID, correlationID, workspaceID, "workspace", workspaceID, "admin.workspace.update", map[string]any{
		"name":          ws.Name,
		"status":        ws.Status,
		"max_documents": ws.MaxDocuments,
	})
	return ws, nil
}

// UpdateWorkspaceStatus suspende ou reativa um workspace.
func (s *AdminService) UpdateWorkspaceStatus(ctx context.Context, actorUserID, correlationID, workspaceID, status string) (*domain.AdminWorkspace, error) {
	if !isUUID(workspaceID) {
		return nil, fmt.Errorf("%w: workspace_id inválido", domain.ErrValidation)
	}
	st := strings.TrimSpace(status)
	if st != domain.WorkspaceStatusActive && st != domain.WorkspaceStatusSuspended {
		return nil, fmt.Errorf("%w: status deve ser active ou suspended", domain.ErrValidation)
	}

	ws, err := s.repo.UpdateWorkspaceStatus(ctx, workspaceID, st)
	if err != nil {
		return nil, err
	}

	s.publishAudit(actorUserID, correlationID, workspaceID, "workspace", workspaceID, "admin.workspace.status", map[string]any{
		"status": st,
	})
	return ws, nil
}

// GetWorkspaceImpact retorna o resumo de impacto da exclusão de um workspace.
func (s *AdminService) GetWorkspaceImpact(ctx context.Context, workspaceID string) (*domain.WorkspaceImpact, error) {
	if !isUUID(workspaceID) {
		return nil, fmt.Errorf("%w: workspace_id inválido", domain.ErrValidation)
	}
	return s.repo.GetWorkspaceImpact(ctx, workspaceID)
}

// ListWorkspaceMembers lista os usuários vinculados a um workspace específico.
func (s *AdminService) ListWorkspaceMembers(ctx context.Context, workspaceID string) ([]domain.WorkspaceMemberItem, error) {
	if !isUUID(workspaceID) {
		return nil, fmt.Errorf("%w: workspace_id inválido", domain.ErrValidation)
	}
	return s.repo.ListWorkspaceMembers(ctx, workspaceID)
}

// DeleteWorkspace exclui um workspace exigindo confirmação exata do nome.
func (s *AdminService) DeleteWorkspace(ctx context.Context, actorUserID, correlationID, workspaceID, confirmName string) error {
	if !isUUID(workspaceID) {
		return fmt.Errorf("%w: workspace_id inválido", domain.ErrValidation)
	}
	ws, err := s.repo.GetWorkspaceByID(ctx, workspaceID)
	if err != nil {
		return err
	}
	if strings.TrimSpace(confirmName) != ws.Name {
		return fmt.Errorf("%w: confirm_name deve coincidir exatamente com o nome do workspace", domain.ErrValidation)
	}

	if err := s.repo.DeleteWorkspace(ctx, workspaceID); err != nil {
		return err
	}

	s.publishAudit(actorUserID, correlationID, "platform", "workspace", workspaceID, "admin.workspace.delete", map[string]any{
		"workspace_name": ws.Name,
	})
	return nil
}

// ListConnections lista API Keys REST e Tokens MCP globais.
func (s *AdminService) ListConnections(ctx context.Context, filter domain.ListConnectionsFilter) ([]domain.AdminConnection, error) {
	if filter.Type != "" && filter.Type != domain.ConnectionTypeAPIKey && filter.Type != domain.ConnectionTypeMCPToken {
		return nil, fmt.Errorf("%w: tipo de conexão inválido (api_key ou mcp_token)", domain.ErrValidation)
	}
	if filter.WorkspaceID != "" && !isUUID(filter.WorkspaceID) {
		return nil, fmt.Errorf("%w: workspace_id inválido", domain.ErrValidation)
	}
	if filter.Status != "" && filter.Status != "active" && filter.Status != "revoked" && filter.Status != "expired" {
		return nil, fmt.Errorf("%w: status inválido", domain.ErrValidation)
	}
	return s.repo.ListConnections(ctx, filter)
}

// CreateConnection gera uma nova API Key ou Token MCP, exibindo o segredo uma única vez.
func (s *AdminService) CreateConnection(ctx context.Context, actorUserID, correlationID string, input domain.CreateConnectionInput) (*domain.CreateConnectionResult, error) {
	connType := strings.TrimSpace(input.Type)
	if connType != domain.ConnectionTypeAPIKey && connType != domain.ConnectionTypeMCPToken {
		return nil, fmt.Errorf("%w: type deve ser api_key ou mcp_token", domain.ErrValidation)
	}
	if !isUUID(input.WorkspaceID) {
		return nil, fmt.Errorf("%w: workspace_id é obrigatório", domain.ErrValidation)
	}
	if input.UserID != "" && !isUUID(input.UserID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrValidation)
	}
	name := strings.TrimSpace(input.Name)
	if name == "" || len([]rune(name)) > maxCredentialNameLen {
		return nil, fmt.Errorf("%w: nome da credencial é obrigatório (máx %d caracteres)", domain.ErrValidation, maxCredentialNameLen)
	}
	scopes, err := validateConnectionScopes(input.Scopes)
	if err != nil {
		return nil, err
	}
	if input.ExpiresAt != nil && !input.ExpiresAt.After(s.now()) {
		return nil, fmt.Errorf("%w: expires_at deve ser uma data futura", domain.ErrValidation)
	}

	prefixBase := domain.APIKeyPrefix
	if connType == domain.ConnectionTypeMCPToken {
		prefixBase = domain.MCPTokenPrefix
	}
	secret, prefix, hash, err := generatePrefixedSecret(prefixBase)
	if err != nil {
		return nil, fmt.Errorf("falha ao gerar segredo: %w", err)
	}

	conn, err := s.repo.CreateConnection(ctx, domain.CreateConnectionParams{
		Type:        connType,
		WorkspaceID: input.WorkspaceID,
		UserID:      input.UserID,
		Name:        name,
		Prefix:      prefix,
		SecretHash:  hash,
		Scopes:      scopes,
		ReadOnly:    input.ReadOnly,
		ExpiresAt:   input.ExpiresAt,
		ActorUserID: actorUserID,
	})
	if err != nil {
		return nil, err
	}

	s.publishAudit(actorUserID, correlationID, input.WorkspaceID, "connection", conn.ID, "admin.connection.create", map[string]any{
		"type":   connType,
		"name":   name,
		"scopes": scopes,
	})

	return &domain.CreateConnectionResult{
		Connection: *conn,
		Secret:     secret,
	}, nil
}

// RevokeConnection revoga imediatamente uma API Key ou Token MCP.
func (s *AdminService) RevokeConnection(ctx context.Context, actorUserID, correlationID, connType, connID string) (*domain.RevokeConnectionResult, error) {
	if connType != domain.ConnectionTypeAPIKey && connType != domain.ConnectionTypeMCPToken {
		return nil, fmt.Errorf("%w: tipo de conexão inválido", domain.ErrValidation)
	}
	if !isUUID(connID) {
		return nil, fmt.Errorf("%w: id da conexão inválido", domain.ErrValidation)
	}

	res, err := s.repo.RevokeConnection(ctx, connType, connID, s.now())
	if err != nil {
		return nil, err
	}

	s.publishAudit(actorUserID, correlationID, "platform", "connection", connID, "admin.connection.revoke", map[string]any{
		"type": connType,
	})
	return res, nil
}

// GetUsabilityAnalytics valida período/workspace e retorna os dados analíticos de usabilidade.
func (s *AdminService) GetUsabilityAnalytics(ctx context.Context, fromRaw, toRaw, workspaceID string) (*domain.UsabilityAnalytics, error) {
	now := s.now().UTC()
	toDate := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	fromDate := toDate.AddDate(0, 0, -29)

	var err error
	if strings.TrimSpace(toRaw) != "" {
		toDate, err = time.Parse("2006-01-02", strings.TrimSpace(toRaw))
		if err != nil {
			return nil, fmt.Errorf("%w: formato de data final inválido (use YYYY-MM-DD)", domain.ErrValidation)
		}
	}
	if strings.TrimSpace(fromRaw) != "" {
		fromDate, err = time.Parse("2006-01-02", strings.TrimSpace(fromRaw))
		if err != nil {
			return nil, fmt.Errorf("%w: formato de data inicial inválido (use YYYY-MM-DD)", domain.ErrValidation)
		}
	}
	if fromDate.After(toDate) {
		return nil, fmt.Errorf("%w: data inicial não pode ser posterior à data final", domain.ErrValidation)
	}

	wsID := strings.TrimSpace(workspaceID)
	if wsID != "" && !isUUID(wsID) {
		return nil, fmt.Errorf("%w: workspace_id inválido", domain.ErrValidation)
	}

	return s.repo.GetUsabilityAnalytics(ctx, domain.UsabilityFilter{
		From:        fromDate,
		To:          toDate,
		WorkspaceID: wsID,
	})
}

func (s *AdminService) publishAudit(actorUserID, correlationID, workspaceID, resourceType, resourceID, action string, metadata map[string]any) {
	if s.auditPub == nil {
		return
	}
	s.auditPub.Publish(audit.AuditEvent{
		WorkspaceID:   workspaceID,
		ActorType:     audit.ActorHuman,
		ActorID:       actorUserID,
		ResourceType:  resourceType,
		ResourceID:    resourceID,
		Action:        action,
		Outcome:       audit.OutcomeSuccess,
		CorrelationID: correlationID,
		Metadata:      metadata,
		OccurredAt:    s.now(),
	})
}

func isValidWorkspaceRole(role string) bool {
	return role == "Administrador" || role == "Membro"
}

func validateConnectionScopes(scopes []string) ([]string, error) {
	seen := make(map[string]bool)
	out := make([]string, 0, len(scopes))
	for _, raw := range scopes {
		s := strings.ToLower(strings.TrimSpace(raw))
		if s == "" {
			continue
		}
		if s != "read" && s != "write" && s != "ingest" {
			return nil, fmt.Errorf("%w: escopo inválido (%s); permitidos: read, write, ingest", domain.ErrValidation, s)
		}
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: informe ao menos um escopo (read, write, ingest)", domain.ErrValidation)
	}
	return out, nil
}

func generatePrefixedSecret(prefixBase string) (secret, prefix, hash string, err error) {
	buf := make([]byte, credentialRandBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", "", "", err
	}
	secret = prefixBase + base64.RawURLEncoding.EncodeToString(buf)
	if len(secret) > credentialPrefixLen {
		prefix = secret[:credentialPrefixLen]
	} else {
		prefix = secret
	}
	sum := sha256.Sum256([]byte(secret))
	hash = hex.EncodeToString(sum[:])
	return secret, prefix, hash, nil
}

func buildSlug(name string) (string, error) {
	var b strings.Builder
	lastHyphen := false
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastHyphen = false
		} else if unicode.IsSpace(r) || r == '-' || r == '_' {
			if b.Len() > 0 && !lastHyphen {
				b.WriteByte('-')
				lastHyphen = true
			}
		}
		if b.Len() >= 40 {
			break
		}
	}
	base := strings.Trim(b.String(), "-")
	if base == "" {
		base = "workspace"
	}
	var suffix [4]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return "", err
	}
	return base + "-" + hex.EncodeToString(suffix[:]), nil
}

func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if ch != '-' {
				return false
			}
			continue
		}
		isHex := (ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')
		if !isHex {
			return false
		}
	}
	return true
}

// ListWebhooks lista webhooks de todos os workspaces sem expor segredos.
func (s *AdminService) ListWebhooks(ctx context.Context, filter domain.ListAdminWebhooksFilter) ([]domain.AdminWebhook, error) {
	if wsID := strings.TrimSpace(filter.WorkspaceID); wsID != "" && !isUUID(wsID) {
		return nil, fmt.Errorf("%w: workspace_id inválido", domain.ErrValidation)
	}
	return s.repo.ListWebhooks(ctx, filter)
}

// UpdateWebhook atualiza nome ou estado ativo de um webhook globalmente.
func (s *AdminService) UpdateWebhook(ctx context.Context, actorUserID, correlationID, webhookID string, input domain.UpdateAdminWebhookInput) (*domain.AdminWebhook, error) {
	if !isUUID(webhookID) {
		return nil, fmt.Errorf("%w: webhook_id inválido", domain.ErrValidation)
	}
	if input.Name != nil && (strings.TrimSpace(*input.Name) == "" || len([]rune(strings.TrimSpace(*input.Name))) > 120) {
		return nil, fmt.Errorf("%w: nome do webhook inválido", domain.ErrValidation)
	}
	updated, err := s.repo.UpdateWebhook(ctx, webhookID, input)
	if err != nil {
		return nil, err
	}
	s.publishAudit(actorUserID, correlationID, updated.WorkspaceID, "webhook", webhookID, "admin.webhook.update", map[string]any{
		"is_active": updated.IsActive,
	})
	return updated, nil
}

// DeleteWebhook remove um webhook globalmente registrando auditoria.
func (s *AdminService) DeleteWebhook(ctx context.Context, actorUserID, correlationID, webhookID string) error {
	if !isUUID(webhookID) {
		return fmt.Errorf("%w: webhook_id inválido", domain.ErrValidation)
	}
	if err := s.repo.DeleteWebhook(ctx, webhookID); err != nil {
		return err
	}
	s.publishAudit(actorUserID, correlationID, "platform", "webhook", webhookID, "admin.webhook.delete", nil)
	return nil
}

// ListWebhookDeliveries retorna o histórico de entregas de um webhook globalmente.
func (s *AdminService) ListWebhookDeliveries(ctx context.Context, webhookID string, limit int) ([]domain.AdminWebhookDelivery, error) {
	if !isUUID(webhookID) {
		return nil, fmt.Errorf("%w: webhook_id inválido", domain.ErrValidation)
	}
	return s.repo.ListWebhookDeliveries(ctx, webhookID, limit)
}

// ListImports lista jobs de importação de todos os workspaces com filtros e paginação.
func (s *AdminService) ListImports(ctx context.Context, filter domain.ListAdminImportsFilter) (*domain.AdminImportList, error) {
	if wsID := strings.TrimSpace(filter.WorkspaceID); wsID != "" {
		if !isUUID(wsID) {
			return nil, fmt.Errorf("%w: workspace_id inválido", domain.ErrValidation)
		}
		filter.WorkspaceID = wsID
	}
	if st := strings.TrimSpace(filter.Status); st != "" {
		if !isValidImportStatus(st) {
			return nil, fmt.Errorf("%w: status de importação inválido", domain.ErrValidation)
		}
		filter.Status = st
	}
	filter.Query = strings.TrimSpace(filter.Query)
	if filter.Limit <= 0 {
		filter.Limit = 50
	} else if filter.Limit > 200 {
		filter.Limit = 200
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	return s.repo.ListAdminImports(ctx, filter)
}

// CancelImport cancela um job de importação pendente ou em processamento e registra auditoria.
func (s *AdminService) CancelImport(ctx context.Context, actorUserID, correlationID, jobID string) (*domain.CancelAdminImportResult, error) {
	if !isUUID(jobID) {
		return nil, fmt.Errorf("%w: job_id inválido", domain.ErrValidation)
	}

	job, err := s.repo.GetAdminImportJob(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if job.Status != domain.ImportStatusPending && job.Status != domain.ImportStatusProcessing {
		return nil, fmt.Errorf("%w: somente importações pendentes ou em processamento podem ser canceladas", domain.ErrConflict)
	}

	res, err := s.repo.CancelAdminImportJob(ctx, jobID)
	if err != nil {
		return nil, err
	}

	s.publishAudit(actorUserID, correlationID, res.Job.WorkspaceID, "import_job", jobID, "admin.import.cancel", map[string]any{
		"batch_id":     res.Job.BatchID,
		"filename":     res.Job.Filename,
		"owner_id":     res.Job.OwnerID,
		"batch_status": res.BatchStatus,
	})
	return res, nil
}

// DeleteImport aciona a limpeza de artefatos no serviço core, remove o registro do job e registra auditoria.
func (s *AdminService) DeleteImport(ctx context.Context, actorUserID, correlationID, jobID string, deleteDocument bool) (*domain.DeleteAdminImportResult, error) {
	if !isUUID(jobID) {
		return nil, fmt.Errorf("%w: job_id inválido", domain.ErrValidation)
	}

	job, err := s.repo.GetAdminImportJob(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if job.Status == domain.ImportStatusProcessing {
		return nil, fmt.Errorf("%w: cancele a importação antes de excluí-la enquanto estiver em processamento", domain.ErrConflict)
	}
	if s.coreCleanup == nil {
		return nil, fmt.Errorf("%w: serviço de limpeza interna não configurado", domain.ErrUpstream)
	}

	docID := ""
	if job.DocumentID != nil {
		docID = strings.TrimSpace(*job.DocumentID)
	}

	storageDeleted, documentDeleted, err := s.coreCleanup.CleanupImportArtifacts(
		ctx,
		actorUserID,
		correlationID,
		job.WorkspaceID,
		job.ID,
		job.StorageKey,
		docID,
		deleteDocument,
	)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", domain.ErrUpstream, err)
	}

	if err := s.repo.DeleteAdminImportJob(ctx, jobID); err != nil {
		return nil, err
	}

	s.publishAudit(actorUserID, correlationID, job.WorkspaceID, "import_job", jobID, "admin.import.delete", map[string]any{
		"batch_id":         job.BatchID,
		"filename":         job.Filename,
		"owner_id":         job.OwnerID,
		"document_id":      docID,
		"delete_document":  deleteDocument,
		"storage_deleted":  storageDeleted,
		"document_deleted": documentDeleted,
	})

	return &domain.DeleteAdminImportResult{
		Deleted:         true,
		JobID:           job.ID,
		StorageDeleted:  storageDeleted,
		DocumentDeleted: documentDeleted,
	}, nil
}

func isValidImportStatus(status string) bool {
	switch status {
	case domain.ImportStatusPending,
		domain.ImportStatusProcessing,
		domain.ImportStatusCompleted,
		domain.ImportStatusError,
		domain.ImportStatusCancelled:
		return true
	default:
		return false
	}
}
