package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/osknow/osknow/services/core/internal/domain"
)

type memTemplateRepo struct {
	templates map[string]domain.NoteTemplate
}

func newMemTemplateRepo() *memTemplateRepo {
	return &memTemplateRepo{
		templates: make(map[string]domain.NoteTemplate),
	}
}

func (m *memTemplateRepo) ListTemplates(_ context.Context, workspaceID string) ([]domain.NoteTemplate, error) {
	items := make([]domain.NoteTemplate, 0)
	for _, tpl := range m.templates {
		if tpl.WorkspaceID == workspaceID {
			items = append(items, tpl)
		}
	}
	return items, nil
}

func (m *memTemplateRepo) CreateTemplate(_ context.Context, params domain.CreateTemplateParams) (*domain.NoteTemplate, error) {
	lower := strings.ToLower(strings.TrimSpace(params.Name))
	for _, existing := range m.templates {
		if existing.WorkspaceID == params.WorkspaceID && strings.ToLower(strings.TrimSpace(existing.Name)) == lower {
			return nil, domain.ErrConflict
		}
	}
	id, err := generateUUIDv4()
	if err != nil {
		return nil, err
	}
	tpl := domain.NoteTemplate{
		ID:          id,
		WorkspaceID: params.WorkspaceID,
		Name:        params.Name,
		Category:    params.Category,
		Description: params.Description,
		Content:     params.Content,
		IsBuiltin:   false,
		CreatedBy:   params.CreatedBy,
		CreatedAt:   time.Now().UTC(),
	}
	m.templates[id] = tpl
	return &tpl, nil
}

func (m *memTemplateRepo) DeleteTemplate(_ context.Context, workspaceID, templateID string) error {
	tpl, ok := m.templates[templateID]
	if !ok || tpl.WorkspaceID != workspaceID {
		return domain.ErrNotFound
	}
	delete(m.templates, templateID)
	return nil
}

func TestTemplateService_BuiltinsIsolationAndProtection(t *testing.T) {
	ctx := context.Background()
	wsRepo := newMemRepo()
	wsA := testWorkspaceID
	wsB := "22222222-2222-4222-8222-222222222222"

	wsRepo.workspaces[wsA] = domain.Workspace{ID: wsA, Name: "WS A", Status: "active"}
	wsRepo.workspaces[wsB] = domain.Workspace{ID: wsB, Name: "WS B", Status: "active"}
	wsRepo.members[wsA] = map[string]domain.WorkspaceMember{
		testUserAdminID: {WorkspaceID: wsA, UserID: testUserAdminID, Role: domain.RoleAdministrator},
	}
	wsRepo.members[wsB] = map[string]domain.WorkspaceMember{
		testUserAdminID: {WorkspaceID: wsB, UserID: testUserAdminID, Role: domain.RoleAdministrator},
	}

	tplRepo := newMemTemplateRepo()
	svc := NewTemplateService(wsRepo, tplRepo)

	// Lista inicial contém os 4 embutidos
	listA, err := svc.ListTemplates(ctx, testUserAdminID, wsA)
	if err != nil {
		t.Fatalf("erro inesperado ao listar templates: %v", err)
	}
	if len(listA) != 4 {
		t.Fatalf("esperava 4 templates embutidos, obteve %d", len(listA))
	}
	for _, b := range listA {
		if !b.IsBuiltin || !strings.HasPrefix(b.ID, "builtin:") {
			t.Fatalf("esperava template embutido válido, obteve %+v", b)
		}
	}

	// Cria template personalizado no WS A
	created, err := svc.CreateTemplate(ctx, testUserAdminID, wsA, "Postmortem de Incidente", "operacoes", "Análise de causa raiz", "# Postmortem\n")
	if err != nil {
		t.Fatalf("erro ao criar template personalizado: %v", err)
	}
	if created.IsBuiltin {
		t.Fatalf("template personalizado não deve ser marcado como embutido")
	}

	// Nome duplicado (case-insensitive) no mesmo workspace -> 409 Conflict
	_, err = svc.CreateTemplate(ctx, testUserAdminID, wsA, "postmortem de incidente", "operacoes", "", "# Outro")
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("esperava ErrConflict para nome duplicado, obteve %v", err)
	}

	// Nome de template embutido -> 409 Conflict
	_, err = svc.CreateTemplate(ctx, testUserAdminID, wsA, "Runbook", "operacoes", "", "# Fake")
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("esperava ErrConflict para nome reservado de embutido, obteve %v", err)
	}

	// Isolamento: WS B não enxerga template de WS A
	listB, err := svc.ListTemplates(ctx, testUserAdminID, wsB)
	if err != nil {
		t.Fatalf("erro ao listar WS B: %v", err)
	}
	if len(listB) != 4 {
		t.Fatalf("esperava apenas 4 templates embutidos no WS B, obteve %d", len(listB))
	}

	// Proteção contra exclusão de embutido -> ErrForbidden
	err = svc.DeleteTemplate(ctx, testUserAdminID, wsA, "builtin:runbook")
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperava ErrForbidden ao tentar excluir template embutido, obteve %v", err)
	}

	// Exclusão cross-workspace -> ErrNotFound
	err = svc.DeleteTemplate(ctx, testUserAdminID, wsB, created.ID)
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("esperava ErrNotFound ao excluir template de outro workspace, obteve %v", err)
	}

	// Exclusão no workspace correto -> sucesso
	if err := svc.DeleteTemplate(ctx, testUserAdminID, wsA, created.ID); err != nil {
		t.Fatalf("erro ao excluir template personalizado: %v", err)
	}

	// Workspace suspenso bloqueia criação e exclusão
	ws := wsRepo.workspaces[wsA]
	ws.Status = "suspended"
	wsRepo.workspaces[wsA] = ws

	_, err = svc.CreateTemplate(ctx, testUserAdminID, wsA, "Novo", "geral", "", "# Conteúdo")
	if !errors.Is(err, domain.ErrWorkspaceSuspended) {
		t.Fatalf("esperava ErrWorkspaceSuspended em workspace suspenso, obteve %v", err)
	}
}
