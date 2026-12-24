package presentation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/osknow/osknow/services/core/internal/domain"
	"github.com/osknow/osknow/services/shared/config"
	"github.com/osknow/osknow/services/shared/health"
)

const (
	httpTestUserID      = "11111111-1111-4111-8111-111111111111"
	httpTestOtherID     = "22222222-2222-4222-8222-222222222222"
	httpTestWorkspaceID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
)

type stubWorkspaceService struct {
	listFn       func(ctx context.Context, userID string) ([]domain.Workspace, error)
	createFn     func(ctx context.Context, userID, name string) (*domain.Workspace, error)
	updateWsFn   func(ctx context.Context, actorUserID, workspaceID, name, description string, isPlatformAdmin bool) (*domain.Workspace, error)
	deleteWsFn   func(ctx context.Context, actorUserID, workspaceID string) error
	getFn        func(ctx context.Context, userID, workspaceID string) (*domain.Workspace, error)
	membersFn    func(ctx context.Context, userID, workspaceID string) ([]domain.WorkspaceMember, error)
	updateFn     func(ctx context.Context, actorUserID, workspaceID, targetUserID, newRole string) (*domain.WorkspaceMember, error)
	removeFn     func(ctx context.Context, actorUserID, workspaceID, targetUserID string) error
	inviteFn     func(ctx context.Context, actorUserID, workspaceID, email, role string) (*domain.CreateInvitationResult, error)
	acceptFn     func(ctx context.Context, userID, rawToken string) (*domain.WorkspaceMember, error)
}

func (s *stubWorkspaceService) ListWorkspaces(ctx context.Context, userID string) ([]domain.Workspace, error) {
	if s.listFn != nil {
		return s.listFn(ctx, userID)
	}
	return []domain.Workspace{}, nil
}

func (s *stubWorkspaceService) CreateWorkspace(ctx context.Context, userID, name string) (*domain.Workspace, error) {
	if s.createFn != nil {
		return s.createFn(ctx, userID, name)
	}
	return &domain.Workspace{ID: httpTestWorkspaceID, Name: name, Slug: "ws-1", OwnerUserID: userID, Role: domain.RoleAdministrator}, nil
}

func (s *stubWorkspaceService) CreateWorkspaceWithDescription(ctx context.Context, userID, name, description string) (*domain.Workspace, error) {
	ws, err := s.CreateWorkspace(ctx, userID, name)
	if ws != nil {
		ws.Description = description
	}
	return ws, err
}

func (s *stubWorkspaceService) UpdateWorkspace(ctx context.Context, actorUserID, workspaceID, name, description string, isPlatformAdmin bool) (*domain.Workspace, error) {
	if s.updateWsFn != nil {
		return s.updateWsFn(ctx, actorUserID, workspaceID, name, description, isPlatformAdmin)
	}
	return &domain.Workspace{ID: workspaceID, Name: name, Description: description, Slug: "ws-1", OwnerUserID: actorUserID, Role: domain.RoleAdministrator}, nil
}

func (s *stubWorkspaceService) DeleteWorkspace(ctx context.Context, actorUserID, workspaceID string) error {
	if s.deleteWsFn != nil {
		return s.deleteWsFn(ctx, actorUserID, workspaceID)
	}
	return nil
}

func (s *stubWorkspaceService) GetWorkspace(ctx context.Context, userID, workspaceID string) (*domain.Workspace, error) {
	if s.getFn != nil {
		return s.getFn(ctx, userID, workspaceID)
	}
	return &domain.Workspace{ID: workspaceID, Name: "WS", Role: domain.RoleAdministrator}, nil
}

func (s *stubWorkspaceService) ListMembers(ctx context.Context, userID, workspaceID string) ([]domain.WorkspaceMember, error) {
	if s.membersFn != nil {
		return s.membersFn(ctx, userID, workspaceID)
	}
	return []domain.WorkspaceMember{}, nil
}

func (s *stubWorkspaceService) AddMember(_ context.Context, _, workspaceID, email, targetUserID, role string, _ bool) (*domain.WorkspaceMember, error) {
	return &domain.WorkspaceMember{WorkspaceID: workspaceID, UserID: targetUserID, Email: email, Role: role}, nil
}

func (s *stubWorkspaceService) UpdateMemberRole(ctx context.Context, actorUserID, workspaceID, targetUserID, newRole string) (*domain.WorkspaceMember, error) {
	if s.updateFn != nil {
		return s.updateFn(ctx, actorUserID, workspaceID, targetUserID, newRole)
	}
	return &domain.WorkspaceMember{WorkspaceID: workspaceID, UserID: targetUserID, Role: newRole}, nil
}

func (s *stubWorkspaceService) RemoveMember(ctx context.Context, actorUserID, workspaceID, targetUserID string) error {
	if s.removeFn != nil {
		return s.removeFn(ctx, actorUserID, workspaceID, targetUserID)
	}
	return nil
}

