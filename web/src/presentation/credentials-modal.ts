import {
  type APIKey,
  type Collection,
  type MCPToken,
  type Notebook,
  type Webhook,
  type WebhookDelivery,
  type Workspace,
  isWorkspaceAdmin,
} from '@/domain/models';
import type { ApiClient } from '@/infrastructure/api-client';
import { buildWorkspaceWebhooksPanel } from '@/presentation/webhooks-panel';

export interface CredentialsModalState {
  activeTab: 'api-keys' | 'mcp-tokens' | 'webhooks';
  apiKeys: APIKey[];
  mcpTokens: MCPToken[];
  oneTimeSecret: string | null;
  copiedFeedback: boolean;
  webhooks?: Webhook[];
  webhookOneTimeSecret?: string | null;
  webhookCopiedFeedback?: boolean;
  selectedWebhookIdForDeliveries?: string | null;
  webhookDeliveries?: WebhookDelivery[];
  webhookTestFeedback?: string | null;
}

export interface CredentialsModalProps {
  api: ApiClient;
  workspace: Workspace | undefined;
  collections: Collection[];
  notebooks: Notebook[];
  state: CredentialsModalState;
  onClose: () => void;
  onRefresh: () => Promise<void>;
  onError: (err: unknown) => void;
  onRender: () => void;
}

function formatCredentialStatus(revokedAt?: string | null, expiresAt?: string | null): string {
  if (revokedAt) return 'Revogada';
  if (expiresAt) {
    const exp = new Date(expiresAt);
    if (!Number.isNaN(exp.getTime()) && exp.getTime() <= Date.now()) {
      return 'Expirada';
    }
  }
  return 'Ativa';
}

function formatDate(iso?: string | null): string {
  if (!iso) return 'Nunca';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleDateString('pt-BR');
}

