package application

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/osknow/osknow/services/core/internal/domain"
	"github.com/osknow/osknow/services/shared/storage"
)

// LibraryService implementa movimentação, relacionamentos cruzados, diff, restauração e download de originais.
type LibraryService struct {
	access  NotebookAccessResolver
	docRepo domain.DocumentRepository
	libRepo domain.LibraryRepository
	storage storage.StorageAdapter
	indexer domain.IndexingPublisher
	quotas  domain.QuotaChecker
}

// WithQuotaChecker configura o validador de quotas multi-tenant.
func (s *LibraryService) WithQuotaChecker(quotas domain.QuotaChecker) *LibraryService {
	s.quotas = quotas
	return s
}

// NewLibraryService instancia o serviço avançado da OSKnow Library.
func NewLibraryService(
	access NotebookAccessResolver,
	docRepo domain.DocumentRepository,
	libRepo domain.LibraryRepository,
	storageAdapter storage.StorageAdapter,
	indexer domain.IndexingPublisher,
) *LibraryService {
	return &LibraryService{
		access:  access,
		docRepo: docRepo,
		libRepo: libRepo,
		storage: storageAdapter,
		indexer: indexer,
	}
}

// MoveDocuments move um ou mais documentos para outro caderno do mesmo workspace preservando histórico.
func (s *LibraryService) MoveDocuments(
	ctx context.Context,
	userID, workspaceID string,
	documentIDs []string,
	targetNotebookID string,
	correlationID string,
) (*domain.MoveDocumentsResult, error) {
	if !IsValidUUID(userID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) || !IsValidUUID(targetNotebookID) {
		return nil, fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}

	uniqueIDs := normalizeStringSlice(documentIDs)
	if len(uniqueIDs) == 0 {
		return nil, fmt.Errorf("%w: informe ao menos um document_id", domain.ErrValidation)
	}
	for _, id := range uniqueIDs {
		if !IsValidUUID(id) {
			return nil, fmt.Errorf("%w: document_id inválido (%s)", domain.ErrValidation, id)
		}
	}

	// Exige Leitura e Edição no caderno de destino (também bloqueia cross-tenant).
	targetAccess, err := s.access.ResolveNotebookAccess(ctx, workspaceID, userID, targetNotebookID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, fmt.Errorf("%w: caderno de destino não pertence ao workspace", domain.ErrForbidden)
		}
		return nil, err
	}
	if !domain.HasWriteAccess(targetAccess) {
		return nil, fmt.Errorf("%w: permissão Leitura e Edição necessária no caderno de destino", domain.ErrForbidden)
	}

	// Exige Leitura e Edição no caderno de origem de cada documento.
	checkedSourceNotebooks := make(map[string]bool)
	for _, docID := range uniqueIDs {
		doc, err := s.docRepo.GetDocument(ctx, workspaceID, docID)
		if err != nil {
			return nil, err
		}
		if !checkedSourceNotebooks[doc.NotebookID] {
			srcAccess, err := s.access.ResolveNotebookAccess(ctx, workspaceID, userID, doc.NotebookID)
			if err != nil {
				return nil, err
			}
			if !domain.HasWriteAccess(srcAccess) {
				return nil, fmt.Errorf("%w: permissão Leitura e Edição necessária no caderno de origem", domain.ErrForbidden)
			}
			checkedSourceNotebooks[doc.NotebookID] = true
		}
	}

	moved, err := s.libRepo.MoveDocuments(ctx, workspaceID, uniqueIDs, targetNotebookID)
	if err != nil {
		return nil, err
	}

	for i := range moved {
		moved[i].EffectiveAccess = targetAccess
		s.publishIndexingBestEffort(ctx, moved[i], correlationID)
	}

	return &domain.MoveDocumentsResult{
		TargetNotebookID: targetNotebookID,
		MovedCount:       len(moved),
		Documents:        moved,
	}, nil
}

