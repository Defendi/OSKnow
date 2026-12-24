package application

import (
	"context"
	"errors"
	"testing"

	"github.com/osknow/osknow/services/core/internal/domain"
)

type stubScheduleDocRepo struct {
	domain.DocumentRepository
	doc *domain.Document
}

func (s *stubScheduleDocRepo) GetDocument(_ context.Context, wsID, docID string) (*domain.Document, error) {
	if s.doc == nil || s.doc.WorkspaceID != wsID || s.doc.ID != docID {
		return nil, domain.ErrNotFound
	}
	return s.doc, nil
}

type stubScheduleAccess struct {
	level string
}

func (s *stubScheduleAccess) ResolveNotebookAccess(_ context.Context, _, _, _ string) (string, error) {
	return s.level, nil
}

func TestScheduleService_ValidatesSourceURLAndSSRF(t *testing.T) {
	const (
		userID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
		wsID   = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
		docID  = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
		nbID   = "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
	)

	repo := newMemEcosystemRepo()
	wsRepo := &stubEcoWorkspaceRepo{ws: &domain.Workspace{ID: wsID, Status: "active", Role: domain.RoleAdministrator}}
	access := &stubScheduleAccess{level: domain.AccessLevelWrite}

	// 1. Documento sem source_url falha com ErrValidation
	svcNoURL := NewScheduleService(wsRepo, access, &stubScheduleDocRepo{
		doc: &domain.Document{ID: docID, WorkspaceID: wsID, NotebookID: nbID, SourceURL: ""},
	}, repo, stubSSRFValidator{})
	if _, err := svcNoURL.UpsertSchedule(context.Background(), userID, wsID, docID, UpsertScheduleInput{IntervalUnit: "daily"}); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("esperava ErrValidation sem source_url, obteve %v", err)
	}

	// 2. Documento com source_url SSRF bloqueado com ErrSSRFBlocked
	svcSSRF := NewScheduleService(wsRepo, access, &stubScheduleDocRepo{
		doc: &domain.Document{ID: docID, WorkspaceID: wsID, NotebookID: nbID, SourceURL: "http://169.254.169.254/latest/meta-data"},
	}, repo, stubSSRFValidator{})
	if _, err := svcSSRF.UpsertSchedule(context.Background(), userID, wsID, docID, UpsertScheduleInput{IntervalUnit: "daily"}); !errors.Is(err, domain.ErrSSRFBlocked) {
		t.Fatalf("esperava ErrSSRFBlocked, obteve %v", err)
	}

	// 3. Documento com source_url pública agenda corretamente
	svcOK := NewScheduleService(wsRepo, access, &stubScheduleDocRepo{
		doc: &domain.Document{ID: docID, WorkspaceID: wsID, NotebookID: nbID, SourceURL: "https://docs.example.com/guide"},
	}, repo, stubSSRFValidator{})
	sched, err := svcOK.UpsertSchedule(context.Background(), userID, wsID, docID, UpsertScheduleInput{IntervalUnit: "weekly"})
	if err != nil {
		t.Fatalf("erro inesperado ao agendar recaptura: %v", err)
	}
	if sched.IntervalUnit != "weekly" || !sched.IsActive {
		t.Fatalf("agendamento inesperado: %+v", sched)
	}

	// 4. DeleteSchedule remove agendamento
	if err := svcOK.DeleteSchedule(context.Background(), userID, wsID, docID); err != nil {
		t.Fatalf("erro ao remover agendamento: %v", err)
	}
}
