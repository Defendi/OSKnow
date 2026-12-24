package application

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/osknow/osknow/services/core/internal/domain"
)

// UpsertScheduleInput representa o payload para configurar recaptura periódica de URL.
type UpsertScheduleInput struct {
	IntervalUnit string `json:"interval_unit"`
	IsActive     *bool  `json:"is_active"`
}

// ScheduleService gerencia agendamentos de recaptura periódica de URLs por documento.
type ScheduleService struct {
	wsRepo  domain.WorkspaceRepository
	access  NotebookAccessResolver
	docRepo domain.DocumentRepository
	repo    domain.EcosystemRepository
	ssrf    SSRFURLValidator
	nowFn   func() time.Time
}

// NewScheduleService cria uma instância do serviço de agendamentos de recaptura.
func NewScheduleService(
	wsRepo domain.WorkspaceRepository,
	access NotebookAccessResolver,
	docRepo domain.DocumentRepository,
	repo domain.EcosystemRepository,
	ssrf SSRFURLValidator,
) *ScheduleService {
	return &ScheduleService{
		wsRepo:  wsRepo,
		access:  access,
		docRepo: docRepo,
		repo:    repo,
		ssrf:    ssrf,
		nowFn:   func() time.Time { return time.Now().UTC() },
	}
}

// GetSchedule retorna o agendamento atual de recaptura de um documento (ou nil se não configurado).
func (s *ScheduleService) GetSchedule(ctx context.Context, userID, workspaceID, documentID string) (*domain.DocumentURLSchedule, error) {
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
	return s.repo.GetDocumentURLSchedule(ctx, workspaceID, documentID)
}

// UpsertSchedule cria ou atualiza o agendamento de recaptura de um documento com source_url válido.
func (s *ScheduleService) UpsertSchedule(ctx context.Context, userID, workspaceID, documentID string, input UpsertScheduleInput) (*domain.DocumentURLSchedule, error) {
	if !IsValidUUID(userID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) || !IsValidUUID(documentID) {
		return nil, fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}

	ws, err := s.wsRepo.GetWorkspaceForMember(ctx, workspaceID, userID)
	if err != nil {
		return nil, err
	}
	if ws != nil && strings.EqualFold(ws.Status, "suspended") {
		return nil, domain.ErrWorkspaceSuspended
	}

	doc, err := s.docRepo.GetDocument(ctx, workspaceID, documentID)
	if err != nil {
		return nil, err
	}
	if doc.DeletedAt != nil {
		return nil, fmt.Errorf("%w: documento na Lixeira não pode ser agendado", domain.ErrValidation)
	}

	accessLevel, err := s.access.ResolveNotebookAccess(ctx, workspaceID, userID, doc.NotebookID)
	if err != nil {
		return nil, err
	}
	if !domain.HasWriteAccess(accessLevel) {
		return nil, fmt.Errorf("%w: permissão de edição necessária para agendar recaptura", domain.ErrForbidden)
	}

	sourceURL := strings.TrimSpace(doc.SourceURL)
	if sourceURL == "" {
		return nil, fmt.Errorf("%w: documento não possui source_url para recaptura periódica", domain.ErrValidation)
	}
	if s.ssrf != nil {
		if err := s.ssrf.ValidateURL(ctx, sourceURL); err != nil {
			return nil, err
		}
	}

	interval := strings.ToLower(strings.TrimSpace(input.IntervalUnit))
	if interval != "daily" && interval != "weekly" && interval != "monthly" {
		return nil, fmt.Errorf("%w: interval_unit deve ser daily, weekly ou monthly", domain.ErrValidation)
	}

	isActive := true
	if input.IsActive != nil {
		isActive = *input.IsActive
	}

	nextRun := computeNextRecaptureRun(s.nowFn(), interval)

	return s.repo.UpsertDocumentURLSchedule(ctx, domain.UpsertDocumentURLScheduleParams{
		WorkspaceID:  workspaceID,
		DocumentID:   documentID,
		SourceURL:    sourceURL,
		IntervalUnit: interval,
		NextRunAt:    nextRun,
		IsActive:     isActive,
		CreatedBy:    userID,
	})
}

// DeleteSchedule remove o agendamento de recaptura de um documento.
func (s *ScheduleService) DeleteSchedule(ctx context.Context, userID, workspaceID, documentID string) error {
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
	accessLevel, err := s.access.ResolveNotebookAccess(ctx, workspaceID, userID, doc.NotebookID)
	if err != nil {
		return err
	}
	if !domain.HasWriteAccess(accessLevel) {
		return fmt.Errorf("%w: permissão de edição necessária", domain.ErrForbidden)
	}
	return s.repo.DeleteDocumentURLSchedule(ctx, workspaceID, documentID)
}

func computeNextRecaptureRun(now time.Time, interval string) time.Time {
	base := now.UTC()
	switch interval {
	case "daily":
		return base.Add(24 * time.Hour)
	case "weekly":
		return base.Add(7 * 24 * time.Hour)
	case "monthly":
		return base.AddDate(0, 1, 0)
	default:
		return base.Add(24 * time.Hour)
	}
}
