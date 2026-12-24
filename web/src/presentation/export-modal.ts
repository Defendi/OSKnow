import type {
  DocumentItem,
  ExportDocumentsInput,
  ExportFormat,
  ExportScope,
  Notebook,
} from '@/domain/models';

export interface ExportModalState {
  scope: ExportScope;
  format: ExportFormat;
  selectedDocumentIds: Set<string>;
  selectedNotebookId: string;
  loading: boolean;
  error: string | null;
  successMessage: string | null;
}

export function createInitialExportModalState(
  initialScope: ExportScope = 'document',
  initialNotebookId = '',
  preselectedDocIds: Iterable<string> = [],
): ExportModalState {
  return {
    scope: initialScope,
    format: 'markdown',
    selectedDocumentIds: new Set(preselectedDocIds),
    selectedNotebookId: initialNotebookId,
    loading: false,
    error: null,
    successMessage: null,
  };
}

export interface ExportModalOptions {
  state: ExportModalState;
  activeDocument: DocumentItem | null;
  documents: DocumentItem[];
  notebooks: Notebook[];
  workspaceName: string;
  onExport: (payload: ExportDocumentsInput) => Promise<void>;
  onPrintCurrent?: () => void;
  onClose: () => void;
  onRender: () => void;
}

const FORMAT_OPTIONS: Array<{ value: ExportFormat; label: string; description: string }> = [
  {
    value: 'markdown',
    label: 'Markdown (.md / .zip)',
    description: 'Frontmatter YAML preservando tags e anexos relativos.',
  },
  {
    value: 'pdf',
    label: 'PDF Editorial (.pdf)',
    description: 'Documento limpo para leitura, distribuição e impressão.',
  },
  {
    value: 'zip',
    label: 'Pacote ZIP (.zip)',
    description: 'Estrutura de pastas por coleção e caderno com Markdown + anexos.',
  },
  {
    value: 'onenote',
    label: 'Padrão OneNote (.zip)',
    description: 'Pacote hierárquico (.mht + .html + assets + índice navegável).',
  },
];

