package presentation

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/osknow/osknow/services/management-api/internal/application"
	"github.com/osknow/osknow/services/management-api/internal/domain"
)

const (
	hdlAdminID = "11111111-1111-4111-8111-111111111111"
	hdlUserID  = "22222222-2222-4222-8222-222222222222"
	hdlWSID    = "33333333-3333-4333-8333-333333333333"
	hdlConnID  = "44444444-4444-4444-8444-444444444444"
)

type mockAdminRepo struct {
	workspace *domain.AdminWorkspace
}

func (m *mockAdminRepo) ListUsers(_ context.Context, _ domain.ListUsersFilter) (*domain.AdminUserList, error) {
	return &domain.AdminUserList{
		Users: []domain.AdminUser{{ID: hdlUserID, Name: "Cliente", Email: "cliente@gotryx.local", AuthProvider: "lldap", PlatformRole: "user", IsActive: true}},
		Total: 1,
	}, nil
}

func (m *mockAdminRepo) UpdateUserStatus(_ context.Context, userID string, isActive bool) (*domain.AdminUser, error) {
	return &domain.AdminUser{ID: userID, IsActive: isActive}, nil
}

func (m *mockAdminRepo) ListUserWorkspaces(_ context.Context, _ string) ([]domain.UserWorkspaceMembership, error) {
	return []domain.UserWorkspaceMembership{{WorkspaceID: hdlWSID, WorkspaceName: "WS", Role: "Membro"}}, nil
}

func (m *mockAdminRepo) AddUserToWorkspace(_ context.Context, _, wsID, role string) (*domain.UserWorkspaceMembership, error) {
	return &domain.UserWorkspaceMembership{WorkspaceID: wsID, Role: role}, nil
}

func (m *mockAdminRepo) UpdateUserWorkspaceRole(_ context.Context, _, wsID, role string) (*domain.UserWorkspaceMembership, error) {
	return &domain.UserWorkspaceMembership{WorkspaceID: wsID, Role: role}, nil
}

func (m *mockAdminRepo) RemoveUserFromWorkspace(_ context.Context, _, _ string, force bool) error {
	if !force {
		return domain.ErrLastWorkspaceAdmin
	}
	return nil
}

func (m *mockAdminRepo) ListQuotas(_ context.Context) ([]domain.AdminQuotaItem, error) {
	return []domain.AdminQuotaItem{{WorkspaceID: hdlWSID, WorkspaceName: "WS", DocumentsCount: 2, MaxDocuments: 100, HealthStatus: "normal"}}, nil
}

func (m *mockAdminRepo) UpdateQuota(_ context.Context, wsID string, maxDocs int64, _ *int64) (*domain.AdminQuotaItem, error) {
	return &domain.AdminQuotaItem{WorkspaceID: wsID, DocumentsCount: 2, MaxDocuments: maxDocs, DocumentsPercent: 100, HealthStatus: "blocked"}, nil
}

func (m *mockAdminRepo) ListWorkspaces(_ context.Context, _ domain.ListWorkspacesFilter) ([]domain.AdminWorkspace, error) {
	return []domain.AdminWorkspace{{ID: hdlWSID, Name: "WS", Status: "active", MaxDocuments: 100}}, nil
}

func (m *mockAdminRepo) GetWorkspaceByID(_ context.Context, _ string) (*domain.AdminWorkspace, error) {
	if m.workspace != nil {
		return m.workspace, nil
	}
	return &domain.AdminWorkspace{ID: hdlWSID, Name: "WS", Status: "active"}, nil
}

func (m *mockAdminRepo) CreateWorkspace(_ context.Context, name, slug, desc string, maxDocs int64, ownerID string) (*domain.AdminWorkspace, error) {
	return &domain.AdminWorkspace{ID: hdlWSID, Name: name, Slug: slug, Description: desc, Status: "active", OwnerUserID: ownerID, MaxDocuments: maxDocs}, nil
}

func (m *mockAdminRepo) UpdateWorkspace(_ context.Context, wsID string, input domain.UpdateAdminWorkspaceInput) (*domain.AdminWorkspace, error) {
	st := "active"
	if input.Status != nil {
		st = *input.Status
	}
	return &domain.AdminWorkspace{ID: wsID, Name: "WS", Status: st}, nil
}

