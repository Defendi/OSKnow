package infrastructure

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/osknow/osknow/services/management-api/internal/domain"
)

const (
	defaultCoreInternalTimeout = 15 * time.Second
	maxCoreErrorBodyBytes      = 4096
)

type coreImportCleanupRequest struct {
	WorkspaceID    string `json:"workspace_id"`
	JobID          string `json:"job_id"`
	StorageKey     string `json:"storage_key"`
	DocumentID     string `json:"document_id,omitempty"`
	DeleteDocument bool   `json:"delete_document"`
}

type coreImportCleanupResponse struct {
	StorageDeleted  bool `json:"storage_deleted"`
	DocumentDeleted bool `json:"document_deleted"`
}

// CoreInternalClient realiza chamadas internas HTTP para o serviço core na rede privada.
type CoreInternalClient struct {
	baseURL    string
	httpClient *http.Client
}

// NewCoreInternalClient instancia o cliente interno para o serviço core.
func NewCoreInternalClient(baseURL string, httpClient *http.Client) *CoreInternalClient {
	client := httpClient
	if client == nil {
		client = &http.Client{Timeout: defaultCoreInternalTimeout}
	}
	return &CoreInternalClient{
		baseURL:    strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		httpClient: client,
	}
}

// CleanupImportArtifacts aciona POST /internal/imports/cleanup no serviço core.
func (c *CoreInternalClient) CleanupImportArtifacts(
	ctx context.Context,
	actorUserID, correlationID, workspaceID, jobID, storageKey, documentID string,
	deleteDocument bool,
) (bool, bool, error) {
	if c.baseURL == "" {
		return false, false, fmt.Errorf("%w: URL do serviço core não configurada", domain.ErrUpstream)
	}

	payload := coreImportCleanupRequest{
		WorkspaceID:    workspaceID,
		JobID:          jobID,
		StorageKey:     storageKey,
		DocumentID:     documentID,
		DeleteDocument: deleteDocument,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return false, false, fmt.Errorf("%w: falha ao serializar requisição de limpeza: %v", domain.ErrUpstream, err)
	}

	endpoint := c.baseURL + "/internal/imports/cleanup"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return false, false, fmt.Errorf("%w: falha ao montar requisição de limpeza: %v", domain.ErrUpstream, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Caller", "management-api")
	if uid := strings.TrimSpace(actorUserID); uid != "" {
		req.Header.Set("X-User-ID", uid)
	}
	if cid := strings.TrimSpace(correlationID); cid != "" {
		req.Header.Set("X-Correlation-ID", cid)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return false, false, fmt.Errorf("%w: serviço core indisponível ao limpar artefatos da importação: %v", domain.ErrUpstream, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		errSnippet, _ := io.ReadAll(io.LimitReader(resp.Body, maxCoreErrorBodyBytes))
		msg := strings.TrimSpace(string(errSnippet))
		if msg == "" {
			msg = http.StatusText(resp.StatusCode)
		}
		return false, false, fmt.Errorf("%w: serviço core retornou status %d ao limpar artefatos: %s", domain.ErrUpstream, resp.StatusCode, msg)
	}

	var parsed coreImportCleanupResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return false, false, fmt.Errorf("%w: resposta inválida do serviço core ao limpar artefatos: %v", domain.ErrUpstream, err)
	}
	return parsed.StorageDeleted, parsed.DocumentDeleted, nil
}
