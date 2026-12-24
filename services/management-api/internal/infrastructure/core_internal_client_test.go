package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/osknow/osknow/services/management-api/internal/domain"
)

func TestCoreInternalClient_CleanupImportArtifacts_Success(t *testing.T) {
	var capturedPath, capturedCaller, capturedUser, capturedCorr string
	var capturedReq coreImportCleanupRequest

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedPath = r.URL.Path
		capturedCaller = r.Header.Get("X-Internal-Caller")
		capturedUser = r.Header.Get("X-User-ID")
		capturedCorr = r.Header.Get("X-Correlation-ID")
		if err := json.NewDecoder(r.Body).Decode(&capturedReq); err != nil {
			t.Errorf("erro ao decodificar request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(coreImportCleanupResponse{
			StorageDeleted:  true,
			DocumentDeleted: true,
		})
	}))
	defer srv.Close()

	client := NewCoreInternalClient(srv.URL, srv.Client())
	storageDel, docDel, err := client.CleanupImportArtifacts(
		context.Background(),
		"11111111-1111-4111-8111-111111111111",
		"corr-123",
		"33333333-3333-4333-8333-333333333333",
		"55555555-5555-4555-8555-555555555555",
		"33333333-3333-4333-8333-333333333333/raw/doc.pdf",
		"66666666-6666-4666-8666-666666666666",
		true,
	)
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if !storageDel || !docDel {
		t.Fatalf("esperava storageDeleted=true e documentDeleted=true, obteve %v/%v", storageDel, docDel)
	}
	if capturedPath != "/internal/imports/cleanup" {
		t.Fatalf("esperava path /internal/imports/cleanup, obteve %s", capturedPath)
	}
	if capturedCaller != "management-api" || capturedUser != "11111111-1111-4111-8111-111111111111" || capturedCorr != "corr-123" {
		t.Fatalf("headers internos inesperados: caller=%s user=%s corr=%s", capturedCaller, capturedUser, capturedCorr)
	}
	if capturedReq.StorageKey != "33333333-3333-4333-8333-333333333333/raw/doc.pdf" || !capturedReq.DeleteDocument {
		t.Fatalf("payload inesperado: %+v", capturedReq)
	}
}

func TestCoreInternalClient_CleanupImportArtifacts_Errors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "falha de storage", http.StatusInternalServerError)
	}))
	defer srv.Close()

	client := NewCoreInternalClient(srv.URL, srv.Client())
	_, _, err := client.CleanupImportArtifacts(context.Background(), "u1", "c1", "w1", "j1", "k1", "", false)
	if !errors.Is(err, domain.ErrUpstream) {
		t.Fatalf("esperava domain.ErrUpstream para status 500, obteve %v", err)
	}

	emptyClient := NewCoreInternalClient("", nil)
	_, _, err = emptyClient.CleanupImportArtifacts(context.Background(), "u1", "c1", "w1", "j1", "k1", "", false)
	if !errors.Is(err, domain.ErrUpstream) {
		t.Fatalf("esperava domain.ErrUpstream para baseURL vazia, obteve %v", err)
	}
}
