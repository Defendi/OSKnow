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

const (
	shareTestUserID = "11111111-1111-4111-8111-111111111111"
	shareTestWSID   = "22222222-2222-4222-8222-222222222222"
	shareTestNB1ID  = "44444444-4444-4444-8444-444444444444"
	shareTestDoc1ID = "66666666-6666-4666-8666-666666666666"
	shareTestAtt1ID = "99999999-9999-4999-8999-999999999999"
)

type fakeShareWSRepo struct {
	domain.WorkspaceRepository
	ws *domain.Workspace
}

func (f *fakeShareWSRepo) GetWorkspaceForMember(_ context.Context, workspaceID, _ string) (*domain.Workspace, error) {
	if f.ws == nil || f.ws.ID != workspaceID {
		return nil, domain.ErrForbidden
	}
	return f.ws, nil
}

type fakeShareAccess struct{}

func (f *fakeShareAccess) ResolveNotebookAccess(_ context.Context, _, _, _ string) (string, error) {
	return "Leitura e Edição", nil
}

type fakeShareDocRepo struct {
	domain.DocumentRepository
	docs map[string]domain.Document
}

func (f *fakeShareDocRepo) GetDocument(_ context.Context, workspaceID, documentID string) (*domain.Document, error) {
	d, ok := f.docs[documentID]
	if !ok || d.WorkspaceID != workspaceID {
		return nil, domain.ErrNotFound
	}
	cp := d
	return &cp, nil
}

type fakeShareStorage struct {
	objects map[string][]byte
}

func (f *fakeShareStorage) PutImmutable(_ context.Context, _, _, _, _ string, _ io.Reader) (storage.StoredObject, error) {
	return storage.StoredObject{}, errors.New("not implemented")
}

func (f *fakeShareStorage) Get(_ context.Context, storageKey string) (io.ReadCloser, storage.StoredObjectMeta, error) {
	data, ok := f.objects[storageKey]
	if !ok {
		return nil, storage.StoredObjectMeta{}, storage.ErrObjectNotFound
	}
	return io.NopCloser(bytes.NewReader(data)), storage.StoredObjectMeta{}, nil
}

func (f *fakeShareStorage) Exists(_ context.Context, storageKey string) (bool, error) {
	_, ok := f.objects[storageKey]
	return ok, nil
}

type fakeShareRepo struct {
	links       map[string]*domain.ShareLink
	tokenHashes map[string]string // linkID -> tokenHash
	records     map[string]*domain.ShareLinkRecord
	attachments map[string][]domain.DocumentAttachment
	touched     map[string]int
}

func newFakeShareRepo() *fakeShareRepo {
	return &fakeShareRepo{
		links:       make(map[string]*domain.ShareLink),
		tokenHashes: make(map[string]string),
		records:     make(map[string]*domain.ShareLinkRecord),
		attachments: make(map[string][]domain.DocumentAttachment),
		touched:     make(map[string]int),
	}
}

func (r *fakeShareRepo) ListShareLinks(_ context.Context, _, documentID string) ([]domain.ShareLink, error) {
	out := make([]domain.ShareLink, 0)
	for _, l := range r.links {
		if l.DocumentID == documentID {
			out = append(out, *l)
		}
	}
	return out, nil
}

func (r *fakeShareRepo) CreateShareLink(_ context.Context, params domain.CreateShareLinkParams) (*domain.ShareLink, error) {
	id := "abababab-abab-4bab-8bab-abababababab"
	now := time.Now().UTC()
	link := &domain.ShareLink{
		ID:         id,
		DocumentID: params.DocumentID,
		Label:      params.Label,
		ExpiresAt:  params.ExpiresAt,
		IsActive:   true,
		CreatedAt:  now,
	}
	r.links[id] = link
	r.tokenHashes[id] = params.TokenHash
	r.records[params.TokenHash] = &domain.ShareLinkRecord{
		ID:                id,
		WorkspaceID:       params.WorkspaceID,
		DocumentID:        params.DocumentID,
		ExpiresAt:         params.ExpiresAt,
		WorkspaceStatus:   "active",
		DocumentTitle:     "Especificação Pública",
		DocumentContent:   "# Olá\n![Img](/api/v1/workspaces/" + params.WorkspaceID + "/documents/" + params.DocumentID + "/attachments/" + shareTestAtt1ID + ")",
		DocumentUpdatedAt: now,
	}
	return link, nil
}

func (r *fakeShareRepo) RevokeShareLink(_ context.Context, _, _, linkID string) error {
	l, ok := r.links[linkID]
	if !ok {
		return domain.ErrNotFound
	}
	now := time.Now().UTC()
	l.RevokedAt = &now
	l.IsActive = false
	if h, exists := r.tokenHashes[linkID]; exists {
		if rec, okRec := r.records[h]; okRec {
			rec.RevokedAt = &now
		}
	}
	return nil
}

func (r *fakeShareRepo) ResolvePublicShareLink(_ context.Context, tokenHash string) (*domain.ShareLinkRecord, error) {
	rec, ok := r.records[tokenHash]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *rec
	return &cp, nil
}

func (r *fakeShareRepo) TouchShareLinkAccess(_ context.Context, linkID string) error {
	r.touched[linkID]++
	return nil
}

func (r *fakeShareRepo) ListPublicDocumentAttachments(_ context.Context, _, documentID string) ([]domain.DocumentAttachment, error) {
	return r.attachments[documentID], nil
}

