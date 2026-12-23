import { ApiClient } from '@/infrastructure/api-client';
import { renderBackofficeView } from '@/presentation/backoffice-view';
import { beforeEach, describe, expect, it, vi } from 'vitest';

function jsonResponse(payload: unknown, status = 200): Response {
  return new Response(JSON.stringify(payload), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

function createBaseFetch(quotaPayload: Record<string, unknown>): typeof fetch {
  return vi.fn<typeof fetch>(async (input) => {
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
    if (url === '/api/v1/workspaces/ws-1/quota') {
      return jsonResponse(quotaPayload);
    }
    if (url === '/api/v1/workspaces/ws-1/collections') {
      return jsonResponse({
        collections: [
          {
            id: 'col-1',
            workspace_id: 'ws-1',
            name: 'Pesquisa',
            effective_access: 'Leitura e Edição',
          },
        ],
      });
    }
    if (url === '/api/v1/workspaces/ws-1/notebooks') {
      return jsonResponse({
        notebooks: [
          {
            id: 'nb-1',
            workspace_id: 'ws-1',
            collection_id: 'col-1',
            name: 'Caderno',
            effective_access: 'Leitura e Edição',
          },
        ],
      });
    }
    if (url === '/api/v1/workspaces/ws-1/notebooks/nb-1/documents') {
      return jsonResponse({
        documents: [
          {
            id: 'doc-1',
            workspace_id: 'ws-1',
            notebook_id: 'nb-1',
            title: 'Nota Existente',
            origin: 'manual',
            current_version: 1,
            content: 'Conteúdo legível mesmo em 100%',
            content_format: 'markdown',
            effective_access: 'Leitura e Edição',
          },
        ],
      });
    }
    if (url === '/api/v1/workspaces/ws-1/documents/doc-1') {
      return jsonResponse({
        document: {
          id: 'doc-1',
          workspace_id: 'ws-1',
          notebook_id: 'nb-1',
          title: 'Nota Existente',
          origin: 'manual',
          current_version: 1,
          content: 'Conteúdo legível mesmo em 100%',
          content_format: 'markdown',
          effective_access: 'Leitura e Edição',
        },
      });
    }
    if (url === '/api/v1/workspaces/ws-1/documents/doc-1/versions') {
      return jsonResponse({ versions: [] });
    }
    if (url === '/api/v1/workspaces/ws-1/documents/doc-1/relations') {
      return jsonResponse({ relations: [] });
    }
    return jsonResponse({ error: 'not found' }, 404);
  });
}

describe('Quotas de Armazenamento e Documentos (Backoffice)', () => {
  beforeEach(() => {
    window.localStorage.clear();
    document.body.innerHTML = '<div id="app"></div>';
  });

  it('exibe banner de alerta preventivo em 80% mantendo escritas habilitadas', async () => {
    const fetchMock = createBaseFetch({
      workspace_id: 'ws-1',
      storage_used_bytes: 850,
      storage_limit_bytes: 1000,
      documents_count: 8,
      documents_limit: 10,
      storage_percent: 85,
      documents_percent: 80,
      alert_80: true,
      blocked_100: false,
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

    await vi.waitFor(() => {
      const warn = container.querySelector('[data-testid="quota-warning-banner"]');
      expect(warn).not.toBeNull();
      expect(warn?.textContent).toContain('80%');
      expect(container.querySelector('[data-testid="quota-blocked-banner"]')).toBeNull();
      expect(container.querySelector('[data-testid="sidebar-quota-meter"]')?.textContent).toContain(
        '85%',
      );
    });

    const newDocBtn = container.querySelector<HTMLButtonElement>(
      '[data-testid="new-document-btn"]',
    );
    expect(newDocBtn?.disabled).toBe(false);
  });

  it('exibe banner de bloqueio em 100%, bloqueia uploads/criação e mantém leitura e exclusão', async () => {
    const fetchMock = createBaseFetch({
      workspace_id: 'ws-1',
      storage_used_bytes: 1000,
      storage_limit_bytes: 1000,
      documents_count: 10,
      documents_limit: 10,
      storage_percent: 100,
      documents_percent: 100,
      alert_80: true,
      blocked_100: true,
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

    await vi.waitFor(() => {
      const blocked = container.querySelector('[data-testid="quota-blocked-banner"]');
      expect(blocked).not.toBeNull();
      expect(blocked?.textContent).toContain('100%');
    });

    const importBtn = container.querySelector<HTMLButtonElement>(
      '[data-testid="open-import-modal"]',
    );
    const newDocBtn = container.querySelector<HTMLButtonElement>(
      '[data-testid="new-document-btn"]',
    );
    expect(importBtn?.disabled).toBe(true);
    expect(newDocBtn?.disabled).toBe(true);

    expect(container.textContent).toContain('Conteúdo legível mesmo em 100%');
    const deleteBtn = Array.from(container.querySelectorAll('button')).find(
      (b) => b.textContent === 'Excluir',
    );
    expect(deleteBtn).toBeDefined();
    expect(deleteBtn?.disabled).toBe(false);
  });
});
