package application

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/osknow/osknow/services/core/internal/domain"
	"github.com/osknow/osknow/services/shared/storage"
)

const (
	// ShareTokenEntropyBytes define entropia criptográfica de 256 bits (32 bytes -> 43 chars base64url).
	ShareTokenEntropyBytes = 32
	// MaxShareLabelLength limita o tamanho do rótulo de um link público.
	MaxShareLabelLength = 120
)

// ShareService gerencia criação, listagem, revogação e resolução pública de links somente-leitura.
type ShareService struct {
	wsRepo    domain.WorkspaceRepository
	access    NotebookAccessResolver
	docRepo   domain.DocumentRepository
	shareRepo domain.ShareLinkRepository
	storage   storage.StorageAdapter
	nowFn     func() time.Time
}

// NewShareService instancia o serviço de links públicos somente-leitura.
func NewShareService(
	wsRepo domain.WorkspaceRepository,
	access NotebookAccessResolver,
	docRepo domain.DocumentRepository,
	shareRepo domain.ShareLinkRepository,
	storageAdapter storage.StorageAdapter,
) *ShareService {
	return &ShareService{
		wsRepo:    wsRepo,
		access:    access,
		docRepo:   docRepo,
		shareRepo: shareRepo,
		storage:   storageAdapter,
		nowFn:     func() time.Time { return time.Now().UTC() },
	}
}

// ListShareLinks lista todos os links de compartilhamento de um documento sem expor token ou hash.
func (s *ShareService) ListShareLinks(ctx context.Context, userID, workspaceID, documentID string) ([]domain.ShareLink, error) {
	if !IsValidUUID(userID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) || !IsValidUUID(documentID) {
		return nil, fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}

	doc, err := s.docRepo.GetDocument(ctx, workspaceID, documentID)
	if err != nil {
		return nil, err
	}
	if _, err := s.access.ResolveNotebookAccess(ctx, workspaceID, userID, doc.NotebookID); err != nil {
		return nil, err
	}

	return s.shareRepo.ListShareLinks(ctx, workspaceID, documentID)
}

// CreateShareLink gera um token 256-bit via crypto/rand, persiste apenas o SHA-256 e retorna o segredo uma única vez.
func (s *ShareService) CreateShareLink(
	ctx context.Context,
	userID, workspaceID, documentID string,
	input domain.CreateShareLinkInput,
) (*domain.CreateShareLinkResult, error) {
	if !IsValidUUID(userID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) || !IsValidUUID(documentID) {
		return nil, fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}

	label := strings.TrimSpace(input.Label)
	if len([]rune(label)) > MaxShareLabelLength {
		return nil, fmt.Errorf("%w: rótulo excede o limite de %d caracteres", domain.ErrValidation, MaxShareLabelLength)
	}

	ws, err := s.wsRepo.GetWorkspaceForMember(ctx, workspaceID, userID)
	if err != nil {
		return nil, err
	}
	if ws != nil && strings.EqualFold(ws.Status, "suspended") {
		return nil, domain.ErrWorkspaceSuspended
	}

	doc, err := s.docRepo.GetDocument(ctx, workspaceID, documentID)
	if err != nil {
		return nil, err
	}
	if doc.DeletedAt != nil {
		return nil, fmt.Errorf("%w: documento na Lixeira não pode ser compartilhado", domain.ErrValidation)
	}

	accessLevel, err := s.access.ResolveNotebookAccess(ctx, workspaceID, userID, doc.NotebookID)
	if err != nil {
		return nil, err
	}
	if !domain.HasWriteAccess(accessLevel) {
		return nil, fmt.Errorf("%w: permissão Leitura e Edição necessária para criar links públicos", domain.ErrForbidden)
	}

	now := s.nowFn()
	var expiresAt *time.Time
	if input.ExpiresAt != nil {
		t := input.ExpiresAt.UTC()
		if !t.After(now) {
			return nil, fmt.Errorf("%w: data de expiração deve estar no futuro", domain.ErrValidation)
		}
		expiresAt = &t
	} else if input.ExpiresInHours != nil {
		if *input.ExpiresInHours <= 0 {
			return nil, fmt.Errorf("%w: expires_in_hours deve ser maior que zero", domain.ErrValidation)
		}
		t := now.Add(time.Duration(*input.ExpiresInHours) * time.Hour)
		expiresAt = &t
	}

	rawToken, tokenHash, err := GenerateShareToken256()
	if err != nil {
		return nil, fmt.Errorf("erro ao gerar token de compartilhamento: %w", err)
	}

	link, err := s.shareRepo.CreateShareLink(ctx, domain.CreateShareLinkParams{
		WorkspaceID: workspaceID,
		DocumentID:  documentID,
		Label:       label,
		TokenHash:   tokenHash,
		CreatedBy:   userID,
		ExpiresAt:   expiresAt,
	})
	if err != nil {
		return nil, err
	}

	return &domain.CreateShareLinkResult{
		ShareLink: *link,
		Token:     rawToken,
		ShareURL:  "/share/" + rawToken,
	}, nil
}

