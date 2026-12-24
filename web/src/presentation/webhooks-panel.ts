import type { AdminWebhook, Webhook, WebhookDelivery } from '@/domain/models';
import type { ApiClient } from '@/infrastructure/api-client';

export const WEBHOOK_EVENT_OPTIONS: ReadonlyArray<{ value: string; label: string }> = [
  { value: 'document.created', label: 'document.created (Nota criada)' },
  { value: 'document.updated', label: 'document.updated (Nota atualizada)' },
  { value: 'document.versioned', label: 'document.versioned (Nova versão)' },
  { value: 'document.deleted', label: 'document.deleted (Nota excluída)' },
  { value: 'ingestion.completed', label: 'ingestion.completed (Ingestão concluída)' },
  { value: 'ingestion.failed', label: 'ingestion.failed (Ingestão falhou)' },
  { value: 'workspace.quota_warning', label: 'workspace.quota_warning (Alerta de cota)' },
];

export interface WorkspaceWebhooksPanelState {
  webhooks: Webhook[];
  oneTimeSecret: string | null;
  copiedFeedback: boolean;
  selectedWebhookIdForDeliveries: string | null;
  deliveries: WebhookDelivery[];
  testFeedback: string | null;
}

export interface WorkspaceWebhooksPanelProps {
  api: ApiClient;
  workspaceId: string;
  canManage: boolean;
  state: WorkspaceWebhooksPanelState;
  onRefresh: () => Promise<void>;
  onError: (err: unknown) => void;
  onRender: () => void;
}

function formatDateTime(iso?: string | null): string {
  if (!iso) return '—';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString('pt-BR');
}

function parseHeadersText(raw: string): Record<string, string> {
  const out: Record<string, string> = {};
  for (const line of raw.split('\n')) {
    const trimmed = line.trim();
    if (!trimmed) continue;
    const idx = trimmed.indexOf(':');
    if (idx <= 0) continue;
    const key = trimmed.slice(0, idx).trim();
    const val = trimmed.slice(idx + 1).trim();
    if (key) {
      out[key] = val;
    }
  }
  return out;
}

