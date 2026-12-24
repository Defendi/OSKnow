import { ApiClient } from '@/infrastructure/api-client';
import { renderBackofficeView } from '@/presentation/backoffice-view';
import { beforeEach, describe, expect, it, vi } from 'vitest';

function jsonResponse(payload: unknown, status = 200): Response {
  return new Response(JSON.stringify(payload), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

describe('Credenciais Programáticas (API Keys e Tokens MCP)', () => {
  beforeEach(() => {
    window.localStorage.clear();
    document.body.innerHTML = '<div id="app"></div>';
  });

  it('permite Admin criar, listar mascarado, rotacionar e revogar API Keys com exibição única', async () => {
    let apiKeys = [
      {
        id: 'key-1',
        workspace_id: 'ws-1',
        name: 'CI Legado',
        key_prefix: 'osk_live_abc',
        scopes: ['read'],
        read_only: true,
        created_at: '2026-12-20T10:00:00Z',
      },
    ];
    let rotatedCalled = false;
    let revokedCalled = false;

    const fetchMock = vi.fn<typeof fetch>(async (input, init) => {
      const url =
        typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;

      if (url === '/api/v1/workspaces') {
        return jsonResponse({
          workspaces: [
            {
              id: 'ws-1',
              name: 'Equipe',
              slug: 'equipe',
              is_personal: false,
              owner_user_id: 'u-1',
              role: 'Administrador',
            },
          ],
        });
      }
      if (url === '/api/v1/workspaces/ws-1/collections') return jsonResponse({ collections: [] });
      if (url === '/api/v1/workspaces/ws-1/notebooks') return jsonResponse({ notebooks: [] });
      if (url === '/api/v1/workspaces/ws-1/mcp-tokens') return jsonResponse({ mcp_tokens: [] });

      if (url === '/api/v1/workspaces/ws-1/api-keys' && (!init?.method || init.method === 'GET')) {
        return jsonResponse({ api_keys: apiKeys });
      }
      if (url === '/api/v1/workspaces/ws-1/api-keys' && init?.method === 'POST') {
        const newKey = {
          id: 'key-2',
          workspace_id: 'ws-1',
          name: 'Pipeline Nova',
          key_prefix: 'osk_live_xyz',
          scopes: ['read'],
          read_only: false,
          created_at: '2026-12-23T10:00:00Z',
        };
        apiKeys = [newKey, ...apiKeys];
        return jsonResponse({ api_key: newKey, secret: 'osk_live_xyz_segredo_unico' }, 201);
      }
      if (url === '/api/v1/workspaces/ws-1/api-keys/key-1/rotate' && init?.method === 'POST') {
        rotatedCalled = true;
        return jsonResponse({
          api_key: { ...apiKeys[0], id: 'key-3', key_prefix: 'osk_live_rot' },
          secret: 'osk_live_rot_novo_segredo',
        });
      }
      if (url === '/api/v1/workspaces/ws-1/api-keys/key-1' && init?.method === 'DELETE') {
        revokedCalled = true;
        apiKeys = apiKeys.map((k) =>
          k.id === 'key-1' ? { ...k, revoked_at: '2026-12-23T11:00:00Z' } : k,
        );
        return new Response(null, { status: 204 });
      }
      return jsonResponse({ error: 'not found' }, 404);
    });

    const container = document.getElementById('app');
    if (!container) throw new Error('#app ausente');

    renderBackofficeView({
      container,
      api: new ApiClient(fetchMock),
      user: {
        id: 'u-1',
        email: 'admin@osknow.dev',
        name: 'Admin',
        email_verified: true,
        is_active: true,
      },
      initialWorkspace: {
        id: 'ws-1',
        name: 'Equipe',
        slug: 'equipe',
        is_personal: false,
        owner_user_id: 'u-1',
        role: 'Administrador',
      },
      initialTheme: 'light',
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
        '[data-testid="ctx-menu-integrations"]',
      );
      expect(btn).not.toBeNull();
      return btn as HTMLButtonElement;
    });
    openBtn.click();

    await vi.waitFor(() => {
      const modal = container.querySelector('[data-testid="credentials-modal"]');
      expect(modal).not.toBeNull();
      expect(modal?.textContent).toContain('osk_live_abc...');
      expect(container.querySelector('[data-testid="tab-api-keys"]')).not.toBeNull();
    });

    const nameInput = container.querySelector<HTMLInputElement>(
      '[data-testid="apikey-name-input"]',
    );
    if (!nameInput) throw new Error('Input nome ausente');
    nameInput.value = 'Pipeline Nova';
    container.querySelector<HTMLButtonElement>('[data-testid="create-apikey-btn"]')?.click();

    await vi.waitFor(() => {
      const banner = container.querySelector('[data-testid="one-time-secret-banner"]');
      expect(banner).not.toBeNull();
      expect(banner?.textContent).toContain('osk_live_xyz_segredo_unico');
    });

    container.querySelector<HTMLButtonElement>('[data-testid="rotate-apikey-key-1"]')?.click();
    await vi.waitFor(() => {
      expect(rotatedCalled).toBe(true);
      expect(
        container.querySelector('[data-testid="one-time-secret-banner"]')?.textContent,
      ).toContain('osk_live_rot_novo_segredo');
    });

    container.querySelector<HTMLButtonElement>('[data-testid="revoke-apikey-key-1"]')?.click();
    await vi.waitFor(() => {
      expect(revokedCalled).toBe(true);
    });
  });

  it('oculta aba API Keys para não-Admin e permite emitir Token MCP somente leitura por padrão', async () => {
    let createdMcpBody: unknown = null;
    let apiKeyListCalled = false;

    const fetchMock = vi.fn<typeof fetch>(async (input, init) => {
      const url =
        typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;

      if (url === '/api/v1/workspaces') {
        return jsonResponse({
          workspaces: [
            {
              id: 'ws-1',
              name: 'Equipe',
              slug: 'equipe',
              is_personal: false,
              owner_user_id: 'u-admin',
              role: 'Membro',
            },
          ],
        });
      }
      if (url === '/api/v1/workspaces/ws-1/collections') {
        return jsonResponse({
          collections: [{ id: 'col-1', workspace_id: 'ws-1', name: 'Pesquisa' }],
        });
      }
      if (url === '/api/v1/workspaces/ws-1/notebooks') {
        return jsonResponse({
          notebooks: [
            { id: 'nb-1', workspace_id: 'ws-1', collection_id: 'col-1', name: 'Caderno MCP' },
          ],
        });
      }
      if (url === '/api/v1/workspaces/ws-1/notebooks/nb-1/documents') {
        return jsonResponse({ documents: [] });
      }
      if (url === '/api/v1/workspaces/ws-1/api-keys') {
        apiKeyListCalled = true;
        return jsonResponse({ api_keys: [] });
      }
      if (
        url === '/api/v1/workspaces/ws-1/mcp-tokens' &&
        (!init?.method || init.method === 'GET')
      ) {
        return jsonResponse({ mcp_tokens: [] });
      }
      if (url === '/api/v1/workspaces/ws-1/mcp-tokens' && init?.method === 'POST') {
        createdMcpBody = JSON.parse(String(init.body));
        return jsonResponse(
          {
            mcp_token: {
              id: 'mcp-1',
              workspace_id: 'ws-1',
              user_id: 'u-2',
              name: 'Agente Leitor',
              token_prefix: 'osk_mcp_123',
              scopes: { collection_ids: ['col-1'], notebook_ids: [] },
              read_only: true,
              created_at: '2026-12-23T10:00:00Z',
            },
            secret: 'osk_mcp_123_segredo_mcp',
          },
          201,
        );
      }
      return jsonResponse({ error: 'not found' }, 404);
    });

    const container = document.getElementById('app');
    if (!container) throw new Error('#app ausente');

    renderBackofficeView({
      container,
      api: new ApiClient(fetchMock),
      user: {
        id: 'u-2',
        email: 'membro@osknow.dev',
        name: 'Membro',
        email_verified: true,
        is_active: true,
      },
      initialWorkspace: {
        id: 'ws-1',
        name: 'Equipe',
        slug: 'equipe',
        is_personal: false,
        owner_user_id: 'u-admin',
        role: 'Membro',
      },
      initialTheme: 'light',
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
        '[data-testid="ctx-menu-integrations"]',
      );
      expect(btn).not.toBeNull();
      return btn as HTMLButtonElement;
    });
    openBtn.click();

    await vi.waitFor(() => {
      expect(container.querySelector('[data-testid="credentials-modal"]')).not.toBeNull();
    });

    expect(container.querySelector('[data-testid="tab-api-keys"]')).toBeNull();
    expect(apiKeyListCalled).toBe(false);

    const roCheckbox = container.querySelector<HTMLInputElement>(
      '[data-testid="mcptoken-readonly-checkbox"]',
    );
    expect(roCheckbox?.checked).toBe(true);

    const mcpName = container.querySelector<HTMLInputElement>(
      '[data-testid="mcptoken-name-input"]',
    );
    if (!mcpName) throw new Error('Input nome MCP ausente');
    mcpName.value = 'Agente Leitor';
    container.querySelector<HTMLButtonElement>('[data-testid="create-mcptoken-btn"]')?.click();

    await vi.waitFor(() => {
      expect(createdMcpBody).toMatchObject({ name: 'Agente Leitor', read_only: true });
      expect(
        container.querySelector('[data-testid="one-time-secret-banner"]')?.textContent,
      ).toContain('osk_mcp_123_segredo_mcp');
    });
  });
});
