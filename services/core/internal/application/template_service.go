package application

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/osknow/osknow/services/core/internal/domain"
)

const (
	maxTemplateNameLen        = 120
	maxTemplateCategoryLen    = 60
	maxTemplateDescriptionLen = 300
)

var builtinTemplateCreatedAt = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// BuiltinNoteTemplates retorna o catálogo imutável dos 4 templates padrão disponíveis em todos os workspaces.
func BuiltinNoteTemplates() []domain.NoteTemplate {
	return []domain.NoteTemplate{
		{
			ID:          "builtin:ata-de-reuniao",
			WorkspaceID: "",
			Name:        "Ata de Reunião",
			Category:    "reunioes",
			Description: "Estrutura padrão com participantes, pauta, decisões e plano de ações.",
			Content: "# Ata de Reunião — {{data}}\n\n" +
				"## Participantes\n- \n\n" +
				"## Pauta\n1. \n\n" +
				"## Decisões\n- \n\n" +
				"## Ações\n- [ ] Responsável — Prazo\n",
			IsBuiltin: true,
			CreatedAt: builtinTemplateCreatedAt,
		},
		{
			ID:          "builtin:runbook",
			WorkspaceID: "",
			Name:        "Runbook",
			Category:    "operacoes",
			Description: "Guia operacional de resposta a incidentes, diagnóstico e rollback.",
			Content: "# Runbook — {{titulo}}\n\n" +
				"## Contexto e Sintomas\n- Serviço afetado:\n- Alerta / Métrica:\n\n" +
				"## Diagnóstico Rápido\n```bash\n# Comandos de verificação\n```\n\n" +
				"## Procedimento de Mitigação\n1. \n2. \n\n" +
				"## Rollback e Validação\n- [ ] Verificar saúde dos serviços\n- [ ] Confirmar normalização de métricas\n",
			IsBuiltin: true,
			CreatedAt: builtinTemplateCreatedAt,
		},
		{
			ID:          "builtin:procedimento-operacional",
			WorkspaceID: "",
			Name:        "Procedimento Operacional",
			Category:    "processos",
			Description: "Passo a passo padronizado com pré-requisitos, execução e checklist final.",
			Content: "# Procedimento Operacional Padrão (POP)\n\n" +
				"## Objetivo\nDescreva o objetivo e o escopo deste procedimento.\n\n" +
				"## Pré-requisitos\n- [ ] Acesso necessário\n- [ ] Backup validado\n\n" +
				"## Passo a Passo\n1. \n2. \n3. \n\n" +
				"## Critérios de Verificação\n- [ ] Resultado conferido\n",
			IsBuiltin: true,
			CreatedAt: builtinTemplateCreatedAt,
		},
		{
			ID:          "builtin:especificacao-tecnica",
			WorkspaceID: "",
			Name:        "Especificação Técnica",
			Category:    "engenharia",
			Description: "Documento técnico com contexto, requisitos, arquitetura e critérios de aceite.",
			Content: "# Especificação Técnica — {{titulo}}\n\n" +
				"## 1. Contexto e Problema\nDescreva o problema e os objetivos.\n\n" +
				"## 2. Requisitos\n- **RF-01:** \n- **RNF-01:** \n\n" +
				"## 3. Arquitetura e Contratos\n> [!NOTE]\n> Detalhe endpoints, modelos de dados e integrações.\n\n" +
				"## 4. Plano de Testes e Rollout\n- [ ] Testes unitários\n- [ ] Validação em staging\n",
			IsBuiltin: true,
			CreatedAt: builtinTemplateCreatedAt,
		},
	}
}

// TemplateService implementa o catálogo de templates embutidos e CRUD isolado por workspace.
type TemplateService struct {
	wsRepo   domain.WorkspaceRepository
	tplRepo  domain.TemplateRepository
	quotas   domain.QuotaChecker
}

// NewTemplateService instancia o serviço de templates de notas.
func NewTemplateService(wsRepo domain.WorkspaceRepository, tplRepo domain.TemplateRepository) *TemplateService {
	return &TemplateService{
		wsRepo:  wsRepo,
		tplRepo: tplRepo,
	}
}

// WithQuotaChecker configura o verificador de status/quota do workspace.
func (s *TemplateService) WithQuotaChecker(quotas domain.QuotaChecker) *TemplateService {
	s.quotas = quotas
	return s
}

