package application

import (
	"context"
	"fmt"
	"math"

	"github.com/osknow/osknow/services/core/internal/domain"
)

const (
	DefaultStorageLimitBytes int64 = 536870912 // 512 MiB
	DefaultDocumentsLimit    int64 = 100
)

// QuotaService gerencia leitura, atualização e aplicação estrita de quotas por Workspace.
type QuotaService struct {
	wsRepo              domain.WorkspaceRepository
	quotaRepo           domain.QuotaRepository
	defaultStorageLimit int64
	defaultDocsLimit    int64
}

// NewQuotaService instancia o serviço de quotas multi-tenant.
func NewQuotaService(
	wsRepo domain.WorkspaceRepository,
	quotaRepo domain.QuotaRepository,
	defaultStorageLimit int64,
	defaultDocsLimit int64,
) *QuotaService {
	if defaultStorageLimit <= 0 {
		defaultStorageLimit = DefaultStorageLimitBytes
	}
	if defaultDocsLimit <= 0 {
		defaultDocsLimit = DefaultDocumentsLimit
	}
	return &QuotaService{
		wsRepo:              wsRepo,
		quotaRepo:           quotaRepo,
		defaultStorageLimit: defaultStorageLimit,
		defaultDocsLimit:    defaultDocsLimit,
	}
}

// GetQuota retorna o uso e limites de quota para qualquer membro ativo do workspace.
func (s *QuotaService) GetQuota(ctx context.Context, userID, workspaceID string) (*domain.WorkspaceQuota, error) {
	if !IsValidUUID(userID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) {
		return nil, fmt.Errorf("%w: workspace_id inválido", domain.ErrValidation)
	}

	if _, err := s.wsRepo.GetMembership(ctx, workspaceID, userID); err != nil {
		return nil, err
	}

	q, err := s.quotaRepo.GetQuotaUsage(ctx, workspaceID, s.defaultStorageLimit, s.defaultDocsLimit)
	if err != nil {
		return nil, err
	}
	ComputeQuotaFlags(q)
	return q, nil
}

// UpdateQuota atualiza os limites de quota do workspace (restrito a Administrador).
func (s *QuotaService) UpdateQuota(ctx context.Context, actorUserID, workspaceID string, storageLimitBytes, documentsLimit int64) (*domain.WorkspaceQuota, error) {
	if !IsValidUUID(actorUserID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) {
		return nil, fmt.Errorf("%w: workspace_id inválido", domain.ErrValidation)
	}
	if storageLimitBytes <= 0 || documentsLimit <= 0 {
		return nil, fmt.Errorf("%w: limites de quota devem ser maiores que zero", domain.ErrValidation)
	}

	member, err := s.wsRepo.GetMembership(ctx, workspaceID, actorUserID)
	if err != nil {
		return nil, err
	}
	if member.Role != domain.RoleAdministrator {
		return nil, fmt.Errorf("%w: apenas Administrador pode alterar limites de quota", domain.ErrForbidden)
	}

	q, err := s.quotaRepo.UpdateQuotaLimits(ctx, workspaceID, storageLimitBytes, documentsLimit)
	if err != nil {
		return nil, err
	}
	ComputeQuotaFlags(q)
	return q, nil
}

// CheckWriteQuota bloqueia escritas quando o workspace já está em 100% ou quando a operação exceder 100%.
func (s *QuotaService) CheckWriteQuota(ctx context.Context, workspaceID string, additionalDocs, additionalBytes int64) error {
	if !IsValidUUID(workspaceID) {
		return fmt.Errorf("%w: workspace_id inválido", domain.ErrValidation)
	}
	q, err := s.quotaRepo.GetQuotaUsage(ctx, workspaceID, s.defaultStorageLimit, s.defaultDocsLimit)
	if err != nil {
		return err
	}
	if q.WorkspaceStatus == "suspended" {
		return domain.ErrWorkspaceSuspended
	}
	ComputeQuotaFlags(q)

	if q.Blocked100 {
		return fmt.Errorf("%w: limite de quota do workspace atingido (100%%)", domain.ErrQuotaExceeded)
	}
	if additionalDocs > 0 && (q.DocumentsCount+additionalDocs) > q.DocumentsLimit {
		return fmt.Errorf("%w: operação excede o limite de documentos (%d/%d)", domain.ErrQuotaExceeded, q.DocumentsCount+additionalDocs, q.DocumentsLimit)
	}
	if additionalBytes > 0 && (q.StorageUsedBytes+additionalBytes) > q.StorageLimitBytes {
		return fmt.Errorf("%w: operação excede a quota de armazenamento (%d/%d bytes)", domain.ErrQuotaExceeded, q.StorageUsedBytes+additionalBytes, q.StorageLimitBytes)
	}
	return nil
}

// ComputeQuotaFlags calcula percentuais e flags alert_80 / blocked_100.
func ComputeQuotaFlags(q *domain.WorkspaceQuota) {
	if q == nil {
		return
	}
	if q.StorageLimitBytes > 0 {
		q.StoragePercent = roundPercent((float64(q.StorageUsedBytes) / float64(q.StorageLimitBytes)) * 100.0)
	}
	if q.DocumentsLimit > 0 {
		q.DocumentsPercent = roundPercent((float64(q.DocumentsCount) / float64(q.DocumentsLimit)) * 100.0)
	}
	q.Alert80 = q.StoragePercent >= 80.0 || q.DocumentsPercent >= 80.0
	q.Blocked100 = (q.StorageLimitBytes > 0 && q.StorageUsedBytes >= q.StorageLimitBytes) ||
		(q.DocumentsLimit > 0 && q.DocumentsCount >= q.DocumentsLimit)
}

func roundPercent(v float64) float64 {
	return math.Round(v*100) / 100
}
