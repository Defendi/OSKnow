import { ApiClient } from '@/infrastructure/api-client';
import { renderBackofficeView } from '@/presentation/backoffice-view';
import { beforeEach, describe, expect, it, vi } from 'vitest';

function jsonResponse(payload: unknown, status = 200): Response {
  return new Response(JSON.stringify(payload), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

describe('Painel Administrativo e Segregação RBAC (OSK-51)', () => {
  beforeEach(() => {
    window.localStorage.clear();
    document.body.innerHTML = '<div id="app"></div>';
  });

  it('oculta Painel Admin e Observabilidade para usuário comum mesmo sendo Administrador do workspace', async () => {
    const fetchMock = vi.fn<typeof fetch>(async (input) => {
      const url =
        typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;
      if (url === '/api/v1/workspaces') {
        return jsonResponse({
          workspaces: [
            {
              id: 'ws-pessoal',
              name: 'Pessoal',
              slug: 'pessoal',
              is_personal: true,
              owner_user_id: 'u-comum',
              role: 'Administrador',
            },
          ],
        });
      }
      if (url === '/api/v1/workspaces/ws-pessoal/collections') {
        return jsonResponse({ collections: [] });
      }
      if (url === '/api/v1/workspaces/ws-pessoal/notebooks') {
        return jsonResponse({ notebooks: [] });
      }
      if (url === '/api/v1/workspaces/ws-pessoal/quota') {
        return jsonResponse({
          workspace_id: 'ws-pessoal',
          storage_used_bytes: 100,
          storage_limit_bytes: 10000,
          documents_count: 1,
          documents_limit: 100,
          storage_percent: 1,
          documents_percent: 0.01,
          alert_80: false,
          blocked_100: false,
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
        id: 'u-comum',
        email: 'cliente@gotryx.local',
        name: 'Cliente Comum',
        auth_provider: 'lldap',
        platform_role: 'user',
        email_verified: true,
        is_active: true,
      },
      initialWorkspace: {
        id: 'ws-pessoal',
        name: 'Pessoal',
        slug: 'pessoal',
        is_personal: true,
        owner_user_id: 'u-comum',
        role: 'Administrador',
      },
      initialTheme: 'light',
      onLoggedOut: vi.fn(),
    });

    await vi.waitFor(() => {
      expect(container.querySelector('[data-testid="sidebar-quota-meter"]')).not.toBeNull();
    });

    expect(container.querySelector('[data-testid="open-admin-panel"]')).toBeNull();
    expect(container.querySelector('[data-testid="open-ops-modal"]')).toBeNull();
  });

  it('navega pelas 5 abas do Painel Admin, gerencia vínculos, atualiza cota, cria conexão e renderiza gráficos SVG', async () => {
    let quotaLimit = 100;
    let deactivatedUserId: string | null = null;
    let revokedConnId: string | null = null;
    const userMemberships: Array<{
      workspace_id: string;
      workspace_name: string;
      workspace_slug: string;
      role: string;
      created_at: string;
    }> = [];

    const fetchMock = vi.fn<typeof fetch>(async (input, init) => {
      const url =
        typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;

      if (url === '/api/v1/workspaces') {
        return jsonResponse({
          workspaces: [
            {
              id: 'ws-1',
              name: 'Engenharia',
              slug: 'engenharia',
              is_personal: false,
              owner_user_id: 'u-admin',
              role: 'Administrador',
            },
          ],
        });
      }
      if (url === '/api/v1/workspaces/ws-1/collections') return jsonResponse({ collections: [] });
      if (url === '/api/v1/workspaces/ws-1/notebooks') return jsonResponse({ notebooks: [] });
      if (url === '/api/v1/workspaces/ws-1/quota') {
        const pct = Math.round((2 / quotaLimit) * 100);
        return jsonResponse({
          workspace_id: 'ws-1',
          storage_used_bytes: 1024,
          storage_limit_bytes: 100000,
          documents_count: 2,
          documents_limit: quotaLimit,
          storage_percent: 1,
          documents_percent: pct,
          alert_80: pct >= 80,
          blocked_100: pct >= 100,
        });
      }
      if (
        url === '/api/v1/admin/users/u-cliente/workspaces' &&
        (!init?.method || init.method === 'GET')
      ) {
        return jsonResponse({ memberships: userMemberships });
      }
      if (url === '/api/v1/admin/users/u-cliente/workspaces' && init?.method === 'POST') {
        const body = JSON.parse(String(init.body)) as { workspace_id: string; role: string };
        const added = {
          workspace_id: body.workspace_id,
          workspace_name: 'Engenharia',
          workspace_slug: 'engenharia',
          role: body.role,
          created_at: '2026-12-24T00:00:00Z',
        };
        userMemberships.push(added);
        return jsonResponse({ membership: added }, 201);
      }
      if (url === '/api/v1/admin/users/u-cliente/workspaces/ws-1' && init?.method === 'DELETE') {
        userMemberships.length = 0;
        return new Response(null, { status: 204 });
      }
      if (url.startsWith('/api/v1/admin/users') && (!init?.method || init.method === 'GET')) {
        return jsonResponse({
          total: 2,
          users: [
            {
              id: 'u-admin',
              name: 'Admin GoTryx',
              email: 'admin@gotryx.local',
              auth_provider: 'lldap',
              platform_role: 'admin',
              is_active: true,
              workspaces_count: 1,
              created_at: '2026-12-01T00:00:00Z',
            },
            {
              id: 'u-cliente',
              name: 'Cliente',
              email: 'cliente@gotryx.local',
              auth_provider: 'lldap',
              platform_role: 'user',
              is_active: deactivatedUserId !== 'u-cliente',
              workspaces_count: 1,
              created_at: '2026-12-02T00:00:00Z',
            },
          ],
        });
      }
      if (url === '/api/v1/admin/users/u-cliente/status' && init?.method === 'PATCH') {
        deactivatedUserId = 'u-cliente';
        return jsonResponse({
          user: {
            id: 'u-cliente',
            name: 'Cliente',
            email: 'cliente@gotryx.local',
            auth_provider: 'lldap',
            platform_role: 'user',
            is_active: false,
            workspaces_count: 1,
            created_at: '2026-12-02T00:00:00Z',
          },
        });
      }
      if (url === '/api/v1/admin/quotas' && (!init?.method || init.method === 'GET')) {
        return jsonResponse({
          quotas: [
            {
              workspace_id: 'ws-1',
              workspace_name: 'Engenharia',
              workspace_slug: 'engenharia',
              status: 'active',
              documents_count: 2,
              max_documents: quotaLimit,
              documents_percent: (2 / quotaLimit) * 100,
              storage_used_bytes: 1024,
              storage_limit_bytes: 100000,
              health_status: quotaLimit <= 2 ? 'blocked' : 'normal',
            },
          ],
        });
      }
      if (url === '/api/v1/admin/quotas/ws-1' && init?.method === 'PUT') {
        const body = JSON.parse(String(init.body)) as { max_documents: number };
        quotaLimit = body.max_documents;
        return jsonResponse({
          quota: {
            workspace_id: 'ws-1',
            workspace_name: 'Engenharia',
            workspace_slug: 'engenharia',
            status: 'active',
            documents_count: 2,
            max_documents: quotaLimit,
            documents_percent: 100,
            storage_used_bytes: 1024,
            storage_limit_bytes: 100000,
            health_status: 'blocked',
          },
          warning: 'workspace ficou acima de 100% da cota (somente leitura/exclusão)',
        });
      }
      if (
        url === '/api/v1/admin/workspaces/ws-1/members' &&
        (!init?.method || init.method === 'GET')
      ) {
        return jsonResponse({
          members: [
            {
              user_id: 'u-admin',
              name: 'Admin GoTryx',
              email: 'admin@gotryx.local',
              role: 'Administrador',
              created_at: '2026-12-01T00:00:00Z',
            },
            ...userMemberships.map((m) => ({
              user_id: 'u-cliente',
              name: 'Cliente',
              email: 'cliente@gotryx.local',
              role: m.role,
              created_at: m.created_at,
            })),
          ],
        });
      }
      if (url.startsWith('/api/v1/admin/workspaces') && (!init?.method || init.method === 'GET')) {
        return jsonResponse({
          workspaces: [
            {
              id: 'ws-1',
              name: 'Engenharia',
              slug: 'engenharia',
              description: 'Base técnica',
              status: 'active',
              owner_user_id: 'u-admin',
              members_count: 2,
              documents_count: 2,
              max_documents: quotaLimit,
              created_at: '2026-12-01T00:00:00Z',
            },
          ],
        });
      }
      if (url.startsWith('/api/v1/admin/connections') && (!init?.method || init.method === 'GET')) {
        return jsonResponse({
          connections: [
            {
              id: 'conn-1',
              type: 'mcp_token',
              name: 'Integração MCP',
              prefix_masked: 'osk_mcp_12345678...',
              workspace_id: 'ws-1',
              workspace_name: 'Engenharia',
              scopes: ['read'],
              read_only: true,
              creator_email: 'admin@gotryx.local',
              created_at: '2026-12-10T00:00:00Z',
              status: revokedConnId === 'conn-1' ? 'revoked' : 'active',
            },
          ],
        });
      }
      if (url === '/api/v1/admin/connections/mcp_token/conn-1/revoke' && init?.method === 'POST') {
        revokedConnId = 'conn-1';
        return jsonResponse({
          id: 'conn-1',
          type: 'mcp_token',
          status: 'revoked',
          revoked_at: '2026-12-23T12:00:00Z',
        });
      }
      if (url.startsWith('/api/v1/admin/analytics/usability')) {
        return jsonResponse({
          from: '2026-12-01',
          to: '2026-12-23',
          workspace_id: null,
          summary: {
            documents_created: 15,
            documents_ingested: 6,
            searches: 120,
            rest_calls: 45,
            mcp_calls: 30,
            active_users: 4,
          },
          series: {
            documents_daily: [{ date: '2026-12-23', created: 5, ingested: 2 }],
            searches_daily: [{ date: '2026-12-23', count: 40 }],
            integrations_daily: [{ date: '2026-12-23', rest_calls: 15, mcp_calls: 10 }],
            active_users_daily: [{ date: '2026-12-23', active_users: 4 }],
          },
          workspace_ranking: [
            {
              workspace_id: 'ws-1',
              workspace_name: 'Engenharia',
              documents_count: 2,
              max_documents: quotaLimit,
              searches_count: 120,
              rest_calls: 45,
              mcp_calls: 30,
            },
          ],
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
        id: 'u-admin',
        email: 'admin@gotryx.local',
        name: 'Admin GoTryx',
        auth_provider: 'lldap',
        platform_role: 'admin',
        email_verified: true,
        is_active: true,
      },
      initialWorkspace: {
        id: 'ws-1',
        name: 'Engenharia',
        slug: 'engenharia',
        is_personal: false,
        owner_user_id: 'u-admin',
        role: 'Administrador',
      },
      initialTheme: 'dark',
      onLoggedOut: vi.fn(),
    });

    const trigger = await vi.waitFor(() => {
      const btn = container.querySelector<HTMLButtonElement>(
        '[data-testid="sidebar-user-trigger"]',
      );
      expect(btn).not.toBeNull();
      return btn as HTMLButtonElement;
    });
    trigger.click();

    const openBtn = await vi.waitFor(() => {
      const btn = container.querySelector<HTMLButtonElement>(
        '[data-testid="ctx-menu-admin-panel"]',
      );
      expect(btn).not.toBeNull();
      return btn as HTMLButtonElement;
    });
    openBtn.click();

    // Aba 1: Usuários
    await vi.waitFor(() => {
      expect(container.querySelector('[data-testid="admin-panel-modal"]')).not.toBeNull();
      expect(
        container.querySelector<HTMLButtonElement>('[data-testid="admin-user-toggle-u-admin"]')
          ?.disabled,
      ).toBe(true);
    });

    container
      .querySelector<HTMLButtonElement>('[data-testid="admin-user-toggle-u-cliente"]')
      ?.click();
    await vi.waitFor(() => {
      expect(deactivatedUserId).toBe('u-cliente');
    });

    // Gerenciador de Vínculos do usuário
    container
      .querySelector<HTMLButtonElement>('[data-testid="admin-user-workspaces-btn-u-cliente"]')
      ?.click();
    const addMembershipBtn = await vi.waitFor(() => {
      expect(container.querySelector('[data-testid="admin-user-workspaces-panel"]')).not.toBeNull();
      const btn = container.querySelector<HTMLButtonElement>(
        '[data-testid="admin-membership-add-btn"]',
      );
      expect(btn).not.toBeNull();
      return btn as HTMLButtonElement;
    });
    addMembershipBtn.click();
    const removeMembershipBtn = await vi.waitFor(() => {
      const btn = container.querySelector<HTMLButtonElement>(
        '[data-testid="admin-membership-remove-ws-1"]',
      );
      expect(btn).not.toBeNull();
      return btn as HTMLButtonElement;
    });
    removeMembershipBtn.click();
    await vi.waitFor(() => {
      expect(container.querySelector('[data-testid="admin-membership-remove-ws-1"]')).toBeNull();
    });

    // Aba 2: Cotas
    container.querySelector<HTMLButtonElement>('[data-testid="admin-tab-quotas"]')?.click();
    const quotaInput = await vi.waitFor(() => {
      const el = container.querySelector<HTMLInputElement>(
        '[data-testid="admin-quota-input-ws-1"]',
      );
      expect(el).not.toBeNull();
      return el as HTMLInputElement;
    });
    quotaInput.value = '2';
    quotaInput.dispatchEvent(new Event('input'));
    container.querySelector<HTMLButtonElement>('[data-testid="admin-quota-save-ws-1"]')?.click();
    await vi.waitFor(() => {
      expect(quotaLimit).toBe(2);
    });

    // Aba 3: Workspaces + Vínculos por Workspace
    container.querySelector<HTMLButtonElement>('[data-testid="admin-tab-workspaces"]')?.click();
    const wsMembersBtn = await vi.waitFor(() => {
      expect(container.querySelector('[data-testid="admin-workspace-create-btn"]')).not.toBeNull();
      const btn = container.querySelector<HTMLButtonElement>(
        '[data-testid="admin-workspace-members-btn-ws-1"]',
      );
      expect(btn).not.toBeNull();
      return btn as HTMLButtonElement;
    });
    wsMembersBtn.click();
    const addWsMemberBtn = await vi.waitFor(() => {
      expect(
        container.querySelector('[data-testid="admin-workspace-members-panel"]'),
      ).not.toBeNull();
      const btn = container.querySelector<HTMLButtonElement>(
        '[data-testid="admin-ws-member-add-btn"]',
      );
      expect(btn).not.toBeNull();
      return btn as HTMLButtonElement;
    });
    addWsMemberBtn.click();
    await vi.waitFor(() => {
      expect(
        container.querySelector('[data-testid="admin-ws-member-remove-u-cliente"]'),
      ).not.toBeNull();
    });

    // Aba 4: Conexões API/MCP
    container.querySelector<HTMLButtonElement>('[data-testid="admin-tab-connections"]')?.click();
    const revokeBtn = await vi.waitFor(() => {
      const btn = container.querySelector<HTMLButtonElement>(
        '[data-testid="admin-connection-revoke-conn-1"]',
      );
      expect(btn).not.toBeNull();
      return btn as HTMLButtonElement;
    });
    revokeBtn.click();
    await vi.waitFor(() => {
      expect(revokedConnId).toBe('conn-1');
    });

    // Aba 5: Usabilidade + gráficos SVG com variáveis CSS do tema
    container.querySelector<HTMLButtonElement>('[data-testid="admin-tab-usability"]')?.click();
    await vi.waitFor(() => {
      const charts = container.querySelector('[data-testid="admin-usability-charts"]');
      expect(charts).not.toBeNull();
      const svgs = charts?.querySelectorAll('svg');
      expect(svgs?.length).toBe(4);
      expect(charts?.textContent).toContain('Ranking de Consumo por Workspace');
      expect(charts?.innerHTML).toContain('var(--accent)');
    });
  });
});
