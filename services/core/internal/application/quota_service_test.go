package application

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/osknow/osknow/services/core/internal/domain"
	"github.com/osknow/osknow/services/shared/storage"
)

type memQuotaRepo struct {
	usedBytes  int64
	limitBytes int64
	docsCount  int64
	docsLimit  int64
	status     string
}

func (m *memQuotaRepo) GetQuotaUsage(_ context.Context, workspaceID string, defaultStorage, defaultDocs int64) (*domain.WorkspaceQuota, error) {
	sb := m.limitBytes
	if sb <= 0 {
		sb = defaultStorage
	}
	dl := m.docsLimit
	if dl <= 0 {
		dl = defaultDocs
	}
	st := m.status
	if st == "" {
		st = "active"
	}
	return &domain.WorkspaceQuota{
		WorkspaceID:       workspaceID,
		WorkspaceStatus:   st,
		StorageUsedBytes:  m.usedBytes,
		StorageLimitBytes: sb,
		DocumentsCount:    m.docsCount,
		DocumentsLimit:    dl,
	}, nil
}

func (m *memQuotaRepo) UpdateQuotaLimits(_ context.Context, workspaceID string, storageLimitBytes, documentsLimit int64) (*domain.WorkspaceQuota, error) {
	m.limitBytes = storageLimitBytes
	m.docsLimit = documentsLimit
	return m.GetQuotaUsage(context.Background(), workspaceID, storageLimitBytes, documentsLimit)
}

func TestQuotaService_Alert80Block100AndBatch95(t *testing.T) {
	wsRepo := newMemRepo()
	wsRepo.workspaces[testWorkspaceID] = domain.Workspace{ID: testWorkspaceID, Name: "Quota WS"}
	wsRepo.members[testWorkspaceID] = map[string]domain.WorkspaceMember{
		testUserAdminID:  {WorkspaceID: testWorkspaceID, UserID: testUserAdminID, Role: domain.RoleAdministrator},
		testUserMemberID: {WorkspaceID: testWorkspaceID, UserID: testUserMemberID, Role: domain.RoleMember},
	}

	qRepo := &memQuotaRepo{
		usedBytes:  800,
		limitBytes: 1000,
		docsCount:  5,
		docsLimit:  100,
	}
	qSvc := NewQuotaService(wsRepo, qRepo, 1000, 100)

	// 80% -> alert_80 = true, blocked_100 = false
	q, err := qSvc.GetQuota(context.Background(), testUserMemberID, testWorkspaceID)
	if err != nil {
		t.Fatalf("erro ao consultar quota: %v", err)
	}
	if !q.Alert80 || q.Blocked100 || q.StoragePercent != 80 {
		t.Fatalf("esperava alert_80=true e blocked_100=false a 80%%, obtido %+v", q)
	}

	// Membro comum não pode alterar limites
	if _, err := qSvc.UpdateQuota(context.Background(), testUserMemberID, testWorkspaceID, 2000, 200); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperava ErrForbidden para membro alterando quota, obtido %v", err)
	}

	// Lote iniciando a 95% (950/1000 bytes) que tenta gravar 100 bytes -> excede 100% sem gravar blobs parciais
	qRepo.usedBytes = 950
	_, _, kSvc := setupKnowledgeTest()
	cRepo := newMemCaptureRepo()
	pub := &stubPublisher{}
	store, _ := storage.NewFilesystemStorageAdapter(t.TempDir())
	capSvc := NewCaptureService(kSvc, cRepo, store, pub, 1024).WithQuotaChecker(qSvc)

	col, _ := kSvc.CreateCollection(context.Background(), testUserAdminID, testWorkspaceID, "Q", "")
	nb, _ := kSvc.CreateNotebook(context.Background(), testUserAdminID, testWorkspaceID, col.ID, "QNB", "")

	_, err = capSvc.CreateBatchImport(context.Background(), BatchImportInput{
		WorkspaceID: testWorkspaceID,
		NotebookID:  nb.ID,
		UserID:      testUserAdminID,
		Files:       []ImportFileInput{{Filename: "excede.md", Content: strings.NewReader(strings.Repeat("x", 100))}},
	})
	if !errors.Is(err, domain.ErrQuotaExceeded) {
		t.Fatalf("esperava ErrQuotaExceeded para lote a 95%% excedendo 100%%, obtido %v", err)
	}
	if len(pub.published) != 0 || len(cRepo.batches) != 0 {
		t.Fatalf("nenhum job ou lote parcial deve ser criado quando quota é excedida")
	}

	// Em 100% -> blocked_100 = true
	qRepo.usedBytes = 1000
	q100, _ := qSvc.GetQuota(context.Background(), testUserMemberID, testWorkspaceID)
	if !q100.Blocked100 {
		t.Fatalf("esperava blocked_100=true em 100%%")
	}
}

func TestQuotaService_SuspendedWorkspaceBlocksWrites(t *testing.T) {
	wsRepo := newMemRepo()
	qRepo := &memQuotaRepo{
		usedBytes:  100,
		limitBytes: 10000,
		docsCount:  1,
		docsLimit:  100,
		status:     "suspended",
	}
	qSvc := NewQuotaService(wsRepo, qRepo, 10000, 100)

	err := qSvc.CheckWriteQuota(context.Background(), testWorkspaceID, 1, 10)
	if !errors.Is(err, domain.ErrWorkspaceSuspended) {
		t.Fatalf("esperava ErrWorkspaceSuspended para workspace suspenso, obteve %v", err)
	}
}
