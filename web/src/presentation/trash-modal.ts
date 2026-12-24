import type { TrashDocument } from '@/domain/models';

export interface TrashModalState {
  retentionDays: number;
  items: TrashDocument[];
  loading: boolean;
  error: string | null;
  confirmPurgeDocId: string | null;
}

export function createInitialTrashModalState(): TrashModalState {
  return {
    retentionDays: 30,
    items: [],
    loading: false,
    error: null,
    confirmPurgeDocId: null,
  };
}

export interface TrashModalOptions {
  state: TrashModalState;
  onRestore: (doc: TrashDocument) => Promise<void>;
  onPurge: (doc: TrashDocument) => Promise<void>;
  onRefresh: () => Promise<void>;
  onClose: () => void;
  onRender: () => void;
}

export function buildTrashModal(options: TrashModalOptions): HTMLElement {
  const { state, onRestore, onPurge, onRefresh, onClose, onRender } = options;

  const backdrop = document.createElement('div');
  backdrop.className = 'modal-backdrop';
  backdrop.setAttribute('data-testid', 'trash-modal');

  const card = document.createElement('div');
  card.className = 'modal-card trash-modal-card';
  card.setAttribute('role', 'dialog');
  card.setAttribute('aria-modal', 'true');
  card.setAttribute('aria-label', 'Lixeira');

  const header = document.createElement('div');
  header.className = 'modal-header-row';
  const title = document.createElement('h2');
  title.style.margin = '0';
  title.textContent = `Lixeira (${state.items.length})`;
  const subtitle = document.createElement('span');
  subtitle.className = 'badge badge-neutral';
  subtitle.textContent = `Retenção: ${state.retentionDays} dias`;

  const headerActions = document.createElement('div');
  headerActions.style.display = 'flex';
  headerActions.style.gap = '0.4rem';
  headerActions.style.alignItems = 'center';

  const refreshBtn = document.createElement('button');
  refreshBtn.type = 'button';
  refreshBtn.className = 'btn btn-ghost btn-sm';
  refreshBtn.textContent = 'Atualizar';
  refreshBtn.addEventListener('click', () => {
    void onRefresh();
  });

  const closeBtn = document.createElement('button');
  closeBtn.type = 'button';
  closeBtn.className = 'btn btn-ghost btn-sm';
  closeBtn.textContent = 'Fechar';
  closeBtn.addEventListener('click', onClose);

  headerActions.append(subtitle, refreshBtn, closeBtn);
  header.append(title, headerActions);
  card.appendChild(header);

  if (state.error) {
    const errBox = document.createElement('div');
    errBox.className = 'banner-error';
    errBox.setAttribute('data-testid', 'trash-error-banner');
    errBox.textContent = state.error;
    card.appendChild(errBox);
  }

  if (state.loading) {
    const loading = document.createElement('p');
    loading.className = 'empty-hint';
    loading.textContent = 'Carregando itens da Lixeira...';
    card.appendChild(loading);
  } else if (state.items.length === 0) {
    const empty = document.createElement('p');
    empty.className = 'empty-hint';
    empty.setAttribute('data-testid', 'trash-empty-state');
    empty.textContent = 'A Lixeira deste workspace está vazia.';
    card.appendChild(empty);
  } else {
    const list = document.createElement('div');
    list.className = 'trash-list';

    for (const item of state.items) {
      const row = document.createElement('div');
      row.className = 'trash-item-row';
      row.setAttribute('data-testid', `trash-item-${item.document_id}`);

      const info = document.createElement('div');
      info.className = 'trash-item-info';

      const docTitle = document.createElement('strong');
      docTitle.textContent = item.title;

      const meta = document.createElement('div');
      meta.className = 'trash-item-meta';
      const deletedLabel = formatTrashDate(item.deleted_at);
      const nbLabel = item.notebook_name ? `Caderno: ${item.notebook_name} • ` : '';
      meta.textContent = `${nbLabel}Excluída em ${deletedLabel}`;

      const badge = document.createElement('span');
      badge.className = `badge ${item.days_remaining <= 5 ? 'badge-danger' : 'badge-neutral'}`;
      badge.textContent =
        item.days_remaining === 1 ? '1 dia restante' : `${item.days_remaining} dias restantes`;

      info.append(docTitle, meta, badge);

      const actions = document.createElement('div');
      actions.className = 'trash-item-actions';

      const restoreBtn = document.createElement('button');
      restoreBtn.type = 'button';
      restoreBtn.className = 'btn btn-secondary btn-sm';
      restoreBtn.setAttribute('data-testid', `trash-restore-${item.document_id}`);
      restoreBtn.textContent = 'Restaurar';
      restoreBtn.addEventListener('click', () => {
        void onRestore(item);
      });

      if (state.confirmPurgeDocId === item.document_id) {
        const confirmBtn = document.createElement('button');
        confirmBtn.type = 'button';
        confirmBtn.className = 'btn btn-danger btn-sm';
        confirmBtn.setAttribute('data-testid', `trash-confirm-purge-${item.document_id}`);
        confirmBtn.textContent = 'Confirmar exclusão definitiva';
        confirmBtn.addEventListener('click', () => {
          void onPurge(item);
        });

        const cancelBtn = document.createElement('button');
        cancelBtn.type = 'button';
        cancelBtn.className = 'btn btn-ghost btn-sm';
        cancelBtn.textContent = 'Cancelar';
        cancelBtn.addEventListener('click', () => {
          state.confirmPurgeDocId = null;
          onRender();
        });

        actions.append(restoreBtn, confirmBtn, cancelBtn);
      } else {
        const purgeBtn = document.createElement('button');
        purgeBtn.type = 'button';
        purgeBtn.className = 'btn btn-danger btn-sm';
        purgeBtn.setAttribute('data-testid', `trash-purge-${item.document_id}`);
        purgeBtn.textContent = 'Excluir permanentemente';
        purgeBtn.addEventListener('click', () => {
          state.confirmPurgeDocId = item.document_id;
          onRender();
        });

        actions.append(restoreBtn, purgeBtn);
      }

      row.append(info, actions);
      list.appendChild(row);
    }

    card.appendChild(list);
  }

  backdrop.appendChild(card);

  backdrop.addEventListener('click', (e) => {
    if (e.target === backdrop) {
      onClose();
    }
  });

  return backdrop;
}

function formatTrashDate(iso: string): string {
  const dt = new Date(iso);
  if (Number.isNaN(dt.getTime())) {
    return iso;
  }
  return dt.toLocaleDateString('pt-BR', { day: '2-digit', month: '2-digit', year: 'numeric' });
}
