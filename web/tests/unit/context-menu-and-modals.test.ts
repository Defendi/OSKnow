// @vitest-environment jsdom
import { ApiClient } from '@/infrastructure/api-client';
import { renderBackofficeView } from '@/presentation/backoffice-view';
import { WIKI_TOPICS } from '@/presentation/wiki-modal';
import { beforeEach, describe, expect, it, vi } from 'vitest';

function jsonResponse(payload: unknown, status = 200): Response {
  return new Response(JSON.stringify(payload), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

describe('OSK-49 — Menu de Contexto, Perfil, Workspaces e Wiki de Ajuda', () => {
  beforeEach(() => {
    document.body.innerHTML = '<div id="app"></div>';
    window.localStorage.clear();
  });

  it('limpa topbar, preserva botão Sair fora do menu e aplica RBAC no menu de contexto (comum vs admin)', async () => {
    const fetchMock = vi.fn<typeof fetch>(async (input) => {
      const url =
        typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;
      if (url === '/api/v1/workspaces') {
        return jsonResponse({
          workspaces: [
            {
              id: 'ws-1',
              name: 'Pessoal',
              slug: 'pessoal',
              is_personal: true,
              owner_user_id: 'u-1',
              role: 'Administrador',
            },
          ],
        });
      }
      if (url.endsWith('/collections')) return jsonResponse({ collections: [] });
      if (url.endsWith('/notebooks')) return jsonResponse({ notebooks: [] });
      if (url.endsWith('/quota')) {
        return jsonResponse({
          workspace_id: 'ws-1',
          storage_used_bytes: 0,
          storage_limit_bytes: 1000000,
          documents_count: 0,
          documents_limit: 100,
          storage_percent: 0,
          documents_percent: 0,
          alert_80: false,
          blocked_100: false,
        });
      }
      return jsonResponse({ error: 'not found' }, 404);
    });

    const container = document.getElementById('app');
    if (!container) throw new Error('#app ausente');

    // 1. Usuário comum
    renderBackofficeView({
      container,
      api: new ApiClient(fetchMock),
      user: {
        id: 'u-1',
        email: 'comum@gotryx.local',
        name: 'Usuário Comum',
        auth_provider: 'lldap',
        platform_role: 'user',
        email_verified: true,
        is_active: true,
      },
      initialWorkspace: {
        id: 'ws-1',
        name: 'Pessoal',
        slug: 'pessoal',
        is_personal: true,
        owner_user_id: 'u-1',
        role: 'Administrador',
      },
      initialTheme: 'light',
      onLoggedOut: vi.fn(),
    });

    await vi.waitFor(() => {
      expect(container.querySelector('[data-testid="sidebar-user-trigger"]')).not.toBeNull();
    });

    // Topbar limpa: sem Integrações / Chaves, Observabilidade nem Painel Admin
    const topbar = container.querySelector('.topbar');
    expect(topbar?.textContent).not.toContain('Integrações / Chaves');
    expect(topbar?.textContent).not.toContain('Observabilidade');
    expect(topbar?.textContent).not.toContain('Painel Admin');

    // Botão Sair permanece visível no .sidebar-footer fora do menu de contexto
    const logoutBtn = container.querySelector('[data-testid="sidebar-logout-btn"]');
    expect(logoutBtn).not.toBeNull();
    expect(logoutBtn?.closest('[data-testid="user-context-menu"]')).toBeNull();

    // Badge de usuário comum
    expect(container.querySelector('[data-testid="sidebar-user-role-badge"]')?.textContent).toBe(
      'Usuário',
    );

    // Abre menu de contexto
    container.querySelector<HTMLButtonElement>('[data-testid="sidebar-user-trigger"]')?.click();
    await vi.waitFor(() => {
      expect(container.querySelector('[data-testid="user-context-menu"]')).not.toBeNull();
    });

    expect(container.querySelector('[data-testid="ctx-menu-edit-user"]')).not.toBeNull();
    expect(container.querySelector('[data-testid="ctx-menu-edit-workspaces"]')).not.toBeNull();
    expect(container.querySelector('[data-testid="ctx-menu-integrations"]')).not.toBeNull();
    expect(container.querySelector('[data-testid="ctx-menu-help"]')).not.toBeNull();
    // Itens exclusivos de admin NÃO aparecem para usuário comum
    expect(container.querySelector('[data-testid="ctx-menu-observability"]')).toBeNull();
    expect(container.querySelector('[data-testid="ctx-menu-admin-panel"]')).toBeNull();

    // Fechamento por tecla Escape
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    expect(container.querySelector('[data-testid="user-context-menu"]')).toBeNull();

    // 2. Administrador global
    renderBackofficeView({
      container,
      api: new ApiClient(fetchMock),
      user: {
        id: 'u-admin',
        email: 'admin@gotryx.local',
        name: 'Admin Global',
        auth_provider: 'lldap',
        platform_role: 'admin',
        email_verified: true,
        is_active: true,
      },
      initialWorkspace: {
        id: 'ws-1',
        name: 'Pessoal',
        slug: 'pessoal',
        is_personal: true,
        owner_user_id: 'u-admin',
        role: 'Administrador',
      },
      initialTheme: 'light',
      onLoggedOut: vi.fn(),
    });

    await vi.waitFor(() => {
      expect(container.querySelector('[data-testid="sidebar-user-role-badge"]')?.textContent).toBe(
        'Administrador',
      );
    });

    container.querySelector<HTMLButtonElement>('[data-testid="sidebar-user-trigger"]')?.click();
    await vi.waitFor(() => {
      expect(container.querySelector('[data-testid="ctx-menu-observability"]')).not.toBeNull();
      expect(container.querySelector('[data-testid="ctx-menu-admin-panel"]')).not.toBeNull();
    });
  });

  it('modal Editar o Usuário exibe aviso SSO, salva perfil e atualiza rodapé da sidebar imediatamente', async () => {
    const captured = { patchedBody: null as Record<string, unknown> | null };
    const fetchMock = vi.fn<typeof fetch>(async (input, init) => {
      const url =
        typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;
      const method = init?.method ?? 'GET';
      if (url === '/api/v1/workspaces') {
        return jsonResponse({
          workspaces: [
            {
              id: 'ws-1',
              name: 'Pessoal',
              slug: 'pessoal',
              is_personal: true,
              owner_user_id: 'u-sso',
              role: 'Administrador',
            },
          ],
        });
      }
      if (url.endsWith('/collections')) return jsonResponse({ collections: [] });
      if (url.endsWith('/notebooks')) return jsonResponse({ notebooks: [] });
      if (url === '/api/v1/me' && method === 'GET') {
        return jsonResponse({
          user: {
            id: 'u-sso',
            email: 'maria@gotryx.local',
            name: 'Maria Silva',
            auth_provider: 'lldap',
            platform_role: 'admin',
            avatar_url: '',
            contact_email: '',
            job_title: 'Engenheira',
            bio: 'Bio inicial',
            can_change_password: false,
          },
        });
      }
      if (url === '/api/v1/me' && method === 'PATCH') {
        const body = JSON.parse(String(init?.body ?? '{}')) as Record<string, unknown>;
        captured.patchedBody = body;
        return jsonResponse({
          user: {
            id: 'u-sso',
            email: 'maria@gotryx.local',
            name: body.name,
            auth_provider: 'lldap',
            platform_role: 'admin',
            avatar_url: body.avatar_url ?? '',
            contact_email: body.contact_email ?? '',
            job_title: body.job_title ?? '',
            bio: body.bio ?? '',
            can_change_password: false,
          },
        });
      }
      return jsonResponse({ error: 'not found' }, 404);
    });

    const container = document.getElementById('app');
    if (!container) throw new Error('#app ausente');

    renderBackofficeView({
      container,
      api: new ApiClient(fetchMock),
      user: {
        id: 'u-sso',
        email: 'maria@gotryx.local',
        name: 'Maria Silva',
        auth_provider: 'lldap',
        platform_role: 'admin',
        email_verified: true,
        is_active: true,
      },
      initialWorkspace: {
        id: 'ws-1',
        name: 'Pessoal',
        slug: 'pessoal',
        is_personal: true,
        owner_user_id: 'u-sso',
        role: 'Administrador',
      },
      initialTheme: 'light',
      onLoggedOut: vi.fn(),
    });

    await vi.waitFor(() => {
      expect(container.querySelector('[data-testid="sidebar-user-trigger"]')).not.toBeNull();
    });

    container.querySelector<HTMLButtonElement>('[data-testid="sidebar-user-trigger"]')?.click();
    container.querySelector<HTMLButtonElement>('[data-testid="ctx-menu-edit-user"]')?.click();

    await vi.waitFor(() => {
      expect(container.querySelector('[data-testid="profile-modal"]')).not.toBeNull();
      expect(container.querySelector('[data-testid="profile-sso-password-notice"]')).not.toBeNull();
    });

    const nameInput = container.querySelector<HTMLInputElement>(
      '[data-testid="profile-input-name"]',
    );
    const jobInput = container.querySelector<HTMLInputElement>(
      '[data-testid="profile-input-job-title"]',
    );
    if (!nameInput || !jobInput) throw new Error('campos de perfil ausentes');

    nameInput.value = 'Maria Arquiteta';
    nameInput.dispatchEvent(new Event('input'));
    jobInput.value = 'Arquiteta Principal';
    jobInput.dispatchEvent(new Event('input'));

    container.querySelector<HTMLButtonElement>('[data-testid="profile-save-btn"]')?.click();

    await vi.waitFor(() => {
      expect(container.querySelector('[data-testid="profile-modal"]')).toBeNull();
      expect(
        container.querySelector('[data-testid="sidebar-user-trigger"]')?.textContent,
      ).toContain('Maria Arquiteta');
    });
    expect(captured.patchedBody?.job_title).toBe('Arquiteta Principal');
  });

  it('modal Editar Workspaces protege último workspace, cria novo e troca automaticamente ao deletar o ativo', async () => {
    const workspacesList = [
      {
        id: 'ws-1',
        name: 'Workspace Inicial',
        slug: 'ws-inicial',
        description: 'Principal',
        is_personal: true,
        owner_user_id: 'u-1',
        role: 'Administrador',
      },
    ];

    const membersList: Array<{
      id: string;
      workspace_id: string;
      user_id: string;
      email: string;
      name: string;
      role: string;
    }> = [
      {
        id: 'm-1',
        workspace_id: 'ws-1',
        user_id: 'u-1',
        email: 'user@osknow.dev',
        name: 'User',
        role: 'Administrador',
      },
    ];

    const fetchMock = vi.fn<typeof fetch>(async (input, init) => {
      const url =
        typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;
      const method = init?.method ?? 'GET';
      if (url === '/api/v1/workspaces/ws-1/members' && method === 'GET') {
        return jsonResponse({ members: membersList });
      }
      if (url === '/api/v1/workspaces/ws-1/members' && method === 'POST') {
        const body = JSON.parse(String(init?.body ?? '{}')) as { email: string; role: string };
        const added = {
          id: 'm-2',
          workspace_id: 'ws-1',
          user_id: 'u-2',
          email: body.email,
          name: 'Colega',
          role: body.role,
        };
        membersList.push(added);
        return jsonResponse({ member: added }, 201);
      }
      if (url === '/api/v1/workspaces/ws-1/members/u-2' && method === 'DELETE') {
        const idx = membersList.findIndex((m) => m.user_id === 'u-2');
        if (idx >= 0) membersList.splice(idx, 1);
        return new Response(null, { status: 204 });
      }
      if (url === '/api/v1/workspaces' && method === 'GET') {
        return jsonResponse({ workspaces: workspacesList });
      }
      if (url === '/api/v1/workspaces' && method === 'POST') {
        const body = JSON.parse(String(init?.body ?? '{}')) as {
          name: string;
          description?: string;
        };
        const created = {
          id: 'ws-2',
          name: body.name,
          slug: 'ws-2',
          description: body.description ?? '',
          is_personal: false,
          owner_user_id: 'u-1',
          role: 'Administrador',
        };
        workspacesList.push(created);
        return jsonResponse({ workspace: created }, 201);
      }
      if (url === '/api/v1/workspaces/ws-2' && method === 'DELETE') {
        const idx = workspacesList.findIndex((w) => w.id === 'ws-2');
        if (idx >= 0) workspacesList.splice(idx, 1);
        return new Response(null, { status: 204 });
      }
      if (url.endsWith('/collections')) return jsonResponse({ collections: [] });
      if (url.endsWith('/notebooks')) return jsonResponse({ notebooks: [] });
      return jsonResponse({ error: 'not found' }, 404);
    });

    const container = document.getElementById('app');
    if (!container) throw new Error('#app ausente');

    renderBackofficeView({
      container,
      api: new ApiClient(fetchMock),
      user: {
        id: 'u-1',
        email: 'user@osknow.dev',
        name: 'User',
        auth_provider: 'local',
        platform_role: 'user',
        email_verified: true,
        is_active: true,
      },
      initialWorkspace: workspacesList[0] ?? null,
      initialTheme: 'light',
      onLoggedOut: vi.fn(),
    });

    await vi.waitFor(() => {
      expect(container.querySelector('[data-testid="sidebar-user-trigger"]')).not.toBeNull();
    });

    container.querySelector<HTMLButtonElement>('[data-testid="sidebar-user-trigger"]')?.click();
    container.querySelector<HTMLButtonElement>('[data-testid="ctx-menu-edit-workspaces"]')?.click();

    // Com apenas 1 workspace, botão deletar está desabilitado
    await vi.waitFor(() => {
      const delBtn = container.querySelector<HTMLButtonElement>(
        '[data-testid="ws-delete-btn-ws-1"]',
      );
      expect(delBtn).not.toBeNull();
      expect(delBtn?.disabled).toBe(true);
    });

    // Cria segundo workspace
    const createName = container.querySelector<HTMLInputElement>('[data-testid="ws-create-name"]');
    if (!createName) throw new Error('ws-create-name ausente');
    createName.value = 'Workspace Equipe';
    createName.dispatchEvent(new Event('input'));
    container.querySelector<HTMLButtonElement>('[data-testid="ws-create-submit"]')?.click();

    await vi.waitFor(() => {
      expect(container.querySelector('[data-testid="ws-item-ws-2"]')).not.toBeNull();
      const delBtn2 = container.querySelector<HTMLButtonElement>(
        '[data-testid="ws-delete-btn-ws-2"]',
      );
      expect(delBtn2?.disabled).toBe(false);
    });

    // Tenta deletar o workspace ativo (ws-2) -> exibe alerta de troca automática
    container.querySelector<HTMLButtonElement>('[data-testid="ws-delete-btn-ws-2"]')?.click();
    await vi.waitFor(() => {
      expect(container.querySelector('[data-testid="ws-delete-active-warning"]')).not.toBeNull();
    });

    // Confirma exclusão -> alterna automaticamente para ws-1
    container.querySelector<HTMLButtonElement>('[data-testid="ws-delete-confirm-btn"]')?.click();
    await vi.waitFor(() => {
      expect(container.querySelector('[data-testid="ws-item-ws-2"]')).toBeNull();
      expect(container.querySelector('[data-testid="ws-item-ws-1"]')).not.toBeNull();
    });

    // Gerencia vínculos de usuários em ws-1 (adicionar por e-mail e remover)
    container.querySelector<HTMLButtonElement>('[data-testid="ws-members-btn-ws-1"]')?.click();
    const emailInput = await vi.waitFor(() => {
      expect(container.querySelector('[data-testid="ws-members-panel"]')).not.toBeNull();
      const input = container.querySelector<HTMLInputElement>(
        '[data-testid="ws-member-email-input"]',
      );
      expect(input).not.toBeNull();
      return input as HTMLInputElement;
    });
    emailInput.value = 'colega@osknow.dev';
    emailInput.dispatchEvent(new Event('input'));
    container.querySelector<HTMLButtonElement>('[data-testid="ws-member-add-btn"]')?.click();

    const rmMemberBtn = await vi.waitFor(() => {
      const btn = container.querySelector<HTMLButtonElement>(
        '[data-testid="ws-member-remove-u-2"]',
      );
      expect(btn).not.toBeNull();
      return btn as HTMLButtonElement;
    });
    rmMemberBtn.click();
    await vi.waitFor(() => {
      expect(container.querySelector('[data-testid="ws-member-remove-u-2"]')).toBeNull();
    });
  });

  it('modal Ajuda abre Wiki com 5 seções, busca em tempo real e reset de scroll ao trocar tópico', async () => {
    const fetchMock = vi.fn<typeof fetch>(async (input) => {
      const url =
        typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;
      if (url === '/api/v1/workspaces') {
        return jsonResponse({
          workspaces: [
            {
              id: 'ws-1',
              name: 'Pessoal',
              slug: 'pessoal',
              is_personal: true,
              owner_user_id: 'u-1',
              role: 'Administrador',
            },
          ],
        });
      }
      if (url.endsWith('/collections')) return jsonResponse({ collections: [] });
      if (url.endsWith('/notebooks')) return jsonResponse({ notebooks: [] });
      return jsonResponse({ error: 'not found' }, 404);
    });

    const container = document.getElementById('app');
    if (!container) throw new Error('#app ausente');

    renderBackofficeView({
      container,
      api: new ApiClient(fetchMock),
      user: {
        id: 'u-1',
        email: 'user@osknow.dev',
        name: 'User',
        auth_provider: 'local',
        platform_role: 'user',
        email_verified: true,
        is_active: true,
      },
      initialWorkspace: {
        id: 'ws-1',
        name: 'Pessoal',
        slug: 'pessoal',
        is_personal: true,
        owner_user_id: 'u-1',
        role: 'Administrador',
      },
      initialTheme: 'dark',
      onLoggedOut: vi.fn(),
    });

    await vi.waitFor(() => {
      expect(container.querySelector('[data-testid="sidebar-user-trigger"]')).not.toBeNull();
    });

    container.querySelector<HTMLButtonElement>('[data-testid="sidebar-user-trigger"]')?.click();
    container.querySelector<HTMLButtonElement>('[data-testid="ctx-menu-help"]')?.click();

    await vi.waitFor(() => {
      expect(container.querySelector('[data-testid="wiki-modal"]')).not.toBeNull();
    });

    // Verifica presença de todas as 5 seções obrigatórias
    expect(WIKI_TOPICS.length).toBeGreaterThanOrEqual(5);
    for (const slug of ['guias-de-uso', 'conceitos', 'clipper', 'integracoes', 'atalhos']) {
      expect(container.querySelector(`[data-testid="wiki-topic-${slug}"]`)).not.toBeNull();
    }

    // Troca de tópico e valida reset de scrollTop
    const contentEl = container.querySelector<HTMLElement>('[data-testid="wiki-content"]');
    if (!contentEl) throw new Error('wiki-content ausente');
    contentEl.scrollTop = 240;

    container.querySelector<HTMLButtonElement>('[data-testid="wiki-topic-integracoes"]')?.click();
    expect(contentEl.scrollTop).toBe(0);
    expect(contentEl.textContent).toContain('osk_mcp_');

    // Busca em tempo real filtra tópicos
    const searchInput = container.querySelector<HTMLInputElement>(
      '[data-testid="wiki-search-input"]',
    );
    if (!searchInput) throw new Error('wiki-search-input ausente');
    searchInput.value = 'Clipper';
    searchInput.dispatchEvent(new Event('input'));

    expect(container.querySelector('[data-testid="wiki-topic-clipper"]')).not.toBeNull();
    expect(container.querySelector('[data-testid="wiki-topic-atalhos"]')).toBeNull();
  });
});
