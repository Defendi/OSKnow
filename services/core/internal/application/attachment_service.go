package application

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/osknow/osknow/services/core/internal/domain"
	"github.com/osknow/osknow/services/shared/storage"
)

const (
	// DefaultMaxAttachmentBytes define o limite padrão de 10 MiB por anexo de documento.
	DefaultMaxAttachmentBytes int64 = 10 << 20
)

// AttachmentService gerencia upload, listagem, download e exclusão de anexos de documentos.
type AttachmentService struct {
	access             NotebookAccessResolver
	wsRepo             domain.WorkspaceRepository
	docRepo            domain.DocumentRepository
	attRepo            domain.AttachmentRepository
	storage            storage.StorageAdapter
	quotas             domain.QuotaChecker
	maxAttachmentBytes int64
}

// NewAttachmentService instancia o serviço de anexos de documento.
func NewAttachmentService(
	access NotebookAccessResolver,
	wsRepo domain.WorkspaceRepository,
	docRepo domain.DocumentRepository,
	attRepo domain.AttachmentRepository,
	storageAdapter storage.StorageAdapter,
	maxAttachmentBytes int64,
) *AttachmentService {
	if maxAttachmentBytes <= 0 {
		maxAttachmentBytes = DefaultMaxAttachmentBytes
	}
	return &AttachmentService{
		access:             access,
		wsRepo:             wsRepo,
		docRepo:            docRepo,
		attRepo:            attRepo,
		storage:            storageAdapter,
		maxAttachmentBytes: maxAttachmentBytes,
	}
}

// WithQuotaChecker configura o verificador de quota e status do workspace.
func (s *AttachmentService) WithQuotaChecker(quotas domain.QuotaChecker) *AttachmentService {
	s.quotas = quotas
	return s
}

// MaxAttachmentBytes retorna o limite máximo em bytes aceito por anexo.
func (s *AttachmentService) MaxAttachmentBytes() int64 {
	return s.maxAttachmentBytes
}

// ListAttachments lista os anexos de um documento respeitando permissão de leitura no caderno.
func (s *AttachmentService) ListAttachments(ctx context.Context, userID, workspaceID, documentID string) ([]domain.DocumentAttachment, error) {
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

	items, err := s.attRepo.ListAttachments(ctx, workspaceID, documentID)
	if err != nil {
		return nil, err
	}
	for i := range items {
		enrichAttachment(&items[i])
	}
	return items, nil
}