func (r *fakeShareRepo) GetPublicDocumentAttachment(_ context.Context, _, documentID, attachmentID string) (*domain.DocumentAttachment, error) {
	for _, a := range r.attachments[documentID] {
		if a.ID == attachmentID {
			cp := a
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}

func TestShareLinkLifecycleHashExpirationAndRevocation(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	wsRepo := &fakeShareWSRepo{
		ws: &domain.Workspace{ID: shareTestWSID, Name: "WS", Status: "active"},
	}
	docRepo := &fakeShareDocRepo{
		docs: map[string]domain.Document{
			shareTestDoc1ID: {
				ID:          shareTestDoc1ID,
				WorkspaceID: shareTestWSID,
				NotebookID:  shareTestNB1ID,
				Title:       "Especificação Pública",
				UpdatedAt:   now,
			},
		},
	}
	shareRepo := newFakeShareRepo()
	shareRepo.attachments[shareTestDoc1ID] = []domain.DocumentAttachment{
		{
			ID:          shareTestAtt1ID,
			WorkspaceID: shareTestWSID,
			DocumentID:  shareTestDoc1ID,
			Filename:    "diagrama.png",
			ContentType: "image/png",
			StorageKey:  "k/diagrama.png",
		},
	}
	store := &fakeShareStorage{
		objects: map[string][]byte{"k/diagrama.png": {0x89, 0x50, 0x4E, 0x47}},
	}

	svc := NewShareService(wsRepo, &fakeShareAccess{}, docRepo, shareRepo, store)
	currentTime := now
	svc.nowFn = func() time.Time { return currentTime }

	hours := 24
	created, err := svc.CreateShareLink(context.Background(), shareTestUserID, shareTestWSID, shareTestDoc1ID, domain.CreateShareLinkInput{
		Label:          "Revisão cliente",
		ExpiresInHours: &hours,
	})
	if err != nil {
		t.Fatalf("CreateShareLink falhou: %v", err)
	}
	if len(created.Token) != 43 {
		t.Fatalf("Token 256-bit base64url deveria ter 43 chars, obteve %d", len(created.Token))
	}
	if created.ShareURL != "/share/"+created.Token {
		t.Fatalf("ShareURL inesperada: %s", created.ShareURL)
	}

	// Verifica que o banco recebeu exclusivamente o hash SHA-256 (nunca o token claro).
	storedHash := shareRepo.tokenHashes[created.ShareLink.ID]
	if storedHash == created.Token {
		t.Fatal("Token claro nunca deve ser persistido no banco")
	}
	if storedHash != HashShareToken(created.Token) || len(storedHash) != 64 {
		t.Fatalf("Hash SHA-256 inválido: %s", storedHash)
	}

	// Acesso público válido
	pubDoc, err := svc.GetPublicSharedDocument(context.Background(), created.Token)
	if err != nil {
		t.Fatalf("GetPublicSharedDocument falhou: %v", err)
	}
	if pubDoc.Title != "Especificação Pública" {
		t.Fatalf("Título inesperado: %s", pubDoc.Title)
	}
	if shareRepo.touched[created.ShareLink.ID] != 1 {
		t.Fatalf("last_accessed_at não foi atualizado")
	}
	expectedPubURL := "/api/v1/public/share/" + created.Token + "/attachments/" + shareTestAtt1ID
	if !strings.Contains(pubDoc.Content, expectedPubURL) {
		t.Fatalf("URL de anexo interno não foi reescrita para URL pública: %s", pubDoc.Content)
	}

	// Download de anexo vinculado ao documento compartilhado
	rc, att, err := svc.DownloadPublicSharedAttachment(context.Background(), created.Token, shareTestAtt1ID)
	if err != nil {
		t.Fatalf("DownloadPublicSharedAttachment falhou: %v", err)
	}
	_ = rc.Close()
	if att.Filename != "diagrama.png" {
		t.Fatalf("Filename inesperado: %s", att.Filename)
	}

	// Expiração: avançar relógio 25 horas -> ErrNotFound
	currentTime = now.Add(25 * time.Hour)
	if _, err := svc.GetPublicSharedDocument(context.Background(), created.Token); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("Esperado ErrNotFound após expiração, obteve: %v", err)
	}

	// Volta relógio para testar revogação imediata
	currentTime = now.Add(1 * time.Hour)
	if err := svc.RevokeShareLink(context.Background(), shareTestUserID, shareTestWSID, shareTestDoc1ID, created.ShareLink.ID); err != nil {
		t.Fatalf("RevokeShareLink falhou: %v", err)
	}
	if _, err := svc.GetPublicSharedDocument(context.Background(), created.Token); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("Esperado ErrNotFound após revogação, obteve: %v", err)
	}
}

func TestShareLinkBlocksSuspendedWorkspaceAndTrashedDocument(t *testing.T) {
	now := time.Now().UTC()
	shareRepo := newFakeShareRepo()
	rawToken, tokenHash, err := GenerateShareToken256()
	if err != nil {
		t.Fatalf("GenerateShareToken256 falhou: %v", err)
	}
	shareRepo.records[tokenHash] = &domain.ShareLinkRecord{
		ID:                "1",
		WorkspaceID:       shareTestWSID,
		DocumentID:        shareTestDoc1ID,
		WorkspaceStatus:   "suspended",
		DocumentTitle:     "Nota",
		DocumentContent:   "abc",
		DocumentUpdatedAt: now,
	}

	svc := NewShareService(nil, nil, nil, shareRepo, nil)
	if _, err := svc.GetPublicSharedDocument(context.Background(), rawToken); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("Workspace suspenso deveria retornar ErrNotFound, obteve: %v", err)
	}

	// Workspace ativo, mas nota na Lixeira
	shareRepo.records[tokenHash].WorkspaceStatus = "active"
	deleted := now
	shareRepo.records[tokenHash].DocumentDeletedAt = &deleted
	if _, err := svc.GetPublicSharedDocument(context.Background(), rawToken); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("Nota na Lixeira deveria retornar ErrNotFound, obteve: %v", err)
	}
}
