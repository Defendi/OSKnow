package application

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/osknow/osknow/services/core/internal/domain"
)

const testDoc1ID = "99999999-9999-4999-8999-999999999999"

type memDocRepo struct {
	docs     map[string]domain.Document
	versions map[string][]domain.DocumentVersion
}

func newMemDocRepo() *memDocRepo {
	return &memDocRepo{
		docs:     make(map[string]domain.Document),
		versions: make(map[string][]domain.DocumentVersion),
	}
}

func (m *memDocRepo) ListDocumentsByNotebook(_ context.Context, workspaceID, notebookID string) ([]domain.Document, error) {
	var out []domain.Document
	for _, d := range m.docs {
		if d.WorkspaceID == workspaceID && d.NotebookID == notebookID && d.DeletedAt == nil {
			out = append(out, d)
		}
	}
	return out, nil
}

func (m *memDocRepo) GetDocument(_ context.Context, workspaceID, documentID string) (*domain.Document, error) {
	d, ok := m.docs[documentID]
	if !ok || d.WorkspaceID != workspaceID || d.DeletedAt != nil {
		return nil, domain.ErrNotFound
	}
	return &d, nil
}

func (m *memDocRepo) CreateDocument(_ context.Context, params domain.CreateDocumentParams) (*domain.Document, error) {
	now := time.Now().UTC()
	d := domain.Document{
		ID:             testDoc1ID,
		WorkspaceID:    params.WorkspaceID,
		NotebookID:     params.NotebookID,
		Title:          params.Title,
		Origin:         params.Origin,
		Categories:     params.Categories,
		Tags:           params.Tags,
		CurrentVersion: 1,
		Content:        params.Content,
		ContentFormat:  params.ContentFormat,
		AuthorUserID:   params.AuthorUserID,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	m.docs[d.ID] = d
	m.versions[d.ID] = []domain.DocumentVersion{
		{
			ID:            "ver-1",
			WorkspaceID:   params.WorkspaceID,
			DocumentID:    d.ID,
			VersionNumber: 1,
			Title:         params.Title,
			Content:       params.Content,
			ContentFormat: params.ContentFormat,
			Origin:        params.Origin,
			AuthorUserID:  params.AuthorUserID,
			CreatedAt:     now,
		},
	}
	return &d, nil
}

func (m *memDocRepo) UpdateDocumentVersion(_ context.Context, params domain.UpdateDocumentParams) (*domain.Document, error) {
	d, ok := m.docs[params.DocumentID]
	if !ok || d.WorkspaceID != params.WorkspaceID || d.DeletedAt != nil {
		return nil, domain.ErrNotFound
	}
	if params.BaseVersion != d.CurrentVersion {
		return nil, fmt.Errorf("%w: base_version %d difere da versão atual %d", domain.ErrConflict, params.BaseVersion, d.CurrentVersion)
	}
	nextVer := d.CurrentVersion + 1
	now := time.Now().UTC()
	d.CurrentVersion = nextVer
	d.Title = params.Title
	d.Content = params.Content
	d.ContentFormat = params.ContentFormat
	d.Origin = params.Origin
	d.Categories = params.Categories
	if params.Tags != nil {
		d.Tags = *params.Tags
	}
	d.UpdatedAt = now
	m.docs[d.ID] = d
	m.versions[d.ID] = append(m.versions[d.ID], domain.DocumentVersion{
		ID:            fmt.Sprintf("ver-%d", nextVer),
		WorkspaceID:   params.WorkspaceID,
		DocumentID:    d.ID,
		VersionNumber: nextVer,
		Title:         params.Title,
		Content:       params.Content,
		ContentFormat: params.ContentFormat,
		Origin:        params.Origin,
		AuthorUserID:  params.AuthorUserID,
		CreatedAt:     now,
	})
	return &d, nil
}

func (m *memDocRepo) SoftDeleteDocument(_ context.Context, workspaceID, documentID string) error {
	d, ok := m.docs[documentID]
	if !ok || d.WorkspaceID != workspaceID || d.DeletedAt != nil {
		return domain.ErrNotFound
	}
	now := time.Now().UTC()
	d.DeletedAt = &now
	m.docs[d.ID] = d
	return nil
}

func (m *memDocRepo) ListDocumentVersions(_ context.Context, workspaceID, documentID string) ([]domain.DocumentVersion, error) {
	if _, err := m.GetDocument(context.Background(), workspaceID, documentID); err != nil {
		return nil, err
	}
	return m.versions[documentID], nil
}

func (m *memDocRepo) GetDocumentVersion(_ context.Context, workspaceID, documentID string, versionNumber int) (*domain.DocumentVersion, error) {
	if _, err := m.GetDocument(context.Background(), workspaceID, documentID); err != nil {
		return nil, err
	}
	for _, v := range m.versions[documentID] {
		if v.VersionNumber == versionNumber {
			return &v, nil
		}
	}
	return nil, domain.ErrNotFound
}

func TestDocumentService_VersioningConcurrencyAndPermissions(t *testing.T) {
	_, _, kSvc := setupKnowledgeTest()
	docRepo := newMemDocRepo()
	docSvc := NewDocumentService(kSvc, docRepo)
	ctx := context.Background()

	col, _ := kSvc.CreateCollection(ctx, testUserAdminID, testWorkspaceID, "Docs", "")
	nb, _ := kSvc.CreateNotebook(ctx, testUserAdminID, testWorkspaceID, col.ID, "Guias", "")

	// Membro com apenas Leitura não pode criar documento
	_, err := docSvc.CreateDocument(ctx, CreateDocumentInput{
		WorkspaceID: testWorkspaceID,
		NotebookID:  nb.ID,
		UserID:      testUserMemberID,
		Title:       "Sem Permissão",
		Content:     "...",
	})
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperava ErrForbidden para leitor criando documento, obtido %v", err)
	}

	// Admin cria documento em v1
	doc, err := docSvc.CreateDocument(ctx, CreateDocumentInput{
		WorkspaceID: testWorkspaceID,
		NotebookID:  nb.ID,
		UserID:      testUserAdminID,
		Title:       "Guia v1",
		Content:     "Conteúdo inicial",
		Tags:        []string{"go", "core"},
	})
	if err != nil || doc.CurrentVersion != 1 {
		t.Fatalf("falha ao criar documento v1: doc=%+v err=%v", doc, err)
	}

	// Membro com Leitura consegue ler o documento e suas versões
	readDoc, err := docSvc.GetDocument(ctx, testUserMemberID, testWorkspaceID, doc.ID)
	if err != nil || readDoc.Title != "Guia v1" {
		t.Fatalf("esperava leitura permitida para membro, obtido doc=%+v err=%v", readDoc, err)
	}

	// Admin atualiza com base_version = 1 -> v2
	docV2, err := docSvc.UpdateDocument(ctx, UpdateDocumentInput{
		WorkspaceID: testWorkspaceID,
		DocumentID:  doc.ID,
		UserID:      testUserAdminID,
		BaseVersion: 1,
		Title:       "Guia v2",
		Content:     "Conteúdo atualizado",
	})
	if err != nil || docV2.CurrentVersion != 2 {
		t.Fatalf("esperava v2 após atualização, obtido doc=%+v err=%v", docV2, err)
	}

	// Atualização concorrente com base_version = 1 deve falhar com 409 Conflict
	_, err = docSvc.UpdateDocument(ctx, UpdateDocumentInput{
		WorkspaceID: testWorkspaceID,
		DocumentID:  doc.ID,
		UserID:      testUserAdminID,
		BaseVersion: 1,
		Title:       "Conflito",
		Content:     "Sobrescrita",
	})
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("esperava ErrConflict com base_version desatualizada, obtido %v", err)
	}

	// v1 e v2 devem estar intactas e legíveis
	v1, err := docSvc.GetDocumentVersion(ctx, testUserMemberID, testWorkspaceID, doc.ID, 1)
	if err != nil || v1.Content != "Conteúdo inicial" {
		t.Fatalf("v1 deveria estar intacta, obtido v1=%+v err=%v", v1, err)
	}
	v2, err := docSvc.GetDocumentVersion(ctx, testUserMemberID, testWorkspaceID, doc.ID, 2)
	if err != nil || v2.Content != "Conteúdo atualizado" {
		t.Fatalf("v2 deveria estar intacta, obtido v2=%+v err=%v", v2, err)
	}
}