func (s *stubWorkspaceService) CreateInvitation(ctx context.Context, actorUserID, workspaceID, email, role string) (*domain.CreateInvitationResult, error) {
	if s.inviteFn != nil {
		return s.inviteFn(ctx, actorUserID, workspaceID, email, role)
	}
	return &domain.CreateInvitationResult{
		Invitation: domain.Invitation{ID: "inv-1", WorkspaceID: workspaceID, Email: email, Role: role, Status: domain.InvitationStatusPending, ExpiresAt: time.Now().Add(7 * 24 * time.Hour)},
		Token:      "raw-token",
	}, nil
}

func (s *stubWorkspaceService) AcceptInvitation(ctx context.Context, userID, rawToken string) (*domain.WorkspaceMember, error) {
	if s.acceptFn != nil {
		return s.acceptFn(ctx, userID, rawToken)
	}
	return &domain.WorkspaceMember{WorkspaceID: httpTestWorkspaceID, UserID: userID, Role: domain.RoleMember}, nil
}

func TestCoreHealth_OK(t *testing.T) {
	router := NewRouter(map[string]health.DependencyCheck{
		"postgres": func(ctx context.Context) error { return nil },
	}, RouterHandlers{}, nil)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200 OK, obtido %d", rec.Code)
	}

	var resp health.Response
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	if resp.Service != "core" || resp.Status != health.StatusHealthy {
		t.Errorf("resposta inesperada: %+v", resp)
	}
}

func TestCoreHealth_FailClosed(t *testing.T) {
	router := NewRouter(map[string]health.DependencyCheck{
		"postgres": func(ctx context.Context) error { return errors.New("db down") },
	}, RouterHandlers{}, nil)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("esperava 503, obtido %d", rec.Code)
	}
}

func TestCoreConfig_FailClosed(t *testing.T) {
	t.Setenv("PORT", "8082")
	t.Setenv("DATABASE_URL", "")

	_, err := config.LoadServiceConfig("core", []string{"DATABASE_URL"})
	if err == nil {
		t.Fatal("esperava falha fail-closed quando DATABASE_URL está ausente")
	}
}

func TestCoreAPI_FailClosedUserContext(t *testing.T) {
	handler := NewWorkspaceHandler(&stubWorkspaceService{}, nil)
	router := NewRouter(nil, RouterHandlers{Workspace: handler}, nil)

	// Sem X-User-ID -> 401
	req := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("esperava 401 sem X-User-ID, obtido %d", rec.Code)
	}

	// Com X-User-ID inválido -> 401
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces", nil)
	req2.Header.Set(HeaderUserID, "nao-e-uuid")
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusUnauthorized {
		t.Fatalf("esperava 401 com X-User-ID inválido, obtido %d", rec2.Code)
	}

	// Com X-Tenant-ID inválido -> 401
	req3 := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces", nil)
	req3.Header.Set(HeaderUserID, httpTestUserID)
	req3.Header.Set(HeaderTenantID, "tenant-invalido")
	rec3 := httptest.NewRecorder()
	router.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusUnauthorized {
		t.Fatalf("esperava 401 com X-Tenant-ID inválido, obtido %d", rec3.Code)
	}
}

func TestCoreAPI_WorkspacesAndLastAdminHTTP(t *testing.T) {
	svc := &stubWorkspaceService{
		getFn: func(_ context.Context, userID, _ string) (*domain.Workspace, error) {
			if userID == httpTestOtherID {
				return nil, domain.ErrForbidden
			}
			return &domain.Workspace{ID: httpTestWorkspaceID, Name: "Core"}, nil
		},
		removeFn: func(_ context.Context, _, _, _ string) error {
			return domain.ErrLastAdmin
		},
	}
	handler := NewWorkspaceHandler(svc, nil)
	router := NewRouter(nil, RouterHandlers{Workspace: handler}, nil)

	// Criar workspace -> 201
	reqCreate := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces", bytes.NewBufferString(`{"name":"Engenharia"}`))
	reqCreate.Header.Set(HeaderUserID, httpTestUserID)
	recCreate := httptest.NewRecorder()
	router.ServeHTTP(recCreate, reqCreate)
	if recCreate.Code != http.StatusCreated {
		t.Fatalf("esperava 201, obtido %d (%s)", recCreate.Code, recCreate.Body.String())
	}

	// Cross-tenant -> 403
	reqCross := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/"+httpTestWorkspaceID, nil)
	reqCross.Header.Set(HeaderUserID, httpTestOtherID)
	recCross := httptest.NewRecorder()
	router.ServeHTTP(recCross, reqCross)
	if recCross.Code != http.StatusForbidden {
		t.Fatalf("esperava 403, obtido %d", recCross.Code)
	}

	// Último administrador -> 409
	reqDel := httptest.NewRequest(http.MethodDelete, "/api/v1/workspaces/"+httpTestWorkspaceID+"/members/"+httpTestUserID, nil)
	reqDel.Header.Set(HeaderUserID, httpTestUserID)
	recDel := httptest.NewRecorder()
	router.ServeHTTP(recDel, reqDel)
	if recDel.Code != http.StatusConflict {
		t.Fatalf("esperava 409, obtido %d", recDel.Code)
	}
}

