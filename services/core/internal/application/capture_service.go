package application

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/osknow/osknow/services/core/internal/domain"
	"github.com/osknow/osknow/services/shared/storage"
)

const DefaultMaxImportFileBytes int64 = 25 * 1024 * 1024 // 25 MiB

// ClipperCaptureInput representa o payload recebido do OSKnow Clipper.
type ClipperCaptureInput struct {
	WorkspaceID string
	NotebookID  string
	UserID      string
	Title       string
	Content     string
	Notes       string
	Tags        []string
	Categories  []string
	SourceURL   string
	Domain      string
	CapturedAt  string
	Mode        string
}

// ImportFileInput representa um arquivo enviado via multipart para importação.
type ImportFileInput struct {
	Filename    string
	ContentType string
	SizeBytes   int64
	Content     io.Reader
}

// BatchImportInput agrupa os arquivos e metadados de um upload em lote.
type BatchImportInput struct {
	WorkspaceID   string
	NotebookID    string
	UserID        string
	CorrelationID string
	Files         []ImportFileInput
}

// CaptureService implementa os casos de uso de captura web (Clipper) e importação em lote.
type CaptureService struct {
	access         NotebookAccessResolver
	captureRepo    domain.CaptureRepository
	storage        storage.StorageAdapter
	publisher      domain.JobPublisher
	indexer        domain.IndexingPublisher
	quotas         domain.QuotaChecker
	maxImportBytes int64
}

// NewCaptureService instancia o serviço de captura e ingestão.
func NewCaptureService(
	access NotebookAccessResolver,
	captureRepo domain.CaptureRepository,
	storageAdapter storage.StorageAdapter,
	publisher domain.JobPublisher,
	maxImportBytes int64,
) *CaptureService {
	if maxImportBytes <= 0 {
		maxImportBytes = DefaultMaxImportFileBytes
	}
	return &CaptureService{
		access:         access,
		captureRepo:    captureRepo,
		storage:        storageAdapter,
		publisher:      publisher,
		maxImportBytes: maxImportBytes,
	}
}

// WithIndexer configura o publicador de eventos de indexação assíncrona.
func (s *CaptureService) WithIndexer(indexer domain.IndexingPublisher) *CaptureService {
	s.indexer = indexer
	return s
}

// WithQuotaChecker configura o validador de quotas multi-tenant.
func (s *CaptureService) WithQuotaChecker(quotas domain.QuotaChecker) *CaptureService {
	s.quotas = quotas
	return s
}

// MaxImportBytes retorna o limite máximo configurado por arquivo.
func (s *CaptureService) MaxImportBytes() int64 {
	return s.maxImportBytes
}

