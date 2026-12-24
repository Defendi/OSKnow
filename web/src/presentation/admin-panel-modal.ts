import type {
  AdminConnection,
  AdminQuotaItem,
  AdminUser,
  AdminWebhook,
  AdminWorkspace,
  AdminWorkspaceMember,
  UsabilityAnalytics,
  UserWorkspaceMembership,
  WebhookDelivery,
  WorkspaceImpact,
} from '@/domain/models';
import type { ApiClient } from '@/infrastructure/api-client';
import { buildAdminWebhooksPanel } from '@/presentation/webhooks-panel';

export type AdminPanelTab =
  | 'users'
  | 'quotas'
  | 'workspaces'
  | 'connections'
  | 'webhooks'
  | 'usability';

export interface AdminPanelState {
  activeTab: AdminPanelTab;
  loading: boolean;
  feedback: string | null;
  error: string | null;
  quotasModified: boolean;

  // Módulo 1: Usuários
  users: AdminUser[];
  usersTotal: number;
  usersSearch: string;
  usersProvider: string;
  usersRole: string;
  usersStatus: string;
  selectedUserForWorkspaces: AdminUser | null;
  selectedUserMemberships: UserWorkspaceMembership[];

  // Módulo 2: Cotas
  quotas: AdminQuotaItem[];
  quotaDrafts: Record<string, string>;

  // Módulo 3: Workspaces
  workspaces: AdminWorkspace[];
  workspacesSearch: string;
  workspacesStatus: string;
  showCreateWorkspaceForm: boolean;
  deleteTargetWorkspace: AdminWorkspace | null;
  deleteTargetImpact: WorkspaceImpact | null;
  deleteConfirmInput: string;
  selectedWorkspaceForMembers: AdminWorkspace | null;
  selectedWorkspaceMembers: AdminWorkspaceMember[];

  // Módulo 4: Conexões API/MCP
  connections: AdminConnection[];
  connectionsType: string;
  connectionsWorkspaceId: string;
  connectionsStatus: string;
  connectionsScope: string;
  showCreateConnectionForm: boolean;
  oneTimeSecret: string | null;

  // Módulo 5: Usabilidade
  usabilityPeriod: '7d' | '30d' | '90d' | 'custom';
  usabilityFrom: string;
  usabilityTo: string;
  usabilityWorkspaceId: string;
  usability: UsabilityAnalytics | null;

  // Módulo 6: Webhooks Globais
  webhooks: AdminWebhook[];
  selectedWebhookIdForDeliveries: string | null;
  webhookDeliveries: WebhookDelivery[];
}

export function createInitialAdminPanelState(): AdminPanelState {
  const today = formatISODate(new Date());
  const thirtyDaysAgo = formatISODate(new Date(Date.now() - 29 * 86400 * 1000));
  return {
    activeTab: 'users',
    loading: false,
    feedback: null,
    error: null,
    quotasModified: false,

    users: [],
    usersTotal: 0,
    usersSearch: '',
    usersProvider: '',
    usersRole: '',
    usersStatus: '',
    selectedUserForWorkspaces: null,
    selectedUserMemberships: [],

    quotas: [],
    quotaDrafts: {},

    workspaces: [],
    workspacesSearch: '',
    workspacesStatus: '',
    showCreateWorkspaceForm: false,
    deleteTargetWorkspace: null,
    deleteTargetImpact: null,
    deleteConfirmInput: '',
    selectedWorkspaceForMembers: null,
    selectedWorkspaceMembers: [],

    connections: [],
    connectionsType: '',
    connectionsWorkspaceId: '',
    connectionsStatus: '',
    connectionsScope: '',
    showCreateConnectionForm: false,
    oneTimeSecret: null,

    usabilityPeriod: '30d',
    usabilityFrom: thirtyDaysAgo,
    usabilityTo: today,
    usabilityWorkspaceId: '',
    usability: null,

    webhooks: [],
    selectedWebhookIdForDeliveries: null,
    webhookDeliveries: [],
  };
}

export interface AdminPanelModalProps {
  api: ApiClient;
  currentUserId: string;
  state: AdminPanelState;
  onClose: () => void;
  onOpenImports?: () => void;
  onOpenOps?: () => void;
  onLoadTab: (tab: AdminPanelTab) => Promise<void>;
  onRender: () => void;
}

export function buildAdminPanelModal(props: AdminPanelModalProps): HTMLElement {
  const { api, currentUserId, state, onClose, onOpenImports, onOpenOps, onLoadTab, onRender } =
    props;

  const backdrop = document.createElement('div');
  backdrop.className = 'modal-backdrop';
  backdrop.addEventListener('click', (e) => {
    if (e.target === backdrop) {
      onClose();
    }
  });

  const card = document.createElement('div');
  card.className = 'modal-card admin-modal-card';
  card.setAttribute('data-testid', 'admin-panel-modal');
  card.setAttribute('role', 'dialog');
  card.setAttribute('aria-modal', 'true');
  card.setAttribute('aria-label', 'Painel Administrativo');

  // Header
  const header = document.createElement('div');
  header.className = 'admin-modal-header';

  const titleWrap = document.createElement('div');
  const title = document.createElement('h3');
  title.style.margin = '0';
  title.textContent = 'Painel Administrativo';
  const subtitle = document.createElement('p');
  subtitle.style.margin = '0.2rem 0 0 0';
  subtitle.style.fontSize = '0.82rem';
  subtitle.style.color = 'var(--text-secondary)';
  subtitle.textContent =
    'Governança global de usuários, cotas dinâmicas, workspaces, conexões API/MCP e usabilidade.';
  titleWrap.append(title, subtitle);

  const headerActions = document.createElement('div');
  headerActions.style.display = 'flex';
  headerActions.style.gap = '0.4rem';

  if (onOpenImports) {
    const importsBtn = document.createElement('button');
    importsBtn.type = 'button';
    importsBtn.className = 'btn btn-secondary btn-sm';
    importsBtn.setAttribute('data-testid', 'admin-open-imports-btn');
    importsBtn.textContent = 'Importações';
    importsBtn.addEventListener('click', onOpenImports);
    headerActions.appendChild(importsBtn);
  }

  if (onOpenOps) {
    const opsBtn = document.createElement('button');
    opsBtn.type = 'button';
    opsBtn.className = 'btn btn-secondary btn-sm';
    opsBtn.setAttribute('data-testid', 'admin-open-ops-btn');
    opsBtn.textContent = 'Observabilidade';
    opsBtn.addEventListener('click', onOpenOps);
    headerActions.appendChild(opsBtn);
  }

  const closeBtn = document.createElement('button');
  closeBtn.type = 'button';
  closeBtn.className = 'btn btn-ghost btn-sm';
  closeBtn.textContent = 'Fechar';
  closeBtn.addEventListener('click', onClose);
  headerActions.appendChild(closeBtn);

  header.append(titleWrap, headerActions);
  card.appendChild(header);

  // Tabs
  const tabsBar = document.createElement('div');
  tabsBar.className = 'admin-tabs';
  tabsBar.setAttribute('role', 'tablist');

  const tabs: Array<{ id: AdminPanelTab; label: string; testId: string }> = [
    { id: 'users', label: 'Usuários', testId: 'admin-tab-users' },
    { id: 'quotas', label: 'Cotas', testId: 'admin-tab-quotas' },
    { id: 'workspaces', label: 'Workspaces', testId: 'admin-tab-workspaces' },
    { id: 'connections', label: 'Conexões API/MCP', testId: 'admin-tab-connections' },
    { id: 'webhooks', label: 'Webhooks', testId: 'admin-tab-webhooks' },
    { id: 'usability', label: 'Usabilidade', testId: 'admin-tab-usability' },
  ];

  for (const t of tabs) {
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = `admin-tab-btn${state.activeTab === t.id ? ' active' : ''}`;
    btn.setAttribute('role', 'tab');
    btn.setAttribute('aria-selected', String(state.activeTab === t.id));
    btn.setAttribute('data-testid', t.testId);
    btn.textContent = t.label;
    btn.addEventListener('click', () => {
      state.activeTab = t.id;
      state.feedback = null;
      state.error = null;
      onRender();
      void onLoadTab(t.id);
    });
    tabsBar.appendChild(btn);
  }
  card.appendChild(tabsBar);

  // Feedback / Error
  if (state.feedback) {
    const fb = document.createElement('div');
    fb.className = 'alert alert-success';
    fb.setAttribute('data-testid', 'admin-feedback-banner');
    fb.textContent = state.feedback;
    card.appendChild(fb);
  }
  if (state.error) {
    const errEl = document.createElement('div');
    errEl.className = 'alert alert-danger';
    errEl.setAttribute('role', 'alert');
    errEl.setAttribute('data-testid', 'admin-error-banner');
    errEl.textContent = state.error;
    card.appendChild(errEl);
  }

  // Body
  const body = document.createElement('div');
  body.className = 'admin-modal-body';

  if (state.loading) {
    const loading = document.createElement('p');
    loading.style.color = 'var(--text-secondary)';
    loading.textContent = 'Carregando dados administrativos...';
    body.appendChild(loading);
  }

  switch (state.activeTab) {
    case 'users':
      body.appendChild(buildUsersTab(api, currentUserId, state, onLoadTab, onRender));
      break;
    case 'quotas':
      body.appendChild(buildQuotasTab(api, state, onLoadTab, onRender));
      break;
    case 'workspaces':
      body.appendChild(buildWorkspacesTab(api, state, onLoadTab, onRender));
      break;
    case 'connections':
      body.appendChild(buildConnectionsTab(api, state, onLoadTab, onRender));
      break;
    case 'webhooks':
      body.appendChild(
        buildAdminWebhooksPanel({
          api,
          webhooks: state.webhooks,
          selectedWebhookId: state.selectedWebhookIdForDeliveries,
          deliveries: state.webhookDeliveries,
          onSelectDeliveries: (webhookId, list) => {
            state.selectedWebhookIdForDeliveries = webhookId;
            state.webhookDeliveries = list;
          },
          onRefresh: async () => {
            await onLoadTab('webhooks');
          },
          onError: (err) => {
            state.error = err instanceof Error ? err.message : 'Erro ao atualizar webhooks.';
            onRender();
          },
          onRender,
        }),
      );
      break;
    case 'usability':
      body.appendChild(buildUsabilityTab(state, onLoadTab, onRender));
      break;
  }

  card.appendChild(body);
  backdrop.appendChild(card);
  return backdrop;
}

