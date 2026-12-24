package presentation

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/osknow/osknow/services/core/internal/application"
	"github.com/osknow/osknow/services/core/internal/domain"
	"github.com/osknow/osknow/services/shared/storage"
)

type stubCleanupDocRepo struct {
	existing map[string]bool
	deleted  []string
	err      error
}

func (r *stubCleanupDocRepo) ListDocumentsByNotebook(context.Context, string, string) ([]domain.Document, error) {
	return nil, nil
}
func (r *stubCleanupDocRepo) GetDocument(context.Context, string, string) (*domain.Document, error) {
	return nil, domain.ErrNotFound
}
func (r *stubCleanupDocRepo) CreateDocument(context.Context, domain.CreateDocumentParams) (*domain.Document, error) {
	return nil, nil
}
func (r *stubCleanupDocRepo) UpdateDocumentVersion(context.Context, domain.UpdateDocumentParams) (*domain.Document, error) {
	return nil, nil
}
func (r *stubCleanupDocRepo) SoftDeleteDocument(context.Context, string, string) error {
	return nil
}
func (r *stubCleanupDocRepo) ListDocumentVersions(context.Context, string, string) ([]domain.DocumentVersion, error) {
	return nil, nil
}
func (r *stubCleanupDocRepo) GetDocumentVersion(context.Context, string, string, int) (*domain.DocumentVersion, error) {
	return nil, domain.ErrNotFound
}
func (r *stubCleanupDocRepo) HardDeleteDocument(_ context.Context, workspaceID, documentID string) (bool, error) {
	if r.err != nil {
		return false, r.err
	}
	key := workspaceID + ":" + documentID
	if !r.existing[key] {
		return false, nil
	}
	delete(r.existing, key)
	r.deleted = append(r.deleted, key)
	return true, nil
}

