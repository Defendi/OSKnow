package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/osknow/osknow/services/management-api/internal/domain"
	"github.com/osknow/osknow/services/shared/audit"
)

const (
	testAdminID = "11111111-1111-4111-8111-111111111111"
	testUserID  = "22222222-2222-4222-8222-222222222222"
	testWSID    = "33333333-3333-4333-8333-333333333333"
	testConnID  = "44444444-4444-4444-8444-444444444444"
)

type stubAuditPub struct {
	events []audit.AuditEvent
}

func (s *stubAuditPub) Publish(ev audit.AuditEvent) { s.events = append(s.events, ev) }
func (s *stubAuditPub) Ping(context.Context) error  { return nil }
func (s *stubAuditPub) Close() error                { return nil }

type stubAdminRepo struct {
	userList        *domain.AdminUserList
	updatedUser     *domain.AdminUser
	memberships     []domain.UserWorkspaceMembership
	removeErr       error
	quotas          []domain.AdminQuotaItem
	updatedQuota    *domain.AdminQuotaItem
	workspaces      []domain.AdminWorkspace
	workspace       *domain.AdminWorkspace
	impact          *domain.WorkspaceImpact
	connections     []domain.AdminConnection
	createdConn     *domain.AdminConnection
	lastConnParams  domain.CreateConnectionParams
	revokedResult   *domain.RevokeConnectionResult
	usabilityResult *domain.UsabilityAnalytics
	deletedWSID     string
}

func (r *stubAdminRepo) ListUsers(_ context.Context, _ domain.ListUsersFilter) (*domain.AdminUserList, error) {
	return r.userList, nil
}

func (r *stubAdminRepo) UpdateUserStatus(_ context.Context, userID string, isActive bool) (*domain.AdminUser, error) {
	if r.updatedUser != nil {
		u := *r.updatedUser
		u.IsActive = isActive
		return &u, nil
	}
	return &domain.AdminUser{ID: userID, IsActive: isActive}, nil
}

func (r *stubAdminRepo) ListUserWorkspaces(_ context.Context, _ string) ([]domain.UserWorkspaceMembership, error) {
	return r.memberships, nil
}

func (r *stubAdminRepo) AddUserToWorkspace(_ context.Context, _, wsID, role string) (*domain.UserWorkspaceMembership, error) {
	return &domain.UserWorkspaceMembership{WorkspaceID: wsID, Role: role}, nil
}

func (r *stubAdminRepo) UpdateUserWorkspaceRole(_ context.Context, _, wsID, role string) (*domain.UserWorkspaceMembership, error) {
	return &domain.UserWorkspaceMembership{WorkspaceID: wsID, Role: role}, nil
}

func (r *stubAdminRepo) RemoveUserFromWorkspace(_ context.Context, _, _ string, _ bool) error {
	return r.removeErr
}

func (r *stubAdminRepo) ListQuotas(_ context.Context) ([]domain.AdminQuotaItem, error) {
	return r.quotas, nil
}

func (r *stubAdminRepo) UpdateQuota(_ context.Context, wsID string, maxDocs int64, storageLimit *int64) (*domain.AdminQuotaItem, error) {
	if r.updatedQuota != nil {
		q := *r.updatedQuota
		q.MaxDocuments = maxDocs
		return &q, nil
	}
	st := domain.DefaultStorageLimitBytes
	if storageLimit != nil {
		st = *storageLimit
	}
	return &domain.AdminQuotaItem{
		WorkspaceID:       wsID,
		MaxDocuments:      maxDocs,
		StorageLimitBytes: st,
	}, nil
}

func (r *stubAdminRepo) ListWorkspaces(_ context.Context, _ domain.ListWorkspacesFilter) ([]domain.AdminWorkspace, error) {
	return r.workspaces, nil
}

func (r *stubAdminRepo) GetWorkspaceByID(_ context.Context, _ string) (*domain.AdminWorkspace, error) {
	if r.workspace == nil {
		return nil, domain.ErrNotFound
	}
	return r.workspace, nil
}

func (r *stubAdminRepo) CreateWorkspace(_ context.Context, name, slug, desc string, maxDocs int64, ownerID string) (*domain.AdminWorkspace, error) {
	return &domain.AdminWorkspace{
		ID:           testWSID,
		Name:         name,
		Slug:         slug,
		Description:  desc,
		Status:       domain.WorkspaceStatusActive,
		OwnerUserID:  ownerID,
		MaxDocuments: maxDocs,
	}, nil
}

