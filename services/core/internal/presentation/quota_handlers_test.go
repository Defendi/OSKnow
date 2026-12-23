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

type stubQuotaService struct{}

func (s *stubQuotaService) GetQuota(_ context.Context, _, workspaceID string) (*domain.WorkspaceQuota, error) {
	return &domain.WorkspaceQuota{
		WorkspaceID:       workspaceID,
		StorageUsedBytes:  850,
		StorageLimitBytes: 1000,
		DocumentsCount:    10,
		DocumentsLimit:    100,
		StoragePercent:    85,
		DocumentsPercent:  10,
		Alert80:           true,
		Blocked100:        false,
	}, nil
}

func (s *stubQuotaService) UpdateQuota(_ context.Context, _, workspaceID string, storageLimitBytes, documentsLimit int64) (*domain.WorkspaceQuota, error) {
	return &domain.WorkspaceQuota{
		WorkspaceID:       workspaceID,
		StorageLimitBytes: storageLimitBytes,
		DocumentsLimit:    documentsLimit,
	}, nil
}

func TestQuotaHTTP_GetUpdateAndQuotaExceeded(t *testing.T) {
	docSvc := &stubDocService{
		createFn: func(context.Context, application.CreateDocumentInput) (*domain.Document, error) {
			return nil, domain.ErrQuotaExceeded
		},
	}

	router := NewRouter(nil, RouterHandlers{
		Document: NewDocumentHandler(docSvc, nil),
		Quota:    NewQuotaHandler(&stubQuotaService{}, nil),
	}, nil)

	// 1. GET /quota -> 200
	reqGet := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/"+httpTestWorkspaceID+"/quota", nil)
	reqGet.Header.Set(HeaderUserID, httpTestUserID)
	recGet := httptest.NewRecorder()
	router.ServeHTTP(recGet, reqGet)
	if recGet.Code != http.StatusOK {
		t.Fatalf("esperava 200 em GET /quota, obtido %d", recGet.Code)
	}
	var q domain.WorkspaceQuota
	if err := json.Unmarshal(recGet.Body.Bytes(), &q); err != nil || !q.Alert80 || q.Blocked100 {
		t.Fatalf("resposta /quota inesperada: %s err=%v", recGet.Body.String(), err)
	}

	// 2. PUT /quota -> 200
	reqPut := httptest.NewRequest(http.MethodPut, "/api/v1/workspaces/"+httpTestWorkspaceID+"/quota", bytes.NewBufferString(`{"storage_limit_bytes":2048,"documents_limit":50}`))
	reqPut.Header.Set(HeaderUserID, httpTestUserID)
	recPut := httptest.NewRecorder()
	router.ServeHTTP(recPut, reqPut)
	if recPut.Code != http.StatusOK {
		t.Fatalf("esperava 200 em PUT /quota, obtido %d (%s)", recPut.Code, recPut.Body.String())
	}

	// 3. Escrita com quota excedida -> 403 com code="quota_exceeded"
	reqCreate := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+httpTestWorkspaceID+"/notebooks/eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee/documents", bytes.NewBufferString(`{"title":"Doc","content":"abc"}`))
	reqCreate.Header.Set(HeaderUserID, httpTestUserID)
	recCreate := httptest.NewRecorder()
	router.ServeHTTP(recCreate, reqCreate)
	if recCreate.Code != http.StatusForbidden {
		t.Fatalf("esperava 403 para ErrQuotaExceeded, obtido %d", recCreate.Code)
	}
	var errBody map[string]string
	_ = json.Unmarshal(recCreate.Body.Bytes(), &errBody)
	if errBody["code"] != "quota_exceeded" {
		t.Fatalf("esperava code=quota_exceeded, obtido %v", errBody)
	}
}