function buildUsersTab(
  api: ApiClient,
  currentUserId: string,
  state: AdminPanelState,
  onLoadTab: (tab: AdminPanelTab) => Promise<void>,
  onRender: () => void,
): HTMLElement {
  const wrap = document.createElement('div');
  wrap.className = 'admin-section';

  const filters = document.createElement('div');
  filters.className = 'admin-filters-row';

  const searchInput = document.createElement('input');
  searchInput.type = 'search';
  searchInput.className = 'form-input';
  searchInput.placeholder = 'Buscar por nome ou e-mail...';
  searchInput.value = state.usersSearch;
  searchInput.setAttribute('data-testid', 'admin-users-search');
  searchInput.addEventListener('input', () => {
    state.usersSearch = searchInput.value;
  });

  const providerSel = document.createElement('select');
  providerSel.className = 'form-input';
  providerSel.setAttribute('data-testid', 'admin-users-filter-provider');
  const providerOptions: ReadonlyArray<readonly [string, string]> = [
    ['', 'Todos os provedores'],
    ['lldap', 'Conta Corporativa'],
    ['google', 'Google'],
    ['local', 'Local'],
  ];
  for (const [val, label] of providerOptions) {
    const opt = document.createElement('option');
    opt.value = val;
    opt.textContent = label;
    opt.selected = state.usersProvider === val;
    providerSel.appendChild(opt);
  }
  providerSel.addEventListener('change', () => {
    state.usersProvider = providerSel.value;
    void onLoadTab('users');
  });

  const roleSel = document.createElement('select');
  roleSel.className = 'form-input';
  roleSel.setAttribute('data-testid', 'admin-users-filter-role');
  const roleOptions: ReadonlyArray<readonly [string, string]> = [
    ['', 'Todos os papéis'],
    ['admin', 'Administrador'],
    ['user', 'Usuário'],
  ];
  for (const [val, label] of roleOptions) {
    const opt = document.createElement('option');
    opt.value = val;
    opt.textContent = label;
    opt.selected = state.usersRole === val;
    roleSel.appendChild(opt);
  }
  roleSel.addEventListener('change', () => {
    state.usersRole = roleSel.value;
    void onLoadTab('users');
  });

  const statusSel = document.createElement('select');
  statusSel.className = 'form-input';
  statusSel.setAttribute('data-testid', 'admin-users-filter-status');
  const statusOptions: ReadonlyArray<readonly [string, string]> = [
    ['', 'Todos os status'],
    ['active', 'Ativos'],
    ['inactive', 'Inativos'],
  ];
  for (const [val, label] of statusOptions) {
    const opt = document.createElement('option');
    opt.value = val;
    opt.textContent = label;
    opt.selected = state.usersStatus === val;
    statusSel.appendChild(opt);
  }
  statusSel.addEventListener('change', () => {
    state.usersStatus = statusSel.value;
    void onLoadTab('users');
  });

  const applyBtn = document.createElement('button');
  applyBtn.type = 'button';
  applyBtn.className = 'btn btn-secondary btn-sm';
  applyBtn.textContent = 'Filtrar';
  applyBtn.addEventListener('click', () => {
    void onLoadTab('users');
  });

  filters.append(searchInput, providerSel, roleSel, statusSel, applyBtn);
  wrap.appendChild(filters);

  const infoNote = document.createElement('p');
  infoNote.className = 'admin-hint';
  infoNote.textContent = `Total: ${state.usersTotal} usuário(s). O papel global (admin/user) é somente-leitura e governado exclusivamente pelo diretório da Conta Corporativa.`;
  wrap.appendChild(infoNote);

  if (state.selectedUserForWorkspaces) {
    wrap.appendChild(buildUserWorkspacesPanel(api, state, onLoadTab, onRender));
  }

  const tableWrap = document.createElement('div');
  tableWrap.className = 'import-table-wrap';
  const table = document.createElement('table');
  table.className = 'import-table';
  table.innerHTML =
    '<thead><tr><th>Nome / E-mail</th><th>Provedor</th><th>Papel Global</th><th>Status</th><th>Workspaces</th><th>Ações</th></tr></thead>';

  const tbody = document.createElement('tbody');
  for (const u of state.users) {
    const tr = document.createElement('tr');

    const tdName = document.createElement('td');
    const nameEl = document.createElement('div');
    nameEl.style.fontWeight = '600';
    nameEl.textContent = u.name || '—';
    const emailEl = document.createElement('div');
    emailEl.className = 'mono';
    emailEl.style.fontSize = '0.78rem';
    emailEl.style.color = 'var(--text-secondary)';
    emailEl.textContent = u.email;
    tdName.append(nameEl, emailEl);

    const tdProv = document.createElement('td');
    tdProv.textContent =
      u.auth_provider === 'lldap'
        ? 'Conta Corporativa'
        : u.auth_provider === 'google'
          ? 'Google'
          : u.auth_provider === 'local'
            ? 'Local'
            : u.auth_provider.toUpperCase();

    const tdRole = document.createElement('td');
    const roleBadge = document.createElement('span');
    roleBadge.className = `badge ${u.platform_role === 'admin' ? 'badge-admin-role' : 'badge-user-role'}`;
    roleBadge.textContent = u.platform_role === 'admin' ? 'Admin' : 'Usuário';
    tdRole.appendChild(roleBadge);

    const tdStatus = document.createElement('td');
    const stBadge = document.createElement('span');
    stBadge.className = `badge ${u.is_active ? 'badge-status-concluido' : 'badge-status-erro'}`;
    stBadge.textContent = u.is_active ? 'Ativo' : 'Inativo';
    tdStatus.appendChild(stBadge);

    const tdWs = document.createElement('td');
    tdWs.textContent = String(u.workspaces_count);

    const tdActions = document.createElement('td');
    tdActions.style.display = 'flex';
    tdActions.style.gap = '0.35rem';

    const toggleBtn = document.createElement('button');
    toggleBtn.type = 'button';
    toggleBtn.className = `btn btn-sm ${u.is_active ? 'btn-danger' : 'btn-secondary'}`;
    toggleBtn.setAttribute('data-testid', `admin-user-toggle-${u.id}`);
    toggleBtn.textContent = u.is_active ? 'Desativar' : 'Ativar';
    toggleBtn.disabled = u.id === currentUserId && u.is_active;
    toggleBtn.addEventListener('click', async () => {
      try {
        state.error = null;
        await api.updateAdminUserStatus(u.id, !u.is_active);
        state.feedback = u.is_active
          ? `Usuário ${u.email} desativado e sessões revogadas.`
          : `Usuário ${u.email} reativado.`;
        await onLoadTab('users');
      } catch (err) {
        state.error = extractErrorMessage(err);
        onRender();
      }
    });

    const wsBtn = document.createElement('button');
    wsBtn.type = 'button';
    const isSelected = state.selectedUserForWorkspaces?.id === u.id;
    wsBtn.className = `btn btn-sm ${isSelected ? 'btn-primary' : 'btn-secondary'}`;
    wsBtn.setAttribute('data-testid', `admin-user-workspaces-btn-${u.id}`);
    wsBtn.textContent = isSelected ? 'Vínculos ✓' : 'Vínculos';
    wsBtn.addEventListener('click', async () => {
      try {
        state.error = null;
        state.feedback = null;
        state.selectedUserForWorkspaces = u;
        const [memberships, allWorkspaces] = await Promise.all([
          api.listAdminUserWorkspaces(u.id),
          state.workspaces.length > 0
            ? Promise.resolve(state.workspaces)
            : api.listAdminWorkspaces(),
        ]);
        state.selectedUserMemberships = memberships;
        state.workspaces = allWorkspaces;
        onRender();
      } catch (err) {
        state.error = extractErrorMessage(err);
        onRender();
      }
    });

    tdActions.append(toggleBtn, wsBtn);
    tr.append(tdName, tdProv, tdRole, tdStatus, tdWs, tdActions);
    tbody.appendChild(tr);
  }
  table.appendChild(tbody);
  tableWrap.appendChild(table);
  wrap.appendChild(tableWrap);

  return wrap;
}

