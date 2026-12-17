package presentation

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/osknow/osknow/services/core/internal/application"
	"github.com/osknow/osknow/services/core/internal/domain"
)

// CaptureUseCases define os casos de uso de captura web e importação em lote.
type CaptureUseCases interface {
	MaxImportBytes() int64
	SubmitClipperCapture(ctx context.Context, input application.ClipperCaptureInput) (*domain.ClipperCaptureResult, error)
	CreateBatchImport(ctx context.Context, input application.BatchImportInput) (*domain.BatchImportResult, error)
	ListImportBatches(ctx context.Context, userID, workspaceID string) ([]domain.BatchImportResult, error)
	GetImportBatch(ctx context.Context, userID, workspaceID, batchID string) (*domain.BatchImportResult, error)
	RetryImportJob(ctx context.Context, userID, workspaceID, batchID, jobID, correlationID string) (*domain.RetryJobResult, error)
}

// CaptureHandler expõe os endpoints REST de captura do Clipper e upload de importações.
type CaptureHandler struct {
	service CaptureUseCases
	logger  *slog.Logger
}

// NewCaptureHandler instancia o handler HTTP de captura e importação.
func NewCaptureHandler(service CaptureUseCases, logger *slog.Logger) *CaptureHandler {
	return &CaptureHandler{
		service: service,
		logger:  logger,
	}
}

type clipperCaptureRequest struct {
	NotebookID string   `json:"notebook_id"`
	Title      string   `json:"title"`
	Content    string   `json:"content"`
	Notes      string   `json:"notes"`
	Tags       []string `json:"tags"`
	Categories []string `json:"categories"`
	SourceURL  string   `json:"source_url"`
	Domain     string   `json:"domain"`
	CapturedAt string   `json:"captured_at"`
	Mode       string   `json:"mode"`
}

// SubmitClipperCapture processa POST /api/v1/workspaces/{workspaceID}/clipper/captures.
func (h *CaptureHandler) SubmitClipperCapture(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")

	var req clipperCaptureRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}

	res, err := h.service.SubmitClipperCapture(r.Context(), application.ClipperCaptureInput{
		WorkspaceID: workspaceID,
		NotebookID:  req.NotebookID,
		UserID:      userID,
		Title:       req.Title,
		Content:     req.Content,
		Notes:       req.Notes,
		Tags:        req.Tags,
		Categories:  req.Categories,
		SourceURL:   req.SourceURL,
		Domain:      req.Domain,
		CapturedAt:  req.CapturedAt,
		Mode:        req.Mode,
	})
	if err != nil {
		handleDomainError(w, r, h.logger, err, "submit_clipper_capture")
		return
	}

	status := http.StatusCreated
	if res.IsRecapture {
		status = http.StatusOK
	}
	writeJSON(w, status, res)
}

// CreateBatchImport processa POST /api/v1/workspaces/{workspaceID}/notebooks/{notebookID}/imports.
func (h *CaptureHandler) CreateBatchImport(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	notebookID := r.PathValue("notebookID")

	maxPerFile := h.service.MaxImportBytes()
	if maxPerFile <= 0 {
		maxPerFile = application.DefaultMaxImportFileBytes
	}
	// Limite total do request multipart (até 10 arquivos + overhead)
	maxRequestBytes := maxPerFile*10 + (1 << 20)
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBytes)

	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "formulário multipart inválido ou excede o limite")
		return
	}
	if r.MultipartForm != nil {
		defer func() { _ = r.MultipartForm.RemoveAll() }()
	}

	fileHeaders := r.MultipartForm.File["files"]
	if len(fileHeaders) == 0 {
		fileHeaders = r.MultipartForm.File["file"]
	}
	if len(fileHeaders) == 0 {
		writeError(w, http.StatusBadRequest, "nenhum arquivo enviado no campo 'files' ou 'file'")
		return
	}

	files := make([]application.ImportFileInput, 0, len(fileHeaders))
	var opened []func() error
	defer func() {
		for _, closeFn := range opened {
			_ = closeFn()
		}
	}()

	for _, fh := range fileHeaders {
		if fh.Size > maxPerFile {
			writeError(w, http.StatusRequestEntityTooLarge, "arquivo excede o tamanho máximo permitido")
			return
		}
		f, err := fh.Open()
		if err != nil {
			writeError(w, http.StatusBadRequest, "falha ao ler arquivo enviado")
			return
		}
		opened = append(opened, f.Close)

		files = append(files, application.ImportFileInput{
			Filename:    fh.Filename,
			ContentType: fh.Header.Get("Content-Type"),
			SizeBytes:   fh.Size,
			Content:     f,
		})
	}

	res, err := h.service.CreateBatchImport(r.Context(), application.BatchImportInput{
		WorkspaceID:   workspaceID,
		NotebookID:    notebookID,
		UserID:        userID,
		CorrelationID: CorrelationIDFromContext(r.Context()),
		Files:         files,
	})
	if err != nil {
		handleDomainError(w, r, h.logger, err, "create_batch_import")
		return
	}

	writeJSON(w, http.StatusAccepted, res)
}

// ListImportBatches processa GET /api/v1/workspaces/{workspaceID}/imports.
func (h *CaptureHandler) ListImportBatches(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")

	batches, err := h.service.ListImportBatches(r.Context(), userID, workspaceID)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "list_import_batches")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"batches": batches})
}

// GetImportBatch processa GET /api/v1/workspaces/{workspaceID}/imports/{batchID}.
func (h *CaptureHandler) GetImportBatch(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	batchID := r.PathValue("batchID")

	res, err := h.service.GetImportBatch(r.Context(), userID, workspaceID, batchID)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "get_import_batch")
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// RetryImportJob processa POST /api/v1/workspaces/{workspaceID}/imports/{batchID}/jobs/{jobID}/retry.
func (h *CaptureHandler) RetryImportJob(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	batchID := r.PathValue("batchID")
	jobID := r.PathValue("jobID")

	res, err := h.service.RetryImportJob(r.Context(), userID, workspaceID, batchID, jobID, CorrelationIDFromContext(r.Context()))
	if err != nil {
		handleDomainError(w, r, h.logger, err, "retry_import_job")
		return
	}
	writeJSON(w, http.StatusOK, res)
}