// RevokeShareLink revoga imediatamente um link público de um documento.
func (s *ShareService) RevokeShareLink(ctx context.Context, userID, workspaceID, documentID, linkID string) error {
	if !IsValidUUID(userID) {
		return fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) || !IsValidUUID(documentID) || !IsValidUUID(linkID) {
		return fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}

	doc, err := s.docRepo.GetDocument(ctx, workspaceID, documentID)
	if err != nil {
		return err
	}
	accessLevel, err := s.access.ResolveNotebookAccess(ctx, workspaceID, userID, doc.NotebookID)
	if err != nil {
		return err
	}
	if !domain.HasWriteAccess(accessLevel) {
		return fmt.Errorf("%w: permissão Leitura e Edição necessária para revogar links públicos", domain.ErrForbidden)
	}

	return s.shareRepo.RevokeShareLink(ctx, workspaceID, documentID, linkID)
}

// GetPublicSharedDocument resolve um link público somente-leitura pelo token puro (via SHA-256).
// Retorna ErrNotFound neutro se o token for inválido, revogado, expirado, nota deletada ou workspace suspenso.
func (s *ShareService) GetPublicSharedDocument(ctx context.Context, rawToken string) (*domain.PublicSharedDocument, error) {
	rec, err := s.resolveActiveRecord(ctx, rawToken)
	if err != nil {
		return nil, err
	}

	_ = s.shareRepo.TouchShareLinkAccess(ctx, rec.ID)

	atts, err := s.shareRepo.ListPublicDocumentAttachments(ctx, rec.WorkspaceID, rec.DocumentID)
	if err != nil {
		return nil, err
	}

	trimmedToken := strings.TrimSpace(rawToken)
	content := rec.DocumentContent
	pubAtts := make([]domain.PublicSharedAttachment, 0, len(atts))
	for _, att := range atts {
		publicURL := fmt.Sprintf("/api/v1/public/share/%s/attachments/%s", trimmedToken, att.ID)
		pubAtts = append(pubAtts, domain.PublicSharedAttachment{
			ID:          att.ID,
			Filename:    att.Filename,
			ContentType: att.ContentType,
			URL:         publicURL,
		})
		// Reescreve links internos de anexo desta nota para a URL pública correspondente.
		internalBase := fmt.Sprintf("/api/v1/workspaces/%s/documents/%s/attachments/%s", rec.WorkspaceID, rec.DocumentID, att.ID)
		content = strings.ReplaceAll(content, internalBase+"/content", publicURL)
		content = strings.ReplaceAll(content, internalBase, publicURL)
	}

	return &domain.PublicSharedDocument{
		Title:       rec.DocumentTitle,
		Content:     content,
		UpdatedAt:   rec.DocumentUpdatedAt,
		Attachments: pubAtts,
	}, nil
}

// DownloadPublicSharedAttachment serve um anexo pertencente exclusivamente ao documento do token público ativo.
func (s *ShareService) DownloadPublicSharedAttachment(
	ctx context.Context,
	rawToken, attachmentID string,
) (io.ReadCloser, *domain.DocumentAttachment, error) {
	if !IsValidUUID(attachmentID) {
		return nil, nil, domain.ErrNotFound
	}
	rec, err := s.resolveActiveRecord(ctx, rawToken)
	if err != nil {
		return nil, nil, err
	}

	att, err := s.shareRepo.GetPublicDocumentAttachment(ctx, rec.WorkspaceID, rec.DocumentID, attachmentID)
	if err != nil {
		return nil, nil, domain.ErrNotFound
	}
	if s.storage == nil {
		return nil, nil, domain.ErrNotFound
	}
	rc, _, err := s.storage.Get(ctx, att.StorageKey)
	if err != nil {
		if errors.Is(err, storage.ErrObjectNotFound) {
			return nil, nil, domain.ErrNotFound
		}
		return nil, nil, err
	}
	return rc, att, nil
}

func (s *ShareService) resolveActiveRecord(ctx context.Context, rawToken string) (*domain.ShareLinkRecord, error) {
	trimmed := strings.TrimSpace(rawToken)
	if len(trimmed) < 16 || len(trimmed) > 256 {
		return nil, domain.ErrNotFound
	}
	tokenHash := HashShareToken(trimmed)
	rec, err := s.shareRepo.ResolvePublicShareLink(ctx, tokenHash)
	if err != nil {
		return nil, domain.ErrNotFound
	}
	now := s.nowFn()
	if rec.RevokedAt != nil {
		return nil, domain.ErrNotFound
	}
	if rec.ExpiresAt != nil && !rec.ExpiresAt.After(now) {
		return nil, domain.ErrNotFound
	}
	if rec.DocumentDeletedAt != nil {
		return nil, domain.ErrNotFound
	}
	if strings.EqualFold(rec.WorkspaceStatus, "suspended") {
		return nil, domain.ErrNotFound
	}
	return rec, nil
}

// GenerateShareToken256 gera um token criptográfico de 256 bits em base64url (43 caracteres) e seu hash SHA-256 hex.
func GenerateShareToken256() (rawToken string, tokenHash string, err error) {
	buf := make([]byte, ShareTokenEntropyBytes)
	if _, err = rand.Read(buf); err != nil {
		return "", "", err
	}
	rawToken = base64.RawURLEncoding.EncodeToString(buf)
	tokenHash = HashShareToken(rawToken)
	return rawToken, tokenHash, nil
}

// HashShareToken calcula o hash SHA-256 hexadecimal (64 chars) de um token de compartilhamento.
func HashShareToken(rawToken string) string {
	sum := sha256.Sum256([]byte(rawToken))
	return hex.EncodeToString(sum[:])
}