function buildUserWorkspacesPanel(
  api: ApiClient,
  state: AdminPanelState,
  onLoadTab: (tab: AdminPanelTab) => Promise<void>,
  onRender: () => void,
): HTMLElement {
  const targetUser = state.selectedUserForWorkspaces;
  const panel = document.createElement('div');
  panel.className = 'admin-subpanel';
  panel.style.borderColor = 'var(--accent)';
  panel.setAttribute('data-testid', 'admin-user-workspaces-panel');

  if (!targetUser) {
    return panel;
  }

  const headerRow = document.createElement('div');
  headerRow.style.display = 'flex';
  headerRow.style.justifyContent = 'space-between';
  headerRow.style.alignItems = 'center';
  headerRow.style.gap = '0.5rem';

  const ph = document.createElement('h4');
  ph.style.margin = '0';
  ph.textContent = `Vínculos de Workspaces — ${targetUser.name || targetUser.email}`;

  const closePanelBtn = document.createElement('button');
  closePanelBtn.type = 'button';
  closePanelBtn.className = 'btn btn-ghost btn-sm';
  closePanelBtn.textContent = 'Fechar';
  closePanelBtn.addEventListener('click', () => {
    state.selectedUserForWorkspaces = null;
    state.selectedUserMemberships = [];
    onRender();
  });

  headerRow.append(ph, closePanelBtn);
  panel.appendChild(headerRow);

  if (state.selectedUserMemberships.length === 0) {
    const empty = document.createElement('p');
    empty.style.margin = '0.25rem 0';
    empty.style.color = 'var(--text-secondary)';
    empty.textContent = 'Nenhum workspace vinculado.';
    panel.appendChild(empty);
  } else {
    for (const m of state.selectedUserMemberships) {
      const row = document.createElement('div');
      row.className = 'admin-membership-row';

      const lbl = document.createElement('span');
      lbl.textContent = m.workspace_name;

      const rightControls = document.createElement('div');
      rightControls.style.display = 'flex';
      rightControls.style.gap = '0.4rem';
      rightControls.style.alignItems = 'center';

      const roleSel = document.createElement('select');
      roleSel.className = 'form-input';
      roleSel.style.width = 'auto';
      roleSel.setAttribute('data-testid', `admin-membership-role-${m.workspace_id}`);
      const roleOpts: ReadonlyArray<readonly ['Administrador' | 'Membro', string]> = [
        ['Membro', 'Membro'],
        ['Administrador', 'Administrador'],
      ];
      for (const [val, text] of roleOpts) {
        const opt = document.createElement('option');
        opt.value = val;
        opt.textContent = text;
        opt.selected = m.role === val;
        roleSel.appendChild(opt);
      }
      roleSel.addEventListener('change', async () => {
        try {
          state.error = null;
          const nextRole = roleSel.value as 'Administrador' | 'Membro';
          await api.updateAdminUserWorkspaceRole(targetUser.id, m.workspace_id, nextRole);
          state.selectedUserMemberships = await api.listAdminUserWorkspaces(targetUser.id);
          state.feedback = `Papel em "${m.workspace_name}" atualizado para ${nextRole}.`;
          onRender();
        } catch (err) {
          state.error = extractErrorMessage(err);
          onRender();
        }
      });

      const rmBtn = document.createElement('button');
      rmBtn.type = 'button';
      rmBtn.className = 'btn btn-danger btn-sm';
      rmBtn.setAttribute('data-testid', `admin-membership-remove-${m.workspace_id}`);
      rmBtn.textContent = 'Remover';
      rmBtn.addEventListener('click', async () => {
        try {
          state.error = null;
          await api.removeAdminUserWorkspace(targetUser.id, m.workspace_id, false);
          state.selectedUserMemberships = await api.listAdminUserWorkspaces(targetUser.id);
          state.feedback = `Vínculo removido de "${m.workspace_name}".`;
          await onLoadTab('users');
        } catch (err) {
          state.error = extractErrorMessage(err);
          onRender();
        }
      });

      rightControls.append(roleSel, rmBtn);
      row.append(lbl, rightControls);
      panel.appendChild(row);
    }
  }

  // Formulário para adicionar novo vínculo a workspace
  const existingIds = new Set(state.selectedUserMemberships.map((m) => m.workspace_id));
  const availableWorkspaces = state.workspaces.filter((ws) => !existingIds.has(ws.id));

  if (availableWorkspaces.length > 0) {
    const addForm = document.createElement('form');
    addForm.className = 'admin-filters-row';
    addForm.style.marginTop = '0.35rem';

    const wsSelect = document.createElement('select');
    wsSelect.className = 'form-input';
    wsSelect.setAttribute('data-testid', 'admin-membership-workspace-select');
    for (const ws of availableWorkspaces) {
      const opt = document.createElement('option');
      opt.value = ws.id;
      opt.textContent = ws.name;
      wsSelect.appendChild(opt);
    }

    const roleSelect = document.createElement('select');
    roleSelect.className = 'form-input';
    roleSelect.setAttribute('data-testid', 'admin-membership-role-select');
    const addRoleOpts: ReadonlyArray<readonly ['Membro' | 'Administrador', string]> = [
      ['Membro', 'Membro'],
      ['Administrador', 'Administrador'],
    ];
    for (const [val, text] of addRoleOpts) {
      const opt = document.createElement('option');
      opt.value = val;
      opt.textContent = text;
      roleSelect.appendChild(opt);
    }

    const addBtn = document.createElement('button');
    addBtn.type = 'submit';
    addBtn.className = 'btn btn-primary btn-sm';
    addBtn.setAttribute('data-testid', 'admin-membership-add-btn');
    addBtn.textContent = '+ Adicionar Vínculo';

    addForm.append(wsSelect, roleSelect, addBtn);
    addForm.addEventListener('submit', async (e) => {
      e.preventDefault();
      const wsId = wsSelect.value;
      const role = roleSelect.value as 'Administrador' | 'Membro';
      if (!wsId) return;
      try {
        state.error = null;
        await api.addAdminUserWorkspace(targetUser.id, wsId, role);
        state.selectedUserMemberships = await api.listAdminUserWorkspaces(targetUser.id);
        state.feedback = 'Vínculo adicionado com sucesso.';
        await onLoadTab('users');
      } catch (err) {
        state.error = extractErrorMessage(err);
        onRender();
      }
    });
    panel.appendChild(addForm);
  }

  return panel;
}

