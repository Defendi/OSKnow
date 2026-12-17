package application

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/osknow/osknow/services/core/internal/domain"
	"github.com/osknow/osknow/services/shared/storage"
)

type memCaptureRepo struct {
	docsByURL map[string]*domain.Document
	versions  map[string][]domain.DocumentVersion
	batches   map[string]domain.ImportBatch
	jobs      map[string][]domain.ImportJob
	seq       int
}

func newMemCaptureRepo() *memCaptureRepo {
	return &memCaptureRepo{
		docsByURL: make(map[string]*domain.Document),
		versions:  make(map[string][]domain.DocumentVersion),
		batches:   make(map[string]domain.ImportBatch),
		jobs:      make(map[string][]domain.ImportJob),
	}
}

func (m *memCaptureRepo) UpsertClipperCapture(_ context.Context, params domain.ClipperCaptureParams) (*domain.ClipperCaptureResult, error) {
	key := params.WorkspaceID + ":" + params.NotebookID + ":" + params.SourceURL
	now := time.Now().UTC()

	if existing, ok := m.docsByURL[key]; ok {
		nextVer := existing.CurrentVersion + 1
		existing.CurrentVersion = nextVer
		existing.Title = params.Title
		existing.Content = params.Content
		existing.Tags = params.Tags
		existing.Categories = params.Categories
		existing.UpdatedAt = now
		m.versions[existing.ID] = append(m.versions[existing.ID], domain.DocumentVersion{
			ID:            fmt.Sprintf("ver-%d", nextVer),
			WorkspaceID:   params.WorkspaceID,
			DocumentID:    existing.ID,
			VersionNumber: nextVer,
			Title:         params.Title,
			Content:       params.Content,
			ContentFormat: "markdown",
			Origin:        params.Origin,
			AuthorUserID:  params.AuthorUserID,
			CreatedAt:     now,
		})
		return &domain.ClipperCaptureResult{
			Document:    *existing,
			IsRecapture: true,
		}, nil
	}

	m.seq++
	docID := fmt.Sprintf("99999999-9999-4999-8999-%012d", m.seq)
	doc := &domain.Document{
		ID:             docID,
		WorkspaceID:    params.WorkspaceID,
		NotebookID:     params.NotebookID,
		Title:          params.Title,
		Origin:         params.Origin,
		Categories:     params.Categories,
		Tags:           params.Tags,
		CurrentVersion: 1,
		Content:        params.Content,
		ContentFormat:  "markdown",
		AuthorUserID:   params.AuthorUserID,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	m.docsByURL[key] = doc
	m.versions[docID] = []domain.DocumentVersion{
		{
			ID:            "ver-1",
			WorkspaceID:   params.WorkspaceID,
			DocumentID:    docID,
			VersionNumber: 1,
			Title:         params.Title,
			Content:       params.Content,
			ContentFormat: "markdown",
			Origin:        params.Origin,
			AuthorUserID:  params.AuthorUserID,
			CreatedAt:     now,
		},
	}
	return &domain.ClipperCaptureResult{
		Document:    *doc,
		IsRecapture: false,
	}, nil
}

func (m *memCaptureRepo) CreateImportBatchAndJobs(_ context.Context, batch domain.CreateImportBatchParams, jobs []domain.CreateImportJobParams) (*domain.ImportBatch, []domain.ImportJob, error) {
	m.seq++
	batchID := fmt.Sprintf("77777777-7777-4777-8777-%012d", m.seq)
	now := time.Now().UTC()
	b := domain.ImportBatch{
		ID:          batchID,
		WorkspaceID: batch.WorkspaceID,
		NotebookID:  batch.NotebookID,
		CreatedBy:   batch.CreatedBy,
		Status:      domain.ImportStatusPending,
		TotalItems:  batch.TotalItems,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	m.batches[batchID] = b

	createdJobs := make([]domain.ImportJob, 0, len(jobs))
	for i, jp := range jobs {
		createdJobs = append(createdJobs, domain.ImportJob{
			ID:            fmt.Sprintf("88888888-8888-4888-8888-%012d", m.seq*100+i+1),
			BatchID:       batchID,
			WorkspaceID:   jp.WorkspaceID,
			NotebookID:    jp.NotebookID,
			Filename:      jp.Filename,
			ContentType:   jp.ContentType,
			Extension:     jp.Extension,
			SizeBytes:     jp.SizeBytes,
			SHA256:        jp.SHA256,
			StorageKey:    jp.StorageKey,
			Status:        domain.ImportStatusPending,
			CorrelationID: jp.CorrelationID,
			CreatedAt:     now,
			UpdatedAt:     now,
		})
	}
	m.jobs[batchID] = createdJobs
	return &b, createdJobs, nil
}

func (m *memCaptureRepo) ListImportBatches(_ context.Context, workspaceID string, limit int) ([]domain.BatchImportResult, error) {
	var out []domain.BatchImportResult
	for _, b := range m.batches {
		if b.WorkspaceID == workspaceID {
			out = append(out, domain.BatchImportResult{Batch: b, Jobs: m.jobs[b.ID]})
		}
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out, nil
}

func (m *memCaptureRepo) GetImportBatch(_ context.Context, workspaceID, batchID string) (*domain.ImportBatch, []domain.ImportJob, error) {
	b, ok := m.batches[batchID]
	if !ok || b.WorkspaceID != workspaceID {
		return nil, nil, domain.ErrNotFound
	}
	return &b, m.jobs[batchID], nil
}

func (m *memCaptureRepo) RetryImportJob(_ context.Context, workspaceID, batchID, jobID string) (*domain.RetryJobResult, error) {
	b, ok := m.batches[batchID]
	if !ok || b.WorkspaceID != workspaceID {
		return nil, domain.ErrNotFound
	}
	jobs := m.jobs[batchID]
	for i := range jobs {
		if jobs[i].ID == jobID {
			if jobs[i].Status != domain.ImportStatusError {
				return &domain.RetryJobResult{Job: jobs[i], Requeued: false}, nil
			}
			jobs[i].Status = domain.ImportStatusPending
			jobs[i].ErrorMessage = ""
			b.Status = domain.ImportStatusPending
			m.batches[batchID] = b
			m.jobs[batchID] = jobs
			return &domain.RetryJobResult{Job: jobs[i], Requeued: true}, nil
		}
	}
	return nil, domain.ErrNotFound
}

type stubPublisher struct {
	published []domain.IngestionJobMessage
}

func (p *stubPublisher) PublishIngestionJob(_ context.Context, msg domain.IngestionJobMessage) error {
	p.published = append(p.published, msg)
	return nil
}

func TestCaptureService_ClipperCaptureAndRecapture(t *testing.T) {
	_, _, kSvc := setupKnowledgeTest()
	cRepo := newMemCaptureRepo()
	pub := &stubPublisher{}
	store, err := storage.NewFilesystemStorageAdapter(t.TempDir())
	if err != nil {
		t.Fatalf("erro ao criar storage: %v", err)
	}
	svc := NewCaptureService(kSvc, cRepo, store, pub, 1024*1024)

	ctx := context.Background()
	col, _ := kSvc.CreateCollection(ctx, testUserAdminID, testWorkspaceID, "Web", "")
	nb, _ := kSvc.CreateNotebook(ctx, testUserAdminID, testWorkspaceID, col.ID, "Artigos", "")

	// Leitor bloqueado -> 403
	_, err = svc.SubmitClipperCapture(ctx, ClipperCaptureInput{
		WorkspaceID: testWorkspaceID,
		NotebookID:  nb.ID,
		UserID:      testUserMemberID,
		Title:       "Artigo",
		Content:     "Conteúdo",
		SourceURL:   "https://example.com/post",
	})
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperava ErrForbidden para membro leitor, obtido %v", err)
	}

	// Primeira captura -> v1
	res1, err := svc.SubmitClipperCapture(ctx, ClipperCaptureInput{
		WorkspaceID: testWorkspaceID,
		NotebookID:  nb.ID,
		UserID:      testUserAdminID,
		Title:       "Artigo v1",
		Content:     "Conteúdo v1",
		SourceURL:   "https://example.com/post",
		Tags:        []string{"web"},
	})
	if err != nil || res1.IsRecapture || res1.Document.CurrentVersion != 1 {
		t.Fatalf("esperava captura v1, obtido res=%+v err=%v", res1, err)
	}

	// Recaptura da mesma URL no mesmo caderno -> v2
	res2, err := svc.SubmitClipperCapture(ctx, ClipperCaptureInput{
		WorkspaceID: testWorkspaceID,
		NotebookID:  nb.ID,
		UserID:      testUserAdminID,
		Title:       "Artigo v2",
		Content:     "Conteúdo v2",
		SourceURL:   "https://example.com/post",
		Tags:        []string{"web", "atualizado"},
	})
	if err != nil || !res2.IsRecapture || res2.Document.CurrentVersion != 2 {
		t.Fatalf("esperava recaptura v2, obtido res=%+v err=%v", res2, err)
	}
	if len(cRepo.versions[res1.Document.ID]) != 2 {
		t.Fatalf("esperava 2 versões preservadas, obtido %d", len(cRepo.versions[res1.Document.ID]))
	}
}

func TestCaptureService_BatchImportValidationAndPublish(t *testing.T) {
	_, _, kSvc := setupKnowledgeTest()
	cRepo := newMemCaptureRepo()
	pub := &stubPublisher{}
	store, err := storage.NewFilesystemStorageAdapter(t.TempDir())
	if err != nil {
		t.Fatalf("erro ao criar storage: %v", err)
	}
	svc := NewCaptureService(kSvc, cRepo, store, pub, 50) // limite de 50 bytes para teste

	ctx := context.Background()
	col, _ := kSvc.CreateCollection(ctx, testUserAdminID, testWorkspaceID, "Imports", "")
	nb, _ := kSvc.CreateNotebook(ctx, testUserAdminID, testWorkspaceID, col.ID, "Lotes", "")

	// Extensão não suportada (.exe) -> ErrValidation
	_, err = svc.CreateBatchImport(ctx, BatchImportInput{
		WorkspaceID: testWorkspaceID,
		NotebookID:  nb.ID,
		UserID:      testUserAdminID,
		Files:       []ImportFileInput{{Filename: "malware.exe", Content: strings.NewReader("abc")}},
	})
	if !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("esperava ErrValidation para .exe, obtido %v", err)
	}

	// Tamanho excedido -> ErrPayloadTooLarge
	_, err = svc.CreateBatchImport(ctx, BatchImportInput{
		WorkspaceID: testWorkspaceID,
		NotebookID:  nb.ID,
		UserID:      testUserAdminID,
		Files:       []ImportFileInput{{Filename: "grande.md", SizeBytes: 100, Content: strings.NewReader(strings.Repeat("a", 100))}},
	})
	if !errors.Is(err, domain.ErrPayloadTooLarge) {
		t.Fatalf("esperava ErrPayloadTooLarge, obtido %v", err)
	}

	// Lote válido (.enex + .md) -> grava no StorageAdapter e publica 2 jobs
	res, err := svc.CreateBatchImport(ctx, BatchImportInput{
		WorkspaceID:   testWorkspaceID,
		NotebookID:    nb.ID,
		UserID:        testUserAdminID,
		CorrelationID: "corr-123",
		Files: []ImportFileInput{
			{Filename: "notas.enex", ContentType: "application/xml", Content: strings.NewReader("<en-export></en-export>")},
			{Filename: "readme.md", ContentType: "text/markdown", Content: strings.NewReader("# Hello")},
		},
	})
	if err != nil {
		t.Fatalf("erro inesperado no lote válido: %v", err)
	}
	if res.Batch.TotalItems != 2 || len(res.Jobs) != 2 || len(pub.published) != 2 {
		t.Fatalf("esperava 2 jobs gravados e publicados, obtido jobs=%d pub=%d", len(res.Jobs), len(pub.published))
	}
	if pub.published[0].CorrelationID != "corr-123" {
		t.Errorf("correlation_id não propagado: %+v", pub.published[0])
	}
}

func TestCaptureService_ListAndIdempotentRetry(t *testing.T) {
	_, _, kSvc := setupKnowledgeTest()
	cRepo := newMemCaptureRepo()
	pub := &stubPublisher{}
	store, _ := storage.NewFilesystemStorageAdapter(t.TempDir())
	svc := NewCaptureService(kSvc, cRepo, store, pub, 1024)

	ctx := context.Background()
	col, _ := kSvc.CreateCollection(ctx, testUserAdminID, testWorkspaceID, "Imports", "")
	nb, _ := kSvc.CreateNotebook(ctx, testUserAdminID, testWorkspaceID, col.ID, "Lotes", "")

	res, err := svc.CreateBatchImport(ctx, BatchImportInput{
		WorkspaceID: testWorkspaceID,
		NotebookID:  nb.ID,
		UserID:      testUserAdminID,
		Files:       []ImportFileInput{{Filename: "a.md", Content: strings.NewReader("# A")}},
	})
	if err != nil {
		t.Fatalf("erro ao criar lote: %v", err)
	}

	// Listagem retorna 1 lote
	batches, err := svc.ListImportBatches(ctx, testUserAdminID, testWorkspaceID)
	if err != nil || len(batches) != 1 {
		t.Fatalf("esperava 1 lote na listagem, obtido len=%d err=%v", len(batches), err)
	}

	// Leitor bloqueado no retry -> 403
	if _, err := svc.RetryImportJob(ctx, testUserMemberID, testWorkspaceID, res.Batch.ID, res.Jobs[0].ID, ""); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperava ErrForbidden no retry por leitor, obtido %v", err)
	}

	// Marca job como erro e faz retry -> requeued: true
	cRepo.jobs[res.Batch.ID][0].Status = domain.ImportStatusError
	cRepo.jobs[res.Batch.ID][0].ErrorMessage = "falha simulada"
	pubCountBefore := len(pub.published)
	retryRes, err := svc.RetryImportJob(ctx, testUserAdminID, testWorkspaceID, res.Batch.ID, res.Jobs[0].ID, "corr-retry")
	if err != nil || !retryRes.Requeued || retryRes.Job.Status != domain.ImportStatusPending {
		t.Fatalf("esperava requeued=true e status pendente, obtido res=%+v err=%v", retryRes, err)
	}
	if len(pub.published) != pubCountBefore+1 {
		t.Fatalf("esperava nova publicação no RabbitMQ")
	}

	// Marca job como concluído e faz retry -> idempotente (requeued: false, sem republicar)
	cRepo.jobs[res.Batch.ID][0].Status = domain.ImportStatusCompleted
	pubCountBefore = len(pub.published)
	retryDone, err := svc.RetryImportJob(ctx, testUserAdminID, testWorkspaceID, res.Batch.ID, res.Jobs[0].ID, "")
	if err != nil || retryDone.Requeued || retryDone.Job.Status != domain.ImportStatusCompleted {
		t.Fatalf("esperava idempotência requeued=false para job concluído, obtido res=%+v err=%v", retryDone, err)
	}
	if len(pub.published) != pubCountBefore {
		t.Fatalf("não deveria republicar job já concluído")
	}
}
