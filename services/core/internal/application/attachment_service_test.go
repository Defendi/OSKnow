package application

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/osknow/osknow/services/core/internal/domain"
	"github.com/osknow/osknow/services/shared/storage"
)

type memAttachmentRepo struct {
	items map[string]domain.DocumentAttachment
}

func newMemAttachmentRepo() *memAttachmentRepo {
	return &memAttachmentRepo{
		items: make(map[string]domain.DocumentAttachment),
	}
}

func (m *memAttachmentRepo) ListAttachments(_ context.Context, workspaceID, documentID string) ([]domain.DocumentAttachment, error) {
	out := make([]domain.DocumentAttachment, 0)
	for _, it := range m.items {
		if it.WorkspaceID == workspaceID && it.DocumentID == documentID {
			out = append(out, it)
		}
	}
	return out, nil
}

func (m *memAttachmentRepo) CreateAttachment(_ context.Context, params domain.CreateAttachmentParams) (*domain.DocumentAttachment, error) {
	att := domain.DocumentAttachment{
		ID:          params.ID,
		WorkspaceID: params.WorkspaceID,
		DocumentID:  params.DocumentID,
		Filename:    params.Filename,
		ContentType: params.ContentType,
		SizeBytes:   params.SizeBytes,
		SHA256:      params.SHA256,
		StorageKey:  params.StorageKey,
		CreatedBy:   params.CreatedBy,
		CreatedAt:   time.Now().UTC(),
	}
	m.items[att.ID] = att
	return &att, nil
}

func (m *memAttachmentRepo) GetAttachment(_ context.Context, workspaceID, documentID, attachmentID string) (*domain.DocumentAttachment, error) {
	att, ok := m.items[attachmentID]
	if !ok || att.WorkspaceID != workspaceID || att.DocumentID != documentID {
		return nil, domain.ErrNotFound
	}
	return &att, nil
}

func (m *memAttachmentRepo) DeleteAttachment(_ context.Context, workspaceID, documentID, attachmentID string) error {
	att, ok := m.items[attachmentID]
	if !ok || att.WorkspaceID != workspaceID || att.DocumentID != documentID {
		return domain.ErrNotFound
	}
	delete(m.items, attachmentID)
	return nil
}

type fakeAttachmentStorage struct {
	objects map[string][]byte
}

func newFakeAttachmentStorage() *fakeAttachmentStorage {
	return &fakeAttachmentStorage{objects: make(map[string][]byte)}
}

func (s *fakeAttachmentStorage) PutImmutable(_ context.Context, workspaceID, objectID, sha256Hex, contentType string, data io.Reader) (storage.StoredObject, error) {
	raw, err := io.ReadAll(data)
	if err != nil {
		return storage.StoredObject{}, err
	}
	key := workspaceID + "/" + objectID
	s.objects[key] = raw
	return storage.StoredObject{
		StorageKey:  key,
		SHA256:      sha256Hex,
		SizeBytes:   int64(len(raw)),
		ContentType: contentType,
	}, nil
}

func (s *fakeAttachmentStorage) Get(_ context.Context, storageKey string) (io.ReadCloser, storage.StoredObjectMeta, error) {
	raw, ok := s.objects[storageKey]
	if !ok {
		return nil, storage.StoredObjectMeta{}, storage.ErrObjectNotFound
	}
	return io.NopCloser(bytes.NewReader(raw)), storage.StoredObjectMeta{
		StorageKey: storageKey,
		SizeBytes:  int64(len(raw)),
	}, nil
}

func (s *fakeAttachmentStorage) Exists(_ context.Context, storageKey string) (bool, error) {
	_, ok := s.objects[storageKey]
	return ok, nil
}