function buildQuotasTab(
  api: ApiClient,
  state: AdminPanelState,
  onLoadTab: (tab: AdminPanelTab) => Promise<void>,
  onRender: () => void,
): HTMLElement {
  const wrap = document.createElement('div');
  wrap.className = 'admin-section';

  const tableWrap = document.createElement('div');
  tableWrap.className = 'import-table-wrap';
  const table = document.createElement('table');
  table.className = 'import-table';
  table.innerHTML =
    '<thead><tr><th>Workspace</th><th>Documentos</th><th>Uso (%)</th><th>Saúde</th><th>Limite Máx. Docs</th><th>Ação</th></tr></thead>';

  const tbody = document.createElement('tbody');
  for (const q of state.quotas) {
    const tr = document.createElement('tr');

    const tdWs = document.createElement('td');
    tdWs.textContent = q.workspace_name;

    const tdDocs = document.createElement('td');
    tdDocs.className = 'mono';
    tdDocs.textContent = `${q.documents_count} / ${q.max_documents}`;

    const tdPct = document.createElement('td');
    tdPct.className = 'mono';
    tdPct.textContent = `${Math.round(q.documents_percent)}%`;

    const tdHealth = document.createElement('td');
    const badge = document.createElement('span');
    badge.className = `badge ${
      q.health_status === 'blocked'
        ? 'badge-status-erro'
        : q.health_status === 'warning'
          ? 'badge-status-warning'
          : 'badge-status-concluido'
    }`;
    badge.textContent =
      q.health_status === 'blocked'
        ? 'Esgotado'
        : q.health_status === 'warning'
          ? 'Atenção'
          : 'Normal';
    tdHealth.appendChild(badge);

    const tdInput = document.createElement('td');
    const input = document.createElement('input');
    input.type = 'number';
    input.min = '1';
    input.className = 'form-input';
    input.style.width = '110px';
    input.value = state.quotaDrafts[q.workspace_id] ?? String(q.max_documents);
    input.setAttribute('data-testid', `admin-quota-input-${q.workspace_id}`);
    input.addEventListener('input', () => {
      state.quotaDrafts[q.workspace_id] = input.value;
    });
    tdInput.appendChild(input);

    const tdSave = document.createElement('td');
    const saveBtn = document.createElement('button');
    saveBtn.type = 'button';
    saveBtn.className = 'btn btn-primary btn-sm';
    saveBtn.setAttribute('data-testid', `admin-quota-save-${q.workspace_id}`);
    saveBtn.textContent = 'Salvar';
    saveBtn.addEventListener('click', async () => {
      const parsed = Number.parseInt(state.quotaDrafts[q.workspace_id] ?? input.value, 10);
      if (!Number.isFinite(parsed) || parsed <= 0) {
        state.error = 'Informe um limite de documentos inteiro maior que zero.';
        onRender();
        return;
      }
      try {
        state.error = null;
        const res = await api.updateAdminQuota(q.workspace_id, parsed);
        state.quotasModified = true;
        state.feedback = res.warning
          ? `Cota atualizada para ${parsed} docs. Aviso: ${res.warning}`
          : `Cota de ${q.workspace_name} atualizada para ${parsed} documentos.`;
        await onLoadTab('quotas');
      } catch (err) {
        state.error = extractErrorMessage(err);
        onRender();
      }
    });
    tdSave.appendChild(saveBtn);

    tr.append(tdWs, tdDocs, tdPct, tdHealth, tdInput, tdSave);
    tbody.appendChild(tr);
  }
  table.appendChild(tbody);
  tableWrap.appendChild(table);
  wrap.appendChild(tableWrap);
  return wrap;
}