// DiffDocumentVersions calcula a comparação textual linha a linha entre duas versões do documento.
func (s *LibraryService) DiffDocumentVersions(
	ctx context.Context,
	userID, workspaceID, documentID string,
	fromVersion, toVersion int,
) (*domain.DocumentDiffResult, error) {
	if !IsValidUUID(userID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) || !IsValidUUID(documentID) {
		return nil, fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}
	if fromVersion < 1 || toVersion < 1 {
		return nil, fmt.Errorf("%w: versões from e to devem ser >= 1", domain.ErrValidation)
	}

	doc, err := s.docRepo.GetDocument(ctx, workspaceID, documentID)
	if err != nil {
		return nil, err
	}
	if _, err := s.access.ResolveNotebookAccess(ctx, workspaceID, userID, doc.NotebookID); err != nil {
		return nil, err
	}

	vFrom, err := s.docRepo.GetDocumentVersion(ctx, workspaceID, documentID, fromVersion)
	if err != nil {
		return nil, err
	}
	vTo, err := s.docRepo.GetDocumentVersion(ctx, workspaceID, documentID, toVersion)
	if err != nil {
		return nil, err
	}

	lines, summary := computeLineDiff(vFrom.Content, vTo.Content)
	return &domain.DocumentDiffResult{
		DocumentID:       documentID,
		FromVersion:      fromVersion,
		ToVersion:        toVersion,
		FromTitle:        vFrom.Title,
		ToTitle:          vTo.Title,
		TitleChanged:     vFrom.Title != vTo.Title,
		FromCreatedAt:    vFrom.CreatedAt,
		ToCreatedAt:      vTo.CreatedAt,
		FromOrigin:       vFrom.Origin,
		ToOrigin:         vTo.Origin,
		FromAuthorUserID: vFrom.AuthorUserID,
		ToAuthorUserID:   vTo.AuthorUserID,
		Summary:          summary,
		Lines:            lines,
	}, nil
}

// RestoreDocumentVersion restaura uma versão anterior criando uma nova versão sequencial vN+1.
func (s *LibraryService) RestoreDocumentVersion(
	ctx context.Context,
	userID, workspaceID, documentID string,
	targetVersion int,
	correlationID string,
) (*domain.RestoreDocumentResult, error) {
	if !IsValidUUID(userID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) || !IsValidUUID(documentID) {
		return nil, fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}
	if targetVersion < 1 {
		return nil, fmt.Errorf("%w: número de versão alvo inválido", domain.ErrValidation)
	}

	doc, err := s.docRepo.GetDocument(ctx, workspaceID, documentID)
	if err != nil {
		return nil, err
	}
	access, err := s.access.ResolveNotebookAccess(ctx, workspaceID, userID, doc.NotebookID)
	if err != nil {
		return nil, err
	}
	if !domain.HasWriteAccess(access) {
		return nil, fmt.Errorf("%w: permissão Leitura e Edição necessária para restaurar versão", domain.ErrForbidden)
	}
	if s.quotas != nil {
		targetVer, err := s.docRepo.GetDocumentVersion(ctx, workspaceID, documentID, targetVersion)
		if err != nil {
			return nil, err
		}
		if err := s.quotas.CheckWriteQuota(ctx, workspaceID, 0, int64(len(targetVer.Content))); err != nil {
			return nil, err
		}
	}

	restored, err := s.libRepo.RestoreDocumentVersion(ctx, workspaceID, documentID, targetVersion, userID)
	if err != nil {
		return nil, err
	}
	restored.EffectiveAccess = access
	s.publishIndexingBestEffort(ctx, *restored, correlationID)

	return &domain.RestoreDocumentResult{
		Document:            *restored,
		RestoredFromVersion: targetVersion,
	}, nil
}

