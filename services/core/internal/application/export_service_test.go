package application_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/osknow/osknow/services/core/internal/application"
	"github.com/osknow/osknow/services/core/internal/domain"
	"github.com/osknow/osknow/services/core/internal/infrastructure"
	"github.com/osknow/osknow/services/shared/storage"
)

const (
	exportTestUserID = "11111111-1111-4111-8111-111111111111"
	exportTestWSID   = "22222222-2222-4222-8222-222222222222"
	exportTestColID  = "33333333-3333-4333-8333-333333333333"
	exportTestNB1ID  = "44444444-4444-4444-8444-444444444444"
	exportTestNB2ID  = "55555555-5555-4555-8555-555555555555"
	exportTestDoc1ID = "66666666-6666-4666-8666-666666666666"
	exportTestDoc2ID = "77777777-7777-4777-8777-777777777777"
	exportTestDoc3ID = "88888888-8888-4888-8888-888888888888"
	exportTestAtt1ID = "99999999-9999-4999-8999-999999999999"
)

type fakeExportWSRepo struct {
	domain.WorkspaceRepository
	ws *domain.Workspace
}

func (f *fakeExportWSRepo) GetWorkspaceForMember(_ context.Context, workspaceID, _ string) (*domain.Workspace, error) {
	if f.ws == nil || f.ws.ID != workspaceID {
		return nil, domain.ErrForbidden
	}
	return f.ws, nil
}

type fakeExportAccess struct {
	deniedNotebooks map[string]bool
}

func (f *fakeExportAccess) ResolveNotebookAccess(_ context.Context, _, _, notebookID string) (string, error) {
	if f.deniedNotebooks != nil && f.deniedNotebooks[notebookID] {
		return "", domain.ErrForbidden
	}
	return "Leitura e Edição", nil
}

type fakeExportKnowledgeRepo struct {
	domain.KnowledgeRepository
	collections []domain.Collection
	notebooks   []domain.Notebook
}

func (f *fakeExportKnowledgeRepo) ListCollections(_ context.Context, _ string) ([]domain.Collection, error) {
	return f.collections, nil
}

func (f *fakeExportKnowledgeRepo) ListNotebooks(_ context.Context, _, _ string) ([]domain.Notebook, error) {
	return f.notebooks, nil
}

type fakeExportDocRepo struct {
	domain.DocumentRepository
	docs map[string]domain.Document
}

func (f *fakeExportDocRepo) GetDocument(_ context.Context, workspaceID, documentID string) (*domain.Document, error) {
	d, ok := f.docs[documentID]
	if !ok || d.WorkspaceID != workspaceID {
		return nil, domain.ErrNotFound
	}
	cp := d
	return &cp, nil
}

func (f *fakeExportDocRepo) ListDocumentsByNotebook(_ context.Context, workspaceID, notebookID string) ([]domain.Document, error) {
	out := make([]domain.Document, 0)
	for _, d := range f.docs {
		if d.WorkspaceID == workspaceID && d.NotebookID == notebookID && d.DeletedAt == nil {
			out = append(out, d)
		}
	}
	return out, nil
}

type fakeExportAttRepo struct {
	domain.AttachmentRepository
	byDoc map[string][]domain.DocumentAttachment
}

func (f *fakeExportAttRepo) ListAttachments(_ context.Context, _, documentID string) ([]domain.DocumentAttachment, error) {
	return f.byDoc[documentID], nil
}

type fakeMemoryStorage struct {
	objects map[string][]byte
}

func (f *fakeMemoryStorage) PutImmutable(_ context.Context, _, _, _, _ string, _ io.Reader) (storage.StoredObject, error) {
	return storage.StoredObject{}, errors.New("not implemented")
}

