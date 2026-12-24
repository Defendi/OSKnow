package application

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/osknow/osknow/services/core/internal/domain"
	"github.com/osknow/osknow/services/shared/storage"
)

const (
	// MaxExportSelectionDocuments limita o número máximo de documentos em uma exportação por seleção.
	MaxExportSelectionDocuments = 500
	// MaxExportAttachmentBytes limita o tamanho máximo lido por anexo durante a exportação.
	MaxExportAttachmentBytes int64 = 25 << 20 // 25 MiB
)

// ExportService orquestra a exportação multi-escopo nos formatos Markdown, ZIP, PDF e OneNote.
type ExportService struct {
	wsRepo   domain.WorkspaceRepository
	access   NotebookAccessResolver
	kRepo    domain.KnowledgeRepository
	docRepo  domain.DocumentRepository
	attRepo  domain.AttachmentRepository
	storage  storage.StorageAdapter
	renderer domain.ExportRenderer
	nowFn    func() time.Time
}

// NewExportService instancia o serviço de exportação multi-escopo.
func NewExportService(
	wsRepo domain.WorkspaceRepository,
	access NotebookAccessResolver,
	kRepo domain.KnowledgeRepository,
	docRepo domain.DocumentRepository,
	attRepo domain.AttachmentRepository,
	storageAdapter storage.StorageAdapter,
	renderer domain.ExportRenderer,
) *ExportService {
	return &ExportService{
		wsRepo:   wsRepo,
		access:   access,
		kRepo:    kRepo,
		docRepo:  docRepo,
		attRepo:  attRepo,
		storage:  storageAdapter,
		renderer: renderer,
		nowFn:    func() time.Time { return time.Now().UTC() },
	}
}

