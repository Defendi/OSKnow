import type { AdminImportJob, AdminWorkspace, ImportJobStatus } from '@/domain/models';
import type { ApiClient } from '@/infrastructure/api-client';

export interface AdminImportsModalState {
  loading: boolean;
  busyJobId: string | null;
  error: string | null;
  feedback: string | null;
  imports: AdminImportJob[];
  total: number;
  search: string;
  statusFilter: string;
  workspaceFilter: string;
  limit: number;
  offset: number;
  cancelTarget: AdminImportJob | null;
  deleteTarget: AdminImportJob | null;
  deleteAlsoDocument: boolean;
  documentsModified: boolean;
}

export interface AdminImportsModalProps {
  api: ApiClient;
  state: AdminImportsModalState;
  workspaces: AdminWorkspace[];
  onClose: () => void;
  onReload: () => Promise<void>;
  onRender: () => void;
}

export function createInitialAdminImportsState(): AdminImportsModalState {
  return {
    loading: false,
    busyJobId: null,
    error: null,
    feedback: null,
    imports: [],
    total: 0,
    search: '',
    statusFilter: '',
    workspaceFilter: '',
    limit: 50,
    offset: 0,
    cancelTarget: null,
    deleteTarget: null,
    deleteAlsoDocument: false,
    documentsModified: false,
  };
}

