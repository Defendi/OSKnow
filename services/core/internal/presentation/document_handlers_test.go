package presentation

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/osknow/osknow/services/core/internal/application"
	"github.com/osknow/osknow/services/core/internal/domain"
)

type stubDocService struct {
	createFn func(ctx context.Context, input application.CreateDocumentInput) (*domain.Document, error)
	updateFn func(ctx context.Context, input application.UpdateDocumentInput) (*domain.Document, error)
}

func (s *stubDocService) ListDocuments(context.Context, string, string, string) ([]domain.Document, error) {
	return []domain.Document{}, nil
}

func (s *stubDocService) GetDocument(_ context.Context, _, workspaceID, documentID string) (*domain.Document, error) {
	return &domain.Document{ID: documentID, WorkspaceID: workspaceID, Title: "Doc", CurrentVersion: 1}, nil
}

func (s *stubDocService) CreateDocument(ctx context.Context, input application.CreateDocumentInput) (*domain.Document, error) {
	if s.createFn != nil {
		return s.createFn(ctx, input)
	}
	return &domain.Document{ID: "99999999-9999-4999-8999-999999999999", WorkspaceID: input.WorkspaceID, NotebookID: input.NotebookID, Title: input.Title, CurrentVersion: 1}, nil
}

func (s *stubDocService) UpdateDocument(ctx context.Context, input application.UpdateDocumentInput) (*domain.Document, error) {
	if s.updateFn != nil {
		return s.updateFn(ctx, input)
	}
	return &domain.Document{ID: input.DocumentID, WorkspaceID: input.WorkspaceID, Title: input.Title, CurrentVersion: input.BaseVersion + 1}, nil
}

func (s *stubDocService) DeleteDocument(context.Context, string, string, string) error {
	return nil
}

func (s *stubDocService) ListDocumentVersions(context.Context, string, string, string) ([]domain.DocumentVersion, error) {
	return []domain.DocumentVersion{{VersionNumber: 1, Title: "v1"}}, nil
}

func (s *stubDocService) GetDocumentVersion(_ context.Context, _, workspaceID, documentID string, versionNumber int) (*domain.DocumentVersion, error) {
	return &domain.DocumentVersion{WorkspaceID: workspaceID, DocumentID: documentID, VersionNumber: versionNumber, Title: "v1"}, nil
}

func TestDocumentHTTP_CreateVersionConflictAndRead(t *testing.T) {
	svc := &stubDocService{
		updateFn: func(_ context.Context, input application.UpdateDocumentInput) (*domain.Document, error) {
			if input.BaseVersion == 1 {
				return nil, domain.ErrConflict
			}
			return &domain.Document{ID: input.DocumentID, CurrentVersion: 3}, nil
		},
	}

	router := NewRouter(nil, RouterHandlers{
		Document: NewDocumentHandler(svc, nil),
	}, nil)

	// 1. Create document v1 -> 201
	reqCreate := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+httpTestWorkspaceID+"/notebooks/eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee/documents", bytes.NewBufferString(`{"title":"Doc 1","content":"Hello"}`))
	reqCreate.Header.Set(HeaderUserID, httpTestUserID)
	rec1 := httptest.NewRecorder()
	router.ServeHTTP(rec1, reqCreate)
	if rec1.Code != http.StatusCreated {
		t.Fatalf("esperava 201 ao criar documento, obtido %d (%s)", rec1.Code, rec1.Body.String())
	}

	// 2. Update com base_version desatualizada -> 409
	reqConflict := httptest.NewRequest(http.MethodPut, "/api/v1/workspaces/"+httpTestWorkspaceID+"/documents/99999999-9999-4999-8999-999999999999", bytes.NewBufferString(`{"base_version":1,"title":"Conflito","content":"X"}`))
	reqConflict.Header.Set(HeaderUserID, httpTestUserID)
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, reqConflict)
	if rec2.Code != http.StatusConflict {
		t.Fatalf("esperava 409 no conflito de versão, obtido %d", rec2.Code)
	}

	// 3. Get version v1 -> 200
	reqVer := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/"+httpTestWorkspaceID+"/documents/99999999-9999-4999-8999-999999999999/versions/1", nil)
	reqVer.Header.Set(HeaderUserID, httpTestUserID)
	rec3 := httptest.NewRecorder()
	router.ServeHTTP(rec3, reqVer)
	if rec3.Code != http.StatusOK {
		t.Fatalf("esperava 200 ao ler v1, obtido %d", rec3.Code)
	}
}