// ListTemplates retorna os 4 templates embutidos seguidos dos templates personalizados do workspace.
func (s *TemplateService) ListTemplates(ctx context.Context, userID, workspaceID string) ([]domain.NoteTemplate, error) {
	if !IsValidUUID(userID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) {
		return nil, fmt.Errorf("%w: workspace_id inválido", domain.ErrValidation)
	}

	if _, err := s.wsRepo.GetMembership(ctx, workspaceID, userID); err != nil {
		return nil, err
	}

	custom, err := s.tplRepo.ListTemplates(ctx, workspaceID)
	if err != nil {
		return nil, err
	}

	builtins := BuiltinNoteTemplates()
	result := make([]domain.NoteTemplate, 0, len(builtins)+len(custom))
	result = append(result, builtins...)
	result = append(result, custom...)
	return result, nil
}

// CreateTemplate cria um template personalizado no workspace ativo.
func (s *TemplateService) CreateTemplate(
	ctx context.Context,
	userID, workspaceID, name, category, description, content string,
) (*domain.NoteTemplate, error) {
	if !IsValidUUID(userID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) {
		return nil, fmt.Errorf("%w: workspace_id inválido", domain.ErrValidation)
	}

	trimmedName := strings.TrimSpace(name)
	if trimmedName == "" || len([]rune(trimmedName)) > maxTemplateNameLen {
		return nil, fmt.Errorf("%w: nome do template é obrigatório (1 a %d caracteres)", domain.ErrValidation, maxTemplateNameLen)
	}

	trimmedCategory := strings.TrimSpace(category)
	if trimmedCategory == "" {
		trimmedCategory = "geral"
	}
	if len([]rune(trimmedCategory)) > maxTemplateCategoryLen {
		return nil, fmt.Errorf("%w: categoria deve ter no máximo %d caracteres", domain.ErrValidation, maxTemplateCategoryLen)
	}

	trimmedDesc := strings.TrimSpace(description)
	if len([]rune(trimmedDesc)) > maxTemplateDescriptionLen {
		return nil, fmt.Errorf("%w: descrição deve ter no máximo %d caracteres", domain.ErrValidation, maxTemplateDescriptionLen)
	}

	// Impede sobrescrever nomes reservados dos templates embutidos.
	lowerName := strings.ToLower(trimmedName)
	for _, b := range BuiltinNoteTemplates() {
		if strings.ToLower(strings.TrimSpace(b.Name)) == lowerName {
			return nil, fmt.Errorf("%w: já existe um template embutido com este nome", domain.ErrConflict)
		}
	}

	if _, err := s.wsRepo.GetMembership(ctx, workspaceID, userID); err != nil {
		return nil, err
	}

	if err := s.ensureWorkspaceActive(ctx, workspaceID, userID); err != nil {
		return nil, err
	}

	return s.tplRepo.CreateTemplate(ctx, domain.CreateTemplateParams{
		WorkspaceID: workspaceID,
		Name:        trimmedName,
		Category:    trimmedCategory,
		Description: trimmedDesc,
		Content:     content,
		CreatedBy:   userID,
	})
}

// DeleteTemplate remove um template personalizado do workspace, protegendo templates embutidos.
func (s *TemplateService) DeleteTemplate(ctx context.Context, userID, workspaceID, templateID string) error {
	if !IsValidUUID(userID) {
		return fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) {
		return fmt.Errorf("%w: workspace_id inválido", domain.ErrValidation)
	}
	trimmedID := strings.TrimSpace(templateID)
	if strings.HasPrefix(trimmedID, "builtin:") {
		return fmt.Errorf("%w: templates embutidos não podem ser excluídos", domain.ErrForbidden)
	}
	if !IsValidUUID(trimmedID) {
		return fmt.Errorf("%w: template_id inválido", domain.ErrValidation)
	}

	if _, err := s.wsRepo.GetMembership(ctx, workspaceID, userID); err != nil {
		return err
	}

	if err := s.ensureWorkspaceActive(ctx, workspaceID, userID); err != nil {
		return err
	}

	return s.tplRepo.DeleteTemplate(ctx, workspaceID, trimmedID)
}

func (s *TemplateService) ensureWorkspaceActive(ctx context.Context, workspaceID, userID string) error {
	ws, err := s.wsRepo.GetWorkspaceForMember(ctx, workspaceID, userID)
	if err == nil && ws != nil && ws.Status == "suspended" {
		return domain.ErrWorkspaceSuspended
	}
	if s.quotas != nil {
		if qErr := s.quotas.CheckWriteQuota(ctx, workspaceID, 0, 0); qErr != nil {
			if qErr == domain.ErrWorkspaceSuspended {
				return domain.ErrWorkspaceSuspended
			}
		}
	}
	return nil
}