// CreateRelation cria um relacionamento cruzado entre dois documentos do mesmo workspace.
func (s *LibraryService) CreateRelation(
	ctx context.Context,
	userID, workspaceID, sourceDocID, targetDocID, relationType string,
) (*domain.DocumentRelation, error) {
	if !IsValidUUID(userID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) || !IsValidUUID(sourceDocID) || !IsValidUUID(targetDocID) {
		return nil, fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}
	if sourceDocID == targetDocID {
		return nil, fmt.Errorf("%w: não é permitido criar auto-relacionamento", domain.ErrValidation)
	}
	relType := strings.TrimSpace(relationType)
	if relType == "" {
		relType = "related"
	}
	if !domain.IsValidRelationType(relType) {
		return nil, fmt.Errorf("%w: relation_type inválido", domain.ErrValidation)
	}

	srcDoc, err := s.docRepo.GetDocument(ctx, workspaceID, sourceDocID)
	if err != nil {
		return nil, err
	}
	srcAccess, err := s.access.ResolveNotebookAccess(ctx, workspaceID, userID, srcDoc.NotebookID)
	if err != nil {
		return nil, err
	}
	if !domain.HasWriteAccess(srcAccess) {
		return nil, fmt.Errorf("%w: permissão Leitura e Edição necessária no documento de origem", domain.ErrForbidden)
	}

	// Garante que targetDoc pertence ao mesmo workspace e é legível pelo solicitante.
	targetDoc, err := s.docRepo.GetDocument(ctx, workspaceID, targetDocID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, fmt.Errorf("%w: documento destino não pertence ao workspace", domain.ErrForbidden)
		}
		return nil, err
	}
	if _, err := s.access.ResolveNotebookAccess(ctx, workspaceID, userID, targetDoc.NotebookID); err != nil {
		return nil, err
	}

	return s.libRepo.CreateRelation(ctx, domain.CreateRelationParams{
		WorkspaceID:      workspaceID,
		SourceDocumentID: sourceDocID,
		TargetDocumentID: targetDocID,
		RelationType:     relType,
		CreatedByUserID:  userID,
	})
}

// ListRelations lista relacionamentos de um documento filtrando estritamente pela permissão de leitura (Zero Leakage).
func (s *LibraryService) ListRelations(ctx context.Context, userID, workspaceID, documentID string) ([]domain.DocumentRelation, error) {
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

	relations, err := s.libRepo.ListRelations(ctx, workspaceID, documentID)
	if err != nil {
		return nil, err
	}

	filtered := make([]domain.DocumentRelation, 0, len(relations))
	checkedNotebooks := make(map[string]bool)
	for _, rel := range relations {
		allowed, seen := checkedNotebooks[rel.RelatedNotebookID]
		if !seen {
			_, accessErr := s.access.ResolveNotebookAccess(ctx, workspaceID, userID, rel.RelatedNotebookID)
			allowed = accessErr == nil
			checkedNotebooks[rel.RelatedNotebookID] = allowed
		}
		if allowed {
			filtered = append(filtered, rel)
		}
	}
	return filtered, nil
}

// DeleteRelation remove um relacionamento entre documentos do workspace.
func (s *LibraryService) DeleteRelation(ctx context.Context, userID, workspaceID, documentID, relationID string) error {
	if !IsValidUUID(userID) {
		return fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) || !IsValidUUID(documentID) || !IsValidUUID(relationID) {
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
		return fmt.Errorf("%w: permissão Leitura e Edição necessária para remover relacionamento", domain.ErrForbidden)
	}

	return s.libRepo.DeleteRelation(ctx, workspaceID, documentID, relationID)
}

// DownloadOriginal abre o stream do arquivo original associado ao documento no StorageAdapter.
func (s *LibraryService) DownloadOriginal(ctx context.Context, userID, workspaceID, documentID string) (io.ReadCloser, *domain.DocumentOriginalInfo, error) {
	if !IsValidUUID(userID) {
		return nil, nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) || !IsValidUUID(documentID) {
		return nil, nil, fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}

	doc, err := s.docRepo.GetDocument(ctx, workspaceID, documentID)
	if err != nil {
		return nil, nil, err
	}
	if _, err := s.access.ResolveNotebookAccess(ctx, workspaceID, userID, doc.NotebookID); err != nil {
		return nil, nil, err
	}

	info, err := s.libRepo.GetDocumentOriginalInfo(ctx, workspaceID, documentID)
	if err != nil {
		return nil, nil, err
	}
	if s.storage == nil {
		return nil, nil, domain.ErrNotFound
	}

	rc, _, err := s.storage.Get(ctx, info.StorageKey)
	if err != nil {
		if errors.Is(err, storage.ErrObjectNotFound) {
			return nil, nil, domain.ErrNotFound
		}
		return nil, nil, err
	}
	return rc, info, nil
}