func TestInternalImportsCleanupHandler(t *testing.T) {
	rootDir := t.TempDir()
	fsStorage, err := storage.NewFilesystemStorageAdapter(rootDir)
	if err != nil {
		t.Fatalf("erro ao inicializar FilesystemStorageAdapter: %v", err)
	}

	wsID := "11111111-1111-4111-8111-111111111111"
	otherWSID := "99999999-9999-4999-8999-999999999999"
	jobID1 := "22222222-2222-4222-8222-222222222222"
	jobID2 := "33333333-3333-4333-8333-333333333333"
	docID1 := "44444444-4444-4444-8444-444444444444"
	docID2 := "55555555-5555-4555-8555-555555555555"

	docRepo := &stubCleanupDocRepo{
		existing: map[string]bool{
			wsID + ":" + docID1: true,
			wsID + ":" + docID2: true,
		},
	}

	libSvc := application.NewLibraryService(nil, docRepo, nil, fsStorage, nil)
	handler := NewInternalImportsHandler(libSvc, nil)
	router := NewRouter(nil, RouterHandlers{
		InternalImports: handler,
	}, nil)

	putArtifact := func(t *testing.T, jobID string, content []byte) string {
		t.Helper()
		sum := sha256.Sum256(content)
		obj, putErr := fsStorage.PutImmutable(
			context.Background(),
			wsID,
			jobID,
			hex.EncodeToString(sum[:]),
			"application/pdf",
			bytes.NewReader(content),
		)
		if putErr != nil {
			t.Fatalf("erro ao gravar arquivo de teste: %v", putErr)
		}
		procDir := filepath.Join(rootDir, wsID, "processed", jobID)
		if mkErr := os.MkdirAll(procDir, 0o750); mkErr != nil {
			t.Fatalf("erro ao criar diretório processado: %v", mkErr)
		}
		if wrErr := os.WriteFile(filepath.Join(procDir, "extracted.md"), []byte("# ok"), 0o600); wrErr != nil {
			t.Fatalf("erro ao criar arquivo processado: %v", wrErr)
		}
		return obj.StorageKey
	}

	t.Run("delete_document=true remove storage, derivados e documento", func(t *testing.T) {
		storageKey := putArtifact(t, jobID1, []byte("conteudo-pdf-1"))

		body, _ := json.Marshal(domain.ImportCleanupRequest{
			WorkspaceID:    wsID,
			JobID:          jobID1,
			StorageKey:     storageKey,
			DocumentID:     docID1,
			DeleteDocument: true,
		})
		req := httptest.NewRequest(http.MethodPost, "/internal/imports/cleanup", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Internal-Caller", "management-api")
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("esperava 200 OK, obtido %d: %s", rec.Code, rec.Body.String())
		}

		var res domain.ImportCleanupResult
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
			t.Fatalf("erro ao decodificar resposta: %v", err)
		}
		if !res.StorageDeleted || !res.DocumentDeleted {
			t.Fatalf("esperava storage_deleted=true e document_deleted=true, obtido %+v", res)
		}

		exists, err := fsStorage.Exists(context.Background(), storageKey)
		if err != nil || exists {
			t.Fatalf("esperava arquivo original removido, exists=%v err=%v", exists, err)
		}
		if _, statErr := os.Stat(filepath.Join(rootDir, wsID, "processed", jobID1)); !errors.Is(statErr, os.ErrNotExist) {
			t.Fatalf("esperava diretório processed removido, statErr=%v", statErr)
		}
		if docRepo.existing[wsID+":"+docID1] {
			t.Fatalf("esperava documento %s removido", docID1)
		}

		// Segunda chamada idempotente (arquivo e documento já removidos)
		req2 := httptest.NewRequest(http.MethodPost, "/internal/imports/cleanup", bytes.NewReader(body))
		req2.Header.Set("Content-Type", "application/json")
		rec2 := httptest.NewRecorder()
		router.ServeHTTP(rec2, req2)
		if rec2.Code != http.StatusOK {
			t.Fatalf("esperava 200 OK na repetição idempotente, obtido %d: %s", rec2.Code, rec2.Body.String())
		}
		var res2 domain.ImportCleanupResult
		if err := json.Unmarshal(rec2.Body.Bytes(), &res2); err != nil {
			t.Fatalf("erro ao decodificar resposta 2: %v", err)
		}
		if !res2.StorageDeleted || res2.DocumentDeleted {
			t.Fatalf("esperava storage_deleted=true e document_deleted=false na repetição, obtido %+v", res2)
		}
	})

	t.Run("delete_document=false remove storage e preserva documento", func(t *testing.T) {
		storageKey := putArtifact(t, jobID2, []byte("conteudo-pdf-2"))

		body, _ := json.Marshal(domain.ImportCleanupRequest{
			WorkspaceID:    wsID,
			JobID:          jobID2,
			StorageKey:     storageKey,
			DocumentID:     docID2,
			DeleteDocument: false,
		})
		req := httptest.NewRequest(http.MethodPost, "/internal/imports/cleanup", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("esperava 200 OK, obtido %d: %s", rec.Code, rec.Body.String())
		}

		var res domain.ImportCleanupResult
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
			t.Fatalf("erro ao decodificar resposta: %v", err)
		}
		if !res.StorageDeleted || res.DocumentDeleted {
			t.Fatalf("esperava storage_deleted=true e document_deleted=false, obtido %+v", res)
		}
		if !docRepo.existing[wsID+":"+docID2] {
			t.Fatalf("esperava documento %s preservado", docID2)
		}
	})

	t.Run("rejeita UUIDs inválidos e storage_key malicioso com 400", func(t *testing.T) {
		cases := []struct {
			name string
			req  domain.ImportCleanupRequest
		}{
			{
				name: "workspace_id inválido",
				req:  domain.ImportCleanupRequest{WorkspaceID: "not-a-uuid", JobID: jobID1},
			},
			{
				name: "job_id inválido",
				req:  domain.ImportCleanupRequest{WorkspaceID: wsID, JobID: "not-a-uuid"},
			},
			{
				name: "document_id inválido",
				req:  domain.ImportCleanupRequest{WorkspaceID: wsID, JobID: jobID1, DocumentID: "bad-doc-id", DeleteDocument: true},
			},
			{
				name: "storage_key path traversal",
				req:  domain.ImportCleanupRequest{WorkspaceID: wsID, JobID: jobID1, StorageKey: wsID + "/originals/../../etc/passwd"},
			},
			{
				name: "storage_key cross-workspace",
				req:  domain.ImportCleanupRequest{WorkspaceID: wsID, JobID: jobID1, StorageKey: otherWSID + "/originals/abc"},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				body, _ := json.Marshal(tc.req)
				req := httptest.NewRequest(http.MethodPost, "/internal/imports/cleanup", bytes.NewReader(body))
				req.Header.Set("Content-Type", "application/json")
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, req)
				if rec.Code != http.StatusBadRequest {
					t.Fatalf("esperava 400 Bad Request para %s, obtido %d: %s", tc.name, rec.Code, rec.Body.String())
				}
			})
		}
	})

	t.Run("rejeita payload JSON malformado com 400", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/internal/imports/cleanup", bytes.NewBufferString(`{"workspace_id":`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("esperava 400 Bad Request, obtido %d", rec.Code)
		}
	})
}