export function buildAdminImportsModal(props: AdminImportsModalProps): HTMLElement {
  const { api, state, workspaces, onClose, onReload, onRender } = props;

  const backdrop = document.createElement('div');
  backdrop.className = 'modal-backdrop';
  backdrop.addEventListener('click', (e) => {
    if (e.target === backdrop) {
      onClose();
    }
  });

  const card = document.createElement('div');
  card.className = 'modal-card admin-modal-card';
  card.setAttribute('data-testid', 'admin-imports-modal');
  card.setAttribute('role', 'dialog');
  card.setAttribute('aria-modal', 'true');
  card.setAttribute('aria-label', 'Importações Administrativas');

  // Header
  const header = document.createElement('div');
  header.className = 'admin-modal-header';

  const titleWrap = document.createElement('div');
  const title = document.createElement('h3');
  title.style.margin = '0';
  title.textContent = 'Importações de Documentos (Admin)';
  const subtitle = document.createElement('p');
  subtitle.style.margin = '0.2rem 0 0 0';
  subtitle.style.fontSize = '0.82rem';
  subtitle.style.color = 'var(--text-secondary)';
  subtitle.textContent =
    'Visão global de importações em todos os workspaces, com cancelamento de jobs ativos e limpeza de artefatos.';
  titleWrap.append(title, subtitle);

  const headerActions = document.createElement('div');
  headerActions.style.display = 'flex';
  headerActions.style.gap = '0.4rem';

  const refreshBtn = document.createElement('button');
  refreshBtn.type = 'button';
  refreshBtn.className = 'btn btn-secondary btn-sm';
  refreshBtn.setAttribute('data-testid', 'admin-imports-refresh-btn');
  refreshBtn.disabled = state.loading;
  refreshBtn.textContent = state.loading ? 'Atualizando...' : 'Atualizar';
  refreshBtn.addEventListener('click', () => {
    void onReload();
  });

  const closeBtn = document.createElement('button');
  closeBtn.type = 'button';
  closeBtn.className = 'btn btn-ghost btn-sm';
  closeBtn.setAttribute('data-testid', 'admin-imports-close-btn');
  closeBtn.textContent = 'Fechar';
  closeBtn.addEventListener('click', onClose);

  headerActions.append(refreshBtn, closeBtn);
  header.append(titleWrap, headerActions);
  card.appendChild(header);

  // Feedback / Error
  if (state.feedback) {
    const fb = document.createElement('div');
    fb.className = 'alert alert-success';
    fb.setAttribute('data-testid', 'admin-imports-feedback-banner');
    fb.textContent = state.feedback;
    card.appendChild(fb);
  }
  if (state.error) {
    const errEl = document.createElement('div');
    errEl.className = 'alert alert-danger';
    errEl.setAttribute('role', 'alert');
    errEl.setAttribute('data-testid', 'admin-imports-error-banner');
    errEl.textContent = state.error;
    card.appendChild(errEl);
  }

  // Body
  const body = document.createElement('div');
  body.className = 'admin-modal-body';

  const section = document.createElement('div');
  section.className = 'admin-section';

  // Filters
  const filtersForm = document.createElement('form');
  filtersForm.className = 'admin-filters-row';
  filtersForm.addEventListener('submit', (e) => {
    e.preventDefault();
    state.offset = 0;
    void onReload();
  });

  const searchInput = document.createElement('input');
  searchInput.type = 'search';
  searchInput.className = 'form-input';
  searchInput.placeholder = 'Buscar por arquivo, nome ou e-mail do dono...';
  searchInput.value = state.search;
  searchInput.setAttribute('data-testid', 'admin-imports-search');
  searchInput.addEventListener('input', () => {
    state.search = searchInput.value;
  });

  const statusSel = document.createElement('select');
  statusSel.className = 'form-input';
  statusSel.setAttribute('data-testid', 'admin-imports-filter-status');
  const statusOptions: ReadonlyArray<readonly [string, string]> = [
    ['', 'Todos os status'],
    ['pendente', 'Pendente'],
    ['processando', 'Processando'],
    ['concluído', 'Concluído'],
    ['erro', 'Erro'],
    ['cancelado', 'Cancelado'],
  ];
  for (const [val, label] of statusOptions) {
    const opt = document.createElement('option');
    opt.value = val;
    opt.textContent = label;
    opt.selected = state.statusFilter === val;
    statusSel.appendChild(opt);
  }
  statusSel.addEventListener('change', () => {
    state.statusFilter = statusSel.value;
    state.offset = 0;
    void onReload();
  });

  const wsSel = document.createElement('select');
  wsSel.className = 'form-input';
  wsSel.setAttribute('data-testid', 'admin-imports-filter-workspace');
  const allWsOpt = document.createElement('option');
  allWsOpt.value = '';
  allWsOpt.textContent = 'Todos os workspaces';
  allWsOpt.selected = state.workspaceFilter === '';
  wsSel.appendChild(allWsOpt);
  for (const ws of workspaces) {
    const opt = document.createElement('option');
    opt.value = ws.id;
    opt.textContent = ws.name;
    opt.selected = state.workspaceFilter === ws.id;
    wsSel.appendChild(opt);
  }
  wsSel.addEventListener('change', () => {
    state.workspaceFilter = wsSel.value;
    state.offset = 0;
    void onReload();
  });

  const filterBtn = document.createElement('button');
  filterBtn.type = 'submit';
  filterBtn.className = 'btn btn-secondary btn-sm';
  filterBtn.setAttribute('data-testid', 'admin-imports-filter-btn');
  filterBtn.textContent = 'Filtrar';

  filtersForm.append(searchInput, statusSel, wsSel, filterBtn);
  section.appendChild(filtersForm);

  // Summary count
  const summaryNote = document.createElement('p');
  summaryNote.className = 'admin-hint';
  summaryNote.setAttribute('data-testid', 'admin-imports-total');
  summaryNote.textContent = `Total: ${state.total} importação(ões).`;
  section.appendChild(summaryNote);

  // Cancel confirmation dialog
  if (state.cancelTarget) {
    section.appendChild(buildCancelConfirmPanel(api, state, onReload, onRender));
  }

  // Delete confirmation dialog
  if (state.deleteTarget) {
    section.appendChild(buildDeleteConfirmPanel(api, state, onReload, onRender));
  }

  if (state.loading && state.imports.length === 0) {
    const loadingText = document.createElement('p');
    loadingText.style.color = 'var(--text-secondary)';
    loadingText.textContent = 'Carregando importações...';
    section.appendChild(loadingText);
  } else if (state.imports.length === 0) {
    const emptyText = document.createElement('p');
    emptyText.style.color = 'var(--text-secondary)';
    emptyText.setAttribute('data-testid', 'admin-imports-empty');
    emptyText.textContent = 'Nenhuma importação encontrada para os filtros aplicados.';
    section.appendChild(emptyText);
  } else {
    section.appendChild(buildImportsTable(state, onRender));
  }

  // Pagination
  if (state.total > state.limit) {
    const pagination = document.createElement('div');
    pagination.style.display = 'flex';
    pagination.style.justifyContent = 'space-between';
    pagination.style.alignItems = 'center';
    pagination.style.marginTop = '0.5rem';

    const pageInfo = document.createElement('span');
    pageInfo.style.fontSize = '0.8rem';
    pageInfo.style.color = 'var(--text-secondary)';
    const startItem = state.offset + 1;
    const endItem = Math.min(state.offset + state.imports.length, state.total);
    pageInfo.textContent = `Exibindo ${startItem}–${endItem} de ${state.total}`;

    const navBtns = document.createElement('div');
    navBtns.style.display = 'flex';
    navBtns.style.gap = '0.4rem';

    const prevBtn = document.createElement('button');
    prevBtn.type = 'button';
    prevBtn.className = 'btn btn-secondary btn-sm';
    prevBtn.setAttribute('data-testid', 'admin-imports-prev-page');
    prevBtn.textContent = 'Anterior';
    prevBtn.disabled = state.loading || state.offset <= 0;
    prevBtn.addEventListener('click', () => {
      state.offset = Math.max(0, state.offset - state.limit);
      void onReload();
    });

    const nextBtn = document.createElement('button');
    nextBtn.type = 'button';
    nextBtn.className = 'btn btn-secondary btn-sm';
    nextBtn.setAttribute('data-testid', 'admin-imports-next-page');
    nextBtn.textContent = 'Próxima';
    nextBtn.disabled = state.loading || state.offset + state.limit >= state.total;
    nextBtn.addEventListener('click', () => {
      state.offset += state.limit;
      void onReload();
    });

    navBtns.append(prevBtn, nextBtn);
    pagination.append(pageInfo, navBtns);
    section.appendChild(pagination);
  }

  body.appendChild(section);
  card.appendChild(body);
  backdrop.appendChild(card);
  return backdrop;
}

