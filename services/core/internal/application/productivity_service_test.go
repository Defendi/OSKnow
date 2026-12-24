package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/osknow/osknow/services/core/internal/domain"
)

const (
	testProdUserA = "11111111-1111-4111-8111-111111111111"
	testProdWS1   = "22222222-2222-4222-8222-222222222222"
	testProdNB1   = "33333333-3333-4333-8333-333333333333"
	testProdNB2   = "44444444-4444-4444-8444-444444444444"
	testProdDoc1  = "55555555-5555-4555-8555-555555555555"
	testProdDoc2  = "66666666-6666-4666-8666-666666666666"
)

type stubProdWSRepo struct {
	domain.WorkspaceRepository
	members map[string]*domain.WorkspaceMember
}

func (s *stubProdWSRepo) GetMembership(_ context.Context, workspaceID, userID string) (*domain.WorkspaceMember, error) {
	m, ok := s.members[workspaceID+":"+userID]
	if !ok {
		return nil, domain.ErrForbidden
	}
	return m, nil
}

type stubProdAccess struct {
	access map[string]string
	err    error
}

func (s *stubProdAccess) ResolveNotebookAccess(_ context.Context, workspaceID, userID, notebookID string) (string, error) {
	if s.err != nil {
		return "", s.err
	}
	acc, ok := s.access[workspaceID+":"+userID+":"+notebookID]
	if !ok {
		return "", domain.ErrNotFound
	}
	return acc, nil
}

type stubProdKnowledgeRepo struct {
	domain.KnowledgeRepository
	notebooks []domain.Notebook
}

func (s *stubProdKnowledgeRepo) ListNotebooks(_ context.Context, _ string, _ string) ([]domain.Notebook, error) {
	return s.notebooks, nil
}

type stubProdDocRepo struct {
	domain.DocumentRepository
	docs map[string]*domain.Document
}