export function buildWorkspaceWebhooksPanel(props: WorkspaceWebhooksPanelProps): HTMLElement {
  const { api, workspaceId, canManage, state, onRefresh, onError, onRender } = props;
  const wrap = document.createElement('div');
  wrap.style.display = 'flex';
  wrap.style.flexDirection = 'column';
  wrap.style.gap = '0.85rem';
  wrap.setAttribute('data-testid', 'workspace-webhooks-panel');

  if (state.oneTimeSecret) {
    const banner = document.createElement('div');
    banner.className = 'alert alert-success';
    banner.setAttribute('data-testid', 'webhook-secret-banner');
    banner.style.display = 'flex';
    banner.style.flexDirection = 'column';
    banner.style.gap = '0.4rem';

    const title = document.createElement('strong');
    title.textContent = 'Segredo HMAC-SHA256 gerado (copie agora — exibido uma única vez):';
    const code = document.createElement('code');
    code.style.wordBreak = 'break-all';
    code.textContent = state.oneTimeSecret;

    const actions = document.createElement('div');
    actions.style.display = 'flex';
    actions.style.gap = '0.5rem';

    const copyBtn = document.createElement('button');
    copyBtn.type = 'button';
    copyBtn.className = 'btn btn-secondary btn-sm';
    copyBtn.textContent = state.copiedFeedback ? 'Copiado!' : 'Copiar segredo';
    copyBtn.addEventListener('click', () => {
      if (state.oneTimeSecret && navigator.clipboard) {
        void navigator.clipboard.writeText(state.oneTimeSecret);
      }
      state.copiedFeedback = true;
      onRender();
    });

    const dismissBtn = document.createElement('button');
    dismissBtn.type = 'button';
    dismissBtn.className = 'btn btn-ghost btn-sm';
    dismissBtn.textContent = 'Dispensar';
    dismissBtn.addEventListener('click', () => {
      state.oneTimeSecret = null;
      state.copiedFeedback = false;
      onRender();
    });

    actions.append(copyBtn, dismissBtn);
    banner.append(title, code, actions);
    wrap.appendChild(banner);
  }

  if (state.testFeedback) {
    const fb = document.createElement('div');
    fb.className = 'alert alert-info';
    fb.setAttribute('data-testid', 'webhook-test-feedback');
    fb.textContent = state.testFeedback;
    wrap.appendChild(fb);
  }

  if (canManage) {
    const form = document.createElement('form');
    form.setAttribute('data-testid', 'webhook-create-form');
    form.style.display = 'flex';
    form.style.flexDirection = 'column';
    form.style.gap = '0.6rem';
    form.style.padding = '0.75rem';
    form.style.border = '1px solid var(--border-subtle)';
    form.style.borderRadius = '8px';

    const formTitle = document.createElement('strong');
    formTitle.textContent = 'Novo Webhook';

    const nameInput = document.createElement('input');
    nameInput.type = 'text';
    nameInput.className = 'input';
    nameInput.placeholder = 'Nome (ex.: Automação n8n)';
    nameInput.required = true;
    nameInput.setAttribute('data-testid', 'webhook-name-input');

    const urlInput = document.createElement('input');
    urlInput.type = 'url';
    urlInput.className = 'input';
    urlInput.placeholder = 'https://hooks.exemplo.com/osknow';
    urlInput.required = true;
    urlInput.setAttribute('data-testid', 'webhook-url-input');

    const eventsWrap = document.createElement('div');
    eventsWrap.style.display = 'grid';
    eventsWrap.style.gridTemplateColumns = 'repeat(auto-fill, minmax(220px, 1fr))';
    eventsWrap.style.gap = '0.35rem';
    const checkboxes: HTMLInputElement[] = [];
    for (const opt of WEBHOOK_EVENT_OPTIONS) {
      const lbl = document.createElement('label');
      lbl.style.display = 'flex';
      lbl.style.alignItems = 'center';
      lbl.style.gap = '0.35rem';
      lbl.style.fontSize = '0.82rem';
      const cb = document.createElement('input');
      cb.type = 'checkbox';
      cb.value = opt.value;
      cb.checked = opt.value === 'document.created' || opt.value === 'document.versioned';
      checkboxes.push(cb);
      lbl.append(cb, document.createTextNode(opt.label));
      eventsWrap.appendChild(lbl);
    }

    const headersInput = document.createElement('textarea');
    headersInput.className = 'input';
    headersInput.rows = 2;
    headersInput.placeholder = 'Cabeçalhos customizados opcionais (um por linha, ex.: X-Env: prod)';
    headersInput.setAttribute('data-testid', 'webhook-headers-input');

    const submitBtn = document.createElement('button');
    submitBtn.type = 'submit';
    submitBtn.className = 'btn btn-primary btn-sm';
    submitBtn.style.alignSelf = 'flex-start';
    submitBtn.setAttribute('data-testid', 'webhook-create-submit');
    submitBtn.textContent = 'Criar Webhook';

    form.addEventListener('submit', (e) => {
      e.preventDefault();
      const selectedEvents = checkboxes.filter((c) => c.checked).map((c) => c.value);
      if (selectedEvents.length === 0) {
        onError(new Error('Selecione ao menos um evento para o webhook.'));
        return;
      }
      void (async () => {
        try {
          const res = await api.createWebhook(workspaceId, {
            name: nameInput.value.trim(),
            target_url: urlInput.value.trim(),
            events: selectedEvents,
            custom_headers: parseHeadersText(headersInput.value),
          });
          state.oneTimeSecret = res.secret;
          state.copiedFeedback = false;
          state.testFeedback = null;
          await onRefresh();
          onRender();
        } catch (err) {
          onError(err);
        }
      })();
    });

    form.append(formTitle, nameInput, urlInput, eventsWrap, headersInput, submitBtn);
    wrap.appendChild(form);
  }

  const list = document.createElement('div');
  list.style.display = 'flex';
  list.style.flexDirection = 'column';
  list.style.gap = '0.5rem';

  if (state.webhooks.length === 0) {
    const empty = document.createElement('p');
    empty.className = 'text-muted';
    empty.textContent = 'Nenhum webhook configurado neste workspace.';
    list.appendChild(empty);
  } else {
    for (const wh of state.webhooks) {
      const item = document.createElement('div');
      item.style.border = '1px solid var(--border-subtle)';
      item.style.borderRadius = '8px';
      item.style.padding = '0.7rem';
      item.style.display = 'flex';
      item.style.flexDirection = 'column';
      item.style.gap = '0.4rem';
      item.setAttribute('data-testid', `webhook-item-${wh.id}`);

      const top = document.createElement('div');
      top.style.display = 'flex';
      top.style.justifyContent = 'space-between';
      top.style.alignItems = 'center';
      top.style.gap = '0.5rem';

      const info = document.createElement('div');
      const strong = document.createElement('strong');
      strong.textContent = `${wh.name} `;
      const badge = document.createElement('span');
      badge.className = `badge ${wh.is_active ? 'badge-success' : 'badge-muted'}`;
      badge.textContent = wh.is_active ? 'Ativo' : 'Pausado';
      const urlText = document.createElement('div');
      urlText.style.fontSize = '0.82rem';
      urlText.className = 'text-muted';
      urlText.textContent = `${wh.target_url} • Prefixo: ${wh.secret_prefix}`;
      const evText = document.createElement('div');
      evText.style.fontSize = '0.78rem';
      evText.className = 'text-muted';
      evText.textContent = `Eventos: ${wh.events.join(', ')}`;
      info.append(strong, badge, urlText, evText);

      const btns = document.createElement('div');
      btns.style.display = 'flex';
      btns.style.gap = '0.35rem';
      btns.style.flexWrap = 'wrap';

      const testBtn = document.createElement('button');
      testBtn.type = 'button';
      testBtn.className = 'btn btn-secondary btn-sm';
      testBtn.setAttribute('data-testid', `webhook-test-btn-${wh.id}`);
      testBtn.textContent = 'Enviar Teste';
      testBtn.addEventListener('click', () => {
        void (async () => {
          try {
            const delivery = await api.testWebhook(workspaceId, wh.id);
            state.testFeedback =
              delivery.status_code >= 200 && delivery.status_code < 300
                ? `Teste entregue com sucesso (HTTP ${delivery.status_code} em ${delivery.duration_ms}ms).`
                : `Teste falhou (HTTP ${delivery.status_code || 'erro'}: ${delivery.error_message || 'sem resposta'}).`;
            state.selectedWebhookIdForDeliveries = wh.id;
            state.deliveries = await api.listWebhookDeliveries(workspaceId, wh.id);
            onRender();
          } catch (err) {
            onError(err);
          }
        })();
      });

      const histBtn = document.createElement('button');
      histBtn.type = 'button';
      histBtn.className = 'btn btn-ghost btn-sm';
      histBtn.setAttribute('data-testid', `webhook-deliveries-btn-${wh.id}`);
      histBtn.textContent = 'Entregas';
      histBtn.addEventListener('click', () => {
        void (async () => {
          try {
            if (state.selectedWebhookIdForDeliveries === wh.id) {
              state.selectedWebhookIdForDeliveries = null;
              state.deliveries = [];
            } else {
              state.selectedWebhookIdForDeliveries = wh.id;
              state.deliveries = await api.listWebhookDeliveries(workspaceId, wh.id);
            }
            onRender();
          } catch (err) {
            onError(err);
          }
        })();
      });

      btns.append(testBtn, histBtn);

      if (canManage) {
        const toggleBtn = document.createElement('button');
        toggleBtn.type = 'button';
        toggleBtn.className = 'btn btn-ghost btn-sm';
        toggleBtn.textContent = wh.is_active ? 'Pausar' : 'Ativar';
        toggleBtn.addEventListener('click', () => {
          void (async () => {
            try {
              await api.updateWebhook(workspaceId, wh.id, { is_active: !wh.is_active });
              await onRefresh();
              onRender();
            } catch (err) {
              onError(err);
            }
          })();
        });

        const delBtn = document.createElement('button');
        delBtn.type = 'button';
        delBtn.className = 'btn btn-danger btn-sm';
        delBtn.textContent = 'Excluir';
        delBtn.addEventListener('click', () => {
          void (async () => {
            try {
              await api.deleteWebhook(workspaceId, wh.id);
              if (state.selectedWebhookIdForDeliveries === wh.id) {
                state.selectedWebhookIdForDeliveries = null;
                state.deliveries = [];
              }
              await onRefresh();
              onRender();
            } catch (err) {
              onError(err);
            }
          })();
        });
        btns.append(toggleBtn, delBtn);
      }

      top.append(info, btns);
      item.appendChild(top);

      if (state.selectedWebhookIdForDeliveries === wh.id) {
        item.appendChild(buildDeliveriesList(state.deliveries));
      }

      list.appendChild(item);
    }
  }

  wrap.appendChild(list);
  return wrap;
}