function buildCancelConfirmPanel(
  api: ApiClient,
  state: AdminImportsModalState,
  onReload: () => Promise<void>,
  onRender: () => void,
): HTMLElement {
  const target = state.cancelTarget;
  const panel = document.createElement('div');
  panel.className = 'admin-subpanel';
  panel.style.borderColor = 'var(--status-warning)';
  panel.setAttribute('data-testid', 'admin-imports-cancel-confirm');

  if (!target) {
    return panel;
  }

  const heading = document.createElement('h4');
  heading.style.margin = '0';
  heading.textContent = `Confirmar cancelamento — ${target.filename}`;

  const desc = document.createElement('p');
  desc.style.margin = '0.25rem 0';
  desc.style.fontSize = '0.85rem';
  const ownerLabel = target.owner_name || target.owner_email || target.owner_id || 'desconhecido';
  desc.textContent = `O job de importação do arquivo "${target.filename}" (dono: ${ownerLabel}) será marcado como cancelado e ignorado pelo processamento.`;

  const actions = document.createElement('div');
  actions.className = 'modal-actions';

  const abortBtn = document.createElement('button');
  abortBtn.type = 'button';
  abortBtn.className = 'btn btn-secondary btn-sm';
  abortBtn.setAttribute('data-testid', 'admin-imports-cancel-abort');
  abortBtn.textContent = 'Voltar';
  abortBtn.disabled = state.busyJobId === target.id;
  abortBtn.addEventListener('click', () => {
    state.cancelTarget = null;
    onRender();
  });

  const confirmBtn = document.createElement('button');
  confirmBtn.type = 'button';
  confirmBtn.className = 'btn btn-danger btn-sm';
  confirmBtn.setAttribute('data-testid', 'admin-imports-cancel-confirm-btn');
  confirmBtn.disabled = state.busyJobId === target.id;
  confirmBtn.textContent =
    state.busyJobId === target.id ? 'Cancelando...' : 'Confirmar cancelamento';
  confirmBtn.addEventListener('click', async () => {
    state.busyJobId = target.id;
    state.error = null;
    state.feedback = null;
    onRender();
    try {
      await api.cancelAdminImport(target.id);
      state.cancelTarget = null;
      state.feedback = `Importação "${target.filename}" cancelada com sucesso.`;
      await onReload();
    } catch (err) {
      state.error = extractErrorMessage(err);
    } finally {
      state.busyJobId = null;
      onRender();
    }
  });

  actions.append(abortBtn, confirmBtn);
  panel.append(heading, desc, actions);
  return panel;
}