func (s *LibraryService) publishIndexingBestEffort(ctx context.Context, doc domain.Document, correlationID string) {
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
		CorrelationID: correlationID,
	})
}

const maxLCSMatrixCells = 2_000_000

func computeLineDiff(fromText, toText string) ([]domain.DiffLine, domain.DiffSummary) {
	fromLines := splitNormalizedLines(fromText)
	toLines := splitNormalizedLines(toText)

	n, m := len(fromLines), len(toLines)
	prefixLen := 0
	for prefixLen < n && prefixLen < m && fromLines[prefixLen] == toLines[prefixLen] {
		prefixLen++
	}

	suffixLen := 0
	for suffixLen < (n-prefixLen) && suffixLen < (m-prefixLen) &&
		fromLines[n-1-suffixLen] == toLines[m-1-suffixLen] {
		suffixLen++
	}

	midFrom := fromLines[prefixLen : n-suffixLen]
	midTo := toLines[prefixLen : m-suffixLen]

	result := make([]domain.DiffLine, 0, n+m)
	var summary domain.DiffSummary

	// Prefixo comum
	for idx := 0; idx < prefixLen; idx++ {
		lf, lt := idx+1, idx+1
		result = append(result, domain.DiffLine{
			Type:           "context",
			LineNumberFrom: &lf,
			LineNumberTo:   &lt,
			Content:        fromLines[idx],
		})
		summary.Unchanged++
	}

	mn, mm := len(midFrom), len(midTo)
	if int64(mn)*int64(mm) > maxLCSMatrixCells {
		// Guarda de complexidade para documentos muito extensos: emite blocos sem alocar matriz quadrática.
		for i := 0; i < mn; i++ {
			lf := prefixLen + i + 1
			result = append(result, domain.DiffLine{
				Type:           "removed",
				LineNumberFrom: &lf,
				Content:        midFrom[i],
			})
			summary.Removed++
		}
		for j := 0; j < mm; j++ {
			lt := prefixLen + j + 1
			result = append(result, domain.DiffLine{
				Type:         "added",
				LineNumberTo: &lt,
				Content:      midTo[j],
			})
			summary.Added++
		}
	} else if mn > 0 || mm > 0 {
		dp := make([][]int, mn+1)
		for i := range dp {
			dp[i] = make([]int, mm+1)
		}
		for i := mn - 1; i >= 0; i-- {
			for j := mm - 1; j >= 0; j-- {
				if midFrom[i] == midTo[j] {
					dp[i][j] = dp[i+1][j+1] + 1
				} else if dp[i+1][j] >= dp[i][j+1] {
					dp[i][j] = dp[i+1][j]
				} else {
					dp[i][j] = dp[i][j+1]
				}
			}
		}

		i, j := 0, 0
		for i < mn || j < mm {
			if i < mn && j < mm && midFrom[i] == midTo[j] {
				lf, lt := prefixLen+i+1, prefixLen+j+1
				result = append(result, domain.DiffLine{
					Type:           "context",
					LineNumberFrom: &lf,
					LineNumberTo:   &lt,
					Content:        midFrom[i],
				})
				summary.Unchanged++
				i++
				j++
			} else if j < mm && (i == mn || dp[i][j+1] >= dp[i+1][j]) {
				lt := prefixLen + j + 1
				result = append(result, domain.DiffLine{
					Type:         "added",
					LineNumberTo: &lt,
					Content:      midTo[j],
				})
				summary.Added++
				j++
			} else {
				lf := prefixLen + i + 1
				result = append(result, domain.DiffLine{
					Type:           "removed",
					LineNumberFrom: &lf,
					Content:        midFrom[i],
				})
				summary.Removed++
				i++
			}
		}
	}

	// Sufixo comum
	for sIdx := 0; sIdx < suffixLen; sIdx++ {
		fromIdx := n - suffixLen + sIdx
		toIdx := m - suffixLen + sIdx
		lf, lt := fromIdx+1, toIdx+1
		result = append(result, domain.DiffLine{
			Type:           "context",
			LineNumberFrom: &lf,
			LineNumberTo:   &lt,
			Content:        fromLines[fromIdx],
		})
		summary.Unchanged++
	}

	return result, summary
}

