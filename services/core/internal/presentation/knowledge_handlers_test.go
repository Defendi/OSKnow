package presentation

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/osknow/osknow/services/core/internal/domain"
)

type stubKnowledgeService struct {
	deleteColFn func(ctx context.Context, userID, workspaceID, collectionID string, confirm bool) error
	createNbFn  func(ctx context.Context, userID, workspaceID, collectionID, name, description string) (*domain.Notebook, error)
}

func (s *stubKnowledgeService) ListCollections(context.Context, string, string) ([]domain.Collection, error) {
	return []domain.Collection{}, nil
}

func (s *stubKnowledgeService) CreateCollection(_ context.Context, userID, workspaceID, name, description string) (*domain.Collection, error) {
	return &domain.Collection{ID: "cccccccc-cccc-4ccc-8ccc-cccccccccccc", WorkspaceID: workspaceID, Name: name, Description: description, CreatedByUserID: userID}, nil
}

func (s *stubKnowledgeService) UpdateCollection(_ context.Context, _, workspaceID, collectionID, name, description string) (*domain.Collection, error) {
	return &domain.Collection{ID: collectionID, WorkspaceID: workspaceID, Name: name, Description: description}, nil
}

func (s *stubKnowledgeService) DeleteCollection(ctx context.Context, userID, workspaceID, collectionID string, confirm bool) error {
	if s.deleteColFn != nil {
		return s.deleteColFn(ctx, userID, workspaceID, collectionID, confirm)
	}
	return nil
}

func (s *stubKnowledgeService) ListNotebooks(context.Context, string, string, string) ([]domain.Notebook, error) {
	return []domain.Notebook{}, nil
}

func (s *stubKnowledgeService) GetNotebook(_ context.Context, _, workspaceID, notebookID string) (*domain.Notebook, error) {
	return &domain.Notebook{ID: notebookID, WorkspaceID: workspaceID, Name: "NB"}, nil
}

func (s *stubKnowledgeService) CreateNotebook(ctx context.Context, userID, workspaceID, collectionID, name, description string) (*domain.Notebook, error) {
	if s.createNbFn != nil {
		return s.createNbFn(ctx, userID, workspaceID, collectionID, name, description)
	}
	return &domain.Notebook{ID: "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee", WorkspaceID: workspaceID, CollectionID: collectionID, Name: name}, nil
}

func (s *stubKnowledgeService) UpdateNotebook(_ context.Context, _, workspaceID, notebookID, collectionID, name, description string) (*domain.Notebook, error) {
	return &domain.Notebook{ID: notebookID, WorkspaceID: workspaceID, CollectionID: collectionID, Name: name, Description: description}, nil
}

func (s *stubKnowledgeService) DeleteNotebook(context.Context, string, string, string) error {
	return nil
}

func (s *stubKnowledgeService) SetPermission(_ context.Context, actorUserID, workspaceID, resourceType, _, targetUserID, accessLevel string) (*domain.Permission, error) {
	return &domain.Permission{ID: "perm-1", WorkspaceID: workspaceID, UserID: targetUserID, ResourceType: resourceType, AccessLevel: accessLevel, GrantedByUserID: actorUserID}, nil
}

func (s *stubKnowledgeService) ListPermissions(context.Context, string, string, string, string) ([]domain.Permission, error) {
	return []domain.Permission{}, nil
}

func (s *stubKnowledgeService) RemovePermission(context.Context, string, string, string, string, string) error {
	return nil
}

func TestKnowledgeHTTP_DeleteConfirmAndCrossTenantAndPermissions(t *testing.T) {
	svc := &stubKnowledgeService{
		deleteColFn: func(_ context.Context, _, _, _ string, confirm bool) error {
			if !confirm {
				return domain.ErrConflict
			}
			return nil
		},
		createNbFn: func(_ context.Context, _, _, _ string, _, _ string) (*domain.Notebook, error) {
			return nil, domain.ErrForbidden
		},
	}

	router := NewRouter(nil, RouterHandlers{
		Knowledge: NewKnowledgeHandler(svc, nil),
	}, nil)

	// 1. Delete collection sem ?confirm=true -> 409
	reqDelNoConfirm := httptest.NewRequest(http.MethodDelete, "/api/v1/workspaces/"+httpTestWorkspaceID+"/collections/cccccccc-cccc-4ccc-8ccc-cccccccccccc", nil)
	reqDelNoConfirm.Header.Set(HeaderUserID, httpTestUserID)
	rec1 := httptest.NewRecorder()
	router.ServeHTTP(rec1, reqDelNoConfirm)
	if rec1.Code != http.StatusConflict {
		t.Fatalf("esperava 409 sem confirm, obtido %d", rec1.Code)
	}

	// 2. Delete collection com ?confirm=true -> 204
	reqDelConfirm := httptest.NewRequest(http.MethodDelete, "/api/v1/workspaces/"+httpTestWorkspaceID+"/collections/cccccccc-cccc-4ccc-8ccc-cccccccccccc?confirm=true", nil)
	reqDelConfirm.Header.Set(HeaderUserID, httpTestUserID)
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, reqDelConfirm)
	if rec2.Code != http.StatusNoContent {
		t.Fatalf("esperava 204 com confirm=true, obtido %d", rec2.Code)
	}

	// 3. Cross-tenant notebook -> 403
	reqNb := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+httpTestWorkspaceID+"/notebooks", bytes.NewBufferString(`{"collection_id":"dddddddd-dddd-4ddd-8ddd-dddddddddddd","name":"NB"}`))
	reqNb.Header.Set(HeaderUserID, httpTestUserID)
	rec3 := httptest.NewRecorder()
	router.ServeHTTP(rec3, reqNb)
	if rec3.Code != http.StatusForbidden {
		t.Fatalf("esperava 403 no bloqueio cross-tenant, obtido %d", rec3.Code)
	}

	// 4. PUT permission -> 200
	reqPerm := httptest.NewRequest(http.MethodPut, "/api/v1/workspaces/"+httpTestWorkspaceID+"/notebooks/eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee/permissions", bytes.NewBufferString(`{"user_id":"`+httpTestOtherID+`","access_level":"Leitura e Edição"}`))
	reqPerm.Header.Set(HeaderUserID, httpTestUserID)
	rec4 := httptest.NewRecorder()
	router.ServeHTTP(rec4, reqPerm)
	if rec4.Code != http.StatusOK {
		t.Fatalf("esperava 200 ao definir permissão, obtido %d (%s)", rec4.Code, rec4.Body.String())
	}
}