export function buildExportModal(options: ExportModalOptions): HTMLElement {
  const {
    state,
    activeDocument,
    documents,
    notebooks,
    workspaceName,
    onExport,
    onPrintCurrent,
    onClose,
    onRender,
  } = options;

  const backdrop = document.createElement('div');
  backdrop.className = 'modal-backdrop';
  backdrop.setAttribute('data-testid', 'export-modal');

  const card = document.createElement('div');
  card.className = 'modal-card export-modal-card';
  card.setAttribute('role', 'dialog');
  card.setAttribute('aria-modal', 'true');
  card.setAttribute('aria-label', 'Exportar conhecimento');

  const header = document.createElement('div');
  header.className = 'modal-header-row';
  const title = document.createElement('h2');
  title.style.margin = '0';
  title.textContent = 'Exportar';

  const closeBtn = document.createElement('button');
  closeBtn.type = 'button';
  closeBtn.className = 'btn btn-ghost btn-sm';
  closeBtn.textContent = 'Fechar';
  closeBtn.addEventListener('click', onClose);
  header.append(title, closeBtn);
  card.appendChild(header);

  if (state.error) {
    const err = document.createElement('div');
    err.className = 'banner-error';
    err.setAttribute('data-testid', 'export-error-banner');
    err.textContent = state.error;
    card.appendChild(err);
  }

  if (state.successMessage) {
    const ok = document.createElement('div');
    ok.className = 'banner-success';
    ok.setAttribute('data-testid', 'export-success-banner');
    ok.textContent = state.successMessage;
    card.appendChild(ok);
  }

  // 1. Escopo
  const scopeSection = document.createElement('div');
  scopeSection.className = 'export-section';
  const scopeLabel = document.createElement('label');
  scopeLabel.className = 'export-section-label';
  scopeLabel.textContent = 'Escopo da exportação';
  scopeSection.appendChild(scopeLabel);

  const scopeGrid = document.createElement('div');
  scopeGrid.className = 'export-options-grid';

  const scopes: Array<{ value: ExportScope; label: string; disabled: boolean; hint: string }> = [
    {
      value: 'document',
      label: 'Nota atual',
      disabled: !activeDocument,
      hint: activeDocument ? activeDocument.title : 'Nenhuma nota aberta',
    },
    {
      value: 'selection',
      label: `Notas selecionadas (${state.selectedDocumentIds.size})`,
      disabled: documents.length === 0,
      hint: 'Escolha uma ou mais notas abaixo',
    },
    {
      value: 'notebook',
      label: 'Caderno inteiro',
      disabled: notebooks.length === 0,
      hint: 'Todas as notas ativas do caderno',
    },
    {
      value: 'workspace',
      label: 'Workspace inteiro',
      disabled: false,
      hint: workspaceName || 'Todas as coleções e cadernos ativos',
    },
  ];

  for (const sc of scopes) {
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = `export-option-card ${state.scope === sc.value ? 'is-selected' : ''}`;
    btn.setAttribute('data-testid', `export-scope-${sc.value}`);
    btn.disabled = sc.disabled || state.loading;

    const strong = document.createElement('strong');
    strong.textContent = sc.label;
    const small = document.createElement('span');
    small.className = 'export-option-hint';
    small.textContent = sc.hint;
    btn.append(strong, small);

    btn.addEventListener('click', () => {
      state.scope = sc.value;
      state.error = null;
      if (sc.value === 'notebook' && !state.selectedNotebookId && notebooks[0]) {
        state.selectedNotebookId = notebooks[0].id;
      }
      onRender();
    });
    scopeGrid.appendChild(btn);
  }
  scopeSection.appendChild(scopeGrid);
  card.appendChild(scopeSection);

  // Detalhes contextuais do escopo
  if (state.scope === 'selection') {
    const selBox = document.createElement('div');
    selBox.className = 'export-selection-box';
    selBox.setAttribute('data-testid', 'export-selection-list');

    const selHeader = document.createElement('div');
    selHeader.className = 'export-selection-header';
    const selInfo = document.createElement('span');
    selInfo.textContent = `Selecione as notas (${state.selectedDocumentIds.size} de ${documents.length})`;
    const toggleAllBtn = document.createElement('button');
    toggleAllBtn.type = 'button';
    toggleAllBtn.className = 'btn btn-ghost btn-sm';
    const allSelected = documents.length > 0 && state.selectedDocumentIds.size === documents.length;
    toggleAllBtn.textContent = allSelected ? 'Desmarcar todas' : 'Selecionar todas';
    toggleAllBtn.addEventListener('click', () => {
      if (allSelected) {
        state.selectedDocumentIds.clear();
      } else {
        for (const d of documents) {
          state.selectedDocumentIds.add(d.id);
        }
      }
      onRender();
    });
    selHeader.append(selInfo, toggleAllBtn);
    selBox.appendChild(selHeader);

    const listEl = document.createElement('div');
    listEl.className = 'export-doc-checkbox-list';
    for (const doc of documents) {
      const row = document.createElement('label');
      row.className = 'export-doc-checkbox-row';
      const cb = document.createElement('input');
      cb.type = 'checkbox';
      cb.checked = state.selectedDocumentIds.has(doc.id);
      cb.setAttribute('data-testid', `export-doc-checkbox-${doc.id}`);
      cb.addEventListener('change', () => {
        if (cb.checked) {
          state.selectedDocumentIds.add(doc.id);
        } else {
          state.selectedDocumentIds.delete(doc.id);
        }
        onRender();
      });
      const span = document.createElement('span');
      span.textContent = doc.title;
      row.append(cb, span);
      listEl.appendChild(row);
    }
    selBox.appendChild(listEl);
    card.appendChild(selBox);
  } else if (state.scope === 'notebook') {
    const nbBox = document.createElement('div');
    nbBox.className = 'export-section';
    const nbLabel = document.createElement('label');
    nbLabel.className = 'export-section-label';
    nbLabel.textContent = 'Caderno';
    const select = document.createElement('select');
    select.className = 'input';
    select.setAttribute('data-testid', 'export-notebook-select');
    for (const nb of notebooks) {
      const opt = document.createElement('option');
      opt.value = nb.id;
      opt.textContent = nb.name;
      opt.selected = nb.id === state.selectedNotebookId;
      select.appendChild(opt);
    }
    select.addEventListener('change', () => {
      state.selectedNotebookId = select.value;
    });
    nbBox.append(nbLabel, select);
    card.appendChild(nbBox);
  }

  // 2. Formato
  const fmtSection = document.createElement('div');
  fmtSection.className = 'export-section';
  const fmtLabel = document.createElement('label');
  fmtLabel.className = 'export-section-label';
  fmtLabel.textContent = 'Formato de saída';
  fmtSection.appendChild(fmtLabel);

  const fmtGrid = document.createElement('div');
  fmtGrid.className = 'export-options-grid';

  for (const fmt of FORMAT_OPTIONS) {
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = `export-option-card ${state.format === fmt.value ? 'is-selected' : ''}`;
    btn.setAttribute('data-testid', `export-format-${fmt.value}`);
    btn.disabled = state.loading;

    const strong = document.createElement('strong');
    strong.textContent = fmt.label;
    const small = document.createElement('span');
    small.className = 'export-option-hint';
    small.textContent = fmt.description;
    btn.append(strong, small);

    btn.addEventListener('click', () => {
      state.format = fmt.value;
      state.error = null;
      onRender();
    });
    fmtGrid.appendChild(btn);
  }
  fmtSection.appendChild(fmtGrid);
  card.appendChild(fmtSection);

  // Rodapé de ações
  const footer = document.createElement('div');
  footer.className = 'modal-footer-row';

  if (activeDocument && onPrintCurrent) {
    const printBtn = document.createElement('button');
    printBtn.type = 'button';
    printBtn.className = 'btn btn-ghost';
    printBtn.setAttribute('data-testid', 'export-print-btn');
    printBtn.textContent = 'Imprimir nota atual';
    printBtn.disabled = state.loading;
    printBtn.addEventListener('click', () => {
      onPrintCurrent();
    });
    footer.appendChild(printBtn);
  }

  const actionGroup = document.createElement('div');
  actionGroup.style.display = 'flex';
  actionGroup.style.gap = '0.5rem';
  actionGroup.style.marginLeft = 'auto';

  const cancelBtn = document.createElement('button');
  cancelBtn.type = 'button';
  cancelBtn.className = 'btn btn-ghost';
  cancelBtn.textContent = 'Cancelar';
  cancelBtn.disabled = state.loading;
  cancelBtn.addEventListener('click', onClose);

  const submitBtn = document.createElement('button');
  submitBtn.type = 'button';
  submitBtn.className = 'btn btn-primary';
  submitBtn.setAttribute('data-testid', 'export-submit-btn');
  submitBtn.disabled = state.loading;
  submitBtn.textContent = state.loading ? 'Gerando exportação...' : 'Baixar exportação';

  submitBtn.addEventListener('click', () => {
    const payload: ExportDocumentsInput = {
      scope: state.scope,
      format: state.format,
    };
    if (state.scope === 'document') {
      if (!activeDocument) {
        state.error = 'Selecione uma nota antes de exportar.';
        onRender();
        return;
      }
      payload.document_id = activeDocument.id;
    } else if (state.scope === 'selection') {
      const ids = Array.from(state.selectedDocumentIds);
      if (ids.length === 0) {
        state.error = 'Selecione ao menos uma nota para exportar.';
        onRender();
        return;
      }
      payload.document_ids = ids;
    } else if (state.scope === 'notebook') {
      const nbId = state.selectedNotebookId || notebooks[0]?.id || '';
      if (!nbId) {
        state.error = 'Selecione um caderno válido.';
        onRender();
        return;
      }
      payload.notebook_id = nbId;
    }

    void onExport(payload);
  });

  actionGroup.append(cancelBtn, submitBtn);
  footer.appendChild(actionGroup);
  card.appendChild(footer);

  backdrop.appendChild(card);
  backdrop.addEventListener('click', (e) => {
    if (e.target === backdrop && !state.loading) {
      onClose();
    }
  });

  return backdrop;
}
