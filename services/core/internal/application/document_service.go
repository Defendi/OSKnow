package application

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/osknow/osknow/services/core/internal/domain"
)

const maxDocumentTitleLen = 255

// NotebookAccessResolver resolve o nível de acesso efetivo de um usuário em um Caderno.
type NotebookAccessResolver interface {
	ResolveNotebookAccess(ctx context.Context, workspaceID, userID, notebookID string) (string, error)
}

// CreateDocumentInput define os dados de entrada para criação de documento em v1.
type CreateDocumentInput struct {
	WorkspaceID   string
	NotebookID    string
	UserID        string
	Title         string
	Content       string
	ContentFormat string
	Origin        string
	Categories    []string
	Tags          []string
}

// UpdateDocumentInput define os dados de entrada para atualização versionada de documento.
type UpdateDocumentInput struct {
	WorkspaceID   string
	DocumentID    string
	UserID        string
	BaseVersion   int
	Title         string
	Content       string
	ContentFormat string
	Origin        string
	Categories    []string
	Tags          *[]string
}

// DocumentService implementa os casos de uso de documentos e versionamento imutável.
type DocumentService struct {
	access       NotebookAccessResolver
	docRepo      domain.DocumentRepository
	indexer      domain.IndexingPublisher
	quotas       domain.QuotaChecker
	productivity ProductivityDocumentHook
	webhooks     domain.WebhookEventPublisher
}

// NewDocumentService instancia o serviço de documentos.
func NewDocumentService(access NotebookAccessResolver, docRepo domain.DocumentRepository) *DocumentService {
	return &DocumentService{
		access:  access,
		docRepo: docRepo,
	}
}

// WithIndexer configura o publicador de eventos de indexação assíncrona.
func (s *DocumentService) WithIndexer(indexer domain.IndexingPublisher) *DocumentService {
	s.indexer = indexer
	return s
}

// WithQuotaChecker configura o validador de quotas multi-tenant.
func (s *DocumentService) WithQuotaChecker(quotas domain.QuotaChecker) *DocumentService {
	s.quotas = quotas
	return s
}

// WithProductivity configura o hook de recentes e backlinks automáticos.
func (s *DocumentService) WithProductivity(hook ProductivityDocumentHook) *DocumentService {
	s.productivity = hook
	return s
}

// WithWebhookPublisher configura o publicador de eventos assíncronos de webhook.
func (s *DocumentService) WithWebhookPublisher(pub domain.WebhookEventPublisher) *DocumentService {
	s.webhooks = pub
	return s
}

// ListDocuments lista documentos ativos de um caderno respeitando a permissão de leitura.
func (s *DocumentService) ListDocuments(ctx context.Context, userID, workspaceID, notebookID string) ([]domain.Document, error) {
	if !IsValidUUID(userID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) || !IsValidUUID(notebookID) {
		return nil, fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}

	effectiveAccess, err := s.access.ResolveNotebookAccess(ctx, workspaceID, userID, notebookID)
	if err != nil {
		return nil, err
	}

	docs, err := s.docRepo.ListDocumentsByNotebook(ctx, workspaceID, notebookID)
	if err != nil {
		return nil, err
	}
	for i := range docs {
		docs[i].EffectiveAccess = effectiveAccess
	}
	return docs, nil
}

// GetDocument retorna o documento atual se o usuário tiver acesso ao caderno.
func (s *DocumentService) GetDocument(ctx context.Context, userID, workspaceID, documentID string) (*domain.Document, error) {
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

	effectiveAccess, err := s.access.ResolveNotebookAccess(ctx, workspaceID, userID, doc.NotebookID)
	if err != nil {
		return nil, err
	}
	doc.EffectiveAccess = effectiveAccess
	if s.productivity != nil {
		s.productivity.RecordRecentAccessBestEffort(ctx, userID, workspaceID, doc.ID)
	}
	return doc, nil
}

