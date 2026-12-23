package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/osknow/osknow/services/core/internal/domain"
)

type memLibRepo struct {
	docRepo   *memDocRepo
	relations map[string]domain.DocumentRelation
	seq       int
}

func newMemLibRepo(docRepo *memDocRepo) *memLibRepo {
	return &memLibRepo{
		docRepo:   docRepo,
		relations: make(map[string]domain.DocumentRelation),
	}
}

func (m *memLibRepo) MoveDocuments(_ context.Context, workspaceID string, documentIDs []string, targetNotebookID string) ([]domain.Document, error) {
	var moved []domain.Document
	for _, id := range documentIDs {
		d, ok := m.docRepo.docs[id]
		if !ok || d.WorkspaceID != workspaceID || d.DeletedAt != nil {
			return nil, domain.ErrNotFound
		}
		d.NotebookID = targetNotebookID
		d.UpdatedAt = time.Now().UTC()
		m.docRepo.docs[id] = d
		moved = append(moved, d)
	}
	return moved, nil
}

func (m *memLibRepo) RestoreDocumentVersion(_ context.Context, workspaceID, documentID string, targetVersion int, authorUserID string) (*domain.Document, error) {
	d, ok := m.docRepo.docs[documentID]
	if !ok || d.WorkspaceID != workspaceID || d.DeletedAt != nil {
		return nil, domain.ErrNotFound
	}
	var target *domain.DocumentVersion
	for i := range m.docRepo.versions[documentID] {
		if m.docRepo.versions[documentID][i].VersionNumber == targetVersion {
			target = &m.docRepo.versions[documentID][i]
			break
		}
	}
	if target == nil {
		return nil, domain.ErrNotFound
	}

	nextVer := d.CurrentVersion + 1
	now := time.Now().UTC()
	d.CurrentVersion = nextVer
	d.Title = target.Title
	d.Content = target.Content
	d.ContentFormat = target.ContentFormat
	d.UpdatedAt = now
	m.docRepo.docs[documentID] = d
	m.docRepo.versions[documentID] = append(m.docRepo.versions[documentID], domain.DocumentVersion{
		WorkspaceID:   workspaceID,
		DocumentID:    documentID,
		VersionNumber: nextVer,
		Title:         target.Title,
		Content:       target.Content,
		ContentFormat: target.ContentFormat,
		Origin:        "restore",
		AuthorUserID:  authorUserID,
		CreatedAt:     now,
	})
	return &d, nil
}

func (m *memLibRepo) CreateRelation(_ context.Context, params domain.CreateRelationParams) (*domain.DocumentRelation, error) {
	m.seq++
	id := "rel-1"
	targetDoc := m.docRepo.docs[params.TargetDocumentID]
	rel := domain.DocumentRelation{
		ID:                id,
		WorkspaceID:       params.WorkspaceID,
		SourceDocumentID:  params.SourceDocumentID,
		TargetDocumentID:  params.TargetDocumentID,
		RelationType:      params.RelationType,
		RelatedDocumentID: targetDoc.ID,
		RelatedTitle:      targetDoc.Title,
		RelatedNotebookID: targetDoc.NotebookID,
		CreatedByUserID:   params.CreatedByUserID,
		CreatedAt:         time.Now().UTC(),
	}
	m.relations[id] = rel
	return &rel, nil
}

func (m *memLibRepo) ListRelations(_ context.Context, workspaceID, documentID string) ([]domain.DocumentRelation, error) {
	var out []domain.DocumentRelation
	for _, r := range m.relations {
		if r.WorkspaceID == workspaceID && (r.SourceDocumentID == documentID || r.TargetDocumentID == documentID) {
			out = append(out, r)
		}
	}
	return out, nil
}

func (m *memLibRepo) DeleteRelation(_ context.Context, workspaceID, _, relationID string) error {
	r, ok := m.relations[relationID]
	if !ok || r.WorkspaceID != workspaceID {
		return domain.ErrNotFound
	}
	delete(m.relations, relationID)
	return nil
}

func (m *memLibRepo) GetDocumentOriginalInfo(context.Context, string, string) (*domain.DocumentOriginalInfo, error) {
	return nil, domain.ErrNotFound
}

type restrictedAccessResolver struct {
	inner     NotebookAccessResolver
	forbidden map[string]bool
}

func (r *restrictedAccessResolver) ResolveNotebookAccess(ctx context.Context, workspaceID, userID, notebookID string) (string, error) {
	if r.forbidden[notebookID] && userID == testUserMemberID {
		return "", domain.ErrForbidden
	}
	return r.inner.ResolveNotebookAccess(ctx, workspaceID, userID, notebookID)
}

type stubIndexer struct {
	msgs []domain.IndexingJobMessage
}

func (s *stubIndexer) PublishIndexingJob(_ context.Context, msg domain.IndexingJobMessage) error {
	s.msgs = append(s.msgs, msg)
	return nil
}