func TestCoreHealth_FailClosed_DoesNotLeakCredentials(t *testing.T) {
	router := NewRouter(map[string]health.DependencyCheck{
		"postgres": func(ctx context.Context) error {
			return errors.New("connect failed postgres://core_user:secret_pass_99@postgres:5432/osknow")
		},
	}, RouterHandlers{}, nil)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("esperava 503, obtido %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "secret_pass_99") || strings.Contains(body, "postgres://") {
		t.Fatalf("resposta /health vazou credenciais ou string de conexão: %s", body)
	}
}

func TestCore_WriteGuard_BlocksWritesOnDBFailure(t *testing.T) {
	svcCalled := false
	svc := &stubWorkspaceService{
		createFn: func(_ context.Context, _, _ string) (*domain.Workspace, error) {
			svcCalled = true
			return nil, nil
		},
		updateFn: func(_ context.Context, _, _, _, _ string) (*domain.WorkspaceMember, error) {
			svcCalled = true
			return nil, nil
		},
		removeFn: func(_ context.Context, _, _, _ string) error {
			svcCalled = true
			return nil
		},
	}

	router := NewRouter(map[string]health.DependencyCheck{
		"postgres": func(ctx context.Context) error { return errors.New("db down") },
	}, RouterHandlers{Workspace: NewWorkspaceHandler(svc, nil)}, nil)

	cases := []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/api/v1/workspaces"},
		{http.MethodPut, "/api/v1/workspaces/" + httpTestWorkspaceID + "/collections/col-1/permissions"},
		{http.MethodPatch, "/api/v1/workspaces/" + httpTestWorkspaceID + "/members/" + httpTestOtherID},
		{http.MethodDelete, "/api/v1/workspaces/" + httpTestWorkspaceID + "/members/" + httpTestOtherID},
	}

	for _, tc := range cases {
		svcCalled = false
		req := httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(`{}`))
		req.Header.Set(HeaderUserID, httpTestUserID)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if svcCalled {
			t.Fatalf("%s %s: serviço não deveria ser chamado com banco indisponível", tc.method, tc.path)
		}
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("%s %s: esperava 503, obtido %d (%s)", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}
}

func TestCore_PatchAndDeleteWorkspace_Routes(t *testing.T) {
	svc := &stubWorkspaceService{
		deleteWsFn: func(_ context.Context, _, workspaceID string) error {
			if workspaceID == "99999999-9999-4999-8999-999999999999" {
				return domain.ErrConflict
			}
			return nil
		},
	}
	router := NewRouter(map[string]health.DependencyCheck{
		"postgres": func(ctx context.Context) error { return nil },
	}, RouterHandlers{Workspace: NewWorkspaceHandler(svc, nil)}, nil)

	// PATCH /api/v1/workspaces/{id} -> 200 OK
	reqPatch := httptest.NewRequest(http.MethodPatch, "/api/v1/workspaces/"+httpTestWorkspaceID, strings.NewReader(`{"name":"Engenharia","description":"Base técnica"}`))
	reqPatch.Header.Set(HeaderUserID, httpTestUserID)
	recPatch := httptest.NewRecorder()
	router.ServeHTTP(recPatch, reqPatch)
	if recPatch.Code != http.StatusOK {
		t.Fatalf("esperava 200 em PATCH workspace, obtido %d: %s", recPatch.Code, recPatch.Body.String())
	}

	// DELETE /api/v1/workspaces/{id} -> 204 No Content
	reqDel := httptest.NewRequest(http.MethodDelete, "/api/v1/workspaces/"+httpTestWorkspaceID, nil)
	reqDel.Header.Set(HeaderUserID, httpTestUserID)
	recDel := httptest.NewRecorder()
	router.ServeHTTP(recDel, reqDel)
	if recDel.Code != http.StatusNoContent {
		t.Fatalf("esperava 204 em DELETE workspace, obtido %d: %s", recDel.Code, recDel.Body.String())
	}

	// DELETE último workspace -> 409 Conflict
	reqConflict := httptest.NewRequest(http.MethodDelete, "/api/v1/workspaces/99999999-9999-4999-8999-999999999999", nil)
	reqConflict.Header.Set(HeaderUserID, httpTestUserID)
	recConflict := httptest.NewRecorder()
	router.ServeHTTP(recConflict, reqConflict)
	if recConflict.Code != http.StatusConflict {
		t.Fatalf("esperava 409 em DELETE último workspace, obtido %d", recConflict.Code)
	}
}
