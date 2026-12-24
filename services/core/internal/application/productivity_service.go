package application

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/osknow/osknow/services/core/internal/domain"
)

const (
	DefaultTrashRetentionDays = 30
	DefaultRecentsLimit       = 10
	MaxRecentsLimit           = 20
)

// StorageDeleter define remoção opcional de objetos no adaptador de storage.
type StorageDeleter interface {
	Delete(ctx context.Context, storageKey string) error
}

// ProductivityDocumentHook conecta eventos de leitura e salvamento de DocumentService à produtividade.
type ProductivityDocumentHook interface {
	RecordRecentAccessBestEffort(ctx context.Context, userID, workspaceID, documentID string)
	SyncDocumentBacklinksBestEffort(ctx context.Context, workspaceID, documentID, title, content string)
}

// ProductivityService implementa os casos de uso de Favoritos, Recentes, Lixeira e Backlinks.
type ProductivityService struct {
	wsRepo        domain.WorkspaceRepository
	access        NotebookAccessResolver
	kRepo         domain.KnowledgeRepository
	docRepo       domain.DocumentRepository
	repo          domain.ProductivityRepository
	quotas        domain.QuotaChecker
	indexer       domain.IndexingPublisher
	storageDel    StorageDeleter
	retentionDays int
}

// NewProductivityService instancia o serviço de produtividade do core.
func NewProductivityService(
	wsRepo domain.WorkspaceRepository,
	access NotebookAccessResolver,
	kRepo domain.KnowledgeRepository,
	docRepo domain.DocumentRepository,
	repo domain.ProductivityRepository,
	retentionDays int,
) *ProductivityService {
	if retentionDays <= 0 {
		retentionDays = DefaultTrashRetentionDays
	}
	return &ProductivityService{
		wsRepo:        wsRepo,
		access:        access,
		kRepo:         kRepo,
		docRepo:       docRepo,
		repo:          repo,
		retentionDays: retentionDays,
	}
}

// WithQuotaChecker configura o validador de cota e status do workspace.
func (s *ProductivityService) WithQuotaChecker(quotas domain.QuotaChecker) *ProductivityService {
	s.quotas = quotas
	return s
}

// WithIndexer configura o publicador de indexação após restauração de documentos.
func (s *ProductivityService) WithIndexer(indexer domain.IndexingPublisher) *ProductivityService {
	s.indexer = indexer
	return s
}

// WithStorageDeleter configura remoção opcional de objetos binários ao excluir permanentemente.
func (s *ProductivityService) WithStorageDeleter(deleter StorageDeleter) *ProductivityService {
	s.storageDel = deleter
	return s
}

// RetentionDays retorna o prazo de retenção da Lixeira em dias.
func (s *ProductivityService) RetentionDays() int {
	return s.retentionDays
}

// ListFavorites lista documentos favoritos ativos do usuário no workspace.
func (s *ProductivityService) ListFavorites(ctx context.Context, userID, workspaceID string) ([]domain.FavoriteDocument, error) {
	if !IsValidUUID(userID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) {
		return nil, fmt.Errorf("%w: workspace_id inválido", domain.ErrValidation)
	}
	if _, err := s.wsRepo.GetMembership(ctx, workspaceID, userID); err != nil {
		return nil, err
	}
	return s.repo.ListFavorites(ctx, userID, workspaceID)
}

// AddFavorite fixa um documento ativo como favorito do usuário no workspace (idempotente).
func (s *ProductivityService) AddFavorite(ctx context.Context, userID, workspaceID, documentID string) error {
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
	if _, err := s.access.ResolveNotebookAccess(ctx, workspaceID, userID, doc.NotebookID); err != nil {
		return err
	}
	return s.repo.AddFavorite(ctx, userID, workspaceID, documentID)
}

// RemoveFavorite desfixa um documento dos favoritos do usuário no workspace.
func (s *ProductivityService) RemoveFavorite(ctx context.Context, userID, workspaceID, documentID string) error {
	if !IsValidUUID(userID) {
		return fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) || !IsValidUUID(documentID) {
		return fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}
	if _, err := s.wsRepo.GetMembership(ctx, workspaceID, userID); err != nil {
		return err
	}
	return s.repo.RemoveFavorite(ctx, userID, workspaceID, documentID)
}