func (m *mockAdminRepo) UpdateWorkspaceStatus(_ context.Context, wsID, status string) (*domain.AdminWorkspace, error) {
	return &domain.AdminWorkspace{ID: wsID, Name: "WS", Status: status}, nil
}

func (m *mockAdminRepo) GetWorkspaceImpact(_ context.Context, wsID string) (*domain.WorkspaceImpact, error) {
	return &domain.WorkspaceImpact{WorkspaceID: wsID, WorkspaceName: "WS", DocumentsCount: 2, MembersCount: 1}, nil
}

func (m *mockAdminRepo) ListWorkspaceMembers(_ context.Context, _ string) ([]domain.WorkspaceMemberItem, error) {
	return []domain.WorkspaceMemberItem{{UserID: hdlUserID, Name: "Cliente", Email: "cliente@gotryx.local", Role: "Membro"}}, nil
}

func (m *mockAdminRepo) DeleteWorkspace(_ context.Context, _ string) error { return nil }

func (m *mockAdminRepo) ListConnections(_ context.Context, _ domain.ListConnectionsFilter) ([]domain.AdminConnection, error) {
	return []domain.AdminConnection{{ID: hdlConnID, Type: "mcp_token", Name: "Bot", PrefixMasked: "osk_mcp_12345678...", Status: "active"}}, nil
}

func (m *mockAdminRepo) CreateConnection(_ context.Context, params domain.CreateConnectionParams) (*domain.AdminConnection, error) {
	return &domain.AdminConnection{ID: hdlConnID, Type: params.Type, Name: params.Name, PrefixMasked: params.Prefix + "...", WorkspaceID: params.WorkspaceID, Scopes: params.Scopes, Status: "active"}, nil
}

func (m *mockAdminRepo) RevokeConnection(_ context.Context, connType, connID string, revokedAt time.Time) (*domain.RevokeConnectionResult, error) {
	return &domain.RevokeConnectionResult{ID: connID, Type: connType, Status: "revoked", RevokedAt: revokedAt}, nil
}

func (m *mockAdminRepo) GetUsabilityAnalytics(_ context.Context, filter domain.UsabilityFilter) (*domain.UsabilityAnalytics, error) {
	return &domain.UsabilityAnalytics{
		From: filter.From.Format("2006-01-02"),
		To:   filter.To.Format("2006-01-02"),
		Summary: domain.UsabilitySummary{
			DocumentsCreated: 10,
			Searches:         42,
			ActiveUsers:      3,
		},
		Series: domain.UsabilitySeries{
			DocumentsDaily:    []domain.DocumentsDailyPoint{{Date: "2026-12-23", Created: 10, Ingested: 2}},
			SearchesDaily:     []domain.SearchesDailyPoint{{Date: "2026-12-23", Count: 42}},
			IntegrationsDaily: []domain.IntegrationsDailyPoint{{Date: "2026-12-23", RESTCalls: 5, MCPCalls: 3}},
			ActiveUsersDaily:  []domain.ActiveUsersDailyPoint{{Date: "2026-12-23", ActiveUsers: 3}},
		},
		WorkspaceRanking: []domain.WorkspaceRankingItem{{WorkspaceID: hdlWSID, WorkspaceName: "WS", DocumentsCount: 10, MaxDocuments: 100}},
	}, nil
}

func (m *mockAdminRepo) ListWebhooks(_ context.Context, _ domain.ListAdminWebhooksFilter) ([]domain.AdminWebhook, error) {
	status := 200
	now := time.Now().UTC()
	return []domain.AdminWebhook{
		{
			ID:                 "55555555-5555-4555-8555-555555555555",
			WorkspaceID:        hdlWSID,
			WorkspaceName:      "WS",
			Name:               "Global Hook",
			TargetURL:          "https://hooks.example.com/osknow",
			SecretPrefix:       "whsec_123456",
			Events:             []string{"document.created"},
			IsActive:           true,
			LastDeliveryStatus: &status,
			LastDeliveredAt:    &now,
			CreatedAt:          now,
		},
	}, nil
}

func (m *mockAdminRepo) UpdateWebhook(_ context.Context, webhookID string, input domain.UpdateAdminWebhookInput) (*domain.AdminWebhook, error) {
	active := true
	if input.IsActive != nil {
		active = *input.IsActive
	}
	return &domain.AdminWebhook{
		ID:            webhookID,
		WorkspaceID:   hdlWSID,
		WorkspaceName: "WS",
		Name:          "Global Hook",
		TargetURL:     "https://hooks.example.com/osknow",
		SecretPrefix:  "whsec_123456",
		Events:        []string{"document.created"},
		IsActive:      active,
	}, nil
}