function buildWorkspacesTab(
  api: ApiClient,
  state: AdminPanelState,
  onLoadTab: (tab: AdminPanelTab) => Promise<void>,
  onRender: () => void,
): HTMLElement {
  const wrap = document.createElement('div');
  wrap.className = 'admin-section';

  const topRow = document.createElement('div');
  topRow.className = 'admin-filters-row';

  const createBtn = document.createElement('button');
  createBtn.type = 'button';
  createBtn.className = 'btn btn-primary btn-sm';
  createBtn.setAttribute('data-testid', 'admin-workspace-create-btn');
  createBtn.textContent = state.showCreateWorkspaceForm ? 'Cancelar criação' : '+ Novo Workspace';
  createBtn.addEventListener('click', () => {
    state.showCreateWorkspaceForm = !state.showCreateWorkspaceForm;
    onRender();
  });
  topRow.appendChild(createBtn);
  wrap.appendChild(topRow);

  if (state.selectedWorkspaceForMembers) {
    wrap.appendChild(buildAdminWorkspaceMembersPanel(api, state, onLoadTab, onRender));
  }

  if (state.showCreateWorkspaceForm) {
    const form = document.createElement('form');
    form.className = 'admin-subpanel';
    const nameInput = document.createElement('input');
    nameInput.type = 'text';
    nameInput.className = 'form-input';
    nameInput.placeholder = 'Nome do Workspace';
    nameInput.required = true;

    const descInput = document.createElement('input');
    descInput.type = 'text';
    descInput.className = 'form-input';
    descInput.placeholder = 'Descrição (opcional)';

    const maxInput = document.createElement('input');
    maxInput.type = 'number';
    maxInput.min = '1';
    maxInput.value = '100';
    maxInput.className = 'form-input';
    maxInput.placeholder = 'Cota de documentos';

    const submit = document.createElement('button');
    submit.type = 'submit';
    submit.className = 'btn btn-primary btn-sm';
    submit.textContent = 'Criar Workspace';

    form.append(nameInput, descInput, maxInput, submit);
    form.addEventListener('submit', async (e) => {
      e.preventDefault();
      try {
        state.error = null;
        const maxDocs = Number.parseInt(maxInput.value, 10) || 100;
        await api.createAdminWorkspace({
          name: nameInput.value.trim(),
          description: descInput.value.trim(),
          max_documents: maxDocs,
        });
        state.showCreateWorkspaceForm = false;
        state.feedback = `Workspace "${nameInput.value.trim()}" criado.`;
        await onLoadTab('workspaces');
      } catch (err) {
        state.error = extractErrorMessage(err);
        onRender();
      }
    });
    wrap.appendChild(form);
  }

  const tableWrap = document.createElement('div');
  tableWrap.className = 'import-table-wrap';
  const table = document.createElement('table');
  table.className = 'import-table';
  table.innerHTML =
    '<thead><tr><th>Workspace</th><th>Status</th><th>Membros</th><th>Docs / Cota</th><th>Ações</th></tr></thead>';

  const tbody = document.createElement('tbody');
  for (const ws of state.workspaces) {
    const tr = document.createElement('tr');

    const tdName = document.createElement('td');
    tdName.textContent = ws.name;

    const tdStatus = document.createElement('td');
    const badge = document.createElement('span');
    badge.className = `badge ${ws.status === 'active' ? 'badge-status-concluido' : 'badge-status-erro'}`;
    badge.textContent = ws.status === 'active' ? 'Ativo' : 'Suspenso';
    tdStatus.appendChild(badge);

    const tdMembers = document.createElement('td');
    tdMembers.textContent = String(ws.members_count);

    const tdDocs = document.createElement('td');
    tdDocs.className = 'mono';
    tdDocs.textContent = `${ws.documents_count} / ${ws.max_documents}`;

    const tdActions = document.createElement('td');
    tdActions.style.display = 'flex';
    tdActions.style.gap = '0.35rem';

    const isWsMembersSelected = state.selectedWorkspaceForMembers?.id === ws.id;
    const membersBtn = document.createElement('button');
    membersBtn.type = 'button';
    membersBtn.className = `btn btn-sm ${isWsMembersSelected ? 'btn-primary' : 'btn-secondary'}`;
    membersBtn.setAttribute('data-testid', `admin-workspace-members-btn-${ws.id}`);
    membersBtn.textContent = isWsMembersSelected ? 'Vínculos ✓' : 'Vínculos';
    membersBtn.addEventListener('click', async () => {
      try {
        state.error = null;
        state.feedback = null;
        state.selectedWorkspaceForMembers = ws;
        const [members, allUsersRes] = await Promise.all([
          api.listAdminWorkspaceMembers(ws.id),
          state.users.length > 0
            ? Promise.resolve({ users: state.users, total: state.usersTotal })
            : api.listAdminUsers({ limit: 200 }),
        ]);
        state.selectedWorkspaceMembers = members;
        state.users = allUsersRes.users;
        state.usersTotal = allUsersRes.total;
        onRender();
      } catch (err) {
        state.error = extractErrorMessage(err);
        onRender();
      }
    });

    const toggleStatusBtn = document.createElement('button');
    toggleStatusBtn.type = 'button';
    toggleStatusBtn.className = 'btn btn-secondary btn-sm';
    toggleStatusBtn.textContent = ws.status === 'active' ? 'Suspender' : 'Reativar';
    toggleStatusBtn.addEventListener('click', async () => {
      try {
        state.error = null;
        const nextStatus = ws.status === 'active' ? 'suspended' : 'active';
        await api.updateAdminWorkspaceStatus(ws.id, nextStatus);
        state.feedback = `Workspace "${ws.name}" alterado para ${nextStatus}.`;
        await onLoadTab('workspaces');
      } catch (err) {
        state.error = extractErrorMessage(err);
        onRender();
      }
    });

    const delBtn = document.createElement('button');
    delBtn.type = 'button';
    delBtn.className = 'btn btn-danger btn-sm';
    delBtn.textContent = 'Excluir';
    delBtn.addEventListener('click', async () => {
      try {
        state.error = null;
        state.deleteTargetWorkspace = ws;
        state.deleteConfirmInput = '';
        state.deleteTargetImpact = await api.getAdminWorkspaceImpact(ws.id);
        onRender();
      } catch (err) {
        state.error = extractErrorMessage(err);
        onRender();
      }
    });

    tdActions.append(membersBtn, toggleStatusBtn, delBtn);
    tr.append(tdName, tdStatus, tdMembers, tdDocs, tdActions);
    tbody.appendChild(tr);
  }
  table.appendChild(tbody);
  tableWrap.appendChild(table);
  wrap.appendChild(tableWrap);

  if (state.deleteTargetWorkspace) {
    const target = state.deleteTargetWorkspace;
    const impact = state.deleteTargetImpact;
    const confirmBox = document.createElement('div');
    confirmBox.className = 'admin-subpanel admin-danger-box';

    const title = document.createElement('h4');
    title.style.margin = '0 0 0.4rem 0';
    title.textContent = `Confirmar exclusão de "${target.name}"`;

    const summary = document.createElement('p');
    summary.style.margin = '0 0 0.5rem 0';
    summary.textContent = impact
      ? `Impacto: ${impact.documents_count} documento(s), ${impact.members_count} membro(s), ${impact.active_api_keys_count} API Key(s) e ${impact.active_mcp_tokens_count} Token(s) MCP.`
      : 'Digite o nome exato do workspace para confirmar a exclusão irreversível.';

    const confirmInput = document.createElement('input');
    confirmInput.type = 'text';
    confirmInput.className = 'form-input';
    confirmInput.placeholder = target.name;
    confirmInput.value = state.deleteConfirmInput;
    confirmInput.setAttribute('data-testid', 'admin-workspace-delete-confirm-input');
    confirmInput.addEventListener('input', () => {
      state.deleteConfirmInput = confirmInput.value;
    });

    const actions = document.createElement('div');
    actions.style.display = 'flex';
    actions.style.gap = '0.4rem';
    actions.style.marginTop = '0.5rem';

    const confirmBtn = document.createElement('button');
    confirmBtn.type = 'button';
    confirmBtn.className = 'btn btn-danger btn-sm';
    confirmBtn.textContent = 'Confirmar Exclusão';
    confirmBtn.addEventListener('click', async () => {
      try {
        state.error = null;
        await api.deleteAdminWorkspace(target.id, state.deleteConfirmInput);
        state.deleteTargetWorkspace = null;
        state.deleteTargetImpact = null;
        state.deleteConfirmInput = '';
        state.feedback = `Workspace "${target.name}" excluído.`;
        await onLoadTab('workspaces');
      } catch (err) {
        state.error = extractErrorMessage(err);
        onRender();
      }
    });

    const cancelBtn = document.createElement('button');
    cancelBtn.type = 'button';
    cancelBtn.className = 'btn btn-ghost btn-sm';
    cancelBtn.textContent = 'Cancelar';
    cancelBtn.addEventListener('click', () => {
      state.deleteTargetWorkspace = null;
      state.deleteTargetImpact = null;
      onRender();
    });

    actions.append(confirmBtn, cancelBtn);
    confirmBox.append(title, summary, confirmInput, actions);
    wrap.appendChild(confirmBox);
  }

  return wrap;
}