// UploadAttachment valida permissões, workspace ativo, cota, tamanho e magic bytes reais antes de gravar no storage.
func (s *AttachmentService) UploadAttachment(ctx context.Context, input domain.AttachmentUploadInput) (*domain.DocumentAttachment, error) {
	if !IsValidUUID(input.UserID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(input.WorkspaceID) || !IsValidUUID(input.DocumentID) {
		return nil, fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}
	if input.Content == nil {
		return nil, fmt.Errorf("%w: conteúdo do arquivo é obrigatório", domain.ErrValidation)
	}
	if input.SizeBytes > s.maxAttachmentBytes {
		return nil, fmt.Errorf("%w: limite máximo de %d bytes excedido", domain.ErrPayloadTooLarge, s.maxAttachmentBytes)
	}

	doc, err := s.docRepo.GetDocument(ctx, input.WorkspaceID, input.DocumentID)
	if err != nil {
		return nil, err
	}
	access, err := s.access.ResolveNotebookAccess(ctx, input.WorkspaceID, input.UserID, doc.NotebookID)
	if err != nil {
		return nil, err
	}
	if !domain.HasWriteAccess(access) {
		return nil, fmt.Errorf("%w: permissão Leitura e Edição necessária para enviar anexos", domain.ErrForbidden)
	}

	if s.wsRepo != nil {
		ws, wsErr := s.wsRepo.GetWorkspaceForMember(ctx, input.WorkspaceID, input.UserID)
		if wsErr == nil && ws != nil && ws.Status == "suspended" {
			return nil, domain.ErrWorkspaceSuspended
		}
	}

	// Lê até maxAttachmentBytes + 1 para validar tamanho real do stream independentemente do header.
	limited := io.LimitReader(input.Content, s.maxAttachmentBytes+1)
	rawBytes, err := io.ReadAll(limited)
	if err != nil {
		return nil, fmt.Errorf("erro ao ler bytes do anexo: %w", err)
	}
	actualSize := int64(len(rawBytes))
	if actualSize == 0 {
		return nil, fmt.Errorf("%w: arquivo vazio não permitido", domain.ErrValidation)
	}
	if actualSize > s.maxAttachmentBytes {
		return nil, fmt.Errorf("%w: limite máximo de %d bytes excedido", domain.ErrPayloadTooLarge, s.maxAttachmentBytes)
	}

	headerLen := len(rawBytes)
	if headerLen > 512 {
		headerLen = 512
	}
	detectedMIME, allowed := domain.DetectAllowedAttachmentMIME(rawBytes[:headerLen])
	if !allowed {
		return nil, fmt.Errorf("%w: apenas PNG, JPEG, WebP e PDF válidos são permitidos", domain.ErrUnsupportedMediaType)
	}

	if s.quotas != nil {
		if err := s.quotas.CheckWriteQuota(ctx, input.WorkspaceID, 0, actualSize); err != nil {
			return nil, err
		}
	}

	if s.storage == nil {
		return nil, errors.New("storage adapter não configurado")
	}

	attID, err := generateUUIDv4()
	if err != nil {
		return nil, fmt.Errorf("erro ao gerar identificador do anexo: %w", err)
	}

	sum := sha256.Sum256(rawBytes)
	shaHex := hex.EncodeToString(sum[:])

	stored, err := s.storage.PutImmutable(
		ctx,
		input.WorkspaceID,
		attID,
		shaHex,
		detectedMIME,
		bytes.NewReader(rawBytes),
	)
	if err != nil {
		return nil, fmt.Errorf("erro ao gravar anexo no storage: %w", err)
	}

	safeFilename := sanitizeAttachmentFilename(input.Filename, detectedMIME)

	att, err := s.attRepo.CreateAttachment(ctx, domain.CreateAttachmentParams{
		ID:          attID,
		WorkspaceID: input.WorkspaceID,
		DocumentID:  input.DocumentID,
		Filename:    safeFilename,
		ContentType: detectedMIME,
		SizeBytes:   actualSize,
		SHA256:      shaHex,
		StorageKey:  stored.StorageKey,
		CreatedBy:   input.UserID,
	})
	if err != nil {
		return nil, err
	}
	enrichAttachment(att)
	return att, nil
}

// DownloadAttachment abre o stream binário de um anexo validando leitura no caderno e isolamento multi-tenant.
func (s *AttachmentService) DownloadAttachment(
	ctx context.Context,
	userID, workspaceID, documentID, attachmentID string,
) (io.ReadCloser, *domain.DocumentAttachment, error) {
	if !IsValidUUID(userID) {
		return nil, nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) || !IsValidUUID(documentID) || !IsValidUUID(attachmentID) {
		return nil, nil, fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}

	doc, err := s.docRepo.GetDocument(ctx, workspaceID, documentID)
	if err != nil {
		return nil, nil, err
	}
	if _, err := s.access.ResolveNotebookAccess(ctx, workspaceID, userID, doc.NotebookID); err != nil {
		return nil, nil, err
	}

	att, err := s.attRepo.GetAttachment(ctx, workspaceID, documentID, attachmentID)
	if err != nil {
		return nil, nil, err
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
	enrichAttachment(att)
	return rc, att, nil
}

// DeleteAttachment remove o registro de anexo exigindo escrita no caderno e workspace ativo.
func (s *AttachmentService) DeleteAttachment(ctx context.Context, userID, workspaceID, documentID, attachmentID string) error {
	if !IsValidUUID(userID) {
		return fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) || !IsValidUUID(documentID) || !IsValidUUID(attachmentID) {
		return fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}

	doc, err := s.docRepo.GetDocument(ctx, workspaceID, documentID)
	if err != nil {
		return err
	}
	access, err := s.access.ResolveNotebookAccess(ctx, workspaceID, userID, doc.NotebookID)
	if err != nil {
		return err
	}
	if !domain.HasWriteAccess(access) {
		return fmt.Errorf("%w: permissão Leitura e Edição necessária para remover anexos", domain.ErrForbidden)
	}

	if s.wsRepo != nil {
		ws, wsErr := s.wsRepo.GetWorkspaceForMember(ctx, workspaceID, userID)
		if wsErr == nil && ws != nil && ws.Status == "suspended" {
			return domain.ErrWorkspaceSuspended
		}
	}

	return s.attRepo.DeleteAttachment(ctx, workspaceID, documentID, attachmentID)
}

func enrichAttachment(att *domain.DocumentAttachment) {
	if att == nil {
		return
	}
	att.URL = fmt.Sprintf("/api/v1/workspaces/%s/documents/%s/attachments/%s", att.WorkspaceID, att.DocumentID, att.ID)
	att.IsImage = domain.IsImageMIME(att.ContentType)
}

func sanitizeAttachmentFilename(raw, mime string) string {
	base := strings.TrimSpace(filepath.Base(strings.ReplaceAll(raw, `\`, "/")))
	base = strings.ReplaceAll(base, `"`, "")
	base = strings.ReplaceAll(base, "\r", "")
	base = strings.ReplaceAll(base, "\n", "")
	if base == "" || base == "." || base == "/" {
		switch mime {
		case "image/png":
			return "imagem.png"
		case "image/jpeg":
			return "imagem.jpg"
		case "image/webp":
			return "imagem.webp"
		case "application/pdf":
			return "documento.pdf"
		default:
			return "anexo"
		}
	}
	return base
}

func generateUUIDv4() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16],
	), nil
}