func (r *stubAdminRepo) UpdateWorkspace(_ context.Context, wsID string, input domain.UpdateAdminWorkspaceInput) (*domain.AdminWorkspace, error) {
	ws := domain.AdminWorkspace{ID: wsID, Name: "Atualizado", Status: domain.WorkspaceStatusActive, MaxDocuments: 100}
	if input.Name != nil {
		ws.Name = *input.Name
	}
	if input.Status != nil {
		ws.Status = *input.Status
	}
	if input.MaxDocuments != nil {
		ws.MaxDocuments = *input.MaxDocuments
	}
	return &ws, nil
}

func (r *stubAdminRepo) UpdateWorkspaceStatus(_ context.Context, wsID, status string) (*domain.AdminWorkspace, error) {
	return &domain.AdminWorkspace{ID: wsID, Status: status}, nil
}

func (r *stubAdminRepo) GetWorkspaceImpact(_ context.Context, _ string) (*domain.WorkspaceImpact, error) {
	return r.impact, nil
}

func (r *stubAdminRepo) ListWorkspaceMembers(_ context.Context, _ string) ([]domain.WorkspaceMemberItem, error) {
	return []domain.WorkspaceMemberItem{{UserID: testUserID, Name: "Cliente", Email: "cliente@gotryx.local", Role: "Membro"}}, nil
}

func (r *stubAdminRepo) DeleteWorkspace(_ context.Context, wsID string) error {
	r.deletedWSID = wsID
	return nil
}

func (r *stubAdminRepo) ListConnections(_ context.Context, _ domain.ListConnectionsFilter) ([]domain.AdminConnection, error) {
	return r.connections, nil
}

func (r *stubAdminRepo) CreateConnection(_ context.Context, params domain.CreateConnectionParams) (*domain.AdminConnection, error) {
	r.lastConnParams = params
	if r.createdConn != nil {
		return r.createdConn, nil
	}
	return &domain.AdminConnection{
		ID:           testConnID,
		Type:         params.Type,
		Name:         params.Name,
		PrefixMasked: params.Prefix + "...",
		WorkspaceID:  params.WorkspaceID,
		Scopes:       params.Scopes,
		Status:       "active",
	}, nil
}

func (r *stubAdminRepo) RevokeConnection(_ context.Context, connType, connID string, revokedAt time.Time) (*domain.RevokeConnectionResult, error) {
	if r.revokedResult != nil {
		return r.revokedResult, nil
	}
	return &domain.RevokeConnectionResult{
		ID:        connID,
		Type:      connType,
		Status:    "revoked",
		RevokedAt: revokedAt,
	}, nil
}

func (r *stubAdminRepo) GetUsabilityAnalytics(_ context.Context, filter domain.UsabilityFilter) (*domain.UsabilityAnalytics, error) {
	if r.usabilityResult != nil {
		return r.usabilityResult, nil
	}
	return &domain.UsabilityAnalytics{
		From: filter.From.Format("2006-01-02"),
		To:   filter.To.Format("2006-01-02"),
	}, nil
}

func (r *stubAdminRepo) ListWebhooks(_ context.Context, _ domain.ListAdminWebhooksFilter) ([]domain.AdminWebhook, error) {
	return []domain.AdminWebhook{}, nil
}

func (r *stubAdminRepo) UpdateWebhook(_ context.Context, id string, input domain.UpdateAdminWebhookInput) (*domain.AdminWebhook, error) {
	active := true
	if input.IsActive != nil {
		active = *input.IsActive
	}
	return &domain.AdminWebhook{ID: id, WorkspaceID: testWSID, Name: "Hook", IsActive: active}, nil
}

func (r *stubAdminRepo) DeleteWebhook(_ context.Context, _ string) error {
	return nil
}

func (r *stubAdminRepo) ListWebhookDeliveries(_ context.Context, _ string, _ int) ([]domain.AdminWebhookDelivery, error) {
	return []domain.AdminWebhookDelivery{}, nil
}

func TestAdminService_UpdateUserStatus_BlocksSelfDeactivationAndAudits(t *testing.T) {
	repo := &stubAdminRepo{}
	aud := &stubAuditPub{}
	svc := NewAdminService(repo, aud)

	if _, err := svc.UpdateUserStatus(context.Background(), testAdminID, "corr-1", testAdminID, false); !errors.Is(err, domain.ErrSelfDeactivate) {
		t.Fatalf("esperava ErrSelfDeactivate, obteve %v", err)
	}

	u, err := svc.UpdateUserStatus(context.Background(), testAdminID, "corr-2", testUserID, false)
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if u.IsActive {
		t.Fatal("esperava usuário desativado")
	}
	if len(aud.events) != 1 || aud.events[0].Action != "admin.user.deactivate" {
		t.Fatalf("esperava evento de auditoria admin.user.deactivate, obteve %+v", aud.events)
	}
}

