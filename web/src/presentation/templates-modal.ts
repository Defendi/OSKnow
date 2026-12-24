import type { NoteTemplate } from '../domain/models';

export interface TemplatesModalOptions {
  templates: NoteTemplate[];
  mode: 'pick' | 'save';
  initialContent?: string;
  initialName?: string;
  isWorkspaceSuspended?: boolean;
  onSelectTemplate: (template: NoteTemplate) => void;
  onCreateTemplate: (payload: {
    name: string;
    category: string;
    description: string;
    content: string;
  }) => Promise<void>;
  onDeleteTemplate: (templateId: string) => Promise<void>;
  onClose: () => void;
}

/**
 * Aplica placeholders simples ({{data}}, {{titulo}}) ao conteúdo de um template.
 */
export function applyTemplatePlaceholders(content: string, title = ''): string {
  const today = new Date().toLocaleDateString('pt-BR');
  return content
    .replace(/\{\{data\}\}/gi, today)
    .replace(/\{\{titulo\}\}/gi, title.trim() || 'Nova Nota');
}

/**
 * Constrói o modal de seleção e gerenciamento de Templates de Notas por workspace.
 */
export function buildTemplatesModal(options: TemplatesModalOptions): HTMLElement {
  const backdrop = document.createElement('div');
  backdrop.className = 'modal-backdrop';
  backdrop.addEventListener('click', (e) => {
    if (e.target === backdrop) {
      options.onClose();
    }
  });

  const card = document.createElement('div');
  card.className = 'modal-card templates-modal-card';
  card.setAttribute('data-testid', 'templates-modal');

  const header = document.createElement('div');
  header.className = 'diff-modal-header';

  const title = document.createElement('h3');
  title.style.margin = '0';
  title.textContent =
    options.mode === 'save' ? 'Salvar como Template do Workspace' : 'Templates de Notas';

  const closeBtn = document.createElement('button');
  closeBtn.type = 'button';
  closeBtn.className = 'btn btn-ghost btn-sm';
  closeBtn.textContent = 'Fechar';
  closeBtn.addEventListener('click', () => options.onClose());

  header.append(title, closeBtn);
  card.appendChild(header);

  if (options.mode === 'save') {
    const form = document.createElement('form');
    form.className = 'templates-save-form';

    const nameGroup = document.createElement('div');
    nameGroup.className = 'form-group';
    const nameLabel = document.createElement('label');
    nameLabel.htmlFor = 'tpl-name-input';
    nameLabel.textContent = 'Nome do Template';
    const nameInput = document.createElement('input');
    nameInput.id = 'tpl-name-input';
    nameInput.className = 'input';
    nameInput.required = true;
    nameInput.maxLength = 120;
    nameInput.placeholder = 'Ex.: Postmortem de Incidente';
    nameInput.value = options.initialName ?? '';
    nameInput.setAttribute('data-testid', 'template-name-input');
    nameGroup.append(nameLabel, nameInput);

    const catGroup = document.createElement('div');
    catGroup.className = 'form-group';
    const catLabel = document.createElement('label');
    catLabel.htmlFor = 'tpl-category-input';
    catLabel.textContent = 'Categoria';
    const catInput = document.createElement('input');
    catInput.id = 'tpl-category-input';
    catInput.className = 'input';
    catInput.maxLength = 60;
    catInput.value = 'geral';
    catInput.setAttribute('data-testid', 'template-category-input');
    catGroup.append(catLabel, catInput);

    const descGroup = document.createElement('div');
    descGroup.className = 'form-group';
    const descLabel = document.createElement('label');
    descLabel.htmlFor = 'tpl-desc-input';
    descLabel.textContent = 'Descrição curta';
    const descInput = document.createElement('input');
    descInput.id = 'tpl-desc-input';
    descInput.className = 'input';
    descInput.maxLength = 300;
    descInput.placeholder = 'Quando usar este modelo...';
    descInput.setAttribute('data-testid', 'template-desc-input');
    descGroup.append(descLabel, descInput);

    const contentGroup = document.createElement('div');
    contentGroup.className = 'form-group';
    const contentLabel = document.createElement('label');
    contentLabel.htmlFor = 'tpl-content-input';
    contentLabel.textContent = 'Conteúdo Markdown';
    const contentInput = document.createElement('textarea');
    contentInput.id = 'tpl-content-input';
    contentInput.className = 'textarea';
    contentInput.rows = 8;
    contentInput.value = options.initialContent ?? '';
    contentInput.setAttribute('data-testid', 'template-content-input');
    contentGroup.append(contentLabel, contentInput);

    const actions = document.createElement('div');
    actions.className = 'modal-actions';
    const cancelBtn = document.createElement('button');
    cancelBtn.type = 'button';
    cancelBtn.className = 'btn btn-secondary';
    cancelBtn.textContent = 'Cancelar';
    cancelBtn.addEventListener('click', () => options.onClose());

    const submitBtn = document.createElement('button');
    submitBtn.type = 'submit';
    submitBtn.className = 'btn btn-primary';
    submitBtn.disabled = Boolean(options.isWorkspaceSuspended);
    submitBtn.setAttribute('data-testid', 'template-save-submit');
    submitBtn.textContent = 'Salvar Template';

    actions.append(cancelBtn, submitBtn);
    form.append(nameGroup, catGroup, descGroup, contentGroup, actions);

    form.addEventListener('submit', async (e) => {
      e.preventDefault();
      const trimmedName = nameInput.value.trim();
      if (!trimmedName) return;
      submitBtn.disabled = true;
      try {
        await options.onCreateTemplate({
          name: trimmedName,
          category: catInput.value.trim() || 'geral',
          description: descInput.value.trim(),
          content: contentInput.value,
        });
      } finally {
        submitBtn.disabled = false;
      }
    });

    card.appendChild(form);
    backdrop.appendChild(card);
    return backdrop;
  }

  // Modo 'pick': lista templates embutidos e personalizados
  const grid = document.createElement('div');
  grid.className = 'templates-grid';
  grid.setAttribute('data-testid', 'templates-list');

  for (const tpl of options.templates) {
    const item = document.createElement('div');
    item.className = 'template-card';
    item.setAttribute('data-testid', `template-card-${tpl.id}`);

    const top = document.createElement('div');
    top.className = 'template-card-header';

    const nameEl = document.createElement('strong');
    nameEl.textContent = tpl.name;

    const badge = document.createElement('span');
    badge.className = tpl.is_builtin ? 'badge' : 'badge badge-neutral';
    badge.textContent = tpl.is_builtin ? 'Embutido' : tpl.category || 'Personalizado';

    top.append(nameEl, badge);

    const desc = document.createElement('p');
    desc.className = 'template-card-desc';
    desc.textContent = tpl.description || 'Modelo Markdown pronto para uso.';

    const footer = document.createElement('div');
    footer.className = 'template-card-actions';

    const useBtn = document.createElement('button');
    useBtn.type = 'button';
    useBtn.className = 'btn btn-primary btn-sm';
    useBtn.setAttribute('data-testid', `use-template-${tpl.id}`);
    useBtn.textContent = 'Usar template';
    useBtn.addEventListener('click', () => options.onSelectTemplate(tpl));
    footer.appendChild(useBtn);

    if (!tpl.is_builtin && !options.isWorkspaceSuspended) {
      const delBtn = document.createElement('button');
      delBtn.type = 'button';
      delBtn.className = 'btn btn-danger btn-sm';
      delBtn.setAttribute('data-testid', `delete-template-${tpl.id}`);
      delBtn.textContent = 'Excluir';
      delBtn.addEventListener('click', () => {
        void options.onDeleteTemplate(tpl.id);
      });
      footer.appendChild(delBtn);
    }

    item.append(top, desc, footer);
    grid.appendChild(item);
  }

  card.appendChild(grid);
  backdrop.appendChild(card);
  return backdrop;
}