export interface AdminWebhooksPanelProps {
  api: ApiClient;
  webhooks: AdminWebhook[];
  selectedWebhookId: string | null;
  deliveries: WebhookDelivery[];
  onSelectDeliveries: (webhookId: string | null, deliveries: WebhookDelivery[]) => void;
  onRefresh: () => Promise<void>;
  onError: (err: unknown) => void;
  onRender: () => void;
}

export function buildAdminWebhooksPanel(props: AdminWebhooksPanelProps): HTMLElement {
  const {
    api,
    webhooks,
    selectedWebhookId,
    deliveries,
    onSelectDeliveries,
    onRefresh,
    onError,
    onRender,
  } = props;

  const wrap = document.createElement('div');
  wrap.style.display = 'flex';
  wrap.style.flexDirection = 'column';
  wrap.style.gap = '0.75rem';
  wrap.setAttribute('data-testid', 'admin-webhooks-panel');

  if (webhooks.length === 0) {
    const empty = document.createElement('p');
    empty.className = 'text-muted';
    empty.textContent = 'Nenhum webhook cadastrado na instância.';
    wrap.appendChild(empty);
    return wrap;
  }

  for (const wh of webhooks) {
    const row = document.createElement('div');
    row.style.border = '1px solid var(--border-subtle)';
    row.style.borderRadius = '8px';
    row.style.padding = '0.7rem';
    row.style.display = 'flex';
    row.style.flexDirection = 'column';
    row.style.gap = '0.4rem';

    const top = document.createElement('div');
    top.style.display = 'flex';
    top.style.justifyContent = 'space-between';
    top.style.alignItems = 'center';
    top.style.gap = '0.5rem';

    const info = document.createElement('div');
    const title = document.createElement('strong');
    title.textContent = `${wh.name} (${wh.workspace_name}) `;
    const badge = document.createElement('span');
    badge.className = `badge ${wh.is_active ? 'badge-success' : 'badge-muted'}`;
    badge.textContent = wh.is_active ? 'Ativo' : 'Pausado';
    const sub = document.createElement('div');
    sub.className = 'text-muted';
    sub.style.fontSize = '0.82rem';
    const lastDelivery =
      wh.last_delivery_status != null
        ? `Última entrega: HTTP ${wh.last_delivery_status} (${formatDateTime(wh.last_delivered_at)})`
        : 'Sem entregas registradas';
    sub.textContent = `${wh.target_url} • ${lastDelivery}`;
    info.append(title, badge, sub);

    const actions = document.createElement('div');
    actions.style.display = 'flex';
    actions.style.gap = '0.35rem';

    const delivBtn = document.createElement('button');
    delivBtn.type = 'button';
    delivBtn.className = 'btn btn-ghost btn-sm';
    delivBtn.textContent = 'Entregas';
    delivBtn.addEventListener('click', () => {
      void (async () => {
        try {
          if (selectedWebhookId === wh.id) {
            onSelectDeliveries(null, []);
          } else {
            const list = await api.listAdminWebhookDeliveries(wh.id);
            onSelectDeliveries(wh.id, list);
          }
          onRender();
        } catch (err) {
          onError(err);
        }
      })();
    });

    const toggleBtn = document.createElement('button');
    toggleBtn.type = 'button';
    toggleBtn.className = 'btn btn-secondary btn-sm';
    toggleBtn.textContent = wh.is_active ? 'Pausar' : 'Ativar';
    toggleBtn.addEventListener('click', () => {
      void (async () => {
        try {
          await api.updateAdminWebhook(wh.id, { is_active: !wh.is_active });
          await onRefresh();
          onRender();
        } catch (err) {
          onError(err);
        }
      })();
    });

    const delBtn = document.createElement('button');
    delBtn.type = 'button';
    delBtn.className = 'btn btn-danger btn-sm';
    delBtn.textContent = 'Excluir';
    delBtn.addEventListener('click', () => {
      void (async () => {
        try {
          await api.deleteAdminWebhook(wh.id);
          await onRefresh();
          onRender();
        } catch (err) {
          onError(err);
        }
      })();
    });

    actions.append(delivBtn, toggleBtn, delBtn);
    top.append(info, actions);
    row.appendChild(top);

    if (selectedWebhookId === wh.id) {
      row.appendChild(buildDeliveriesList(deliveries));
    }

    wrap.appendChild(row);
  }

  return wrap;
}

function buildDeliveriesList(deliveries: WebhookDelivery[]): HTMLElement {
  const box = document.createElement('div');
  box.setAttribute('data-testid', 'webhook-deliveries-list');
  box.style.marginTop = '0.35rem';
  box.style.padding = '0.5rem';
  box.style.background = 'var(--surface-muted)';
  box.style.borderRadius = '6px';
  box.style.fontSize = '0.8rem';

  if (deliveries.length === 0) {
    box.textContent = 'Nenhuma tentativa de entrega registrada.';
    return box;
  }

  for (const d of deliveries.slice(0, 15)) {
    const line = document.createElement('div');
    line.style.display = 'flex';
    line.style.justifyContent = 'space-between';
    line.style.gap = '0.5rem';
    line.style.padding = '0.2rem 0';
    const statusLabel = d.status_code > 0 ? `HTTP ${d.status_code}` : 'Erro';
    line.textContent = `${formatDateTime(d.delivered_at)} • ${d.event_type} • Tentativa #${d.attempt} • ${statusLabel} (${d.duration_ms}ms)${d.error_message ? ` — ${d.error_message}` : ''}`;
    box.appendChild(line);
  }

  return box;
}