func (m *mockAdminRepo) DeleteWebhook(_ context.Context, _ string) error {
	return nil
}

func (m *mockAdminRepo) ListWebhookDeliveries(_ context.Context, webhookID string, _ int) ([]domain.AdminWebhookDelivery, error) {
	return []domain.AdminWebhookDelivery{
		{
			ID:          "66666666-6666-4666-8666-666666666666",
			WebhookID:   webhookID,
			WorkspaceID: hdlWSID,
			EventType:   "document.created",
			StatusCode:  200,
			Attempt:     1,
			DurationMs:  42,
			DeliveredAt: time.Now().UTC(),
		},
	}, nil
}

func TestAdminHandlers_RBACAndAllFiveModules(t *testing.T) {
	adminSvc := application.NewAdminService(&mockAdminRepo{}, nil)
	router := NewRouter(nil, nil, OpsRouterConfig{
		AdminService: adminSvc,
		AdminChecker: &stubAdminChecker{adminUserID: hdlAdminID},
	})

	// 1. Não-admin bloqueado com 403
	reqForbidden := httptest.NewRequest(http.MethodGet, "/api/v1/admin/users", nil)
	reqForbidden.Header.Set("X-User-ID", hdlUserID)
	recForbidden := httptest.NewRecorder()
	router.ServeHTTP(recForbidden, reqForbidden)
	if recForbidden.Code != http.StatusForbidden {
		t.Fatalf("esperava 403 para não-admin, obteve %d", recForbidden.Code)
	}

	// 2. API Key bloqueada com 403 mesmo com X-User-ID de admin
	reqAPIKey := httptest.NewRequest(http.MethodGet, "/api/v1/admin/users", nil)
	reqAPIKey.Header.Set("X-User-ID", hdlAdminID)
	reqAPIKey.Header.Set("X-Auth-Method", "api_key")
	recAPIKey := httptest.NewRecorder()
	router.ServeHTTP(recAPIKey, reqAPIKey)
	if recAPIKey.Code != http.StatusForbidden {
		t.Fatalf("esperava 403 para API Key, obteve %d", recAPIKey.Code)
	}

	// 3. Módulo Usuários: listar, bloquear auto-desativação (400), desativar outro (200), remover último admin (409)
	reqUsers := httptest.NewRequest(http.MethodGet, "/api/v1/admin/users", nil)
	reqUsers.Header.Set("X-User-ID", hdlAdminID)
	recUsers := httptest.NewRecorder()
	router.ServeHTTP(recUsers, reqUsers)
	if recUsers.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/admin/users falhou: %d %s", recUsers.Code, recUsers.Body.String())
	}

	reqSelf := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/users/"+hdlAdminID+"/status", bytes.NewBufferString(`{"is_active":false}`))
	reqSelf.Header.Set("X-User-ID", hdlAdminID)
	recSelf := httptest.NewRecorder()
	router.ServeHTTP(recSelf, reqSelf)
	if recSelf.Code != http.StatusBadRequest {
		t.Fatalf("esperava 400 na auto-desativação, obteve %d", recSelf.Code)
	}

	reqDelLast := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/users/"+hdlUserID+"/workspaces/"+hdlWSID, nil)
	reqDelLast.Header.Set("X-User-ID", hdlAdminID)
	recDelLast := httptest.NewRecorder()
	router.ServeHTTP(recDelLast, reqDelLast)
	if recDelLast.Code != http.StatusConflict {
		t.Fatalf("esperava 409 ao remover único admin sem force=true, obteve %d", recDelLast.Code)
	}

	// 4. Módulo Cotas: listar e atualizar
	reqQuota := httptest.NewRequest(http.MethodPut, "/api/v1/admin/quotas/"+hdlWSID, bytes.NewBufferString(`{"max_documents":2}`))
	reqQuota.Header.Set("X-User-ID", hdlAdminID)
	recQuota := httptest.NewRecorder()
	router.ServeHTTP(recQuota, reqQuota)
	if recQuota.Code != http.StatusOK {
		t.Fatalf("PUT /api/v1/admin/quotas falhou: %d %s", recQuota.Code, recQuota.Body.String())
	}

	// 5. Módulo Workspaces: suspender, impacto, exclusão com confirm_name errado (400) e correto (204)
	reqSuspend := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/workspaces/"+hdlWSID+"/status", bytes.NewBufferString(`{"status":"suspended"}`))
	reqSuspend.Header.Set("X-User-ID", hdlAdminID)
	recSuspend := httptest.NewRecorder()
	router.ServeHTTP(recSuspend, reqSuspend)
	if recSuspend.Code != http.StatusOK {
		t.Fatalf("PATCH status falhou: %d", recSuspend.Code)
	}

	reqMembers := httptest.NewRequest(http.MethodGet, "/api/v1/admin/workspaces/"+hdlWSID+"/members", nil)
	reqMembers.Header.Set("X-User-ID", hdlAdminID)
	recMembers := httptest.NewRecorder()
	router.ServeHTTP(recMembers, reqMembers)
	if recMembers.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/admin/workspaces/{id}/members falhou: %d %s", recMembers.Code, recMembers.Body.String())
	}

	reqDelWrong := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/workspaces/"+hdlWSID, bytes.NewBufferString(`{"confirm_name":"Outro"}`))
	reqDelWrong.Header.Set("X-User-ID", hdlAdminID)
	recDelWrong := httptest.NewRecorder()
	router.ServeHTTP(recDelWrong, reqDelWrong)
	if recDelWrong.Code != http.StatusBadRequest {
		t.Fatalf("esperava 400 para confirm_name divergente, obteve %d", recDelWrong.Code)
	}

	reqDelOk := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/workspaces/"+hdlWSID, bytes.NewBufferString(`{"confirm_name":"WS"}`))
	reqDelOk.Header.Set("X-User-ID", hdlAdminID)
	recDelOk := httptest.NewRecorder()
	router.ServeHTTP(recDelOk, reqDelOk)
	if recDelOk.Code != http.StatusNoContent {
		t.Fatalf("esperava 204 para exclusão confirmada, obteve %d", recDelOk.Code)
	}

	// 6. Módulo Conexões: criar (201 + segredo) e revogar (200)
	reqCreateConn := httptest.NewRequest(http.MethodPost, "/api/v1/admin/connections", bytes.NewBufferString(`{"type":"mcp_token","workspace_id":"`+hdlWSID+`","name":"Bot","scopes":["read"],"read_only":true}`))
	reqCreateConn.Header.Set("X-User-ID", hdlAdminID)
	recCreateConn := httptest.NewRecorder()
	router.ServeHTTP(recCreateConn, reqCreateConn)
	if recCreateConn.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/admin/connections falhou: %d %s", recCreateConn.Code, recCreateConn.Body.String())
	}
	var created domain.CreateConnectionResult
	if err := json.Unmarshal(recCreateConn.Body.Bytes(), &created); err != nil || created.Secret == "" {
		t.Fatalf("esperava secret retornado uma única vez: %+v err=%v", created, err)
	}

	reqRevoke := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/connections/mcp_token/"+hdlConnID, nil)
	reqRevoke.Header.Set("X-User-ID", hdlAdminID)
	recRevoke := httptest.NewRecorder()
	router.ServeHTTP(recRevoke, reqRevoke)
	if recRevoke.Code != http.StatusOK {
		t.Fatalf("DELETE connection falhou: %d %s", recRevoke.Code, recRevoke.Body.String())
	}

	// 7. Módulo Usabilidade: intervalo inválido (400) e válido (200)
	reqBadRange := httptest.NewRequest(http.MethodGet, "/api/v1/admin/analytics/usability?from=2026-12-23&to=2026-12-01", nil)
	reqBadRange.Header.Set("X-User-ID", hdlAdminID)
	recBadRange := httptest.NewRecorder()
	router.ServeHTTP(recBadRange, reqBadRange)
	if recBadRange.Code != http.StatusBadRequest {
		t.Fatalf("esperava 400 para from > to, obteve %d", recBadRange.Code)
	}

	reqUsab := httptest.NewRequest(http.MethodGet, "/api/v1/admin/analytics/usability?from=2026-12-01&to=2026-12-23", nil)
	reqUsab.Header.Set("X-User-ID", hdlAdminID)
	recUsab := httptest.NewRecorder()
	router.ServeHTTP(recUsab, reqUsab)
	if recUsab.Code != http.StatusOK {
		t.Fatalf("GET usability falhou: %d %s", recUsab.Code, recUsab.Body.String())
	}
}
