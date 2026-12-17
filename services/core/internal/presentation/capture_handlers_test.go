package presentation

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/osknow/osknow/services/core/internal/application"
	"github.com/osknow/osknow/services/core/internal/domain"
)

type stubCaptureService struct {
	maxBytes  int64
	clipperFn func(ctx context.Context, input application.ClipperCaptureInput) (*domain.ClipperCaptureResult, error)
	importFn  func(ctx context.Context, input application.BatchImportInput) (*domain.BatchImportResult, error)
	retryFn   func(ctx context.Context, userID, workspaceID, batchID, jobID, correlationID string) (*domain.RetryJobResult, error)
}

func (s *stubCaptureService) MaxImportBytes() int64 {
	if s.maxBytes > 0 {
		return s.maxBytes
	}
	return application.DefaultMaxImportFileBytes
}

func (s *stubCaptureService) SubmitClipperCapture(ctx context.Context, input application.ClipperCaptureInput) (*domain.ClipperCaptureResult, error) {
	if s.clipperFn != nil {
		return s.clipperFn(ctx, input)
	}
	return &domain.ClipperCaptureResult{
		Document: domain.Document{ID: "doc-1", CurrentVersion: 1, Title: input.Title},
	}, nil
}

func (s *stubCaptureService) CreateBatchImport(ctx context.Context, input application.BatchImportInput) (*domain.BatchImportResult, error) {
	if s.importFn != nil {
		return s.importFn(ctx, input)
	}
	return &domain.BatchImportResult{
		Batch: domain.ImportBatch{ID: "batch-1", Status: domain.ImportStatusPending, TotalItems: len(input.Files)},
		Jobs:  []domain.ImportJob{{ID: "job-1", Filename: input.Files[0].Filename, Status: domain.ImportStatusPending}},
	}, nil
}

func (s *stubCaptureService) ListImportBatches(context.Context, string, string) ([]domain.BatchImportResult, error) {
	return []domain.BatchImportResult{{Batch: domain.ImportBatch{ID: "batch-1", Status: domain.ImportStatusPending}}}, nil
}

func (s *stubCaptureService) GetImportBatch(context.Context, string, string, string) (*domain.BatchImportResult, error) {
	return &domain.BatchImportResult{}, nil
}

func (s *stubCaptureService) RetryImportJob(ctx context.Context, userID, workspaceID, batchID, jobID, correlationID string) (*domain.RetryJobResult, error) {
	if s.retryFn != nil {
		return s.retryFn(ctx, userID, workspaceID, batchID, jobID, correlationID)
	}
	return &domain.RetryJobResult{
		Job:      domain.ImportJob{ID: jobID, BatchID: batchID, Status: domain.ImportStatusPending},
		Requeued: true,
	}, nil
}

func TestCaptureHTTP_ClipperAndMultipartImport(t *testing.T) {
	svc := &stubCaptureService{maxBytes: 1024}
	router := NewRouter(nil, RouterHandlers{
		Capture: NewCaptureHandler(svc, nil),
	}, nil)

	// 1. Clipper capture -> 201
	reqClip := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+httpTestWorkspaceID+"/clipper/captures",
		bytes.NewBufferString(`{"notebook_id":"eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee","title":"Artigo","content":"Texto","source_url":"https://example.com","domain":"example.com","captured_at":"2026-12-17T19:00:00Z","mode":"article","tags":["web"],"categories":[]}`))
	reqClip.Header.Set(HeaderUserID, httpTestUserID)
	rec1 := httptest.NewRecorder()
	router.ServeHTTP(rec1, reqClip)
	if rec1.Code != http.StatusCreated {
		t.Fatalf("esperava 201 na captura do Clipper, obtido %d (%s)", rec1.Code, rec1.Body.String())
	}

	// 2. Multipart import -> 202 Accepted
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("files", "doc.md")
	_, _ = fw.Write([]byte("# Markdown"))
	_ = mw.Close()

	reqImp := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+httpTestWorkspaceID+"/notebooks/eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee/imports", &body)
	reqImp.Header.Set(HeaderUserID, httpTestUserID)
	reqImp.Header.Set("Content-Type", mw.FormDataContentType())
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, reqImp)
	if rec2.Code != http.StatusAccepted {
		t.Fatalf("esperava 202 no upload multipart, obtido %d (%s)", rec2.Code, rec2.Body.String())
	}

	// 3. List batches -> 200
	reqList := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/"+httpTestWorkspaceID+"/imports", nil)
	reqList.Header.Set(HeaderUserID, httpTestUserID)
	rec3 := httptest.NewRecorder()
	router.ServeHTTP(rec3, reqList)
	if rec3.Code != http.StatusOK {
		t.Fatalf("esperava 200 ao listar lotes, obtido %d", rec3.Code)
	}

	// 4. Retry job -> 200
	reqRetry := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+httpTestWorkspaceID+"/imports/77777777-7777-4777-8777-000000000001/jobs/88888888-8888-4888-8888-000000000001/retry", nil)
	reqRetry.Header.Set(HeaderUserID, httpTestUserID)
	rec4 := httptest.NewRecorder()
	router.ServeHTTP(rec4, reqRetry)
	if rec4.Code != http.StatusOK {
		t.Fatalf("esperava 200 no retry, obtido %d (%s)", rec4.Code, rec4.Body.String())
	}
}