func (f *fakeMemoryStorage) Get(_ context.Context, storageKey string) (io.ReadCloser, storage.StoredObjectMeta, error) {
	data, ok := f.objects[storageKey]
	if !ok {
		return nil, storage.StoredObjectMeta{}, storage.ErrObjectNotFound
	}
	return io.NopCloser(bytes.NewReader(data)), storage.StoredObjectMeta{}, nil
}

func (f *fakeMemoryStorage) Exists(_ context.Context, storageKey string) (bool, error) {
	_, ok := f.objects[storageKey]
	return ok, nil
}

func newTestExportFixture() (*application.ExportService, []byte) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	deleted := now.Add(-time.Hour)
	pngBytes := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D}

	wsRepo := &fakeExportWSRepo{
		ws: &domain.Workspace{ID: exportTestWSID, Name: "Engenharia Platform", Status: "active"},
	}
	kRepo := &fakeExportKnowledgeRepo{
		collections: []domain.Collection{
			{ID: exportTestColID, WorkspaceID: exportTestWSID, Name: "Engenharia"},
		},
		notebooks: []domain.Notebook{
			{ID: exportTestNB1ID, WorkspaceID: exportTestWSID, CollectionID: exportTestColID, Name: "Runbooks"},
			{ID: exportTestNB2ID, WorkspaceID: exportTestWSID, CollectionID: exportTestColID, Name: "Arquitetura"},
		},
	}
	docRepo := &fakeExportDocRepo{
		docs: map[string]domain.Document{
			exportTestDoc1ID: {
				ID:             exportTestDoc1ID,
				WorkspaceID:    exportTestWSID,
				NotebookID:     exportTestNB1ID,
				Title:          "Deploy: Prod/Cluster",
				Tags:           []string{"ops", "prod"},
				CurrentVersion: 2,
				Content:        "# Procedimento\n\n![Diagrama](/api/v1/workspaces/" + exportTestWSID + "/documents/" + exportTestDoc1ID + "/attachments/" + exportTestAtt1ID + ")\n\n| Etapa | Responsável |\n| --- | --- |\n| Build | CI |\n\n```bash\nmake deploy\n```",
				UpdatedAt:      now,
			},
			exportTestDoc2ID: {
				ID:             exportTestDoc2ID,
				WorkspaceID:    exportTestWSID,
				NotebookID:     exportTestNB2ID,
				Title:          "ADR: Mensageria",
				Tags:           []string{"adr"},
				CurrentVersion: 1,
				Content:        "## Decisão\n\n- [x] RabbitMQ\n- [ ] Kafka",
				UpdatedAt:      now,
			},
			exportTestDoc3ID: {
				ID:             exportTestDoc3ID,
				WorkspaceID:    exportTestWSID,
				NotebookID:     exportTestNB1ID,
				Title:          "Nota na Lixeira",
				CurrentVersion: 1,
				Content:        "Não deve ser exportada",
				UpdatedAt:      now,
				DeletedAt:      &deleted,
			},
		},
	}
	attRepo := &fakeExportAttRepo{
		byDoc: map[string][]domain.DocumentAttachment{
			exportTestDoc1ID: {
				{
					ID:          exportTestAtt1ID,
					WorkspaceID: exportTestWSID,
					DocumentID:  exportTestDoc1ID,
					Filename:    "diagrama.png",
					ContentType: "image/png",
					StorageKey:  "k/diagrama.png",
				},
			},
		},
	}
	store := &fakeMemoryStorage{
		objects: map[string][]byte{
			"k/diagrama.png": pngBytes,
		},
	}

	svc := application.NewExportService(wsRepo, &fakeExportAccess{}, kRepo, docRepo, attRepo, store, infrastructure.NewExportRenderer())
	return svc, pngBytes
}

