package presentation

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/osknow/osknow/services/core/internal/domain"
)

type stubProductivityUseCases struct {
	favorites     []domain.FavoriteDocument
	recents       []domain.RecentDocument
	trash         *domain.TrashListResult
	restoredDoc   *domain.Document
	backlinks     *domain.DocumentBacklinksResult
	restoreErr    error
	hardDeleteErr error
	addFavCalled  bool
	remFavCalled  bool
	hardDelCalled bool
}

func (s *stubProductivityUseCases) ListFavorites(_ context.Context, _, _ string) ([]domain.FavoriteDocument, error) {
	return s.favorites, nil
}
func (s *stubProductivityUseCases) AddFavorite(_ context.Context, _, _, _ string) error {
	s.addFavCalled = true
	return nil
}
func (s *stubProductivityUseCases) RemoveFavorite(_ context.Context, _, _, _ string) error {
	s.remFavCalled = true
	return nil
}
func (s *stubProductivityUseCases) RecordRecentAccess(_ context.Context, _, _, _ string) error {
	return nil
}
func (s *stubProductivityUseCases) ListRecents(_ context.Context, _, _ string, _ int) ([]domain.RecentDocument, error) {
	return s.recents, nil
}
func (s *stubProductivityUseCases) ListTrash(_ context.Context, _, _ string) (*domain.TrashListResult, error) {
	return s.trash, nil
}
func (s *stubProductivityUseCases) RestoreTrashDocument(_ context.Context, _, _, _ string) (*domain.Document, error) {
	if s.restoreErr != nil {
		return nil, s.restoreErr
	}
	return s.restoredDoc, nil
}
func (s *stubProductivityUseCases) HardDeleteTrashDocument(_ context.Context, _, _, _ string) error {
	s.hardDelCalled = true
	return s.hardDeleteErr
}
func (s *stubProductivityUseCases) GetDocumentBacklinks(_ context.Context, _, _, _ string) (*domain.DocumentBacklinksResult, error) {
	return s.backlinks, nil
}

func TestProductivityRouterEndpoints(t *testing.T) {
	stub := &stubProductivityUseCases{
		favorites: []domain.FavoriteDocument{{DocumentID: "doc-1", Title: "Favorita"}},
		recents:   []domain.RecentDocument{{DocumentID: "doc-1", Title: "Recente"}},
		trash:     &domain.TrashListResult{RetentionDays: 30, Items: []domain.TrashDocument{{DocumentID: "doc-2", Title: "Apagada", DaysRemaining: 28}}},
		restoredDoc: &domain.Document{
			ID:    "doc-2",
			Title: "Apagada",
		},
		backlinks: &domain.DocumentBacklinksResult{
			DocumentID: "doc-1",
			Backlinks:  []domain.DocumentBacklink{{SourceDocumentID: "doc-3", SourceTitle: "Origem", RawTarget: "Favorita"}},
			Outgoing:   []domain.OutgoingLink{},
		},
	}

	router := NewRouter(nil, RouterHandlers{
		Productivity: NewProductivityHandler(stub, nil),
	}, nil)

	const wsID = "22222222-2222-4222-8222-222222222222"
	const docID = "55555555-5555-4555-8555-555555555555"
	const userID = "11111111-1111-4111-8111-111111111111"

	doReq := func(method, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("X-User-ID", userID)
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)
		return rr
	}

	if rr := doReq(http.MethodGet, "/api/v1/workspaces/"+wsID+"/favorites"); rr.Code != http.StatusOK {
		t.Fatalf("GET favorites status = %d, want 200", rr.Code)
	}
	if rr := doReq(http.MethodPut, "/api/v1/workspaces/"+wsID+"/documents/"+docID+"/favorite"); rr.Code != http.StatusNoContent || !stub.addFavCalled {
		t.Fatalf("PUT favorite status = %d, called=%v", rr.Code, stub.addFavCalled)
	}
	if rr := doReq(http.MethodDelete, "/api/v1/workspaces/"+wsID+"/documents/"+docID+"/favorite"); rr.Code != http.StatusNoContent || !stub.remFavCalled {
		t.Fatalf("DELETE favorite status = %d, called=%v", rr.Code, stub.remFavCalled)
	}
	if rr := doReq(http.MethodGet, "/api/v1/workspaces/"+wsID+"/recents?limit=10"); rr.Code != http.StatusOK {
		t.Fatalf("GET recents status = %d, want 200", rr.Code)
	}
	if rr := doReq(http.MethodGet, "/api/v1/workspaces/"+wsID+"/trash"); rr.Code != http.StatusOK {
		t.Fatalf("GET trash status = %d, want 200", rr.Code)
	}
	if rr := doReq(http.MethodPost, "/api/v1/workspaces/"+wsID+"/trash/"+docID+"/restore"); rr.Code != http.StatusOK {
		t.Fatalf("POST trash restore status = %d, want 200", rr.Code)
	}

	// Cota excedida na restauração deve retornar 403
	stub.restoreErr = domain.ErrQuotaExceeded
	rrQuota := doReq(http.MethodPost, "/api/v1/workspaces/"+wsID+"/trash/"+docID+"/restore")
	if rrQuota.Code != http.StatusForbidden {
		t.Fatalf("POST trash restore quota exceeded status = %d, want 403", rrQuota.Code)
	}
	stub.restoreErr = nil

	if rr := doReq(http.MethodDelete, "/api/v1/workspaces/"+wsID+"/trash/"+docID); rr.Code != http.StatusNoContent || !stub.hardDelCalled {
		t.Fatalf("DELETE trash status = %d, called=%v", rr.Code, stub.hardDelCalled)
	}

	rrBL := doReq(http.MethodGet, "/api/v1/workspaces/"+wsID+"/documents/"+docID+"/backlinks")
	if rrBL.Code != http.StatusOK {
		t.Fatalf("GET backlinks status = %d, want 200", rrBL.Code)
	}
	var payload domain.DocumentBacklinksResult
	if err := json.Unmarshal(rrBL.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal backlinks: %v", err)
	}
	if len(payload.Backlinks) != 1 || payload.Backlinks[0].SourceTitle != "Origem" {
		t.Fatalf("unexpected backlinks payload: %#v", payload)
	}
}
