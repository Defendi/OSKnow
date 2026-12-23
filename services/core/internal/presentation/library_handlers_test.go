package presentation

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/osknow/osknow/services/core/internal/domain"
)

type stubLibraryService struct{}

func (s *stubLibraryService) MoveDocuments(_ context.Context, _, _ string, documentIDs []string, targetNotebookID, _ string) (*domain.MoveDocumentsResult, error) {
	return &domain.MoveDocumentsResult{TargetNotebookID: targetNotebookID, MovedCount: len(documentIDs), Documents: []domain.Document{}}, nil
}

func (s *stubLibraryService) DiffDocumentVersions(_ context.Context, _, _, documentID string, fromVersion, toVersion int) (*domain.DocumentDiffResult, error) {
	return &domain.DocumentDiffResult{
		DocumentID:  documentID,
		FromVersion: fromVersion,
		ToVersion:   toVersion,
		Lines:       []domain.DiffLine{},
	}, nil
}

func (s *stubLibraryService) RestoreDocumentVersion(_ context.Context, _, workspaceID, documentID string, targetVersion int, _ string) (*domain.RestoreDocumentResult, error) {
	return &domain.RestoreDocumentResult{
		Document:            domain.Document{ID: documentID, WorkspaceID: workspaceID, CurrentVersion: 4},
		RestoredFromVersion: targetVersion,
	}, nil
}

func (s *stubLibraryService) CreateRelation(_ context.Context, _, workspaceID, sourceDocID, targetDocID, relationType string) (*domain.DocumentRelation, error) {
	return &domain.DocumentRelation{ID: "rel-1", WorkspaceID: workspaceID, SourceDocumentID: sourceDocID, TargetDocumentID: targetDocID, RelationType: relationType}, nil
}

func (s *stubLibraryService) ListRelations(context.Context, string, string, string) ([]domain.DocumentRelation, error) {
	return []domain.DocumentRelation{}, nil
}

func (s *stubLibraryService) DeleteRelation(context.Context, string, string, string, string) error {
	return nil
}

func (s *stubLibraryService) DownloadOriginal(context.Context, string, string, string) (io.ReadCloser, *domain.DocumentOriginalInfo, error) {
	return io.NopCloser(bytes.NewBufferString("raw-original")), &domain.DocumentOriginalInfo{
		Filename:    "nota.md",
		ContentType: "text/markdown",
	}, nil
}

func TestLibraryHTTP_MoveDiffRestoreRelationsOriginal(t *testing.T) {
	router := NewRouter(nil, RouterHandlers{
		Document: NewDocumentHandler(&stubDocService{}, nil),
		Library:  NewLibraryHandler(&stubLibraryService{}, nil),
	}, nil)

	docID := "99999999-9999-4999-8999-999999999999"

	// 1. Diff -> 200 (não colide com /versions/{versionNumber})
	reqDiff := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/"+httpTestWorkspaceID+"/documents/"+docID+"/versions/diff?from=v1&to=v3", nil)
	reqDiff.Header.Set(HeaderUserID, httpTestUserID)
	recDiff := httptest.NewRecorder()
	router.ServeHTTP(recDiff, reqDiff)
	if recDiff.Code != http.StatusOK {
		t.Fatalf("esperava 200 no diff, obtido %d (%s)", recDiff.Code, recDiff.Body.String())
	}

	// 2. Restore v1 -> 201
	reqRestore := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+httpTestWorkspaceID+"/documents/"+docID+"/versions/v1/restore", nil)
	reqRestore.Header.Set(HeaderUserID, httpTestUserID)
	recRestore := httptest.NewRecorder()
	router.ServeHTTP(recRestore, reqRestore)
	if recRestore.Code != http.StatusCreated {
		t.Fatalf("esperava 201 no restore, obtido %d (%s)", recRestore.Code, recRestore.Body.String())
	}

	// 3. Move -> 200
	reqMove := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+httpTestWorkspaceID+"/documents/"+docID+"/move", bytes.NewBufferString(`{"target_notebook_id":"eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee"}`))
	reqMove.Header.Set(HeaderUserID, httpTestUserID)
	recMove := httptest.NewRecorder()
	router.ServeHTTP(recMove, reqMove)
	if recMove.Code != http.StatusOK {
		t.Fatalf("esperava 200 no move, obtido %d (%s)", recMove.Code, recMove.Body.String())
	}

	// 4. Relations -> 201
	reqRel := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+httpTestWorkspaceID+"/documents/"+docID+"/relations", bytes.NewBufferString(`{"target_document_id":"99999999-9999-4999-8999-000000000002","relation_type":"references"}`))
	reqRel.Header.Set(HeaderUserID, httpTestUserID)
	recRel := httptest.NewRecorder()
	router.ServeHTTP(recRel, reqRel)
	if recRel.Code != http.StatusCreated {
		t.Fatalf("esperava 201 na relação, obtido %d (%s)", recRel.Code, recRel.Body.String())
	}

	// 5. Original download -> 200
	reqOrig := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/"+httpTestWorkspaceID+"/documents/"+docID+"/original", nil)
	reqOrig.Header.Set(HeaderUserID, httpTestUserID)
	recOrig := httptest.NewRecorder()
	router.ServeHTTP(recOrig, reqOrig)
	if recOrig.Code != http.StatusOK || recOrig.Body.String() != "raw-original" {
		t.Fatalf("esperava 200 e raw-original, obtido %d (%s)", recOrig.Code, recOrig.Body.String())
	}
}