function buildAdminWorkspaceMembersPanel(
  api: ApiClient,
  state: AdminPanelState,
  onLoadTab: (tab: AdminPanelTab) => Promise<void>,
  onRender: () => void,
): HTMLElement {
  const targetWs = state.selectedWorkspaceForMembers;
  const panel = document.createElement('div');
  panel.className = 'admin-subpanel';
  panel.style.borderColor = 'var(--accent)';
  panel.setAttribute('data-testid', 'admin-workspace-members-panel');

  if (!targetWs) {
    return panel;
  }

  const headerRow = document.createElement('div');
  headerRow.style.display = 'flex';
  headerRow.style.justifyContent = 'space-between';
  headerRow.style.alignItems = 'center';
  headerRow.style.gap = '0.5rem';

  const ph = document.createElement('h4');
  ph.style.margin = '0';
  ph.textContent = `Vínculos de Usuários — ${targetWs.name}`;

  const closePanelBtn = document.createElement('button');
  closePanelBtn.type = 'button';
  closePanelBtn.className = 'btn btn-ghost btn-sm';
  closePanelBtn.textContent = 'Fechar';
  closePanelBtn.addEventListener('click', () => {
    state.selectedWorkspaceForMembers = null;
    state.selectedWorkspaceMembers = [];
    onRender();
  });

  headerRow.append(ph, closePanelBtn);
  panel.appendChild(headerRow);

  if (state.selectedWorkspaceMembers.length === 0) {
    const empty = document.createElement('p');
    empty.style.margin = '0.25rem 0';
    empty.style.color = 'var(--text-secondary)';
    empty.textContent = 'Nenhum usuário vinculado a este workspace.';
    panel.appendChild(empty);
  } else {
    for (const m of state.selectedWorkspaceMembers) {
      const row = document.createElement('div');
      row.className = 'admin-membership-row';

      const userInfo = document.createElement('div');
      const nameEl = document.createElement('strong');
      nameEl.textContent = m.name || m.email;
      userInfo.appendChild(nameEl);
      if (m.name && m.email) {
        const emailEl = document.createElement('span');
        emailEl.className = 'mono';
        emailEl.style.marginLeft = '0.4rem';
        emailEl.style.fontSize = '0.78rem';
        emailEl.style.color = 'var(--text-secondary)';
        emailEl.textContent = m.email;
        userInfo.appendChild(emailEl);
      }

      const controls = document.createElement('div');
      controls.style.display = 'flex';
      controls.style.gap = '0.4rem';
      controls.style.alignItems = 'center';

      const roleSel = document.createElement('select');
      roleSel.className = 'form-input';
      roleSel.style.width = 'auto';
      roleSel.setAttribute('data-testid', `admin-ws-member-role-${m.user_id}`);
      const roleOpts: ReadonlyArray<readonly ['Membro' | 'Administrador', string]> = [
        ['Membro', 'Membro'],
        ['Administrador', 'Administrador'],
      ];
      for (const [val, text] of roleOpts) {
        const opt = document.createElement('option');
        opt.value = val;
        opt.textContent = text;
        opt.selected = m.role === val;
        roleSel.appendChild(opt);
      }
      roleSel.addEventListener('change', async () => {
        try {
          state.error = null;
          const nextRole = roleSel.value as 'Administrador' | 'Membro';
          await api.updateAdminUserWorkspaceRole(m.user_id, targetWs.id, nextRole);
          state.selectedWorkspaceMembers = await api.listAdminWorkspaceMembers(targetWs.id);
          state.feedback = `Papel de ${m.name || m.email} atualizado para ${nextRole}.`;
          onRender();
        } catch (err) {
          state.error = extractErrorMessage(err);
          onRender();
        }
      });

      const rmBtn = document.createElement('button');
      rmBtn.type = 'button';
      rmBtn.className = 'btn btn-danger btn-sm';
      rmBtn.setAttribute('data-testid', `admin-ws-member-remove-${m.user_id}`);
      rmBtn.textContent = 'Remover';
      rmBtn.addEventListener('click', async () => {
        try {
          state.error = null;
          await api.removeAdminUserWorkspace(m.user_id, targetWs.id, false);
          state.selectedWorkspaceMembers = await api.listAdminWorkspaceMembers(targetWs.id);
          state.feedback = `Vínculo de ${m.name || m.email} removido.`;
          await onLoadTab('workspaces');
        } catch (err) {
          state.error = extractErrorMessage(err);
          onRender();
        }
      });

      controls.append(roleSel, rmBtn);
      row.append(userInfo, controls);
      panel.appendChild(row);
    }
  }

  const existingUserIds = new Set(state.selectedWorkspaceMembers.map((m) => m.user_id));
  const availableUsers = state.users.filter((u) => !existingUserIds.has(u.id));

  if (availableUsers.length > 0) {
    const addForm = document.createElement('form');
    addForm.className = 'admin-filters-row';
    addForm.style.marginTop = '0.35rem';

    const userSelect = document.createElement('select');
    userSelect.className = 'form-input';
    userSelect.setAttribute('data-testid', 'admin-ws-member-user-select');
    for (const u of availableUsers) {
      const opt = document.createElement('option');
      opt.value = u.id;
      opt.textContent = u.name ? `${u.name} (${u.email})` : u.email;
      userSelect.appendChild(opt);
    }

    const roleSelect = document.createElement('select');
    roleSelect.className = 'form-input';
    roleSelect.setAttribute('data-testid', 'admin-ws-member-role-select');
    const addRoleOpts: ReadonlyArray<readonly ['Membro' | 'Administrador', string]> = [
      ['Membro', 'Membro'],
      ['Administrador', 'Administrador'],
    ];
    for (const [val, text] of addRoleOpts) {
      const opt = document.createElement('option');
      opt.value = val;
      opt.textContent = text;
      roleSelect.appendChild(opt);
    }

    const addBtn = document.createElement('button');
    addBtn.type = 'submit';
    addBtn.className = 'btn btn-primary btn-sm';
    addBtn.setAttribute('data-testid', 'admin-ws-member-add-btn');
    addBtn.textContent = '+ Vincular Usuário';

    addForm.append(userSelect, roleSelect, addBtn);
    addForm.addEventListener('submit', async (e) => {
      e.preventDefault();
      const uid = userSelect.value;
      const role = roleSelect.value as 'Administrador' | 'Membro';
      if (!uid) return;
      try {
        state.error = null;
        await api.addAdminUserWorkspace(uid, targetWs.id, role);
        state.selectedWorkspaceMembers = await api.listAdminWorkspaceMembers(targetWs.id);
        state.feedback = 'Usuário vinculado ao workspace com sucesso.';
        await onLoadTab('workspaces');
      } catch (err) {
        state.error = extractErrorMessage(err);
        onRender();
      }
    });
    panel.appendChild(addForm);
  }

  return panel;
}

function buildConnectionsTab(
  api: ApiClient,
  state: AdminPanelState,
  onLoadTab: (tab: AdminPanelTab) => Promise<void>,
  onRender: () => void,
): HTMLElement {
  const wrap = document.createElement('div');
  wrap.className = 'admin-section';

  if (state.oneTimeSecret) {
    const banner = document.createElement('div');
    banner.className = 'alert alert-warning';
    banner.setAttribute('data-testid', 'admin-connection-secret-banner');
    banner.innerHTML = '';
    const msg = document.createElement('strong');
    msg.textContent = 'Segredo gerado (exibido uma única vez — copie agora): ';
    const code = document.createElement('code');
    code.className = 'mono';
    code.textContent = state.oneTimeSecret;
    banner.append(msg, code);
    wrap.appendChild(banner);
  }

  const topRow = document.createElement('div');
  topRow.className = 'admin-filters-row';

  const typeSel = document.createElement('select');
  typeSel.className = 'form-input';
  const connTypeOptions: ReadonlyArray<readonly [string, string]> = [
    ['', 'Todos os tipos'],
    ['api_key', 'API Key REST'],
    ['mcp_token', 'Token MCP'],
  ];
  for (const [val, label] of connTypeOptions) {
    const opt = document.createElement('option');
    opt.value = val;
    opt.textContent = label;
    opt.selected = state.connectionsType === val;
    typeSel.appendChild(opt);
  }
  typeSel.addEventListener('change', () => {
    state.connectionsType = typeSel.value;
    void onLoadTab('connections');
  });

  const statusSel = document.createElement('select');
  statusSel.className = 'form-input';
  const connStatusOptions: ReadonlyArray<readonly [string, string]> = [
    ['', 'Todos os status'],
    ['active', 'Ativas'],
    ['revoked', 'Revogadas'],
    ['expired', 'Expiradas'],
  ];
  for (const [val, label] of connStatusOptions) {
    const opt = document.createElement('option');
    opt.value = val;
    opt.textContent = label;
    opt.selected = state.connectionsStatus === val;
    statusSel.appendChild(opt);
  }
  statusSel.addEventListener('change', () => {
    state.connectionsStatus = statusSel.value;
    void onLoadTab('connections');
  });

  const createBtn = document.createElement('button');
  createBtn.type = 'button';
  createBtn.className = 'btn btn-primary btn-sm';
  createBtn.setAttribute('data-testid', 'admin-connection-create-btn');
  createBtn.textContent = state.showCreateConnectionForm ? 'Cancelar' : '+ Nova Conexão';
  createBtn.addEventListener('click', () => {
    state.showCreateConnectionForm = !state.showCreateConnectionForm;
    onRender();
  });

  topRow.append(typeSel, statusSel, createBtn);
  wrap.appendChild(topRow);

  if (state.showCreateConnectionForm) {
    const form = document.createElement('form');
    form.className = 'admin-subpanel';

    const typeInput = document.createElement('select');
    typeInput.className = 'form-input';
    typeInput.innerHTML =
      '<option value="api_key">API Key REST</option><option value="mcp_token">Token MCP</option>';

    const wsInput = document.createElement('select');
    wsInput.className = 'form-input';
    for (const ws of state.workspaces) {
      const opt = document.createElement('option');
      opt.value = ws.id;
      opt.textContent = ws.name;
      wsInput.appendChild(opt);
    }

    const nameInput = document.createElement('input');
    nameInput.type = 'text';
    nameInput.className = 'form-input';
    nameInput.placeholder = 'Nome da integração (ex.: ERP / Agente)';
    nameInput.required = true;

    const scopesInput = document.createElement('input');
    scopesInput.type = 'text';
    scopesInput.className = 'form-input';
    scopesInput.value = 'read,ingest';
    scopesInput.placeholder = 'Escopos (read, write, ingest)';

    const submit = document.createElement('button');
    submit.type = 'submit';
    submit.className = 'btn btn-primary btn-sm';
    submit.textContent = 'Gerar Credencial';

    form.append(typeInput, wsInput, nameInput, scopesInput, submit);
    form.addEventListener('submit', async (e) => {
      e.preventDefault();
      try {
        state.error = null;
        const scopes = scopesInput.value
          .split(',')
          .map((s) => s.trim())
          .filter(Boolean);
        const created = await api.createAdminConnection({
          type: typeInput.value as 'api_key' | 'mcp_token',
          workspace_id: wsInput.value,
          name: nameInput.value.trim(),
          scopes,
          read_only: !scopes.includes('write'),
        });
        state.oneTimeSecret = created.secret;
        state.showCreateConnectionForm = false;
        state.feedback = `Credencial "${created.connection.name}" criada.`;
        await onLoadTab('connections');
      } catch (err) {
        state.error = extractErrorMessage(err);
        onRender();
      }
    });
    wrap.appendChild(form);
  }

  const tableWrap = document.createElement('div');
  tableWrap.className = 'import-table-wrap';
  const table = document.createElement('table');
  table.className = 'import-table';
  table.innerHTML =
    '<thead><tr><th>Nome</th><th>Tipo</th><th>Prefixo</th><th>Workspace</th><th>Escopos</th><th>Status</th><th>Ação</th></tr></thead>';

  const tbody = document.createElement('tbody');
  for (const c of state.connections) {
    const tr = document.createElement('tr');

    const tdName = document.createElement('td');
    tdName.textContent = c.name;

    const tdType = document.createElement('td');
    tdType.textContent = c.type === 'mcp_token' ? 'MCP' : 'REST API';

    const tdPrefix = document.createElement('td');
    tdPrefix.className = 'mono';
    tdPrefix.textContent = c.prefix_masked;

    const tdWs = document.createElement('td');
    tdWs.textContent = c.workspace_name || c.workspace_id;

    const tdScopes = document.createElement('td');
    tdScopes.className = 'mono';
    tdScopes.textContent = c.scopes.join(', ') || '—';

    const tdStatus = document.createElement('td');
    const badge = document.createElement('span');
    badge.className = `badge ${c.status === 'active' ? 'badge-status-concluido' : 'badge-status-erro'}`;
    badge.textContent =
      c.status === 'active' ? 'Ativa' : c.status === 'revoked' ? 'Revogada' : 'Expirada';
    tdStatus.appendChild(badge);

    const tdAct = document.createElement('td');
    if (c.status === 'active') {
      const revBtn = document.createElement('button');
      revBtn.type = 'button';
      revBtn.className = 'btn btn-danger btn-sm';
      revBtn.setAttribute('data-testid', `admin-connection-revoke-${c.id}`);
      revBtn.textContent = 'Revogar';
      revBtn.addEventListener('click', async () => {
        try {
          state.error = null;
          await api.revokeAdminConnection(c.type, c.id);
          state.feedback = `Credencial "${c.name}" revogada imediatamente.`;
          await onLoadTab('connections');
        } catch (err) {
          state.error = extractErrorMessage(err);
          onRender();
        }
      });
      tdAct.appendChild(revBtn);
    } else {
      tdAct.textContent = '—';
    }

    tr.append(tdName, tdType, tdPrefix, tdWs, tdScopes, tdStatus, tdAct);
    tbody.appendChild(tr);
  }
  table.appendChild(tbody);
  tableWrap.appendChild(table);
  wrap.appendChild(tableWrap);
  return wrap;
}

