package presentation

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/osknow/osknow/services/core/internal/application"
	"github.com/osknow/osknow/services/core/internal/domain"
)

type stubDocService struct {
	listFn   func(ctx context.Context, userID, workspaceID, notebookID string) ([]domain.Document, error)
	getFn    func(ctx context.Context, userID, workspaceID, documentID string) (*domain.Document, error)
	createFn func(ctx context.Context, input application.CreateDocumentInput) (*domain.Document, error)
	updateFn func(ctx context.Context, input application.UpdateDocumentInput) (*domain.Document, error)
}

func (s *stubDocService) ListDocuments(ctx context.Context, userID, workspaceID, notebookID string) ([]domain.Document, error) {
	if s.listFn != nil {
		return s.listFn(ctx, userID, workspaceID, notebookID)
	}
	return []domain.Document{}, nil
}

func (s *stubDocService) GetDocument(ctx context.Context, userID, workspaceID, documentID string) (*domain.Document, error) {
	if s.getFn != nil {
		return s.getFn(ctx, userID, workspaceID, documentID)
	}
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

func TestDocumentHandlers_SerializesHasOriginal(t *testing.T) {
	const (
		docWithOrigID    = "11111111-1111-4111-8111-111111111111"
		docWithoutOrigID = "22222222-2222-4222-8222-222222222222"
		notebookID       = "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee"
	)

	svc := &stubDocService{
		getFn: func(_ context.Context, _, workspaceID, documentID string) (*domain.Document, error) {
			return &domain.Document{
				ID:             documentID,
				WorkspaceID:    workspaceID,
				NotebookID:     notebookID,
				Title:          "Documento Teste",
				CurrentVersion: 1,
				HasOriginal:    documentID == docWithOrigID,
			}, nil
		},
		listFn: func(_ context.Context, _, workspaceID, nbID string) ([]domain.Document, error) {
			return []domain.Document{
				{
					ID:             docWithOrigID,
					WorkspaceID:    workspaceID,
					NotebookID:     nbID,
					Title:          "Importado",
					CurrentVersion: 1,
					HasOriginal:    true,
				},
				{
					ID:             docWithoutOrigID,
					WorkspaceID:    workspaceID,
					NotebookID:     nbID,
					Title:          "Manual",
					CurrentVersion: 1,
					HasOriginal:    false,
				},
			}, nil
		},
		updateFn: func(_ context.Context, input application.UpdateDocumentInput) (*domain.Document, error) {
			return &domain.Document{
				ID:             input.DocumentID,
				WorkspaceID:    input.WorkspaceID,
				NotebookID:     notebookID,
				Title:          input.Title,
				CurrentVersion: input.BaseVersion + 1,
				HasOriginal:    input.DocumentID == docWithOrigID,
			}, nil
		},
	}

	router := NewRouter(nil, RouterHandlers{
		Document: NewDocumentHandler(svc, nil),
	}, nil)

	t.Run("GET documento com arquivo original serializa has_original true", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/"+httpTestWorkspaceID+"/documents/"+docWithOrigID, nil)
		req.Header.Set(HeaderUserID, httpTestUserID)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("esperava 200, obtido %d (%s)", rec.Code, rec.Body.String())
		}

		var payload struct {
			Document map[string]any `json:"document"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("erro ao decodificar JSON: %v", err)
		}
		val, exists := payload.Document["has_original"]
		if !exists {
			t.Fatalf("chave has_original ausente no payload JSON: %s", rec.Body.String())
		}
		boolVal, ok := val.(bool)
		if !ok || !boolVal {
			t.Fatalf("esperava has_original=true, obtido %#v", val)
		}
	})

	t.Run("GET documento sem arquivo original serializa has_original false explicitamente", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/"+httpTestWorkspaceID+"/documents/"+docWithoutOrigID, nil)
		req.Header.Set(HeaderUserID, httpTestUserID)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("esperava 200, obtido %d (%s)", rec.Code, rec.Body.String())
		}

		var payload struct {
			Document map[string]any `json:"document"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("erro ao decodificar JSON: %v", err)
		}
		val, exists := payload.Document["has_original"]
		if !exists {
			t.Fatalf("chave has_original deve estar explicitamente presente mesmo quando false: %s", rec.Body.String())
		}
		boolVal, ok := val.(bool)
		if !ok || boolVal {
			t.Fatalf("esperava has_original=false, obtido %#v", val)
		}
	})

	t.Run("LIST documentos serializa has_original para cada item", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/"+httpTestWorkspaceID+"/notebooks/"+notebookID+"/documents", nil)
		req.Header.Set(HeaderUserID, httpTestUserID)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("esperava 200, obtido %d (%s)", rec.Code, rec.Body.String())
		}

		var payload struct {
			Documents []map[string]any `json:"documents"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("erro ao decodificar JSON: %v", err)
		}
		if len(payload.Documents) != 2 {
			t.Fatalf("esperava 2 documentos, obtido %d", len(payload.Documents))
		}
		if v, ok := payload.Documents[0]["has_original"].(bool); !ok || !v {
			t.Fatalf("esperava documents[0].has_original=true, obtido %#v", payload.Documents[0]["has_original"])
		}
		if v, ok := payload.Documents[1]["has_original"].(bool); !ok || v {
			t.Fatalf("esperava documents[1].has_original=false, obtido %#v", payload.Documents[1]["has_original"])
		}
	})

	t.Run("PUT atualizacao de documento importado preserva has_original true", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPut, "/api/v1/workspaces/"+httpTestWorkspaceID+"/documents/"+docWithOrigID, bytes.NewBufferString(`{"base_version":1,"title":"Editado","content":"Novo conteudo"}`))
		req.Header.Set(HeaderUserID, httpTestUserID)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("esperava 200, obtido %d (%s)", rec.Code, rec.Body.String())
		}

		var payload struct {
			Document map[string]any `json:"document"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("erro ao decodificar JSON: %v", err)
		}
		if v, ok := payload.Document["has_original"].(bool); !ok || !v {
			t.Fatalf("esperava has_original=true após atualização, obtido %#v", payload.Document["has_original"])
		}
	})

	t.Run("POST criacao manual serializa has_original false", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+httpTestWorkspaceID+"/notebooks/"+notebookID+"/documents", bytes.NewBufferString(`{"title":"Novo Manual","content":"Texto"}`))
		req.Header.Set(HeaderUserID, httpTestUserID)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("esperava 201, obtido %d (%s)", rec.Code, rec.Body.String())
		}

		var payload struct {
			Document map[string]any `json:"document"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("erro ao decodificar JSON: %v", err)
		}
		val, exists := payload.Document["has_original"]
		if !exists {
			t.Fatalf("chave has_original ausente no payload de criação: %s", rec.Body.String())
		}
		if v, ok := val.(bool); !ok || v {
			t.Fatalf("esperava has_original=false na criação manual, obtido %#v", val)
		}
	})
}