// SubmitClipperCapture valida permissão, grava snapshot imutável e cria v1 ou vN+1 por source_url.
func (s *CaptureService) SubmitClipperCapture(ctx context.Context, input ClipperCaptureInput) (*domain.ClipperCaptureResult, error) {
	if !IsValidUUID(input.UserID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(input.WorkspaceID) || !IsValidUUID(input.NotebookID) {
		return nil, fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}

	trimmedTitle := strings.TrimSpace(input.Title)
	if trimmedTitle == "" || len([]rune(trimmedTitle)) > maxDocumentTitleLen {
		return nil, fmt.Errorf("%w: título da captura é obrigatório", domain.ErrValidation)
	}

	cleanURL, err := validateHTTPURL(input.SourceURL)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", domain.ErrValidation, err)
	}

	effectiveAccess, err := s.access.ResolveNotebookAccess(ctx, input.WorkspaceID, input.UserID, input.NotebookID)
	if err != nil {
		return nil, err
	}
	if !domain.HasWriteAccess(effectiveAccess) {
		return nil, fmt.Errorf("%w: permissão Leitura e Edição necessária no caderno de destino", domain.ErrForbidden)
	}
	if s.quotas != nil {
		if err := s.quotas.CheckWriteQuota(ctx, input.WorkspaceID, 1, int64(len(input.Content))); err != nil {
			return nil, err
		}
	}

	snapshotPayload, err := json.Marshal(map[string]any{
		"source_url":  cleanURL,
		"domain":      strings.TrimSpace(input.Domain),
		"captured_at": strings.TrimSpace(input.CapturedAt),
		"mode":        strings.TrimSpace(input.Mode),
		"title":       trimmedTitle,
		"content":     input.Content,
		"notes":       strings.TrimSpace(input.Notes),
		"tags":        normalizeStringSlice(input.Tags),
		"categories":  normalizeStringSlice(input.Categories),
	})
	if err != nil {
		return nil, fmt.Errorf("falha ao serializar snapshot da captura: %w", err)
	}
	sum := sha256.Sum256(snapshotPayload)
	shaHex := hex.EncodeToString(sum[:])

	stored, err := s.storage.PutImmutable(
		ctx,
		input.WorkspaceID,
		shaHex,
		shaHex,
		"application/json",
		bytes.NewReader(snapshotPayload),
	)
	if err != nil {
		return nil, fmt.Errorf("falha ao persistir snapshot imutável da captura: %w", err)
	}

	docContent := input.Content
	if trimmedNotes := strings.TrimSpace(input.Notes); trimmedNotes != "" {
		if strings.TrimSpace(docContent) != "" {
			docContent += "\n\n---\n\n**Notas:**\n" + trimmedNotes
		} else {
			docContent = trimmedNotes
		}
	}

	res, err := s.captureRepo.UpsertClipperCapture(ctx, domain.ClipperCaptureParams{
		WorkspaceID:  input.WorkspaceID,
		NotebookID:   input.NotebookID,
		AuthorUserID: input.UserID,
		Title:        trimmedTitle,
		Content:      docContent,
		SourceURL:    cleanURL,
		Origin:       "clipper",
		Categories:   normalizeStringSlice(input.Categories),
		Tags:         normalizeStringSlice(input.Tags),
	})
	if err != nil {
		return nil, err
	}
	res.Document.EffectiveAccess = effectiveAccess
	res.StorageKey = stored.StorageKey
	if s.indexer != nil {
		_ = s.indexer.PublishIndexingJob(ctx, domain.IndexingJobMessage{
			DocumentID:    res.Document.ID,
			WorkspaceID:   res.Document.WorkspaceID,
			NotebookID:    res.Document.NotebookID,
			VersionNumber: res.Document.CurrentVersion,
			Title:         res.Document.Title,
			Content:       res.Document.Content,
		})
	}
	return res, nil
}