function buildDeleteConfirmPanel(
  api: ApiClient,
  state: AdminImportsModalState,
  onReload: () => Promise<void>,
  onRender: () => void,
): HTMLElement {
  const target = state.deleteTarget;
  const panel = document.createElement('div');
  panel.className = 'admin-subpanel';
  panel.style.borderColor = 'var(--status-danger)';
  panel.setAttribute('data-testid', 'admin-imports-delete-confirm');

  if (!target) {
    return panel;
  }

  const heading = document.createElement('h4');
  heading.style.margin = '0';
  heading.textContent = `Confirmar exclusão — ${target.filename}`;

  const desc = document.createElement('p');
  desc.style.margin = '0.25rem 0';
  desc.style.fontSize = '0.85rem';
  desc.textContent = `Esta ação removerá o registro da importação "${target.filename}" e os arquivos armazenados na biblioteca de importação.`;

  panel.append(heading, desc);

  if (target.document_id) {
    const checkboxRow = document.createElement('label');
    checkboxRow.style.display = 'flex';
    checkboxRow.style.alignItems = 'center';
    checkboxRow.style.gap = '0.45rem';
    checkboxRow.style.fontSize = '0.85rem';
    checkboxRow.style.margin = '0.35rem 0';
    checkboxRow.style.cursor = 'pointer';

    const checkbox = document.createElement('input');
    checkbox.type = 'checkbox';
    checkbox.checked = state.deleteAlsoDocument;
    checkbox.setAttribute('data-testid', 'admin-imports-delete-doc-checkbox');
    checkbox.addEventListener('change', () => {
      state.deleteAlsoDocument = checkbox.checked;
    });

    const labelText = document.createElement('span');
    labelText.textContent = 'Excluir também o documento gerado na biblioteca';

    checkboxRow.append(checkbox, labelText);
    panel.appendChild(checkboxRow);
  }

  const actions = document.createElement('div');
  actions.className = 'modal-actions';

  const abortBtn = document.createElement('button');
  abortBtn.type = 'button';
  abortBtn.className = 'btn btn-secondary btn-sm';
  abortBtn.setAttribute('data-testid', 'admin-imports-delete-abort');
  abortBtn.textContent = 'Voltar';
  abortBtn.disabled = state.busyJobId === target.id;
  abortBtn.addEventListener('click', () => {
    state.deleteTarget = null;
    state.deleteAlsoDocument = false;
    onRender();
  });

  const confirmBtn = document.createElement('button');
  confirmBtn.type = 'button';
  confirmBtn.className = 'btn btn-danger btn-sm';
  confirmBtn.setAttribute('data-testid', 'admin-imports-delete-confirm-btn');
  confirmBtn.disabled = state.busyJobId === target.id;
  confirmBtn.textContent = state.busyJobId === target.id ? 'Excluindo...' : 'Confirmar exclusão';
  confirmBtn.addEventListener('click', async () => {
    state.busyJobId = target.id;
    state.error = null;
    state.feedback = null;
    onRender();
    try {
      const deleteDoc = Boolean(target.document_id && state.deleteAlsoDocument);
      const res = await api.deleteAdminImport(target.id, deleteDoc);
      if (res.document_deleted) {
        state.documentsModified = true;
      }
      state.deleteTarget = null;
      state.deleteAlsoDocument = false;
      state.feedback = res.document_deleted
        ? `Importação "${target.filename}" e documento gerado excluídos com sucesso.`
        : `Importação "${target.filename}" excluída com sucesso.`;
      await onReload();
    } catch (err) {
      state.error = extractErrorMessage(err);
    } finally {
      state.busyJobId = null;
      onRender();
    }
  });

  actions.append(abortBtn, confirmBtn);
  panel.appendChild(actions);
  return panel;
}