// Export executa a exportação multi-escopo validando permissões de leitura, isolamento multi-tenant e exclusão da Lixeira.
func (s *ExportService) Export(ctx context.Context, userID, workspaceID string, req domain.ExportRequest) (*domain.ExportResult, error) {
	if !IsValidUUID(userID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) {
		return nil, fmt.Errorf("%w: workspace_id inválido", domain.ErrValidation)
	}

	ws, err := s.wsRepo.GetWorkspaceForMember(ctx, workspaceID, userID)
	if err != nil {
		return nil, err
	}

	scope := strings.ToLower(strings.TrimSpace(req.Scope))
	if scope == domain.ExportScopeDocuments {
		scope = domain.ExportScopeSelection
	}
	format := strings.ToLower(strings.TrimSpace(req.Format))

	switch format {
	case domain.ExportFormatMarkdown, domain.ExportFormatZip, domain.ExportFormatPDF, domain.ExportFormatOneNote:
	default:
		return nil, fmt.Errorf("%w: formato de exportação inválido (use markdown, zip, pdf ou onenote)", domain.ErrValidation)
	}

	collections, err := s.kRepo.ListCollections(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	colByID := make(map[string]string, len(collections))
	for _, c := range collections {
		colByID[c.ID] = c.Name
	}

	notebooks, err := s.kRepo.ListNotebooks(ctx, workspaceID, "")
	if err != nil {
		return nil, err
	}
	nbByID := make(map[string]domain.Notebook, len(notebooks))
	for _, nb := range notebooks {
		nbByID[nb.ID] = nb
	}

	var docs []domain.Document
	switch scope {
	case domain.ExportScopeDocument:
		if !IsValidUUID(req.DocumentID) {
			return nil, fmt.Errorf("%w: document_id é obrigatório para escopo document", domain.ErrValidation)
		}
		doc, getErr := s.docRepo.GetDocument(ctx, workspaceID, req.DocumentID)
		if getErr != nil {
			return nil, getErr
		}
		if doc.DeletedAt != nil {
			return nil, fmt.Errorf("%w: documento está na Lixeira e não pode ser exportado", domain.ErrValidation)
		}
		if _, accErr := s.access.ResolveNotebookAccess(ctx, workspaceID, userID, doc.NotebookID); accErr != nil {
			return nil, accErr
		}
		docs = []domain.Document{*doc}

	case domain.ExportScopeSelection:
		if len(req.DocumentIDs) == 0 {
			return nil, fmt.Errorf("%w: document_ids deve conter ao menos 1 documento", domain.ErrValidation)
		}
		if len(req.DocumentIDs) > MaxExportSelectionDocuments {
			return nil, fmt.Errorf("%w: máximo de %d documentos por exportação", domain.ErrValidation, MaxExportSelectionDocuments)
		}
		seen := make(map[string]struct{}, len(req.DocumentIDs))
		for _, rawID := range req.DocumentIDs {
			docID := strings.TrimSpace(rawID)
			if !IsValidUUID(docID) {
				return nil, fmt.Errorf("%w: document_id inválido na seleção", domain.ErrValidation)
			}
			if _, dup := seen[docID]; dup {
				continue
			}
			seen[docID] = struct{}{}

			doc, getErr := s.docRepo.GetDocument(ctx, workspaceID, docID)
			if getErr != nil {
				if errors.Is(getErr, domain.ErrNotFound) {
					return nil, fmt.Errorf("%w: documento não encontrado no workspace", domain.ErrForbidden)
				}
				return nil, getErr
			}
			if doc.DeletedAt != nil {
				continue
			}
			if _, accErr := s.access.ResolveNotebookAccess(ctx, workspaceID, userID, doc.NotebookID); accErr != nil {
				return nil, accErr
			}
			docs = append(docs, *doc)
		}

	case domain.ExportScopeNotebook:
		if !IsValidUUID(req.NotebookID) {
			return nil, fmt.Errorf("%w: notebook_id é obrigatório para escopo notebook", domain.ErrValidation)
		}
		if _, exists := nbByID[req.NotebookID]; !exists {
			return nil, domain.ErrNotFound
		}
		if _, accErr := s.access.ResolveNotebookAccess(ctx, workspaceID, userID, req.NotebookID); accErr != nil {
			return nil, accErr
		}
		listed, listErr := s.docRepo.ListDocumentsByNotebook(ctx, workspaceID, req.NotebookID)
		if listErr != nil {
			return nil, listErr
		}
		for _, doc := range listed {
			if doc.DeletedAt == nil {
				docs = append(docs, doc)
			}
		}

	case domain.ExportScopeWorkspace:
		for _, nb := range notebooks {
			if _, accErr := s.access.ResolveNotebookAccess(ctx, workspaceID, userID, nb.ID); accErr != nil {
				if errors.Is(accErr, domain.ErrForbidden) {
					continue
				}
				return nil, accErr
			}
			listed, listErr := s.docRepo.ListDocumentsByNotebook(ctx, workspaceID, nb.ID)
			if listErr != nil {
				return nil, listErr
			}
			for _, doc := range listed {
				if doc.DeletedAt == nil {
					docs = append(docs, doc)
				}
			}
		}

	default:
		return nil, fmt.Errorf("%w: escopo de exportação inválido (use document, selection, notebook ou workspace)", domain.ErrValidation)
	}

	if len(docs) == 0 {
		return nil, fmt.Errorf("%w: nenhum documento ativo encontrado para exportação", domain.ErrValidation)
	}

	items := make([]domain.ExportDocumentItem, 0, len(docs))
	for _, doc := range docs {
		nb := nbByID[doc.NotebookID]
		colName := colByID[nb.CollectionID]
		if strings.TrimSpace(colName) == "" {
			colName = "Geral"
		}
		nbName := nb.Name
		if strings.TrimSpace(nbName) == "" {
			nbName = "Caderno"
		}

		attachments := s.loadDocumentAttachments(ctx, workspaceID, doc.ID, format)
		items = append(items, domain.ExportDocumentItem{
			Document:       doc,
			CollectionName: colName,
			NotebookName:   nbName,
			Attachments:    attachments,
		})
	}

	bundle := &domain.ExportDocumentBundle{
		WorkspaceName: ws.Name,
		Scope:         scope,
		GeneratedAt:   s.nowFn(),
		Items:         items,
	}

	if s.renderer == nil {
		return nil, errors.New("export renderer não configurado")
	}

	switch format {
	case domain.ExportFormatMarkdown:
		return s.renderer.RenderMarkdown(bundle, false)
	case domain.ExportFormatZip:
		return s.renderer.RenderMarkdown(bundle, true)
	case domain.ExportFormatPDF:
		return s.renderer.RenderPDF(bundle)
	case domain.ExportFormatOneNote:
		return s.renderer.RenderOneNote(bundle)
	default:
		return nil, fmt.Errorf("%w: formato não suportado", domain.ErrValidation)
	}
}

func (s *ExportService) loadDocumentAttachments(ctx context.Context, workspaceID, documentID, format string) []domain.ExportAttachmentData {
	if format == domain.ExportFormatPDF || s.attRepo == nil || s.storage == nil {
		return nil
	}
	attMetas, err := s.attRepo.ListAttachments(ctx, workspaceID, documentID)
	if err != nil || len(attMetas) == 0 {
		return nil
	}

	result := make([]domain.ExportAttachmentData, 0, len(attMetas))
	for _, meta := range attMetas {
		rc, _, getErr := s.storage.Get(ctx, meta.StorageKey)
		if getErr != nil {
			continue
		}
		raw, readErr := io.ReadAll(io.LimitReader(rc, MaxExportAttachmentBytes))
		_ = rc.Close()
		if readErr != nil || len(raw) == 0 {
			continue
		}
		result = append(result, domain.ExportAttachmentData{
			ID:          meta.ID,
			Filename:    meta.Filename,
			ContentType: meta.ContentType,
			Data:        raw,
		})
	}
	return result
}