function buildUsabilityTab(
  state: AdminPanelState,
  onLoadTab: (tab: AdminPanelTab) => Promise<void>,
  onRender: () => void,
): HTMLElement {
  const wrap = document.createElement('div');
  wrap.className = 'admin-section';

  const filters = document.createElement('div');
  filters.className = 'admin-filters-row';

  const periodSel = document.createElement('select');
  periodSel.className = 'form-input';
  periodSel.setAttribute('data-testid', 'admin-usability-period-select');
  const periodOptions: ReadonlyArray<readonly [string, string]> = [
    ['7d', 'Últimos 7 dias'],
    ['30d', 'Últimos 30 dias'],
    ['90d', 'Últimos 90 dias'],
    ['custom', 'Personalizado'],
  ];
  for (const [val, label] of periodOptions) {
    const opt = document.createElement('option');
    opt.value = val;
    opt.textContent = label;
    opt.selected = state.usabilityPeriod === val;
    periodSel.appendChild(opt);
  }
  periodSel.addEventListener('change', () => {
    const p = periodSel.value as AdminPanelState['usabilityPeriod'];
    state.usabilityPeriod = p;
    const now = new Date();
    if (p === '7d' || p === '30d' || p === '90d') {
      const days = p === '7d' ? 6 : p === '30d' ? 29 : 89;
      state.usabilityTo = formatISODate(now);
      state.usabilityFrom = formatISODate(new Date(now.getTime() - days * 86400 * 1000));
      void onLoadTab('usability');
    } else {
      onRender();
    }
  });

  const wsSel = document.createElement('select');
  wsSel.className = 'form-input';
  wsSel.setAttribute('data-testid', 'admin-usability-workspace-select');
  const allOpt = document.createElement('option');
  allOpt.value = '';
  allOpt.textContent = 'Todos os Workspaces';
  wsSel.appendChild(allOpt);
  for (const ws of state.workspaces) {
    const opt = document.createElement('option');
    opt.value = ws.id;
    opt.textContent = ws.name;
    opt.selected = state.usabilityWorkspaceId === ws.id;
    wsSel.appendChild(opt);
  }
  wsSel.addEventListener('change', () => {
    state.usabilityWorkspaceId = wsSel.value;
    void onLoadTab('usability');
  });

  filters.append(periodSel, wsSel);

  if (state.usabilityPeriod === 'custom') {
    const fromIn = document.createElement('input');
    fromIn.type = 'date';
    fromIn.className = 'form-input';
    fromIn.value = state.usabilityFrom;
    fromIn.addEventListener('change', () => {
      state.usabilityFrom = fromIn.value;
    });

    const toIn = document.createElement('input');
    toIn.type = 'date';
    toIn.className = 'form-input';
    toIn.value = state.usabilityTo;
    toIn.addEventListener('change', () => {
      state.usabilityTo = toIn.value;
    });

    const applyBtn = document.createElement('button');
    applyBtn.type = 'button';
    applyBtn.className = 'btn btn-secondary btn-sm';
    applyBtn.textContent = 'Aplicar';
    applyBtn.addEventListener('click', () => {
      void onLoadTab('usability');
    });

    filters.append(fromIn, toIn, applyBtn);
  }

  wrap.appendChild(filters);

  const chartsContainer = document.createElement('div');
  chartsContainer.className = 'admin-usability-grid';
  chartsContainer.setAttribute('data-testid', 'admin-usability-charts');

  const data = state.usability;
  if (!data) {
    const empty = document.createElement('p');
    empty.style.color = 'var(--text-secondary)';
    empty.textContent = 'Carregando métricas de usabilidade...';
    chartsContainer.appendChild(empty);
    wrap.appendChild(chartsContainer);
    return wrap;
  }

  // KPIs resumo
  const kpiRow = document.createElement('div');
  kpiRow.className = 'admin-kpi-grid';
  const kpis = [
    { label: 'Docs Criados', value: data.summary.documents_created },
    { label: 'Docs Ingeridos', value: data.summary.documents_ingested },
    { label: 'Buscas', value: data.summary.searches },
    { label: 'Chamadas REST', value: data.summary.rest_calls },
    { label: 'Chamadas MCP', value: data.summary.mcp_calls },
    { label: 'Usuários Ativos', value: data.summary.active_users },
  ];
  for (const k of kpis) {
    const box = document.createElement('div');
    box.className = 'admin-kpi-card';
    const lbl = document.createElement('span');
    lbl.className = 'admin-kpi-label';
    lbl.textContent = k.label;
    const val = document.createElement('strong');
    val.className = 'admin-kpi-value';
    val.textContent = String(k.value);
    box.append(lbl, val);
    kpiRow.appendChild(box);
  }
  wrap.appendChild(kpiRow);

  // 1. Documentos Criados vs Ingeridos
  chartsContainer.appendChild(
    buildDualSeriesSVGCard(
      'Documentos Criados vs Ingeridos',
      data.series.documents_daily.map((d) => ({
        label: d.date.slice(5),
        a: d.created,
        b: d.ingested,
      })),
      'Criados',
      'Ingeridos',
      'var(--accent)',
      'var(--success)',
    ),
  );

  // 2. Buscas Executadas
  chartsContainer.appendChild(
    buildSingleLineSVGCard(
      'Buscas Executadas',
      data.series.searches_daily.map((d) => ({ label: d.date.slice(5), value: d.count })),
      'var(--accent)',
    ),
  );

  // 3. Chamadas REST vs MCP
  chartsContainer.appendChild(
    buildDualSeriesSVGCard(
      'Chamadas de Integração (REST vs MCP)',
      data.series.integrations_daily.map((d) => ({
        label: d.date.slice(5),
        a: d.rest_calls,
        b: d.mcp_calls,
      })),
      'REST API',
      'MCP',
      'var(--warning)',
      'var(--accent)',
    ),
  );

  // 4. Usuários Ativos
  chartsContainer.appendChild(
    buildSingleLineSVGCard(
      'Usuários Ativos por Dia',
      data.series.active_users_daily.map((d) => ({
        label: d.date.slice(5),
        value: d.active_users,
      })),
      'var(--success)',
    ),
  );

  // 5. Ranking de Consumo por Workspace
  const rankCard = document.createElement('div');
  rankCard.className = 'admin-chart-card admin-chart-wide';
  const rankTitle = document.createElement('h4');
  rankTitle.className = 'admin-chart-title';
  rankTitle.textContent = 'Ranking de Consumo por Workspace';
  rankCard.appendChild(rankTitle);

  if (data.workspace_ranking.length === 0) {
    const empty = document.createElement('p');
    empty.style.color = 'var(--text-secondary)';
    empty.textContent = 'Nenhum dado de workspace no período.';
    rankCard.appendChild(empty);
  } else {
    const maxDocs = Math.max(1, ...data.workspace_ranking.map((r) => r.documents_count));
    for (const r of data.workspace_ranking) {
      const row = document.createElement('div');
      row.className = 'admin-rank-row';
      const meta = document.createElement('div');
      meta.className = 'admin-rank-meta';
      const name = document.createElement('span');
      name.textContent = r.workspace_name;
      const stats = document.createElement('span');
      stats.className = 'mono';
      stats.textContent = `${r.documents_count}/${r.max_documents} docs · ${r.searches_count} buscas · ${r.rest_calls} REST · ${r.mcp_calls} MCP`;
      meta.append(name, stats);

      const barTrack = document.createElement('div');
      barTrack.className = 'quota-bar-track';
      const barFill = document.createElement('div');
      barFill.className = 'quota-bar-fill';
      barFill.style.width = `${Math.max(4, Math.round((r.documents_count / maxDocs) * 100))}%`;
      barTrack.appendChild(barFill);

      row.append(meta, barTrack);
      rankCard.appendChild(row);
    }
  }
  chartsContainer.appendChild(rankCard);

  wrap.appendChild(chartsContainer);
  return wrap;
}

