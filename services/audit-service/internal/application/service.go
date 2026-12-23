package application

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/osknow/osknow/services/audit-service/internal/domain"
	"github.com/osknow/osknow/services/shared/audit"
)

const (
	DefaultRetentionDays = 90
	defaultLimit         = 50
	maxLimit             = 200
	maxExportLimit       = 5000
)

// Service orquestra gravação, consulta e exportação da trilha de auditoria.
type Service struct {
	repo          domain.AuditRepository
	retentionDays int
}

// NewService instancia o serviço de auditoria com retenção configurável.
func NewService(repo domain.AuditRepository, retentionDays int) *Service {
	if retentionDays <= 0 {
		retentionDays = DefaultRetentionDays
	}
	return &Service{
		repo:          repo,
		retentionDays: retentionDays,
	}
}

// Record sanitiza, valida e persiste um evento de auditoria com política de retenção.
func (s *Service) Record(ctx context.Context, ev audit.AuditEvent) error {
	clean := audit.SanitizeEvent(ev)
	if strings.TrimSpace(clean.WorkspaceID) == "" ||
		strings.TrimSpace(clean.ActorID) == "" ||
		strings.TrimSpace(clean.ResourceType) == "" ||
		strings.TrimSpace(clean.Action) == "" {
		return fmt.Errorf("%w: campos obrigatórios ausentes", domain.ErrInvalidInput)
	}
	if !isValidActorType(clean.ActorType) {
		return fmt.Errorf("%w: actor_type inválido %q", domain.ErrInvalidInput, clean.ActorType)
	}
	if !isValidOutcome(clean.Outcome) {
		return fmt.Errorf("%w: outcome inválido %q", domain.ErrInvalidInput, clean.Outcome)
	}

	retainUntil := clean.OccurredAt.UTC().Add(time.Duration(s.retentionDays) * 24 * time.Hour)
	return s.repo.Insert(ctx, clean, &retainUntil)
}

// Query retorna eventos paginados do workspace somente para Administradores.
func (s *Service) Query(ctx context.Context, userID string, filter domain.AuditFilter) (*domain.AuditPage, error) {
	if err := s.authorizeAdmin(ctx, filter.WorkspaceID, userID); err != nil {
		return nil, err
	}
	normalized, err := normalizeFilter(filter, defaultLimit, maxLimit)
	if err != nil {
		return nil, err
	}
	return s.repo.List(ctx, normalized)
}

// ExportJSON exporta eventos do workspace em JSON formatado para Administradores.
func (s *Service) ExportJSON(ctx context.Context, userID string, filter domain.AuditFilter) ([]byte, error) {
	if err := s.authorizeAdmin(ctx, filter.WorkspaceID, userID); err != nil {
		return nil, err
	}
	normalized, err := normalizeFilter(filter, maxExportLimit, maxExportLimit)
	if err != nil {
		return nil, err
	}
	normalized.Offset = 0

	page, err := s.repo.List(ctx, normalized)
	if err != nil {
		return nil, err
	}
	return json.MarshalIndent(page.Items, "", "  ")
}

// ExportCSV exporta eventos do workspace em CSV seguro para Administradores.
func (s *Service) ExportCSV(ctx context.Context, userID string, filter domain.AuditFilter) ([]byte, error) {
	if err := s.authorizeAdmin(ctx, filter.WorkspaceID, userID); err != nil {
		return nil, err
	}
	normalized, err := normalizeFilter(filter, maxExportLimit, maxExportLimit)
	if err != nil {
		return nil, err
	}
	normalized.Offset = 0

	page, err := s.repo.List(ctx, normalized)
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{
		"id",
		"occurred_at",
		"workspace_id",
		"actor_type",
		"actor_id",
		"credential_prefix",
		"resource_type",
		"resource_id",
		"action",
		"outcome",
		"correlation_id",
		"metadata",
	})

	for _, item := range page.Items {
		metaBytes, _ := json.Marshal(item.Metadata)
		_ = w.Write([]string{
			safeCSVCell(item.ID),
			safeCSVCell(item.OccurredAt.UTC().Format(time.RFC3339)),
			safeCSVCell(item.WorkspaceID),
			safeCSVCell(item.ActorType),
			safeCSVCell(item.ActorID),
			safeCSVCell(item.CredentialPrefix),
			safeCSVCell(item.ResourceType),
			safeCSVCell(item.ResourceID),
			safeCSVCell(item.Action),
			safeCSVCell(item.Outcome),
			safeCSVCell(item.CorrelationID),
			safeCSVCell(string(metaBytes)),
		})
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, fmt.Errorf("falha ao gerar CSV de auditoria: %w", err)
	}
	return buf.Bytes(), nil
}

func (s *Service) authorizeAdmin(ctx context.Context, workspaceID, userID string) error {
	if strings.TrimSpace(workspaceID) == "" || strings.TrimSpace(userID) == "" {
		return fmt.Errorf("%w: workspace_id e user_id obrigatórios", domain.ErrInvalidInput)
	}
	isAdmin, err := s.repo.IsWorkspaceAdmin(ctx, workspaceID, userID)
	if err != nil {
		return err
	}
	if !isAdmin {
		return domain.ErrForbidden
	}
	return nil
}

func normalizeFilter(f domain.AuditFilter, defLimit, maxAllowed int) (domain.AuditFilter, error) {
	f.ActorType = strings.TrimSpace(f.ActorType)
	if f.ActorType != "" && !isValidActorType(f.ActorType) {
		return f, fmt.Errorf("%w: actor_type inválido", domain.ErrInvalidInput)
	}
	f.Outcome = strings.TrimSpace(f.Outcome)
	if f.Outcome != "" && !isValidOutcome(f.Outcome) {
		return f, fmt.Errorf("%w: outcome inválido", domain.ErrInvalidInput)
	}
	f.Action = strings.TrimSpace(f.Action)
	f.ResourceType = strings.TrimSpace(f.ResourceType)
	f.CorrelationID = strings.TrimSpace(f.CorrelationID)

	if f.Limit <= 0 {
		f.Limit = defLimit
	}
	if f.Limit > maxAllowed {
		f.Limit = maxAllowed
	}
	if f.Offset < 0 {
		f.Offset = 0
	}
	return f, nil
}

func isValidActorType(v string) bool {
	return v == audit.ActorHuman || v == audit.ActorSystem || v == audit.ActorAgent
}

func isValidOutcome(v string) bool {
	return v == audit.OutcomeSuccess || v == audit.OutcomeDenied || v == audit.OutcomeError
}

func safeCSVCell(val string) string {
	if val == "" {
		return ""
	}
	switch val[0] {
	case '=', '+', '-', '@':
		return "'" + val
	default:
		return val
	}
}