func TestAttachmentService_MagicBytesSizeAndSecurity(t *testing.T) {
	ctx := context.Background()
	wsRepo := newMemRepo()
	kRepo := newMemKnowledgeRepo()
	docRepo := newMemDocRepo()
	attRepo := newMemAttachmentRepo()
	st := newFakeAttachmentStorage()

	wsRepo.workspaces[testWorkspaceID] = domain.Workspace{ID: testWorkspaceID, Name: "WS", Status: "active"}
	wsRepo.members[testWorkspaceID] = map[string]domain.WorkspaceMember{
		testUserAdminID:  {WorkspaceID: testWorkspaceID, UserID: testUserAdminID, Role: domain.RoleAdministrator},
		testUserMemberID: {WorkspaceID: testWorkspaceID, UserID: testUserMemberID, Role: domain.RoleMember},
	}

	kSvc := NewKnowledgeService(wsRepo, kRepo)
	col, err := kSvc.CreateCollection(ctx, testUserAdminID, testWorkspaceID, "Docs", "")
	if err != nil {
		t.Fatalf("erro ao criar coleção: %v", err)
	}
	nb, err := kSvc.CreateNotebook(ctx, testUserAdminID, testWorkspaceID, col.ID, "Geral", "")
	if err != nil {
		t.Fatalf("erro ao criar caderno: %v", err)
	}

	docSvc := NewDocumentService(kSvc, docRepo)
	doc, err := docSvc.CreateDocument(ctx, CreateDocumentInput{
		WorkspaceID: testWorkspaceID,
		NotebookID:  nb.ID,
		UserID:      testUserAdminID,
		Title:       "Nota com anexos",
		Content:     "Conteúdo inicial",
	})
	if err != nil {
		t.Fatalf("erro ao criar documento: %v", err)
	}

	qRepo := &memQuotaRepo{usedBytes: 0, limitBytes: 10 << 20, docsCount: 1, docsLimit: 100, status: "active"}
	qSvc := NewQuotaService(wsRepo, qRepo, 10<<20, 100)
	attSvc := NewAttachmentService(kSvc, wsRepo, docRepo, attRepo, st, 2048).WithQuotaChecker(qSvc)

	// 1. PNG válido -> 201 + gravado no storage
	validPNG := append([]byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}, []byte("png-payload")...)
	attPNG, err := attSvc.UploadAttachment(ctx, domain.AttachmentUploadInput{
		UserID:      testUserAdminID,
		WorkspaceID: testWorkspaceID,
		DocumentID:  doc.ID,
		Filename:    "diagrama.png",
		SizeBytes:   int64(len(validPNG)),
		Content:     bytes.NewReader(validPNG),
	})
	if err != nil {
		t.Fatalf("upload PNG válido falhou: %v", err)
	}
	if attPNG.ContentType != "image/png" || !attPNG.IsImage {
		t.Fatalf("esperava image/png com IsImage=true, obteve %+v", attPNG)
	}
	if !strings.Contains(attPNG.URL, "/attachments/"+attPNG.ID) {
		t.Fatalf("URL do anexo inesperada: %s", attPNG.URL)
	}

	// 2. PDF válido -> 201 com IsImage=false
	validPDF := []byte("%PDF-1.4\n1 0 obj\n<<>>\nendobj\n")
	attPDF, err := attSvc.UploadAttachment(ctx, domain.AttachmentUploadInput{
		UserID:      testUserAdminID,
		WorkspaceID: testWorkspaceID,
		DocumentID:  doc.ID,
		Filename:    "manual.pdf",
		SizeBytes:   int64(len(validPDF)),
		Content:     bytes.NewReader(validPDF),
	})
	if err != nil {
		t.Fatalf("upload PDF válido falhou: %v", err)
	}
	if attPDF.ContentType != "application/pdf" || attPDF.IsImage {
		t.Fatalf("esperava application/pdf com IsImage=false, obteve %+v", attPDF)
	}

	// 3. JPEG e WebP válidos
	validJPEG := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10}
	if _, err := attSvc.UploadAttachment(ctx, domain.AttachmentUploadInput{
		UserID:      testUserAdminID,
		WorkspaceID: testWorkspaceID,
		DocumentID:  doc.ID,
		Filename:    "foto.jpg",
		SizeBytes:   int64(len(validJPEG)),
		Content:     bytes.NewReader(validJPEG),
	}); err != nil {
		t.Fatalf("upload JPEG válido falhou: %v", err)
	}

	validWebP := []byte("RIFF\x24\x00\x00\x00WEBPVP8 ")
	if _, err := attSvc.UploadAttachment(ctx, domain.AttachmentUploadInput{
		UserID:      testUserAdminID,
		WorkspaceID: testWorkspaceID,
		DocumentID:  doc.ID,
		Filename:    "banner.webp",
		SizeBytes:   int64(len(validWebP)),
		Content:     bytes.NewReader(validWebP),
	}); err != nil {
		t.Fatalf("upload WebP válido falhou: %v", err)
	}

	// 4. Executável MZ ou SVG disfarçado de .png -> ErrUnsupportedMediaType e NÃO grava no storage
	storedBefore := len(st.objects)
	for _, fake := range [][]byte{
		[]byte("MZ\x90\x00\x03\x00\x00\x00"),
		[]byte(`<svg onload="alert(1)"></svg>`),
	} {
		_, err := attSvc.UploadAttachment(ctx, domain.AttachmentUploadInput{
			UserID:      testUserAdminID,
			WorkspaceID: testWorkspaceID,
			DocumentID:  doc.ID,
			Filename:    "malicioso.png",
			SizeBytes:   int64(len(fake)),
			Content:     bytes.NewReader(fake),
		})
		if !errors.Is(err, domain.ErrUnsupportedMediaType) {
			t.Fatalf("esperava ErrUnsupportedMediaType para conteúdo falsificado, obteve %v", err)
		}
	}
	if len(st.objects) != storedBefore {
		t.Fatalf("nenhum objeto deveria ter sido gravado no storage em upload rejeitado")
	}

	// 5. Exceder limite de tamanho -> ErrPayloadTooLarge
	tooBig := append([]byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}, bytes.Repeat([]byte("A"), 2050)...)
	_, err = attSvc.UploadAttachment(ctx, domain.AttachmentUploadInput{
		UserID:      testUserAdminID,
		WorkspaceID: testWorkspaceID,
		DocumentID:  doc.ID,
		Filename:    "grande.png",
		SizeBytes:   int64(len(tooBig)),
		Content:     bytes.NewReader(tooBig),
	})
	if !errors.Is(err, domain.ErrPayloadTooLarge) {
		t.Fatalf("esperava ErrPayloadTooLarge, obteve %v", err)
	}

	// 6. Download e listagem
	list, err := attSvc.ListAttachments(ctx, testUserAdminID, testWorkspaceID, doc.ID)
	if err != nil || len(list) != 4 {
		t.Fatalf("esperava 4 anexos listados, obteve len=%d err=%v", len(list), err)
	}

	rc, meta, err := attSvc.DownloadAttachment(ctx, testUserAdminID, testWorkspaceID, doc.ID, attPNG.ID)
	if err != nil {
		t.Fatalf("erro no download do anexo: %v", err)
	}
	defer func() { _ = rc.Close() }()
	body, _ := io.ReadAll(rc)
	if !bytes.Equal(body, validPNG) || meta.ContentType != "image/png" {
		t.Fatalf("conteúdo ou MIME divergente no download")
	}

	// 7. Workspace suspenso bloqueia upload e delete
	ws := wsRepo.workspaces[testWorkspaceID]
	ws.Status = "suspended"
	wsRepo.workspaces[testWorkspaceID] = ws

	_, err = attSvc.UploadAttachment(ctx, domain.AttachmentUploadInput{
		UserID:      testUserAdminID,
		WorkspaceID: testWorkspaceID,
		DocumentID:  doc.ID,
		Filename:    "bloqueado.png",
		SizeBytes:   int64(len(validPNG)),
		Content:     bytes.NewReader(validPNG),
	})
	if !errors.Is(err, domain.ErrWorkspaceSuspended) {
		t.Fatalf("esperava ErrWorkspaceSuspended no upload em workspace suspenso, obteve %v", err)
	}

	err = attSvc.DeleteAttachment(ctx, testUserAdminID, testWorkspaceID, doc.ID, attPNG.ID)
	if !errors.Is(err, domain.ErrWorkspaceSuspended) {
		t.Fatalf("esperava ErrWorkspaceSuspended na exclusão em workspace suspenso, obteve %v", err)
	}
}

