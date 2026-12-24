package domain

import "context"

// WorkspaceQuota representa o consumo atual e os limites configurados de um workspace.
type WorkspaceQuota struct {
	WorkspaceID       string  `json:"workspace_id"`
	WorkspaceStatus   string  `json:"workspace_status,omitempty"`
	StorageUsedBytes  int64   `json:"storage_used_bytes"`
	StorageLimitBytes int64   `json:"storage_limit_bytes"`
	DocumentsCount    int64   `json:"documents_count"`
	DocumentsLimit    int64   `json:"documents_limit"`
	StoragePercent    float64 `json:"storage_percent"`
	DocumentsPercent  float64 `json:"documents_percent"`
	Alert80           bool    `json:"alert_80"`
	Blocked100        bool    `json:"blocked_100"`
}

// QuotaRepository define a persistência de limites e cálculo de consumo de quotas por workspace.
type QuotaRepository interface {
	GetQuotaUsage(ctx context.Context, workspaceID string, defaultStorageLimitBytes, defaultDocumentsLimit int64) (*WorkspaceQuota, error)
	UpdateQuotaLimits(ctx context.Context, workspaceID string, storageLimitBytes, documentsLimit int64) (*WorkspaceQuota, error)
}

// QuotaChecker valida se uma operação de escrita cabe na quota do workspace.
type QuotaChecker interface {
	CheckWriteQuota(ctx context.Context, workspaceID string, additionalDocs, additionalBytes int64) error
}