func splitNormalizedLines(text string) []string {
	if text == "" {
		return nil
	}
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	return strings.Split(normalized, "\n")
}

// CleanupImportArtifacts remove de forma idempotente o arquivo original, derivados processados e,
// opcionalmente, o documento gerado no banco de dados.
func (s *LibraryService) CleanupImportArtifacts(ctx context.Context, req domain.ImportCleanupRequest) (*domain.ImportCleanupResult, error) {
	wsID := strings.TrimSpace(req.WorkspaceID)
	jobID := strings.TrimSpace(req.JobID)
	docID := strings.TrimSpace(req.DocumentID)
	storageKey := strings.TrimSpace(req.StorageKey)

	if !IsValidUUID(wsID) {
		return nil, fmt.Errorf("%w: workspace_id inválido", domain.ErrValidation)
	}
	if !IsValidUUID(jobID) {
		return nil, fmt.Errorf("%w: job_id inválido", domain.ErrValidation)
	}
	if docID != "" && !IsValidUUID(docID) {
		return nil, fmt.Errorf("%w: document_id inválido", domain.ErrValidation)
	}

	deletable, ok := s.storage.(storage.DeletableStorageAdapter)
	if !ok {
		return nil, errors.New("adaptador de storage não suporta remoção de artefatos")
	}

	if storageKey != "" {
		if !strings.HasPrefix(storageKey, wsID+"/") {
			return nil, fmt.Errorf("%w: storage_key não pertence ao workspace informado", domain.ErrValidation)
		}
		if err := deletable.Delete(ctx, storageKey); err != nil {
			if errors.Is(err, storage.ErrInvalidStorageKey) {
				return nil, fmt.Errorf("%w: storage_key inválido", domain.ErrValidation)
			}
			return nil, fmt.Errorf("falha ao remover arquivo original da importação: %w", err)
		}
	}

	processedPrefix := wsID + "/processed/" + jobID
	if err := deletable.DeletePrefix(ctx, processedPrefix); err != nil {
		if errors.Is(err, storage.ErrInvalidStorageKey) {
			return nil, fmt.Errorf("%w: prefixo de artefatos inválido", domain.ErrValidation)
		}
		return nil, fmt.Errorf("falha ao remover artefatos processados da importação: %w", err)
	}

	documentDeleted := false
	if req.DeleteDocument && docID != "" {
		if hardDeleter, ok := s.docRepo.(domain.DocumentHardDeleter); ok {
			deleted, err := hardDeleter.HardDeleteDocument(ctx, wsID, docID)
			if err != nil {
				return nil, fmt.Errorf("falha ao excluir documento gerado: %w", err)
			}
			documentDeleted = deleted
		} else {
			if err := s.docRepo.SoftDeleteDocument(ctx, wsID, docID); err != nil {
				if !errors.Is(err, domain.ErrNotFound) {
					return nil, fmt.Errorf("falha ao excluir documento gerado: %w", err)
				}
			} else {
				documentDeleted = true
			}
		}
	}

	return &domain.ImportCleanupResult{
		StorageDeleted:  true,
		DocumentDeleted: documentDeleted,
	}, nil
}