func TestAdminService_UpdateQuota_ValidatesPositiveAndReturnsWarning(t *testing.T) {
	repo := &stubAdminRepo{
		updatedQuota: &domain.AdminQuotaItem{
			WorkspaceID:    testWSID,
			DocumentsCount: 5,
		},
	}
	aud := &stubAuditPub{}
	svc := NewAdminService(repo, aud)

	if _, err := svc.UpdateQuota(context.Background(), testAdminID, "corr-1", testWSID, domain.UpdateQuotaInput{MaxDocuments: 0}); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("esperava ErrValidation para cota <= 0, obteve %v", err)
	}

	res, err := svc.UpdateQuota(context.Background(), testAdminID, "corr-2", testWSID, domain.UpdateQuotaInput{MaxDocuments: 3})
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if res.Warning == nil {
		t.Fatal("esperava warning quando documents_count >= max_documents")
	}
	if len(aud.events) != 1 || aud.events[0].Action != "admin.quota.update" {
		t.Fatalf("esperava auditoria de cota, obteve %+v", aud.events)
	}
}

func TestAdminService_DeleteWorkspace_RequiresExactConfirmName(t *testing.T) {
	repo := &stubAdminRepo{
		workspace: &domain.AdminWorkspace{ID: testWSID, Name: "Cliente ACME"},
	}
	aud := &stubAuditPub{}
	svc := NewAdminService(repo, aud)

	if err := svc.DeleteWorkspace(context.Background(), testAdminID, "corr-1", testWSID, "Nome Errado"); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("esperava ErrValidation para confirm_name divergente, obteve %v", err)
	}

	if err := svc.DeleteWorkspace(context.Background(), testAdminID, "corr-2", testWSID, "Cliente ACME"); err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if repo.deletedWSID != testWSID {
		t.Fatalf("esperava workspace excluído %s, obteve %s", testWSID, repo.deletedWSID)
	}
}

func TestAdminService_Connections_GeneratesMaskedSecretAndRevokes(t *testing.T) {
	repo := &stubAdminRepo{}
	aud := &stubAuditPub{}
	svc := NewAdminService(repo, aud)

	// Escopo inválido
	if _, err := svc.CreateConnection(context.Background(), testAdminID, "corr-1", domain.CreateConnectionInput{
		Type:        domain.ConnectionTypeMCPToken,
		WorkspaceID: testWSID,
		Name:        "Bot",
		Scopes:      []string{"root"},
	}); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("esperava ErrValidation para escopo inválido, obteve %v", err)
	}

	res, err := svc.CreateConnection(context.Background(), testAdminID, "corr-2", domain.CreateConnectionInput{
		Type:        domain.ConnectionTypeMCPToken,
		WorkspaceID: testWSID,
		Name:        "Agente Docs",
		Scopes:      []string{"read", "ingest"},
		ReadOnly:    true,
	})
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if !strings.HasPrefix(res.Secret, domain.MCPTokenPrefix) {
		t.Fatalf("esperava segredo com prefixo %s, obteve %s", domain.MCPTokenPrefix, res.Secret)
	}
	if len(repo.lastConnParams.SecretHash) != 64 {
		t.Fatalf("esperava hash SHA-256 de 64 caracteres, obteve %d", len(repo.lastConnParams.SecretHash))
	}

	rev, err := svc.RevokeConnection(context.Background(), testAdminID, "corr-3", domain.ConnectionTypeMCPToken, testConnID)
	if err != nil {
		t.Fatalf("erro inesperado ao revogar: %v", err)
	}
	if rev.Status != "revoked" {
		t.Fatalf("esperava status revoked, obteve %s", rev.Status)
	}
}

func TestAdminService_Usability_ValidatesDateRange(t *testing.T) {
	repo := &stubAdminRepo{}
	svc := NewAdminService(repo, nil)

	if _, err := svc.GetUsabilityAnalytics(context.Background(), "2026-12-23", "2026-12-01", ""); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("esperava ErrValidation para from > to, obteve %v", err)
	}

	res, err := svc.GetUsabilityAnalytics(context.Background(), "2026-12-01", "2026-12-23", "")
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if res.From != "2026-12-01" || res.To != "2026-12-23" {
		t.Fatalf("intervalo inesperado: %+v", res)
	}
}