// CreateBatchImport valida arquivos, grava originais no StorageAdapter, cria lote/jobs e publica no RabbitMQ.
func (s *CaptureService) CreateBatchImport(ctx context.Context, input BatchImportInput) (*domain.BatchImportResult, error) {
	if !IsValidUUID(input.UserID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(input.WorkspaceID) || !IsValidUUID(input.NotebookID) {
		return nil, fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}
	if len(input.Files) == 0 {
		return nil, fmt.Errorf("%w: ao menos um arquivo deve ser enviado", domain.ErrValidation)
	}

	effectiveAccess, err := s.access.ResolveNotebookAccess(ctx, input.WorkspaceID, input.UserID, input.NotebookID)
	if err != nil {
		return nil, err
	}
	if !domain.HasWriteAccess(effectiveAccess) {
		return nil, fmt.Errorf("%w: permissão Leitura e Edição necessária no caderno de destino", domain.ErrForbidden)
	}

	// Validação prévia fail-closed de todos os arquivos antes de persistir qualquer objeto.
	type preparedFile struct {
		filename    string
		contentType string
		ext         string
		data        []byte
		shaHex      string
	}
	prepared := make([]preparedFile, 0, len(input.Files))
	var totalBatchBytes int64

	for _, f := range input.Files {
		baseName := strings.TrimSpace(filepath.Base(f.Filename))
		if baseName == "" || baseName == "." || baseName == ".." {
			return nil, fmt.Errorf("%w: nome de arquivo inválido", domain.ErrValidation)
		}
		ext := strings.ToLower(filepath.Ext(baseName))
		if !domain.IsSupportedImportExtension(ext) {
			return nil, fmt.Errorf("%w: extensão não suportada (%s)", domain.ErrValidation, ext)
		}
		if f.SizeBytes > s.maxImportBytes {
			return nil, fmt.Errorf("%w: arquivo %q excede o limite de %d bytes", domain.ErrPayloadTooLarge, baseName, s.maxImportBytes)
		}
		if f.Content == nil {
			return nil, fmt.Errorf("%w: conteúdo do arquivo %q ausente", domain.ErrValidation, baseName)
		}

		limited := io.LimitReader(f.Content, s.maxImportBytes+1)
		rawBytes, err := io.ReadAll(limited)
		if err != nil {
			return nil, fmt.Errorf("falha ao ler arquivo enviado: %w", err)
		}
		if int64(len(rawBytes)) > s.maxImportBytes {
			return nil, fmt.Errorf("%w: arquivo %q excede o limite de %d bytes", domain.ErrPayloadTooLarge, baseName, s.maxImportBytes)
		}
		if len(rawBytes) == 0 {
			return nil, fmt.Errorf("%w: arquivo %q está vazio", domain.ErrValidation, baseName)
		}

		ct := strings.TrimSpace(f.ContentType)
		if ct == "" {
			ct = "application/octet-stream"
		}
		sum := sha256.Sum256(rawBytes)
		totalBatchBytes += int64(len(rawBytes))
		prepared = append(prepared, preparedFile{
			filename:    baseName,
			contentType: ct,
			ext:         ext,
			data:        rawBytes,
			shaHex:      hex.EncodeToString(sum[:]),
		})
	}

	if s.quotas != nil {
		if err := s.quotas.CheckWriteQuota(ctx, input.WorkspaceID, int64(len(prepared)), totalBatchBytes); err != nil {
			return nil, err
		}
	}

	jobParams := make([]domain.CreateImportJobParams, 0, len(prepared))
	for _, pf := range prepared {
		stored, err := s.storage.PutImmutable(
			ctx,
			input.WorkspaceID,
			pf.shaHex,
			pf.shaHex,
			pf.contentType,
			bytes.NewReader(pf.data),
		)
		if err != nil {
			return nil, fmt.Errorf("falha ao armazenar arquivo original %q: %w", pf.filename, err)
		}
		jobParams = append(jobParams, domain.CreateImportJobParams{
			WorkspaceID:   input.WorkspaceID,
			NotebookID:    input.NotebookID,
			Filename:      pf.filename,
			ContentType:   pf.contentType,
			Extension:     pf.ext,
			SizeBytes:     stored.SizeBytes,
			SHA256:        stored.SHA256,
			StorageKey:    stored.StorageKey,
			CorrelationID: input.CorrelationID,
		})
	}

	batch, jobs, err := s.captureRepo.CreateImportBatchAndJobs(ctx, domain.CreateImportBatchParams{
		WorkspaceID: input.WorkspaceID,
		NotebookID:  input.NotebookID,
		CreatedBy:   input.UserID,
		TotalItems:  len(jobParams),
	}, jobParams)
	if err != nil {
		return nil, err
	}

	for _, job := range jobs {
		msg := domain.IngestionJobMessage{
			JobID:         job.ID,
			BatchID:       batch.ID,
			WorkspaceID:   job.WorkspaceID,
			NotebookID:    job.NotebookID,
			UserID:        input.UserID,
			Filename:      job.Filename,
			ContentType:   job.ContentType,
			Extension:     job.Extension,
			SizeBytes:     job.SizeBytes,
			SHA256:        job.SHA256,
			StorageKey:    job.StorageKey,
			CorrelationID: input.CorrelationID,
		}
		if err := s.publisher.PublishIngestionJob(ctx, msg); err != nil {
			return nil, fmt.Errorf("falha ao enfileirar job de importação: %w", err)
		}
	}

	return &domain.BatchImportResult{
		Batch: *batch,
		Jobs:  jobs,
	}, nil
}

// ListImportBatches lista os lotes de importação do workspace acessíveis ao usuário (máx 50).
func (s *CaptureService) ListImportBatches(ctx context.Context, userID, workspaceID string) ([]domain.BatchImportResult, error) {
	if !IsValidUUID(userID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) {
		return nil, fmt.Errorf("%w: workspace_id inválido", domain.ErrValidation)
	}

	batches, err := s.captureRepo.ListImportBatches(ctx, workspaceID, 50)
	if err != nil {
		return nil, err
	}

	allowed := make([]domain.BatchImportResult, 0, len(batches))
	checkedNotebooks := make(map[string]bool)
	for _, item := range batches {
		ok, seen := checkedNotebooks[item.Batch.NotebookID]
		if !seen {
			_, accessErr := s.access.ResolveNotebookAccess(ctx, workspaceID, userID, item.Batch.NotebookID)
			if accessErr != nil {
				if strings.Contains(accessErr.Error(), domain.ErrForbidden.Error()) {
					// Se não for membro do workspace, falha imediatamente.
					return nil, accessErr
				}
				checkedNotebooks[item.Batch.NotebookID] = false
				continue
			}
			ok = true
			checkedNotebooks[item.Batch.NotebookID] = true
		}
		if ok {
			allowed = append(allowed, item)
		}
	}
	return allowed, nil
}

// GetImportBatch consulta o status de um lote de importação (exige acesso de leitura ao caderno).
func (s *CaptureService) GetImportBatch(ctx context.Context, userID, workspaceID, batchID string) (*domain.BatchImportResult, error) {
	if !IsValidUUID(userID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) || !IsValidUUID(batchID) {
		return nil, fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}

	batch, jobs, err := s.captureRepo.GetImportBatch(ctx, workspaceID, batchID)
	if err != nil {
		return nil, err
	}
	if _, err := s.access.ResolveNotebookAccess(ctx, workspaceID, userID, batch.NotebookID); err != nil {
		return nil, err
	}

	return &domain.BatchImportResult{
		Batch: *batch,
		Jobs:  jobs,
	}, nil
}

// RetryImportJob reenfileira de forma idempotente um job com status 'erro'.
func (s *CaptureService) RetryImportJob(ctx context.Context, userID, workspaceID, batchID, jobID, correlationID string) (*domain.RetryJobResult, error) {
	if !IsValidUUID(userID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) || !IsValidUUID(batchID) || !IsValidUUID(jobID) {
		return nil, fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}

	batch, _, err := s.captureRepo.GetImportBatch(ctx, workspaceID, batchID)
	if err != nil {
		return nil, err
	}

	effectiveAccess, err := s.access.ResolveNotebookAccess(ctx, workspaceID, userID, batch.NotebookID)
	if err != nil {
		return nil, err
	}
	if !domain.HasWriteAccess(effectiveAccess) {
		return nil, fmt.Errorf("%w: permissão Leitura e Edição necessária para reprocessar importação", domain.ErrForbidden)
	}

	res, err := s.captureRepo.RetryImportJob(ctx, workspaceID, batchID, jobID)
	if err != nil {
		return nil, err
	}

	if res.Requeued {
		corr := strings.TrimSpace(correlationID)
		if corr == "" {
			corr = res.Job.CorrelationID
		}
		if err := s.publisher.PublishIngestionJob(ctx, domain.IngestionJobMessage{
			JobID:         res.Job.ID,
			BatchID:       res.Job.BatchID,
			WorkspaceID:   res.Job.WorkspaceID,
			NotebookID:    res.Job.NotebookID,
			UserID:        userID,
			Filename:      res.Job.Filename,
			ContentType:   res.Job.ContentType,
			Extension:     res.Job.Extension,
			SizeBytes:     res.Job.SizeBytes,
			SHA256:        res.Job.SHA256,
			StorageKey:    res.Job.StorageKey,
			CorrelationID: corr,
		}); err != nil {
			return nil, fmt.Errorf("falha ao republicar job no RabbitMQ: %w", err)
		}
	}

	return res, nil
}

func validateHTTPURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("source_url é obrigatória")
	}
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("source_url deve usar http:// ou https:// com host válido")
	}
	return u.String(), nil
}
