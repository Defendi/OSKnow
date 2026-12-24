import type { CreateShareLinkResult, ShareLink } from '@/domain/models';

export interface ShareModalState {
  links: ShareLink[];
  loading: boolean;
  creating: boolean;
  revokingId: string | null;
  error: string | null;
  labelInput: string;
  expirationChoice: 'none' | '24h' | '7d' | '30d';
  newlyCreated: CreateShareLinkResult | null;
  copiedFeedback: boolean;
}

export function createInitialShareModalState(): ShareModalState {
  return {
    links: [],
    loading: false,
    creating: false,
    revokingId: null,
    error: null,
    labelInput: '',
    expirationChoice: '7d',
    newlyCreated: null,
    copiedFeedback: false,
  };
}

export interface ShareModalOptions {
  state: ShareModalState;
  documentTitle: string;
  canManage: boolean;
  onCreate: (payload: { label?: string; expires_in_hours?: number }) => Promise<void>;
  onRevoke: (linkId: string) => Promise<void>;
  onClose: () => void;
  onRender: () => void;
}

export function buildShareModal(options: ShareModalOptions): HTMLElement {
  const { state, documentTitle, canManage, onCreate, onRevoke, onClose, onRender } = options;

  const backdrop = document.createElement('div');
  backdrop.className = 'modal-backdrop';
  backdrop.setAttribute('data-testid', 'share-modal');

  const card = document.createElement('div');
  card.className = 'modal-card share-modal-card';
  card.setAttribute('role', 'dialog');
  card.setAttribute('aria-modal', 'true');
  card.setAttribute('aria-label', 'Compartilhar nota');

  const header = document.createElement('div');
  header.className = 'modal-header-row';
  const titleWrap = document.createElement('div');
  const title = document.createElement('h2');
  title.style.margin = '0';
  title.textContent = 'Compartilhar nota';
  const subtitle = document.createElement('p');
  subtitle.className = 'share-modal-subtitle';
  subtitle.textContent = `Link público somente-leitura para "${documentTitle}" (não indexado por buscadores).`;
  titleWrap.append(title, subtitle);

  const closeBtn = document.createElement('button');
  closeBtn.type = 'button';
  closeBtn.className = 'btn btn-ghost btn-sm';
  closeBtn.textContent = 'Fechar';
  closeBtn.addEventListener('click', onClose);

  header.append(titleWrap, closeBtn);
  card.appendChild(header);

  if (state.error) {
    const err = document.createElement('div');
    err.className = 'banner-error';
    err.setAttribute('data-testid', 'share-error-banner');
    err.textContent = state.error;
    card.appendChild(err);
  }

  // Exibição única do link recém-criado
  if (state.newlyCreated) {
    const origin = typeof window !== 'undefined' && window.location ? window.location.origin : '';
    const fullUrl = `${origin}${state.newlyCreated.share_url}`;

    const secretBox = document.createElement('div');
    secretBox.className = 'share-created-box';
    secretBox.setAttribute('data-testid', 'share-created-box');

    const warn = document.createElement('p');
    warn.className = 'share-created-warning';
    warn.textContent =
      'Copie este link agora. Por segurança, o endereço completo é exibido uma única vez.';

    const urlRow = document.createElement('div');
    urlRow.className = 'share-created-row';

    const urlInput = document.createElement('input');
    urlInput.type = 'text';
    urlInput.readOnly = true;
    urlInput.className = 'input share-url-input';
    urlInput.setAttribute('data-testid', 'share-created-url');
    urlInput.value = fullUrl;

    const copyBtn = document.createElement('button');
    copyBtn.type = 'button';
    copyBtn.className = 'btn btn-primary btn-sm';
    copyBtn.setAttribute('data-testid', 'share-copy-btn');
    copyBtn.textContent = state.copiedFeedback ? 'Copiado!' : 'Copiar link';
    copyBtn.addEventListener('click', () => {
      const doCopy = async (): Promise<void> => {
        try {
          if (navigator.clipboard?.writeText) {
            await navigator.clipboard.writeText(fullUrl);
          } else {
            urlInput.select();
            document.execCommand('copy');
          }
          state.copiedFeedback = true;
          onRender();
        } catch {
          urlInput.select();
        }
      };
      void doCopy();
    });

    urlRow.append(urlInput, copyBtn);
    secretBox.append(warn, urlRow);
    card.appendChild(secretBox);
  }

  // Formulário de criação
  if (canManage) {
    const form = document.createElement('form');
    form.className = 'share-create-form';
    form.setAttribute('data-testid', 'share-create-form');

    const labelInput = document.createElement('input');
    labelInput.type = 'text';
    labelInput.className = 'input';
    labelInput.placeholder = 'Rótulo opcional (ex.: Revisão cliente)';
    labelInput.maxLength = 120;
    labelInput.value = state.labelInput;
    labelInput.setAttribute('data-testid', 'share-label-input');
    labelInput.addEventListener('input', () => {
      state.labelInput = labelInput.value;
    });

    const expSelect = document.createElement('select');
    expSelect.className = 'input';
    expSelect.setAttribute('data-testid', 'share-expiration-select');
    const expOptions: Array<{ value: ShareModalState['expirationChoice']; label: string }> = [
      { value: 'none', label: 'Sem expiração' },
      { value: '24h', label: 'Expira em 24 horas' },
      { value: '7d', label: 'Expira em 7 dias' },
      { value: '30d', label: 'Expira em 30 dias' },
    ];
    for (const optDef of expOptions) {
      const opt = document.createElement('option');
      opt.value = optDef.value;
      opt.textContent = optDef.label;
      opt.selected = state.expirationChoice === optDef.value;
      expSelect.appendChild(opt);
    }
    expSelect.addEventListener('change', () => {
      state.expirationChoice = expSelect.value as ShareModalState['expirationChoice'];
    });

    const createBtn = document.createElement('button');
    createBtn.type = 'submit';
    createBtn.className = 'btn btn-primary';
    createBtn.setAttribute('data-testid', 'share-create-btn');
    createBtn.disabled = state.creating;
    createBtn.textContent = state.creating ? 'Gerando...' : 'Gerar link';

    form.addEventListener('submit', (e) => {
      e.preventDefault();
      const hoursMap: Record<ShareModalState['expirationChoice'], number | undefined> = {
        none: undefined,
        '24h': 24,
        '7d': 168,
        '30d': 720,
      };
      const payload: { label?: string; expires_in_hours?: number } = {};
      const trimmedLabel = state.labelInput.trim();
      if (trimmedLabel) {
        payload.label = trimmedLabel;
      }
      const hours = hoursMap[state.expirationChoice];
      if (hours !== undefined) {
        payload.expires_in_hours = hours;
      }
      void onCreate(payload);
    });

    form.append(labelInput, expSelect, createBtn);
    card.appendChild(form);
  }

  // Lista de links existentes
  const listTitle = document.createElement('h3');
  listTitle.className = 'share-list-heading';
  listTitle.textContent = `Links criados (${state.links.length})`;
  card.appendChild(listTitle);

  if (state.loading) {
    const p = document.createElement('p');
    p.className = 'empty-hint';
    p.textContent = 'Carregando links de compartilhamento...';
    card.appendChild(p);
  } else if (state.links.length === 0) {
    const p = document.createElement('p');
    p.className = 'empty-hint';
    p.setAttribute('data-testid', 'share-empty-state');
    p.textContent = 'Nenhum link público foi criado para esta nota.';
    card.appendChild(p);
  } else {
    const list = document.createElement('div');
    list.className = 'share-links-list';

    for (const link of state.links) {
      const row = document.createElement('div');
      row.className = 'share-link-row';
      row.setAttribute('data-testid', `share-link-row-${link.id}`);

      const info = document.createElement('div');
      info.className = 'share-link-info';

      const topLine = document.createElement('div');
      topLine.className = 'share-link-top';
      const labelEl = document.createElement('strong');
      labelEl.textContent = link.label || 'Link sem rótulo';

      const badge = document.createElement('span');
      const statusText = link.revoked_at ? 'Revogado' : link.is_active ? 'Ativo' : 'Expirado';
      badge.className = `badge ${link.is_active ? 'badge-success' : 'badge-neutral'}`;
      badge.textContent = statusText;
      topLine.append(labelEl, badge);

      const meta = document.createElement('div');
      meta.className = 'share-link-meta';
      const parts = [`Criado em ${formatShareDate(link.created_at)}`];
      if (link.expires_at) {
        parts.push(`Expira em ${formatShareDate(link.expires_at)}`);
      } else {
        parts.push('Sem expiração');
      }
      if (link.last_accessed_at) {
        parts.push(`Último acesso: ${formatShareDate(link.last_accessed_at)}`);
      }
      meta.textContent = parts.join(' · ');

      info.append(topLine, meta);
      row.appendChild(info);

      if (canManage && link.is_active && !link.revoked_at) {
        const revokeBtn = document.createElement('button');
        revokeBtn.type = 'button';
        revokeBtn.className = 'btn btn-danger btn-sm';
        revokeBtn.setAttribute('data-testid', `share-revoke-btn-${link.id}`);
        revokeBtn.disabled = state.revokingId === link.id;
        revokeBtn.textContent = state.revokingId === link.id ? 'Revogando...' : 'Revogar';
        revokeBtn.addEventListener('click', () => {
          void onRevoke(link.id);
        });
        row.appendChild(revokeBtn);
      }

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

function formatShareDate(iso: string): string {
  try {
    return new Date(iso).toLocaleString('pt-BR', {
      day: '2-digit',
      month: '2-digit',
      year: 'numeric',
      hour: '2-digit',
      minute: '2-digit',
    });
  } catch {
    return iso;
  }
}