function buildSingleLineSVGCard(
  title: string,
  points: Array<{ label: string; value: number }>,
  colorVar: string,
): HTMLElement {
  const card = document.createElement('div');
  card.className = 'admin-chart-card';
  const h = document.createElement('h4');
  h.className = 'admin-chart-title';
  h.textContent = title;
  card.appendChild(h);

  const svgNS = 'http://www.w3.org/2000/svg';
  const width = 360;
  const height = 130;
  const pad = 20;
  const svg = document.createElementNS(svgNS, 'svg');
  svg.setAttribute('viewBox', `0 0 ${width} ${height}`);
  svg.setAttribute('class', 'admin-svg-chart');
  svg.setAttribute('role', 'img');
  svg.setAttribute('aria-label', title);

  const maxVal = Math.max(1, ...points.map((p) => p.value));
  const stepX = points.length > 1 ? (width - pad * 2) / (points.length - 1) : 0;

  // Linha de base
  const axis = document.createElementNS(svgNS, 'line');
  axis.setAttribute('x1', String(pad));
  axis.setAttribute('y1', String(height - pad));
  axis.setAttribute('x2', String(width - pad));
  axis.setAttribute('y2', String(height - pad));
  axis.setAttribute('stroke', 'var(--border)');
  axis.setAttribute('stroke-width', '1');
  svg.appendChild(axis);

  if (points.length > 0) {
    const coords = points.map((p, idx) => {
      const x = pad + idx * stepX;
      const y = height - pad - (p.value / maxVal) * (height - pad * 2);
      return `${x.toFixed(1)},${y.toFixed(1)}`;
    });
    const polyline = document.createElementNS(svgNS, 'polyline');
    polyline.setAttribute('fill', 'none');
    polyline.setAttribute('stroke', colorVar);
    polyline.setAttribute('stroke-width', '2.2');
    polyline.setAttribute('points', coords.join(' '));
    svg.appendChild(polyline);
  }

  card.appendChild(svg);
  return card;
}

function buildDualSeriesSVGCard(
  title: string,
  points: Array<{ label: string; a: number; b: number }>,
  labelA: string,
  labelB: string,
  colorA: string,
  colorB: string,
): HTMLElement {
  const card = document.createElement('div');
  card.className = 'admin-chart-card';
  const h = document.createElement('h4');
  h.className = 'admin-chart-title';
  h.textContent = title;
  card.appendChild(h);

  const legend = document.createElement('div');
  legend.className = 'admin-chart-legend';
  legend.innerHTML = `<span style="color:${colorA}">● ${labelA}</span> <span style="color:${colorB}">● ${labelB}</span>`;
  card.appendChild(legend);

  const svgNS = 'http://www.w3.org/2000/svg';
  const width = 360;
  const height = 130;
  const pad = 20;
  const svg = document.createElementNS(svgNS, 'svg');
  svg.setAttribute('viewBox', `0 0 ${width} ${height}`);
  svg.setAttribute('class', 'admin-svg-chart');
  svg.setAttribute('role', 'img');
  svg.setAttribute('aria-label', title);

  const maxVal = Math.max(1, ...points.map((p) => Math.max(p.a, p.b)));
  const groupW = points.length > 0 ? (width - pad * 2) / points.length : 10;
  const barW = Math.max(2, Math.min(12, groupW * 0.38));

  const axis = document.createElementNS(svgNS, 'line');
  axis.setAttribute('x1', String(pad));
  axis.setAttribute('y1', String(height - pad));
  axis.setAttribute('x2', String(width - pad));
  axis.setAttribute('y2', String(height - pad));
  axis.setAttribute('stroke', 'var(--border)');
  axis.setAttribute('stroke-width', '1');
  svg.appendChild(axis);

  points.forEach((p, idx) => {
    const xBase = pad + idx * groupW;
    const hA = (p.a / maxVal) * (height - pad * 2);
    const hB = (p.b / maxVal) * (height - pad * 2);

    const rectA = document.createElementNS(svgNS, 'rect');
    rectA.setAttribute('x', xBase.toFixed(1));
    rectA.setAttribute('y', (height - pad - hA).toFixed(1));
    rectA.setAttribute('width', barW.toFixed(1));
    rectA.setAttribute('height', Math.max(1, hA).toFixed(1));
    rectA.setAttribute('fill', colorA);
    svg.appendChild(rectA);

    const rectB = document.createElementNS(svgNS, 'rect');
    rectB.setAttribute('x', (xBase + barW + 1).toFixed(1));
    rectB.setAttribute('y', (height - pad - hB).toFixed(1));
    rectB.setAttribute('width', barW.toFixed(1));
    rectB.setAttribute('height', Math.max(1, hB).toFixed(1));
    rectB.setAttribute('fill', colorB);
    svg.appendChild(rectB);
  });

  card.appendChild(svg);
  return card;
}

function formatISODate(d: Date): string {
  const y = d.getUTCFullYear();
  const m = String(d.getUTCMonth() + 1).padStart(2, '0');
  const day = String(d.getUTCDate()).padStart(2, '0');
  return `${y}-${m}-${day}`;
}

function extractErrorMessage(err: unknown): string {
  if (err instanceof Error && err.message) {
    return err.message;
  }
  return 'Erro ao executar operação administrativa.';
}