func TestExportMarkdownSingleWithoutAttachments(t *testing.T) {
	svc, _ := newTestExportFixture()
	// Doc2 não tem anexos
	res, err := svc.Export(context.Background(), exportTestUserID, exportTestWSID, domain.ExportRequest{
		Scope:      domain.ExportScopeDocument,
		Format:     domain.ExportFormatMarkdown,
		DocumentID: exportTestDoc2ID,
	})
	if err != nil {
		t.Fatalf("Export falhou: %v", err)
	}
	if res.ContentType != "text/markdown; charset=utf-8" {
		t.Fatalf("ContentType inesperado: %s", res.ContentType)
	}
	if strings.ContainsAny(res.Filename, `/\:`) {
		t.Fatalf("Filename não sanitizado: %s", res.Filename)
	}
	body := string(res.Data)
	if !strings.Contains(body, `title: "ADR: Mensageria"`) {
		t.Fatalf("Frontmatter YAML não preservou o título original: %s", body)
	}
	if !strings.Contains(body, `  - "adr"`) {
		t.Fatalf("Frontmatter YAML não preservou as tags: %s", body)
	}
}

func TestExportZipSlipSanitization(t *testing.T) {
	now := time.Now().UTC()
	wsRepo := &fakeExportWSRepo{
		ws: &domain.Workspace{ID: exportTestWSID, Name: "../../etc", Status: "active"},
	}
	kRepo := &fakeExportKnowledgeRepo{
		collections: []domain.Collection{
			{ID: exportTestColID, WorkspaceID: exportTestWSID, Name: "../../evil-col"},
		},
		notebooks: []domain.Notebook{
			{ID: exportTestNB1ID, WorkspaceID: exportTestWSID, CollectionID: exportTestColID, Name: `..\evil-nb:prod`},
		},
	}
	docRepo := &fakeExportDocRepo{
		docs: map[string]domain.Document{
			exportTestDoc1ID: {
				ID:             exportTestDoc1ID,
				WorkspaceID:    exportTestWSID,
				NotebookID:     exportTestNB1ID,
				Title:          "../../../passwd:nota/secreta",
				CurrentVersion: 1,
				Content:        "conteúdo seguro",
				UpdatedAt:      now,
			},
		},
	}

	svc := application.NewExportService(wsRepo, &fakeExportAccess{}, kRepo, docRepo, nil, nil, infrastructure.NewExportRenderer())
	res, err := svc.Export(context.Background(), exportTestUserID, exportTestWSID, domain.ExportRequest{
		Scope:  domain.ExportScopeWorkspace,
		Format: domain.ExportFormatZip,
	})
	if err != nil {
		t.Fatalf("Export ZIP falhou: %v", err)
	}

	zr, err := zip.NewReader(bytes.NewReader(res.Data), int64(len(res.Data)))
	if err != nil {
		t.Fatalf("ZIP inválido: %v", err)
	}
	if len(zr.File) == 0 {
		t.Fatal("ZIP vazio")
	}
	for _, f := range zr.File {
		if strings.HasPrefix(f.Name, "/") || strings.Contains(f.Name, "..") || strings.Contains(f.Name, `\`) {
			t.Fatalf("Zip Slip detectado na entrada: %q", f.Name)
		}
	}
}

func TestExportOneNoteWorkspaceExcludesTrashAndEmbedsBase64(t *testing.T) {
	svc, pngBytes := newTestExportFixture()
	res, err := svc.Export(context.Background(), exportTestUserID, exportTestWSID, domain.ExportRequest{
		Scope:  domain.ExportScopeWorkspace,
		Format: domain.ExportFormatOneNote,
	})
	if err != nil {
		t.Fatalf("Export OneNote falhou: %v", err)
	}
	if res.ContentType != "application/zip" {
		t.Fatalf("ContentType inesperado: %s", res.ContentType)
	}

	zr, err := zip.NewReader(bytes.NewReader(res.Data), int64(len(res.Data)))
	if err != nil {
		t.Fatalf("ZIP OneNote inválido: %v", err)
	}

	files := make(map[string]string, len(zr.File))
	for _, f := range zr.File {
		if strings.Contains(f.Name, "..") || strings.HasPrefix(f.Name, "/") {
			t.Fatalf("Entrada insegura no ZIP OneNote: %s", f.Name)
		}
		rc, openErr := f.Open()
		if openErr != nil {
			t.Fatalf("Erro ao abrir entrada %s: %v", f.Name, openErr)
		}
		raw, _ := io.ReadAll(rc)
		_ = rc.Close()
		files[f.Name] = string(raw)
	}

	if _, hasIndex := files["index.html"]; !hasIndex {
		t.Fatal("index.html ausente na raiz do pacote OneNote")
	}

	foundMHT := false
	foundHTML := false
	foundAsset := false
	encodedPNG := base64.StdEncoding.EncodeToString(pngBytes)

	for name, content := range files {
		if strings.Contains(name, "Lixeira") {
			t.Fatalf("Nota da Lixeira vazou na exportação OneNote: %s", name)
		}
		if strings.HasSuffix(name, ".mht") && strings.Contains(name, "Engenharia/Runbooks/") {
			foundMHT = true
			if !strings.Contains(content, `name="ProgId" content="OneNote.File"`) {
				t.Fatalf("MHT sem meta ProgId=OneNote.File: %s", name)
			}
			if !strings.Contains(content, encodedPNG) {
				t.Fatalf("MHT não embutiu imagem PNG em base64: %s", name)
			}
		}
		if strings.HasSuffix(name, ".html") && strings.Contains(name, "Engenharia/Runbooks/") {
			foundHTML = true
		}
		if strings.Contains(name, "/assets/") && strings.HasSuffix(name, ".png") {
			foundAsset = true
		}
	}

	if !foundMHT || !foundHTML || !foundAsset {
		t.Fatalf("Pacote OneNote incompleto: mht=%v html=%v asset=%v", foundMHT, foundHTML, foundAsset)
	}
}

func TestExportPDFValidHeaderAndMultiNoteSummary(t *testing.T) {
	svc, _ := newTestExportFixture()
	res, err := svc.Export(context.Background(), exportTestUserID, exportTestWSID, domain.ExportRequest{
		Scope:       domain.ExportScopeSelection,
		Format:      domain.ExportFormatPDF,
		DocumentIDs: []string{exportTestDoc1ID, exportTestDoc2ID},
	})
	if err != nil {
		t.Fatalf("Export PDF falhou: %v", err)
	}
	if res.ContentType != "application/pdf" {
		t.Fatalf("ContentType inesperado: %s", res.ContentType)
	}
	if !bytes.HasPrefix(res.Data, []byte("%PDF-1.4\n")) {
		t.Fatalf("PDF não inicia com %%PDF-1.4")
	}
	if !bytes.Contains(res.Data, []byte("%%EOF")) {
		t.Fatalf("PDF não contém marcador %%EOF")
	}
	if !bytes.Contains(res.Data, []byte("Sum")) {
		t.Fatalf("PDF multi-notas não contém sumário")
	}
}

func TestExportValidationAndMultiTenantIsolation(t *testing.T) {
	svc, _ := newTestExportFixture()

	// Seleção vazia -> ErrValidation
	_, err := svc.Export(context.Background(), exportTestUserID, exportTestWSID, domain.ExportRequest{
		Scope:       domain.ExportScopeSelection,
		Format:      domain.ExportFormatMarkdown,
		DocumentIDs: []string{},
	})
	if !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("Esperado ErrValidation para seleção vazia, obteve: %v", err)
	}

	// Documento de outro workspace -> ErrForbidden
	otherDocID := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	_, err = svc.Export(context.Background(), exportTestUserID, exportTestWSID, domain.ExportRequest{
		Scope:       domain.ExportScopeDocuments,
		Format:      domain.ExportFormatMarkdown,
		DocumentIDs: []string{otherDocID},
	})
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("Esperado ErrForbidden para documento fora do workspace, obteve: %v", err)
	}
}