// CreateDocument cria um documento em v1 (exige permissão Leitura e Edição no caderno).
func (s *DocumentService) CreateDocument(ctx context.Context, input CreateDocumentInput) (*domain.Document, error) {
	if !IsValidUUID(input.UserID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(input.WorkspaceID) || !IsValidUUID(input.NotebookID) {
		return nil, fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}

	trimmedTitle := strings.TrimSpace(input.Title)
	if trimmedTitle == "" || len([]rune(trimmedTitle)) > maxDocumentTitleLen {
		return nil, fmt.Errorf("%w: título do documento é obrigatório (máx %d caracteres)", domain.ErrValidation, maxDocumentTitleLen)
	}

	effectiveAccess, err := s.access.ResolveNotebookAccess(ctx, input.WorkspaceID, input.UserID, input.NotebookID)
	if err != nil {
		return nil, err
	}
	if !domain.HasWriteAccess(effectiveAccess) {
		return nil, fmt.Errorf("%w: permissão Leitura e Edição necessária para criar documentos neste caderno", domain.ErrForbidden)
	}
	if s.quotas != nil {
		if err := s.quotas.CheckWriteQuota(ctx, input.WorkspaceID, 1, int64(len(input.Content))); err != nil {
			return nil, err
		}
	}

	contentFormat := strings.TrimSpace(input.ContentFormat)
	if contentFormat == "" {
		contentFormat = "markdown"
	}
	origin := strings.TrimSpace(input.Origin)
	if origin == "" {
		origin = "manual"
	}

	doc, err := s.docRepo.CreateDocument(ctx, domain.CreateDocumentParams{
		WorkspaceID:   input.WorkspaceID,
		NotebookID:    input.NotebookID,
		Title:         trimmedTitle,
		Content:       input.Content,
		ContentFormat: contentFormat,
		Origin:        origin,
		Categories:    normalizeStringSlice(input.Categories),
		Tags:          normalizeStringSlice(input.Tags),
		AuthorUserID:  input.UserID,
	})
	if err != nil {
		return nil, err
	}
	doc.EffectiveAccess = effectiveAccess
	if s.productivity != nil {
		s.productivity.SyncDocumentBacklinksBestEffort(ctx, doc.WorkspaceID, doc.ID, doc.Title, doc.Content)
	}
	s.publishIndexingBestEffort(ctx, *doc)
	s.publishWebhookBestEffort(ctx, domain.WebhookEventDocumentCreated, doc.WorkspaceID, map[string]any{
		"document_id":     doc.ID,
		"notebook_id":     doc.NotebookID,
		"title":           doc.Title,
		"current_version": doc.CurrentVersion,
		"origin":          doc.Origin,
		"actor_user_id":   input.UserID,
	})
	return doc, nil
}

// UpdateDocument cria uma nova versão imutável validando base_version contra concorrência.
func (s *DocumentService) UpdateDocument(ctx context.Context, input UpdateDocumentInput) (*domain.Document, error) {
	if !IsValidUUID(input.UserID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(input.WorkspaceID) || !IsValidUUID(input.DocumentID) {
		return nil, fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}
	if input.BaseVersion < 1 {
		return nil, fmt.Errorf("%w: base_version é obrigatório e deve ser >= 1", domain.ErrValidation)
	}

	trimmedTitle := strings.TrimSpace(input.Title)
	if trimmedTitle == "" || len([]rune(trimmedTitle)) > maxDocumentTitleLen {
		return nil, fmt.Errorf("%w: título do documento é obrigatório (máx %d caracteres)", domain.ErrValidation, maxDocumentTitleLen)
	}

	existing, err := s.docRepo.GetDocument(ctx, input.WorkspaceID, input.DocumentID)
	if err != nil {
		return nil, err
	}

	effectiveAccess, err := s.access.ResolveNotebookAccess(ctx, input.WorkspaceID, input.UserID, existing.NotebookID)
	if err != nil {
		return nil, err
	}
	if !domain.HasWriteAccess(effectiveAccess) {
		return nil, fmt.Errorf("%w: permissão Leitura e Edição necessária para editar este documento", domain.ErrForbidden)
	}
	if s.quotas != nil {
		if err := s.quotas.CheckWriteQuota(ctx, input.WorkspaceID, 0, int64(len(input.Content))); err != nil {
			return nil, err
		}
	}

	contentFormat := strings.TrimSpace(input.ContentFormat)
	if contentFormat == "" {
		contentFormat = existing.ContentFormat
	}
	origin := strings.TrimSpace(input.Origin)
	if origin == "" {
		origin = existing.Origin
	}

	var normalizedTags *[]string
	if input.Tags != nil {
		t := normalizeStringSlice(*input.Tags)
		normalizedTags = &t
	}

	categories := existing.Categories
	if input.Categories != nil {
		categories = normalizeStringSlice(input.Categories)
	}

	doc, err := s.docRepo.UpdateDocumentVersion(ctx, domain.UpdateDocumentParams{
		WorkspaceID:   input.WorkspaceID,
		DocumentID:    input.DocumentID,
		BaseVersion:   input.BaseVersion,
		Title:         trimmedTitle,
		Content:       input.Content,
		ContentFormat: contentFormat,
		Origin:        origin,
		Categories:    categories,
		Tags:          normalizedTags,
		AuthorUserID:  input.UserID,
	})
	if err != nil {
		return nil, err
	}
	doc.EffectiveAccess = effectiveAccess
	if s.productivity != nil {
		s.productivity.SyncDocumentBacklinksBestEffort(ctx, doc.WorkspaceID, doc.ID, doc.Title, doc.Content)
	}
	s.publishIndexingBestEffort(ctx, *doc)
	payload := map[string]any{
		"document_id":     doc.ID,
		"notebook_id":     doc.NotebookID,
		"title":           doc.Title,
		"current_version": doc.CurrentVersion,
		"origin":          doc.Origin,
		"actor_user_id":   input.UserID,
	}
	s.publishWebhookBestEffort(ctx, domain.WebhookEventDocumentUpdated, doc.WorkspaceID, payload)
	s.publishWebhookBestEffort(ctx, domain.WebhookEventDocumentVersioned, doc.WorkspaceID, payload)
	return doc, nil
}

// DeleteDocument arquiva logicamente o documento preservando o histórico imutável de versões.
func (s *DocumentService) DeleteDocument(ctx context.Context, userID, workspaceID, documentID string) error {
	if !IsValidUUID(userID) {
		return fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) || !IsValidUUID(documentID) {
		return fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}

	doc, err := s.docRepo.GetDocument(ctx, workspaceID, documentID)
	if err != nil {
		return err
	}

	effectiveAccess, err := s.access.ResolveNotebookAccess(ctx, workspaceID, userID, doc.NotebookID)
	if err != nil {
		return err
	}
	if !domain.HasWriteAccess(effectiveAccess) {
		return fmt.Errorf("%w: permissão Leitura e Edição necessária para excluir este documento", domain.ErrForbidden)
	}

	if err := s.docRepo.SoftDeleteDocument(ctx, workspaceID, documentID); err != nil {
		return err
	}
	s.publishWebhookBestEffort(ctx, domain.WebhookEventDocumentDeleted, workspaceID, map[string]any{
		"document_id":   documentID,
		"notebook_id":   doc.NotebookID,
		"title":         doc.Title,
		"actor_user_id": userID,
	})
	return nil
}

// ListDocumentVersions lista o histórico imutável de versões de um documento.
func (s *DocumentService) ListDocumentVersions(ctx context.Context, userID, workspaceID, documentID string) ([]domain.DocumentVersion, error) {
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

	return s.docRepo.ListDocumentVersions(ctx, workspaceID, documentID)
}

// GetDocumentVersion retorna uma versão específica imutável de um documento.
func (s *DocumentService) GetDocumentVersion(ctx context.Context, userID, workspaceID, documentID string, versionNumber int) (*domain.DocumentVersion, error) {
	if !IsValidUUID(userID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) || !IsValidUUID(documentID) {
		return nil, fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}
	if versionNumber < 1 {
		return nil, fmt.Errorf("%w: número de versão inválido", domain.ErrValidation)
	}

	doc, err := s.docRepo.GetDocument(ctx, workspaceID, documentID)
	if err != nil {
		return nil, err
	}
	if _, err := s.access.ResolveNotebookAccess(ctx, workspaceID, userID, doc.NotebookID); err != nil {
		return nil, err
	}

	return s.docRepo.GetDocumentVersion(ctx, workspaceID, documentID, versionNumber)
}

func normalizeStringSlice(items []string) []string {
	if len(items) == 0 {
		return []string{}
	}
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, item := range items {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		if _, exists := seen[trimmed]; exists {
			continue
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}
	return out
}

func (s *DocumentService) publishIndexingBestEffort(ctx context.Context, doc domain.Document) {
	if s.indexer == nil {
		return
	}
	_ = s.indexer.PublishIndexingJob(ctx, domain.IndexingJobMessage{
		DocumentID:    doc.ID,
		WorkspaceID:   doc.WorkspaceID,
		NotebookID:    doc.NotebookID,
		VersionNumber: doc.CurrentVersion,
		Title:         doc.Title,
		Content:       doc.Content,
	})
}

func (s *DocumentService) publishWebhookBestEffort(ctx context.Context, eventType, workspaceID string, payload map[string]any) {
	if s.webhooks == nil {
		return
	}
	deliveryID, err := generateRandomHex(16)
	if err != nil {
		deliveryID = fmt.Sprintf("evt-%d", time.Now().UTC().UnixNano())
	}
	_ = s.webhooks.PublishWebhookEvent(ctx, domain.WebhookEventMessage{
		DeliveryID:  deliveryID,
		WorkspaceID: workspaceID,
		EventType:   eventType,
		OccurredAt:  time.Now().UTC(),
		Payload:     payload,
	})
}