// RecordRecentAccess registra um acesso recente validando permissão de leitura no documento.
func (s *ProductivityService) RecordRecentAccess(ctx context.Context, userID, workspaceID, documentID string) error {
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
	if _, err := s.access.ResolveNotebookAccess(ctx, workspaceID, userID, doc.NotebookID); err != nil {
		return err
	}
	return s.repo.RecordRecentAccess(ctx, userID, workspaceID, documentID)
}

// RecordRecentAccessBestEffort registra acesso recente sem interromper a leitura em caso de falha transitória.
func (s *ProductivityService) RecordRecentAccessBestEffort(ctx context.Context, userID, workspaceID, documentID string) {
	if s == nil || s.repo == nil || !IsValidUUID(userID) || !IsValidUUID(workspaceID) || !IsValidUUID(documentID) {
		return
	}
	_ = s.repo.RecordRecentAccess(ctx, userID, workspaceID, documentID)
}

// ListRecents lista até `limit` (padrão 10, máx 20) documentos recentes ativos do usuário no workspace.
func (s *ProductivityService) ListRecents(ctx context.Context, userID, workspaceID string, limit int) ([]domain.RecentDocument, error) {
	if !IsValidUUID(userID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) {
		return nil, fmt.Errorf("%w: workspace_id inválido", domain.ErrValidation)
	}
	if _, err := s.wsRepo.GetMembership(ctx, workspaceID, userID); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = DefaultRecentsLimit
	}
	if limit > MaxRecentsLimit {
		limit = MaxRecentsLimit
	}
	return s.repo.ListRecents(ctx, userID, workspaceID, limit)
}

// ListTrash lista os documentos na Lixeira dentro da janela de retenção do workspace.
func (s *ProductivityService) ListTrash(ctx context.Context, userID, workspaceID string) (*domain.TrashListResult, error) {
	if !IsValidUUID(userID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) {
		return nil, fmt.Errorf("%w: workspace_id inválido", domain.ErrValidation)
	}
	if _, err := s.wsRepo.GetMembership(ctx, workspaceID, userID); err != nil {
		return nil, err
	}
	items, err := s.repo.ListTrash(ctx, workspaceID, s.retentionDays)
	if err != nil {
		return nil, err
	}
	return &domain.TrashListResult{
		RetentionDays: s.retentionDays,
		Items:         items,
	}, nil
}

// RestoreTrashDocument restaura um documento da Lixeira validando status ativo, permissão de escrita e cota.
func (s *ProductivityService) RestoreTrashDocument(ctx context.Context, userID, workspaceID, documentID string) (*domain.Document, error) {
	if !IsValidUUID(userID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) || !IsValidUUID(documentID) {
		return nil, fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}

	trashed, err := s.repo.GetTrashedDocument(ctx, workspaceID, documentID)
	if err != nil {
		return nil, err
	}

	fallbackNotebookID, err := s.ensureTrashWriteAccess(ctx, userID, workspaceID, trashed.NotebookID, true)
	if err != nil {
		return nil, err
	}

	// Valida status ativo do workspace (bloqueando suspenso com 403) e cota de documentos (bloqueando com 403).
	if s.quotas != nil {
		if err := s.quotas.CheckWriteQuota(ctx, workspaceID, 1, 0); err != nil {
			return nil, err
		}
	}

	restored, err := s.repo.RestoreTrashedDocument(ctx, workspaceID, documentID, fallbackNotebookID)
	if err != nil {
		return nil, err
	}

	// Reconcilia backlinks pendentes e ressincroniza os links de saída do documento restaurado.
	s.SyncDocumentBacklinksBestEffort(ctx, restored.WorkspaceID, restored.ID, restored.Title, restored.Content)

	if s.indexer != nil {
		_ = s.indexer.PublishIndexingJob(ctx, domain.IndexingJobMessage{
			DocumentID:    restored.ID,
			WorkspaceID:   restored.WorkspaceID,
			NotebookID:    restored.NotebookID,
			VersionNumber: restored.CurrentVersion,
			Title:         restored.Title,
			Content:       restored.Content,
		})
	}

	return restored, nil
}