func TestLibraryService_DiffRestoreMoveAndRelationFiltering(t *testing.T) {
	_, _, kSvc := setupKnowledgeTest()
	docRepo := newMemDocRepo()
	libRepo := newMemLibRepo(docRepo)
	indexer := &stubIndexer{}

	ctx := context.Background()
	col, _ := kSvc.CreateCollection(ctx, testUserAdminID, testWorkspaceID, "Lib", "")
	nbPublic, _ := kSvc.CreateNotebook(ctx, testUserAdminID, testWorkspaceID, col.ID, "Publico", "")
	nbPrivate, _ := kSvc.CreateNotebook(ctx, testUserAdminID, testWorkspaceID, col.ID, "Privado", "")

	resolver := &restrictedAccessResolver{
		inner:     kSvc,
		forbidden: map[string]bool{nbPrivate.ID: true},
	}
	docSvc := NewDocumentService(resolver, docRepo)
	libSvc := NewLibraryService(resolver, docRepo, libRepo, nil, indexer)

	// Cria doc1 em nbPublic (v1 -> v2 -> v3) e doc2 em nbPrivate
	doc1, _ := docSvc.CreateDocument(ctx, CreateDocumentInput{
		WorkspaceID: testWorkspaceID, NotebookID: nbPublic.ID, UserID: testUserAdminID,
		Title: "Doc 1", Content: "linha A\nlinha B",
	})
	_, _ = docSvc.UpdateDocument(ctx, UpdateDocumentInput{
		WorkspaceID: testWorkspaceID, DocumentID: doc1.ID, UserID: testUserAdminID,
		BaseVersion: 1, Title: "Doc 1 v2", Content: "linha A\nlinha C",
	})
	_, _ = docSvc.UpdateDocument(ctx, UpdateDocumentInput{
		WorkspaceID: testWorkspaceID, DocumentID: doc1.ID, UserID: testUserAdminID,
		BaseVersion: 2, Title: "Doc 1 v3", Content: "linha A\nlinha D",
	})

	// Diff v1 vs v3
	diff, err := libSvc.DiffDocumentVersions(ctx, testUserMemberID, testWorkspaceID, doc1.ID, 1, 3)
	if err != nil {
		t.Fatalf("erro no diff: %v", err)
	}
	if diff.Summary.Removed != 1 || diff.Summary.Added != 1 || diff.Summary.Unchanged != 1 {
		t.Fatalf("resumo diff inesperado: %+v", diff.Summary)
	}

	// Restauração não destrutiva de v1 -> cria v4 mantendo v1..v3
	restored, err := libSvc.RestoreDocumentVersion(ctx, testUserAdminID, testWorkspaceID, doc1.ID, 1, "corr-1")
	if err != nil || restored.Document.CurrentVersion != 4 || restored.Document.Content != "linha A\nlinha B" {
		t.Fatalf("falha na restauração v4: res=%+v err=%v", restored, err)
	}
	if len(docRepo.versions[doc1.ID]) != 4 {
		t.Fatalf("esperava 4 versões preservadas, obtido %d", len(docRepo.versions[doc1.ID]))
	}
	if len(indexer.msgs) == 0 {
		t.Fatalf("esperava publicação de evento de indexação após restauração")
	}

	// Relacionamento com doc2 (em nbPrivate): admin vê; membro não vê (Zero Leakage)
	doc2ID := "99999999-9999-4999-8999-000000000002"
	docRepo.docs[doc2ID] = domain.Document{ID: doc2ID, WorkspaceID: testWorkspaceID, NotebookID: nbPrivate.ID, Title: "Secreto"}
	if _, err := libSvc.CreateRelation(ctx, testUserAdminID, testWorkspaceID, doc1.ID, doc2ID, "references"); err != nil {
		t.Fatalf("falha ao criar relação: %v", err)
	}
	adminRels, _ := libSvc.ListRelations(ctx, testUserAdminID, testWorkspaceID, doc1.ID)
	memberRels, _ := libSvc.ListRelations(ctx, testUserMemberID, testWorkspaceID, doc1.ID)
	if len(adminRels) != 1 || len(memberRels) != 0 {
		t.Fatalf("esperava admin=1 e member=0 (Zero Leakage), obtido admin=%d member=%d", len(adminRels), len(memberRels))
	}

	// Movimentação por membro leitor bloqueada (403)
	if _, err := libSvc.MoveDocuments(ctx, testUserMemberID, testWorkspaceID, []string{doc1.ID}, nbPrivate.ID, ""); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperava ErrForbidden na movimentação por leitor, obtido %v", err)
	}

	// Movimentação por admin -> preserva versões
	moved, err := libSvc.MoveDocuments(ctx, testUserAdminID, testWorkspaceID, []string{doc1.ID}, nbPrivate.ID, "")
	if err != nil || moved.MovedCount != 1 || moved.Documents[0].NotebookID != nbPrivate.ID {
		t.Fatalf("falha na movimentação: moved=%+v err=%v", moved, err)
	}
}