func (s *stubProdDocRepo) GetDocument(_ context.Context, workspaceID, documentID string) (*domain.Document, error) {
	d, ok := s.docs[workspaceID+":"+documentID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *d
	return &cp, nil
}

type stubProdQuotaChecker struct {
	err error
}

func (s *stubProdQuotaChecker) CheckWriteQuota(_ context.Context, _ string, _, _ int64) error {
	return s.err
}

type stubProdIndexer struct {
	jobs []domain.IndexingJobMessage
}

func (s *stubProdIndexer) PublishIndexingJob(_ context.Context, msg domain.IndexingJobMessage) error {
	s.jobs = append(s.jobs, msg)
	return nil
}

type stubStorageDeleter struct {
	deletedKeys []string
}

func (s *stubStorageDeleter) Delete(_ context.Context, key string) error {
	s.deletedKeys = append(s.deletedKeys, key)
	return nil
}

type stubProductivityRepo struct {
	favorites      []domain.FavoriteDocument
	recents        []domain.RecentDocument
	trash          []domain.TrashDocument
	trashedDocs    map[string]*domain.Document
	restoredDocs   map[string]*domain.Document
	hardDeletedIDs []string
	storageKeys    []string
	syncedTargets  []string
	reconciled     []string
	backlinks      *domain.DocumentBacklinksResult
	lastLimit      int
	lastFallbackNB string
	purgedCount    int64
}

func (s *stubProductivityRepo) ListFavorites(_ context.Context, _, _ string) ([]domain.FavoriteDocument, error) {
	return s.favorites, nil
}

func (s *stubProductivityRepo) AddFavorite(_ context.Context, _, _, docID string) error {
	for _, f := range s.favorites {
		if f.DocumentID == docID {
			return nil
		}
	}
	s.favorites = append(s.favorites, domain.FavoriteDocument{DocumentID: docID, NotebookID: testProdNB1, Title: "Nota"})
	return nil
}

func (s *stubProductivityRepo) RemoveFavorite(_ context.Context, _, _, docID string) error {
	out := make([]domain.FavoriteDocument, 0, len(s.favorites))
	for _, f := range s.favorites {
		if f.DocumentID != docID {
			out = append(out, f)
		}
	}
	s.favorites = out
	return nil
}

func (s *stubProductivityRepo) RecordRecentAccess(_ context.Context, _, _, docID string) error {
	s.recents = append(s.recents, domain.RecentDocument{DocumentID: docID, NotebookID: testProdNB1, Title: "Nota", AccessedAt: time.Now()})
	return nil
}

func (s *stubProductivityRepo) ListRecents(_ context.Context, _, _ string, limit int) ([]domain.RecentDocument, error) {
	s.lastLimit = limit
	return s.recents, nil
}

func (s *stubProductivityRepo) ListTrash(_ context.Context, _ string, _ int) ([]domain.TrashDocument, error) {
	return s.trash, nil
}

func (s *stubProductivityRepo) GetTrashedDocument(_ context.Context, workspaceID, documentID string) (*domain.Document, error) {
	d, ok := s.trashedDocs[workspaceID+":"+documentID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *d
	return &cp, nil
}

func (s *stubProductivityRepo) RestoreTrashedDocument(_ context.Context, workspaceID, documentID, fallbackNotebookID string) (*domain.Document, error) {
	s.lastFallbackNB = fallbackNotebookID
	d, ok := s.trashedDocs[workspaceID+":"+documentID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *d
	cp.DeletedAt = nil
	if fallbackNotebookID != "" {
		cp.NotebookID = fallbackNotebookID
	}
	if s.restoredDocs == nil {
		s.restoredDocs = map[string]*domain.Document{}
	}
	s.restoredDocs[workspaceID+":"+documentID] = &cp
	return &cp, nil
}

func (s *stubProductivityRepo) HardDeleteTrashedDocument(_ context.Context, workspaceID, documentID string) ([]string, error) {
	if _, ok := s.trashedDocs[workspaceID+":"+documentID]; !ok {
		return nil, domain.ErrNotFound
	}
	delete(s.trashedDocs, workspaceID+":"+documentID)
	s.hardDeletedIDs = append(s.hardDeletedIDs, documentID)
	return s.storageKeys, nil
}

func (s *stubProductivityRepo) PurgeExpiredTrash(_ context.Context, _ int) (int64, []string, error) {
	return s.purgedCount, s.storageKeys, nil
}

func (s *stubProductivityRepo) SyncDocumentLinks(_ context.Context, _, _ string, rawTargets []string) error {
	s.syncedTargets = rawTargets
	return nil
}

func (s *stubProductivityRepo) ReconcilePendingBacklinks(_ context.Context, _, documentID, title string) error {
	s.reconciled = append(s.reconciled, documentID+":"+title)
	return nil
}

func (s *stubProductivityRepo) GetDocumentBacklinks(_ context.Context, _, _ string) (*domain.DocumentBacklinksResult, error) {
	return s.backlinks, nil
}

func TestProductivityService_FavoritesAndRecents(t *testing.T) {
	wsRepo := &stubProdWSRepo{members: map[string]*domain.WorkspaceMember{
		testProdWS1 + ":" + testProdUserA: {WorkspaceID: testProdWS1, UserID: testProdUserA, Role: domain.RoleMember},
	}}
	access := &stubProdAccess{access: map[string]string{
		testProdWS1 + ":" + testProdUserA + ":" + testProdNB1: domain.AccessLevelWrite,
	}}
	docRepo := &stubProdDocRepo{docs: map[string]*domain.Document{
		testProdWS1 + ":" + testProdDoc1: {ID: testProdDoc1, WorkspaceID: testProdWS1, NotebookID: testProdNB1, Title: "Nota 1"},
	}}
	prodRepo := &stubProductivityRepo{}

	svc := NewProductivityService(wsRepo, access, nil, docRepo, prodRepo, 30)

	// AddFavorite idempotente
	if err := svc.AddFavorite(context.Background(), testProdUserA, testProdWS1, testProdDoc1); err != nil {
		t.Fatalf("AddFavorite failed: %v", err)
	}
	if err := svc.AddFavorite(context.Background(), testProdUserA, testProdWS1, testProdDoc1); err != nil {
		t.Fatalf("AddFavorite second call failed: %v", err)
	}
	favs, err := svc.ListFavorites(context.Background(), testProdUserA, testProdWS1)
	if err != nil || len(favs) != 1 {
		t.Fatalf("ListFavorites = %d, err=%v; want 1", len(favs), err)
	}

	// RemoveFavorite
	if err := svc.RemoveFavorite(context.Background(), testProdUserA, testProdWS1, testProdDoc1); err != nil {
		t.Fatalf("RemoveFavorite failed: %v", err)
	}
	favs, _ = svc.ListFavorites(context.Background(), testProdUserA, testProdWS1)
	if len(favs) != 0 {
		t.Fatalf("expected 0 favorites after removal, got %d", len(favs))
	}

	// ListRecents limita entre padrão 10 e máximo 20
	if _, err := svc.ListRecents(context.Background(), testProdUserA, testProdWS1, 0); err != nil {
		t.Fatalf("ListRecents default failed: %v", err)
	}
	if prodRepo.lastLimit != DefaultRecentsLimit {
		t.Fatalf("expected default limit %d, got %d", DefaultRecentsLimit, prodRepo.lastLimit)
	}
	if _, err := svc.ListRecents(context.Background(), testProdUserA, testProdWS1, 99); err != nil {
		t.Fatalf("ListRecents cap failed: %v", err)
	}
	if prodRepo.lastLimit != MaxRecentsLimit {
		t.Fatalf("expected capped limit %d, got %d", MaxRecentsLimit, prodRepo.lastLimit)
	}
}

func TestProductivityService_RestoreRespectsQuotaAndSuspended(t *testing.T) {
	now := time.Now()
	wsRepo := &stubProdWSRepo{members: map[string]*domain.WorkspaceMember{
		testProdWS1 + ":" + testProdUserA: {WorkspaceID: testProdWS1, UserID: testProdUserA, Role: domain.RoleMember},
	}}
	access := &stubProdAccess{access: map[string]string{
		testProdWS1 + ":" + testProdUserA + ":" + testProdNB1: domain.AccessLevelWrite,
	}}
	prodRepo := &stubProductivityRepo{
		trashedDocs: map[string]*domain.Document{
			testProdWS1 + ":" + testProdDoc1: {
				ID:             testProdDoc1,
				WorkspaceID:    testProdWS1,
				NotebookID:     testProdNB1,
				Title:          "Nota Apagada",
				Content:        "Link para [[Outra Nota]]",
				CurrentVersion: 2,
				DeletedAt:      &now,
			},
		},
	}

	// 1. Workspace suspenso bloqueia restauração
	svcSuspended := NewProductivityService(wsRepo, access, nil, nil, prodRepo, 30).
		WithQuotaChecker(&stubProdQuotaChecker{err: domain.ErrWorkspaceSuspended})
	if _, err := svcSuspended.RestoreTrashDocument(context.Background(), testProdUserA, testProdWS1, testProdDoc1); !errors.Is(err, domain.ErrWorkspaceSuspended) {
		t.Fatalf("expected ErrWorkspaceSuspended, got %v", err)
	}

	// 2. Cota atingida bloqueia restauração
	svcQuota := NewProductivityService(wsRepo, access, nil, nil, prodRepo, 30).
		WithQuotaChecker(&stubProdQuotaChecker{err: domain.ErrQuotaExceeded})
	if _, err := svcQuota.RestoreTrashDocument(context.Background(), testProdUserA, testProdWS1, testProdDoc1); !errors.Is(err, domain.ErrQuotaExceeded) {
		t.Fatalf("expected ErrQuotaExceeded, got %v", err)
	}

	// 3. Restauração válida reconcilia backlinks e republica indexação
	indexer := &stubProdIndexer{}
	svcOK := NewProductivityService(wsRepo, access, nil, nil, prodRepo, 30).
		WithQuotaChecker(&stubProdQuotaChecker{}).
		WithIndexer(indexer)
	restored, err := svcOK.RestoreTrashDocument(context.Background(), testProdUserA, testProdWS1, testProdDoc1)
	if err != nil {
		t.Fatalf("RestoreTrashDocument failed: %v", err)
	}
	if restored.DeletedAt != nil {
		t.Fatalf("expected DeletedAt to be nil")
	}
	if len(prodRepo.syncedTargets) != 1 || prodRepo.syncedTargets[0] != "Outra Nota" {
		t.Fatalf("expected outgoing backlink sync, got %#v", prodRepo.syncedTargets)
	}
	if len(prodRepo.reconciled) != 1 {
		t.Fatalf("expected pending backlinks reconciliation, got %#v", prodRepo.reconciled)
	}
	if len(indexer.jobs) != 1 {
		t.Fatalf("expected 1 indexing job after restore, got %d", len(indexer.jobs))
	}
}

func TestProductivityService_RestoreFallbackNotebook(t *testing.T) {
	now := time.Now()
	wsRepo := &stubProdWSRepo{members: map[string]*domain.WorkspaceMember{
		testProdWS1 + ":" + testProdUserA: {WorkspaceID: testProdWS1, UserID: testProdUserA, Role: domain.RoleAdministrator},
	}}
	// Caderno original não existe mais -> access retorna ErrNotFound
	access := &stubProdAccess{access: map[string]string{}}
	kRepo := &stubProdKnowledgeRepo{notebooks: []domain.Notebook{{ID: testProdNB2, WorkspaceID: testProdWS1, Name: "Geral"}}}
	prodRepo := &stubProductivityRepo{
		trashedDocs: map[string]*domain.Document{
			testProdWS1 + ":" + testProdDoc1: {
				ID:          testProdDoc1,
				WorkspaceID: testProdWS1,
				NotebookID:  testProdNB1,
				Title:       "Orfã",
				DeletedAt:   &now,
			},
		},
	}

	svc := NewProductivityService(wsRepo, access, kRepo, nil, prodRepo, 30)
	restored, err := svc.RestoreTrashDocument(context.Background(), testProdUserA, testProdWS1, testProdDoc1)
	if err != nil {
		t.Fatalf("RestoreTrashDocument fallback failed: %v", err)
	}
	if restored.NotebookID != testProdNB2 || prodRepo.lastFallbackNB != testProdNB2 {
		t.Fatalf("expected fallback notebook %s, got %s", testProdNB2, restored.NotebookID)
	}
}

func TestProductivityService_HardDeleteAndPurgeCleanupStorage(t *testing.T) {
	now := time.Now()
	wsRepo := &stubProdWSRepo{members: map[string]*domain.WorkspaceMember{
		testProdWS1 + ":" + testProdUserA: {WorkspaceID: testProdWS1, UserID: testProdUserA, Role: domain.RoleMember},
	}}
	access := &stubProdAccess{access: map[string]string{
		testProdWS1 + ":" + testProdUserA + ":" + testProdNB1: domain.AccessLevelWrite,
	}}
	prodRepo := &stubProductivityRepo{
		trashedDocs: map[string]*domain.Document{
			testProdWS1 + ":" + testProdDoc1: {
				ID:          testProdDoc1,
				WorkspaceID: testProdWS1,
				NotebookID:  testProdNB1,
				Title:       "Para Expurgar",
				DeletedAt:   &now,
			},
		},
		storageKeys: []string{"ws/att-1.png", "ws/att-2.pdf"},
		purgedCount: 2,
	}
	deleter := &stubStorageDeleter{}

	svc := NewProductivityService(wsRepo, access, nil, nil, prodRepo, 30).WithStorageDeleter(deleter)

	if err := svc.HardDeleteTrashDocument(context.Background(), testProdUserA, testProdWS1, testProdDoc1); err != nil {
		t.Fatalf("HardDeleteTrashDocument failed: %v", err)
	}
	if len(prodRepo.hardDeletedIDs) != 1 || prodRepo.hardDeletedIDs[0] != testProdDoc1 {
		t.Fatalf("expected hard-delete of %s, got %#v", testProdDoc1, prodRepo.hardDeletedIDs)
	}
	if len(deleter.deletedKeys) != 2 {
		t.Fatalf("expected 2 storage keys cleaned up, got %#v", deleter.deletedKeys)
	}

	purged, err := svc.PurgeExpiredTrash(context.Background())
	if err != nil || purged != 2 {
		t.Fatalf("PurgeExpiredTrash = (%d, %v), want (2, nil)", purged, err)
	}
}

func TestProductivityService_HardDeleteRequiresWritePermission(t *testing.T) {
	now := time.Now()
	wsRepo := &stubProdWSRepo{members: map[string]*domain.WorkspaceMember{
		testProdWS1 + ":" + testProdUserA: {WorkspaceID: testProdWS1, UserID: testProdUserA, Role: domain.RoleMember},
	}}
	access := &stubProdAccess{access: map[string]string{
		testProdWS1 + ":" + testProdUserA + ":" + testProdNB1: domain.AccessLevelRead,
	}}
	prodRepo := &stubProductivityRepo{
		trashedDocs: map[string]*domain.Document{
			testProdWS1 + ":" + testProdDoc1: {
				ID:          testProdDoc1,
				WorkspaceID: testProdWS1,
				NotebookID:  testProdNB1,
				Title:       "Somente Leitura",
				DeletedAt:   &now,
			},
		},
	}

	svc := NewProductivityService(wsRepo, access, nil, nil, prodRepo, 30)
	if err := svc.HardDeleteTrashDocument(context.Background(), testProdUserA, testProdWS1, testProdDoc1); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for reader hard-delete, got %v", err)
	}
}