func TestComputeLineDiff_LargeDocumentComplexityGuard(t *testing.T) {
	// Cria dois textos grandes (> 1500 linhas distintas no miolo) para acionar a guarda de complexidade (1500*1500 > 2_000_000).
	var fromBuilder, toBuilder strings.Builder
	fromBuilder.WriteString("cabecalho\n")
	toBuilder.WriteString("cabecalho\n")
	for i := 0; i < 1500; i++ {
		fromBuilder.WriteString("linha-antiga-" + string(rune('a'+(i%26))) + "\n")
		toBuilder.WriteString("linha-nova-" + string(rune('a'+(i%26))) + "\n")
	}
	fromBuilder.WriteString("rodape")
	toBuilder.WriteString("rodape")

	lines, summary := computeLineDiff(fromBuilder.String(), toBuilder.String())
	if summary.Unchanged != 2 {
		t.Fatalf("esperava 2 linhas inalteradas (prefixo + sufixo), obteve %d", summary.Unchanged)
	}
	if summary.Removed != 1500 || summary.Added != 1500 {
		t.Fatalf("esperava 1500 removidas e 1500 adicionadas, obteve %+v", summary)
	}
	if len(lines) != 3002 {
		t.Fatalf("esperava 3002 linhas no diff, obteve %d", len(lines))
	}
}