function buildImportsTable(state: AdminImportsModalState, onRender: () => void): HTMLElement {
  const tableWrap = document.createElement('div');
  tableWrap.className = 'import-table-wrap';

  const table = document.createElement('table');
  table.className = 'import-table';
  table.setAttribute('data-testid', 'admin-imports-table');

  const thead = document.createElement('thead');
  const headRow = document.createElement('tr');
  const headers = [
    'Arquivo',
    'Dono',
    'Workspace',
    'Caderno',
    'Status',
    'Tamanho',
    'Tentativas',
    'Data/Hora',
    'Erro',
    'Ações',
  ];
  for (const col of headers) {
    const th = document.createElement('th');
    th.textContent = col;
    headRow.appendChild(th);
  }
  thead.appendChild(headRow);
  table.appendChild(thead);

  const tbody = document.createElement('tbody');
  for (const job of state.imports) {
    const tr = document.createElement('tr');
    tr.setAttribute('data-testid', `admin-import-row-${job.id}`);

    // Arquivo
    const tdFile = document.createElement('td');
    const fileNameEl = document.createElement('div');
    fileNameEl.style.fontWeight = '600';
    fileNameEl.textContent = job.filename;
    tdFile.appendChild(fileNameEl);

    // Dono
    const tdOwner = document.createElement('td');
    tdOwner.setAttribute('data-testid', `admin-import-owner-${job.id}`);
    const ownerNameEl = document.createElement('div');
    ownerNameEl.style.fontWeight = '600';
    ownerNameEl.textContent = job.owner_name || '—';
    const ownerEmailEl = document.createElement('div');
    ownerEmailEl.className = 'mono';
    ownerEmailEl.style.fontSize = '0.76rem';
    ownerEmailEl.style.color = 'var(--text-secondary)';
    ownerEmailEl.textContent = job.owner_email || '—';
    tdOwner.append(ownerNameEl, ownerEmailEl);

    // Workspace
    const tdWs = document.createElement('td');
    tdWs.textContent = job.workspace_name || job.workspace_id || '—';

    // Caderno
    const tdNb = document.createElement('td');
    tdNb.textContent = job.notebook_name || job.notebook_id || '—';

    // Status
    const tdStatus = document.createElement('td');
    const statusBadge = document.createElement('span');
    statusBadge.className = `badge badge-status-${normalizeImportStatusClass(job.status)}`;
    statusBadge.setAttribute('data-testid', `admin-import-status-${job.id}`);
    statusBadge.textContent = job.status;
    tdStatus.appendChild(statusBadge);

    // Tamanho
    const tdSize = document.createElement('td');
    tdSize.className = 'mono';
    tdSize.textContent = formatBytes(job.size_bytes);

    // Tentativas
    const tdAttempts = document.createElement('td');
    tdAttempts.className = 'mono';
    tdAttempts.textContent = String(job.attempts);

    // Data/Hora
    const tdDate = document.createElement('td');
    tdDate.className = 'mono';
    tdDate.style.fontSize = '0.76rem';
    tdDate.textContent = formatDateTime(job.created_at);

    // Erro
    const tdError = document.createElement('td');
    tdError.style.fontSize = '0.78rem';
    tdError.style.color = job.status === 'erro' ? 'var(--status-danger)' : 'var(--text-secondary)';
    tdError.textContent = job.error_message || '—';

    // Ações
    const tdActions = document.createElement('td');
    tdActions.style.display = 'flex';
    tdActions.style.gap = '0.35rem';
    tdActions.style.alignItems = 'center';

    const isBusy = state.busyJobId === job.id;
    const isActive = job.status === 'pendente' || job.status === 'processando';

    if (isActive) {
      const cancelBtn = document.createElement('button');
      cancelBtn.type = 'button';
      cancelBtn.className = 'btn btn-secondary btn-sm';
      cancelBtn.setAttribute('data-testid', `admin-import-cancel-${job.id}`);
      cancelBtn.textContent = 'Cancelar';
      cancelBtn.disabled = isBusy;
      cancelBtn.addEventListener('click', () => {
        state.cancelTarget = job;
        state.deleteTarget = null;
        state.deleteAlsoDocument = false;
        state.error = null;
        state.feedback = null;
        onRender();
      });
      tdActions.appendChild(cancelBtn);
    }

    const deleteBtn = document.createElement('button');
    deleteBtn.type = 'button';
    deleteBtn.className = 'btn btn-danger btn-sm';
    deleteBtn.setAttribute('data-testid', `admin-import-delete-${job.id}`);
    deleteBtn.textContent = 'Excluir';
    const isProcessing = job.status === 'processando';
    deleteBtn.disabled = isBusy || isProcessing;
    if (isProcessing) {
      deleteBtn.title = 'Cancele o job em processamento antes de excluir';
    }
    deleteBtn.addEventListener('click', () => {
      state.deleteTarget = job;
      state.cancelTarget = null;
      state.deleteAlsoDocument = false;
      state.error = null;
      state.feedback = null;
      onRender();
    });
    tdActions.appendChild(deleteBtn);

    tr.append(
      tdFile,
      tdOwner,
      tdWs,
      tdNb,
      tdStatus,
      tdSize,
      tdAttempts,
      tdDate,
      tdError,
      tdActions,
    );
    tbody.appendChild(tr);
  }

  table.appendChild(tbody);
  tableWrap.appendChild(table);
  return tableWrap;
}

export function normalizeImportStatusClass(status: ImportJobStatus | string): string {
  switch (status) {
    case 'concluído':
      return 'concluido';
    case 'processando':
      return 'processando';
    case 'erro':
      return 'erro';
    case 'cancelado':
      return 'cancelado';
    default:
      return 'pendente';
  }
}

function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) return '0 B';
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

function formatDateTime(iso: string): string {
  if (!iso) return '—';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString('pt-BR');
}

function extractErrorMessage(err: unknown): string {
  if (err instanceof Error && err.message) {
    return err.message;
  }
  return 'Erro ao executar operação de importação.';
}