export function buildCredentialsModal(props: CredentialsModalProps): HTMLElement {
  const { api, workspace, collections, notebooks, state, onClose, onRefresh, onError, onRender } =
    props;
  const isAdmin = isWorkspaceAdmin(workspace);
  if (!isAdmin && state.activeTab === 'api-keys') {
    state.activeTab = 'mcp-tokens';
  }

  const backdrop = document.createElement('div');
  backdrop.className = 'modal-backdrop';
  backdrop.addEventListener('click', (e) => {
    if (e.target === backdrop) {
      state.oneTimeSecret = null;
      onClose();
    }
  });

  const card = document.createElement('div');
  card.className = 'modal-card';
  card.style.maxWidth = '740px';
  card.style.maxHeight = '85vh';
  card.style.overflowY = 'auto';
  card.setAttribute('data-testid', 'credentials-modal');

  const headerRow = document.createElement('div');
  headerRow.style.display = 'flex';
  headerRow.style.justifyContent = 'space-between';
  headerRow.style.alignItems = 'center';

  const h3 = document.createElement('h3');
  h3.style.margin = '0';
  h3.textContent = 'Integrações e Credenciais Programáticas';

  const closeBtn = document.createElement('button');
  closeBtn.type = 'button';
  closeBtn.className = 'btn btn-ghost btn-sm';
  closeBtn.textContent = 'Fechar';
  closeBtn.addEventListener('click', () => {
    state.oneTimeSecret = null;
    onClose();
  });
  headerRow.append(h3, closeBtn);
  card.appendChild(headerRow);

  const tabsRow = document.createElement('div');
  tabsRow.style.display = 'flex';
  tabsRow.style.gap = '0.5rem';

  if (isAdmin) {
    const apiTab = document.createElement('button');
    apiTab.type = 'button';
    apiTab.className = `btn btn-sm ${state.activeTab === 'api-keys' ? 'btn-primary' : 'btn-secondary'}`;
    apiTab.setAttribute('data-testid', 'tab-api-keys');
    apiTab.textContent = 'API Keys (REST)';
    apiTab.addEventListener('click', () => {
      state.activeTab = 'api-keys';
      state.oneTimeSecret = null;
      onRender();
    });
    tabsRow.appendChild(apiTab);
  }

  const mcpTab = document.createElement('button');
  mcpTab.type = 'button';
  mcpTab.className = `btn btn-sm ${state.activeTab === 'mcp-tokens' ? 'btn-primary' : 'btn-secondary'}`;
  mcpTab.setAttribute('data-testid', 'tab-mcp-tokens');
  mcpTab.textContent = 'Tokens MCP';
  mcpTab.addEventListener('click', () => {
    state.activeTab = 'mcp-tokens';
    state.oneTimeSecret = null;
    onRender();
  });
  tabsRow.appendChild(mcpTab);

  const webhooksTab = document.createElement('button');
  webhooksTab.type = 'button';
  webhooksTab.className = `btn btn-sm ${state.activeTab === 'webhooks' ? 'btn-primary' : 'btn-secondary'}`;
  webhooksTab.setAttribute('data-testid', 'tab-webhooks');
  webhooksTab.textContent = 'Webhooks';
  webhooksTab.addEventListener('click', () => {
    state.activeTab = 'webhooks';
    state.oneTimeSecret = null;
    onRender();
  });
  tabsRow.appendChild(webhooksTab);
  card.appendChild(tabsRow);

  if (state.oneTimeSecret) {
    const banner = document.createElement('div');
    banner.className = 'alert alert-success';
    banner.setAttribute('data-testid', 'one-time-secret-banner');
    banner.style.flexDirection = 'column';
    banner.style.alignItems = 'stretch';

    const warn = document.createElement('strong');
    warn.textContent =
      'Copie o segredo agora. Por segurança, ele não será exibido novamente após fechar este aviso:';

    const secretRow = document.createElement('div');
    secretRow.style.display = 'flex';
    secretRow.style.alignItems = 'center';
    secretRow.style.gap = '0.5rem';

    const code = document.createElement('code');
    code.className = 'mono';
    code.style.flex = '1';
    code.style.wordBreak = 'break-all';
    code.textContent = state.oneTimeSecret;

    const copyBtn = document.createElement('button');
    copyBtn.type = 'button';
    copyBtn.className = 'btn btn-secondary btn-sm';
    copyBtn.setAttribute('data-testid', 'copy-secret-btn');
    copyBtn.textContent = state.copiedFeedback ? 'Copiado!' : 'Copiar';
    copyBtn.addEventListener('click', () => {
      if (state.oneTimeSecret) {
        void navigator.clipboard?.writeText(state.oneTimeSecret);
        state.copiedFeedback = true;
        onRender();
      }
    });

    secretRow.append(code, copyBtn);
    banner.append(warn, secretRow);
    card.appendChild(banner);
  }

  if (!workspace) {
    const noWs = document.createElement('p');
    noWs.textContent = 'Selecione um workspace ativo.';
    card.appendChild(noWs);
    backdrop.appendChild(card);
    return backdrop;
  }

  if (state.activeTab === 'api-keys' && isAdmin) {
    card.appendChild(buildAPIKeysSection(workspace.id));
  } else if (state.activeTab === 'webhooks') {
    const whState = {
      webhooks: state.webhooks ?? [],
      oneTimeSecret: state.webhookOneTimeSecret ?? null,
      copiedFeedback: state.webhookCopiedFeedback ?? false,
      selectedWebhookIdForDeliveries: state.selectedWebhookIdForDeliveries ?? null,
      deliveries: state.webhookDeliveries ?? [],
      testFeedback: state.webhookTestFeedback ?? null,
    };
    const syncWhState = (): void => {
      state.webhooks = whState.webhooks;
      state.webhookOneTimeSecret = whState.oneTimeSecret;
      state.webhookCopiedFeedback = whState.copiedFeedback;
      state.selectedWebhookIdForDeliveries = whState.selectedWebhookIdForDeliveries;
      state.webhookDeliveries = whState.deliveries;
      state.webhookTestFeedback = whState.testFeedback;
    };
    card.appendChild(
      buildWorkspaceWebhooksPanel({
        api,
        workspaceId: workspace.id,
        canManage: isAdmin || workspace.is_personal,
        state: whState,
        onRefresh: async () => {
          syncWhState();
          await onRefresh();
          whState.webhooks = state.webhooks ?? [];
        },
        onError,
        onRender: () => {
          syncWhState();
          onRender();
        },
      }),
    );
  } else {
    card.appendChild(buildMCPTokensSection(workspace.id));
  }

  backdrop.appendChild(card);
  return backdrop;

  function buildAPIKeysSection(workspaceId: string): HTMLElement {
    const container = document.createElement('div');
    container.style.display = 'flex';
    container.style.flexDirection = 'column';
    container.style.gap = '0.85rem';

    const form = document.createElement('form');
    form.className = 'editorial-card';
    form.style.padding = '0.85rem';
    form.style.display = 'flex';
    form.style.flexDirection = 'column';
    form.style.gap = '0.6rem';

    const nameInput = document.createElement('input');
    nameInput.type = 'text';
    nameInput.required = true;
    nameInput.className = 'input';
    nameInput.placeholder = 'Nome da API Key (ex.: Pipeline CI)';
    nameInput.setAttribute('data-testid', 'apikey-name-input');

    const scopeRow = document.createElement('div');
    scopeRow.style.display = 'flex';
    scopeRow.style.flexWrap = 'wrap';
    scopeRow.style.gap = '0.75rem';
    scopeRow.style.fontSize = '0.82rem';

    const scopeChecks: Record<string, HTMLInputElement> = {};
    for (const scope of ['read', 'write', 'ingest']) {
      const lbl = document.createElement('label');
      lbl.style.display = 'inline-flex';
      lbl.style.alignItems = 'center';
      lbl.style.gap = '0.3rem';
      const cb = document.createElement('input');
      cb.type = 'checkbox';
      cb.checked = scope === 'read';
      scopeChecks[scope] = cb;
      lbl.append(cb, document.createTextNode(scope));
      scopeRow.appendChild(lbl);
    }

    const readOnlyLbl = document.createElement('label');
    readOnlyLbl.style.display = 'inline-flex';
    readOnlyLbl.style.alignItems = 'center';
    readOnlyLbl.style.gap = '0.3rem';
    const readOnlyCb = document.createElement('input');
    readOnlyCb.type = 'checkbox';
    readOnlyLbl.append(readOnlyCb, document.createTextNode('Somente leitura'));
    scopeRow.appendChild(readOnlyLbl);

    const submitRow = document.createElement('div');
    submitRow.style.display = 'flex';
    submitRow.style.gap = '0.5rem';
    submitRow.style.alignItems = 'center';

    const expInput = document.createElement('input');
    expInput.type = 'date';
    expInput.className = 'input';
    expInput.style.width = 'auto';

    const createBtn = document.createElement('button');
    createBtn.type = 'submit';
    createBtn.className = 'btn btn-primary btn-sm';
    createBtn.setAttribute('data-testid', 'create-apikey-btn');
    createBtn.textContent = 'Gerar API Key';

    submitRow.append(expInput, createBtn);
    form.append(nameInput, scopeRow, submitRow);

    form.addEventListener('submit', async (e) => {
      e.preventDefault();
      const selectedScopes = Object.entries(scopeChecks)
        .filter(([, el]) => el.checked)
        .map(([name]) => name);
      try {
        const created = await api.createAPIKey(workspaceId, {
          name: nameInput.value.trim(),
          scopes: selectedScopes.length > 0 ? selectedScopes : ['read'],
          read_only: readOnlyCb.checked,
          expires_at: expInput.value ? new Date(`${expInput.value}T23:59:59Z`).toISOString() : null,
        });
        state.oneTimeSecret = created.secret;
        state.copiedFeedback = false;
        await onRefresh();
      } catch (err: unknown) {
        onError(err);
      }
    });

    container.appendChild(form);

    const wrap = document.createElement('div');
    wrap.className = 'import-table-wrap';
    const table = document.createElement('table');
    table.className = 'import-table';
    const thead = document.createElement('thead');
    const hr = document.createElement('tr');
    for (const h of ['Nome', 'Prefixo', 'Escopos', 'Último Uso', 'Status', 'Ações']) {
      const th = document.createElement('th');
      th.textContent = h;
      hr.appendChild(th);
    }
    thead.appendChild(hr);
    table.appendChild(thead);

    const tbody = document.createElement('tbody');
    for (const key of state.apiKeys) {
      const tr = document.createElement('tr');
      const status = formatCredentialStatus(key.revoked_at, key.expires_at);

      const tdName = document.createElement('td');
      tdName.textContent = key.name;

      const tdPrefix = document.createElement('td');
      tdPrefix.className = 'mono';
      tdPrefix.textContent = `${key.key_prefix}...`;

      const tdScopes = document.createElement('td');
      tdScopes.textContent = `${key.scopes.join(', ')}${key.read_only ? ' (RO)' : ''}`;

      const tdLast = document.createElement('td');
      tdLast.textContent = formatDate(key.last_used_at);

      const tdStatus = document.createElement('td');
      const badge = document.createElement('span');
      badge.className = `badge ${status === 'Ativa' ? 'badge-status-concluido' : 'badge-status-erro'}`;
      badge.textContent = status;
      tdStatus.appendChild(badge);

      const tdAct = document.createElement('td');
      tdAct.style.display = 'flex';
      tdAct.style.gap = '0.35rem';
      if (status === 'Ativa') {
        const rotBtn = document.createElement('button');
        rotBtn.type = 'button';
        rotBtn.className = 'btn btn-secondary btn-sm';
        rotBtn.setAttribute('data-testid', `rotate-apikey-${key.id}`);
        rotBtn.textContent = 'Rotacionar';
        rotBtn.addEventListener('click', async () => {
          try {
            const rotated = await api.rotateAPIKey(workspaceId, key.id);
            state.oneTimeSecret = rotated.secret;
            state.copiedFeedback = false;
            await onRefresh();
          } catch (err: unknown) {
            onError(err);
          }
        });

        const revBtn = document.createElement('button');
        revBtn.type = 'button';
        revBtn.className = 'btn btn-danger btn-sm';
        revBtn.setAttribute('data-testid', `revoke-apikey-${key.id}`);
        revBtn.textContent = 'Revogar';
        revBtn.addEventListener('click', async () => {
          try {
            await api.revokeAPIKey(workspaceId, key.id);
            await onRefresh();
          } catch (err: unknown) {
            onError(err);
          }
        });
        tdAct.append(rotBtn, revBtn);
      }

      tr.append(tdName, tdPrefix, tdScopes, tdLast, tdStatus, tdAct);
      tbody.appendChild(tr);
    }

    table.appendChild(tbody);
    wrap.appendChild(table);
    container.appendChild(wrap);
    return container;
  }

  function buildMCPTokensSection(workspaceId: string): HTMLElement {
    const container = document.createElement('div');
    container.style.display = 'flex';
    container.style.flexDirection = 'column';
    container.style.gap = '0.85rem';

    const form = document.createElement('form');
    form.className = 'editorial-card';
    form.style.padding = '0.85rem';
    form.style.display = 'flex';
    form.style.flexDirection = 'column';
    form.style.gap = '0.6rem';

    const nameInput = document.createElement('input');
    nameInput.type = 'text';
    nameInput.required = true;
    nameInput.className = 'input';
    nameInput.placeholder = 'Nome do Token MCP (ex.: Cliente Local)';
    nameInput.setAttribute('data-testid', 'mcptoken-name-input');

    const readOnlyLbl = document.createElement('label');
    readOnlyLbl.style.display = 'inline-flex';
    readOnlyLbl.style.alignItems = 'center';
    readOnlyLbl.style.gap = '0.35rem';
    readOnlyLbl.style.fontSize = '0.82rem';
    const readOnlyCb = document.createElement('input');
    readOnlyCb.type = 'checkbox';
    readOnlyCb.checked = true;
    readOnlyCb.setAttribute('data-testid', 'mcptoken-readonly-checkbox');
    readOnlyLbl.append(readOnlyCb, document.createTextNode('Somente leitura (padrão seguro)'));

    const scopesGrid = document.createElement('div');
    scopesGrid.className = 'search-filters-grid';

    const colBox = document.createElement('div');
    const colTitle = document.createElement('div');
    colTitle.style.fontSize = '0.75rem';
    colTitle.style.fontWeight = '600';
    colTitle.textContent = 'Coleções permitidas';
    colBox.appendChild(colTitle);
    const colChecks: Record<string, HTMLInputElement> = {};
    for (const col of collections) {
      const lbl = document.createElement('label');
      lbl.style.display = 'flex';
      lbl.style.alignItems = 'center';
      lbl.style.gap = '0.3rem';
      lbl.style.fontSize = '0.8rem';
      const cb = document.createElement('input');
      cb.type = 'checkbox';
      colChecks[col.id] = cb;
      lbl.append(cb, document.createTextNode(col.name));
      colBox.appendChild(lbl);
    }

    const nbBox = document.createElement('div');
    const nbTitle = document.createElement('div');
    nbTitle.style.fontSize = '0.75rem';
    nbTitle.style.fontWeight = '600';
    nbTitle.textContent = 'Cadernos permitidos';
    nbBox.appendChild(nbTitle);
    const nbChecks: Record<string, HTMLInputElement> = {};
    for (const nb of notebooks) {
      const lbl = document.createElement('label');
      lbl.style.display = 'flex';
      lbl.style.alignItems = 'center';
      lbl.style.gap = '0.3rem';
      lbl.style.fontSize = '0.8rem';
      const cb = document.createElement('input');
      cb.type = 'checkbox';
      nbChecks[nb.id] = cb;
      lbl.append(cb, document.createTextNode(nb.name));
      nbBox.appendChild(lbl);
    }

    scopesGrid.append(colBox, nbBox);

    const createBtn = document.createElement('button');
    createBtn.type = 'submit';
    createBtn.className = 'btn btn-primary btn-sm';
    createBtn.style.alignSelf = 'flex-start';
    createBtn.setAttribute('data-testid', 'create-mcptoken-btn');
    createBtn.textContent = 'Emitir Token MCP';

    form.append(nameInput, readOnlyLbl, scopesGrid, createBtn);

    form.addEventListener('submit', async (e) => {
      e.preventDefault();
      const collectionIds = Object.entries(colChecks)
        .filter(([, el]) => el.checked)
        .map(([id]) => id);
      const notebookIds = Object.entries(nbChecks)
        .filter(([, el]) => el.checked)
        .map(([id]) => id);

      try {
        const created = await api.createMCPToken(workspaceId, {
          name: nameInput.value.trim(),
          scopes: {
            collection_ids: collectionIds,
            notebook_ids: notebookIds,
          },
          read_only: readOnlyCb.checked,
        });
        state.oneTimeSecret = created.secret;
        state.copiedFeedback = false;
        await onRefresh();
      } catch (err: unknown) {
        onError(err);
      }
    });

    container.appendChild(form);

    const wrap = document.createElement('div');
    wrap.className = 'import-table-wrap';
    const table = document.createElement('table');
    table.className = 'import-table';
    const thead = document.createElement('thead');
    const hr = document.createElement('tr');
    for (const h of ['Nome', 'Prefixo', 'Perfil', 'Escopos', 'Status', 'Ações']) {
      const th = document.createElement('th');
      th.textContent = h;
      hr.appendChild(th);
    }
    thead.appendChild(hr);
    table.appendChild(thead);

    const tbody = document.createElement('tbody');
    for (const token of state.mcpTokens) {
      const tr = document.createElement('tr');
      const status = formatCredentialStatus(token.revoked_at, token.expires_at);

      const tdName = document.createElement('td');
      tdName.textContent = token.name;

      const tdPrefix = document.createElement('td');
      tdPrefix.className = 'mono';
      tdPrefix.textContent = `${token.token_prefix}...`;

      const tdProfile = document.createElement('td');
      tdProfile.textContent = token.read_only ? 'Somente leitura' : 'Leitura e Escrita';

      const tdScopes = document.createElement('td');
      tdScopes.textContent = `${token.scopes.collection_ids.length} col. / ${token.scopes.notebook_ids.length} cad.`;

      const tdStatus = document.createElement('td');
      const badge = document.createElement('span');
      badge.className = `badge ${status === 'Ativo' || status === 'Ativa' ? 'badge-status-concluido' : 'badge-status-erro'}`;
      badge.textContent =
        status === 'Ativa' ? 'Ativo' : status === 'Revogada' ? 'Revogado' : 'Expirado';
      tdStatus.appendChild(badge);

      const tdAct = document.createElement('td');
      tdAct.style.display = 'flex';
      tdAct.style.gap = '0.35rem';
      if (status === 'Ativa') {
        const rotBtn = document.createElement('button');
        rotBtn.type = 'button';
        rotBtn.className = 'btn btn-secondary btn-sm';
        rotBtn.setAttribute('data-testid', `rotate-mcptoken-${token.id}`);
        rotBtn.textContent = 'Rotacionar';
        rotBtn.addEventListener('click', async () => {
          try {
            const rotated = await api.rotateMCPToken(workspaceId, token.id);
            state.oneTimeSecret = rotated.secret;
            state.copiedFeedback = false;
            await onRefresh();
          } catch (err: unknown) {
            onError(err);
          }
        });

        const revBtn = document.createElement('button');
        revBtn.type = 'button';
        revBtn.className = 'btn btn-danger btn-sm';
        revBtn.setAttribute('data-testid', `revoke-mcptoken-${token.id}`);
        revBtn.textContent = 'Revogar';
        revBtn.addEventListener('click', async () => {
          try {
            await api.revokeMCPToken(workspaceId, token.id);
            await onRefresh();
          } catch (err: unknown) {
            onError(err);
          }
        });
        tdAct.append(rotBtn, revBtn);
      }

      tr.append(tdName, tdPrefix, tdProfile, tdScopes, tdStatus, tdAct);
      tbody.appendChild(tr);
    }

    table.appendChild(tbody);
    wrap.appendChild(table);
    container.appendChild(wrap);
    return container;
  }
}