// HardDeleteTrashDocument remove permanentemente um documento já na Lixeira e limpa anexos no storage.
func (s *ProductivityService) HardDeleteTrashDocument(ctx context.Context, userID, workspaceID, documentID string) error {
	if !IsValidUUID(userID) {
		return fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) || !IsValidUUID(documentID) {
		return fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}

	trashed, err := s.repo.GetTrashedDocument(ctx, workspaceID, documentID)
	if err != nil {
		return err
	}

	if _, err := s.ensureTrashWriteAccess(ctx, userID, workspaceID, trashed.NotebookID, false); err != nil {
		return err
	}

	storageKeys, err := s.repo.HardDeleteTrashedDocument(ctx, workspaceID, documentID)
	if err != nil {
		return err
	}

	s.cleanupStorageKeysBestEffort(ctx, storageKeys)
	return nil
}

// PurgeExpiredTrash expurga todos os documentos na Lixeira que ultrapassaram o prazo de retenção.
func (s *ProductivityService) PurgeExpiredTrash(ctx context.Context) (int64, error) {
	if s == nil || s.repo == nil {
		return 0, nil
	}
	count, storageKeys, err := s.repo.PurgeExpiredTrash(ctx, s.retentionDays)
	if err != nil {
		return 0, err
	}
	s.cleanupStorageKeysBestEffort(ctx, storageKeys)
	return count, nil
}

// SyncDocumentBacklinksBestEffort extrai [[Título]] do conteúdo, atualiza document_links e reconcilia pendências.
func (s *ProductivityService) SyncDocumentBacklinksBestEffort(ctx context.Context, workspaceID, documentID, title, content string) {
	if s == nil || s.repo == nil || !IsValidUUID(workspaceID) || !IsValidUUID(documentID) {
		return
	}
	targets := ExtractWikiLinks(content)
	_ = s.repo.SyncDocumentLinks(ctx, workspaceID, documentID, targets)
	if strings.TrimSpace(title) != "" {
		_ = s.repo.ReconcilePendingBacklinks(ctx, workspaceID, documentID, title)
	}
}

// GetDocumentBacklinks retorna backlinks recebidos e links de saída de um documento ativo.
func (s *ProductivityService) GetDocumentBacklinks(ctx context.Context, userID, workspaceID, documentID string) (*domain.DocumentBacklinksResult, error) {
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
	return s.repo.GetDocumentBacklinks(ctx, workspaceID, documentID)
}

func (s *ProductivityService) ensureTrashWriteAccess(ctx context.Context, userID, workspaceID, notebookID string, requireFallback bool) (string, error) {
	effectiveAccess, err := s.access.ResolveNotebookAccess(ctx, workspaceID, userID, notebookID)
	if err == nil {
		if !domain.HasWriteAccess(effectiveAccess) {
			return "", fmt.Errorf("%w: permissão Leitura e Edição necessária para gerenciar itens da Lixeira", domain.ErrForbidden)
		}
		return "", nil
	}

	// Se o caderno original foi removido (ErrNotFound), valida permissão de escrita no workspace
	// e seleciona o primeiro caderno disponível como fallback quando for restauração.
	if !errors.Is(err, domain.ErrNotFound) {
		return "", err
	}

	member, memErr := s.wsRepo.GetMembership(ctx, workspaceID, userID)
	if memErr != nil {
		return "", memErr
	}
	if member.Role != domain.RoleAdministrator {
		return "", fmt.Errorf("%w: apenas Administrador pode gerenciar itens órfãos da Lixeira", domain.ErrForbidden)
	}
	if !requireFallback {
		return "", nil
	}
	if s.kRepo == nil {
		return "", fmt.Errorf("%w: caderno original não encontrado e nenhum caderno alternativo disponível", domain.ErrConflict)
	}
	notebooks, listErr := s.kRepo.ListNotebooks(ctx, workspaceID, "")
	if listErr != nil {
		return "", listErr
	}
	if len(notebooks) == 0 {
		return "", fmt.Errorf("%w: não há cadernos disponíveis neste workspace para restaurar a nota", domain.ErrConflict)
	}
	return notebooks[0].ID, nil
}

func (s *ProductivityService) cleanupStorageKeysBestEffort(ctx context.Context, storageKeys []string) {
	if s.storageDel == nil || len(storageKeys) == 0 {
		return
	}
	for _, key := range storageKeys {
		if strings.TrimSpace(key) == "" {
			continue
		}
		_ = s.storageDel.Delete(ctx, key)
	}
}
