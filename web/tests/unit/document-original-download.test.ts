import { DocumentSchema } from '@/domain/models';
import { ApiClient } from '@/infrastructure/api-client';
import { renderBackofficeView } from '@/presentation/backoffice-view';
import { beforeEach, describe, expect, it, vi } from 'vitest';

function jsonResponse(payload: unknown, status = 200): Response {
  return new Response(JSON.stringify(payload), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

function buildFetchMock(docPayload: Record<string, unknown>): typeof fetch {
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
    if (url === '/api/v1/workspaces/ws-1/collections') {
      return jsonResponse({
        collections: [
          {
            id: 'col-1',
            workspace_id: 'ws-1',
            name: 'Base',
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
      return jsonResponse({ documents: [docPayload] });
    }
    if (url === '/api/v1/workspaces/ws-1/documents/doc-1') {
      return jsonResponse({ document: docPayload });
    }
    if (url === '/api/v1/workspaces/ws-1/documents/doc-1/versions') {
      return jsonResponse({ versions: [] });
    }
    if (url === '/api/v1/workspaces/ws-1/documents/doc-1/relations') {
      return jsonResponse({ relations: [] });
    }
    if (url === '/api/v1/workspaces/ws-1/documents/doc-1/attachments') {
      return jsonResponse({ attachments: [] });
    }
    if (url === '/api/v1/workspaces/ws-1/documents/doc-1/backlinks') {
      return jsonResponse({ document_id: 'doc-1', backlinks: [], outgoing: [] });
    }
    if (url === '/api/v1/workspaces/ws-1/favorites') {
      return jsonResponse({ favorites: [] });
    }
    if (url === '/api/v1/workspaces/ws-1/recents?limit=10') {
      return jsonResponse({ recents: [] });
    }
    if (url === '/api/v1/workspaces/ws-1/trash') {
      return jsonResponse({ retention_days: 30, items: [] });
    }
    if (url === '/api/v1/workspaces/ws-1/quota') {
      return jsonResponse({
        workspace_id: 'ws-1',
        workspace_status: 'active',
        storage_used_bytes: 1024,
        storage_limit_bytes: 1048576,
        documents_count: 1,
        documents_limit: 100,
        storage_percent: 0.1,
        documents_percent: 1,
        alert_80: false,
        blocked_100: false,
      });
    }
    return jsonResponse({ error: 'not found' }, 404);
  });
}

describe('Botões de download do arquivo original (OSK-60)', () => {
  beforeEach(() => {
    window.localStorage.clear();
    document.body.innerHTML = '<div id="app"></div>';
  });

  it('DocumentSchema aceita has_original true, false e undefined', () => {
    const base = {
      id: 'doc-1',
      workspace_id: 'ws-1',
      notebook_id: 'nb-1',
      title: 'Relatório',
      current_version: 1,
    };

    expect(DocumentSchema.parse({ ...base, has_original: true }).has_original).toBe(true);
    expect(DocumentSchema.parse({ ...base, has_original: false }).has_original).toBe(false);
    expect(DocumentSchema.parse(base).has_original).toBeUndefined();
  });

  it('exibe ambos os botões de download original quando doc.has_original === true', async () => {
    const container = document.getElementById('app');
    if (!container) throw new Error('#app ausente');

    const fetchMock = buildFetchMock({
      id: 'doc-1',
      workspace_id: 'ws-1',
      notebook_id: 'nb-1',
      title: 'Relatório Importado',
      origin: 'import',
      current_version: 1,
      content: '# Conteúdo',
      content_format: 'markdown',
      effective_access: 'Leitura e Edição',
      has_original: true,
    });

    renderBackofficeView({
      container,
      api: new ApiClient(fetchMock),
      user: {
        id: 'u-1',
        email: 'editor@osknow.dev',
        name: 'Editor',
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
      const readerBtn = container.querySelector('[data-testid="download-original-btn"]');
      const inspectorBtn = container.querySelector(
        '[data-testid="inspector-download-original-btn"]',
      );
      expect(readerBtn).not.toBeNull();
      expect(readerBtn?.textContent).toBe('Baixar Original');
      expect(inspectorBtn).not.toBeNull();
      expect(inspectorBtn?.textContent).toBe('Baixar Arquivo Original');
    });
  });

  it('oculta ambos os botões de download original quando doc.has_original === false', async () => {
    const container = document.getElementById('app');
    if (!container) throw new Error('#app ausente');

    const fetchMock = buildFetchMock({
      id: 'doc-1',
      workspace_id: 'ws-1',
      notebook_id: 'nb-1',
      title: 'Nota Manual',
      origin: 'manual',
      current_version: 1,
      content: '# Conteúdo Manual',
      content_format: 'markdown',
      effective_access: 'Leitura e Edição',
      has_original: false,
    });

    renderBackofficeView({
      container,
      api: new ApiClient(fetchMock),
      user: {
        id: 'u-1',
        email: 'editor@osknow.dev',
        name: 'Editor',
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
      expect(container.textContent).toContain('Nota Manual');
      expect(container.textContent).toContain('Histórico de Versões');
    });

    expect(container.querySelector('[data-testid="download-original-btn"]')).toBeNull();
    expect(container.querySelector('[data-testid="inspector-download-original-btn"]')).toBeNull();
  });

  it('oculta ambos os botões de download original quando has_original está ausente (undefined)', async () => {
    const container = document.getElementById('app');
    if (!container) throw new Error('#app ausente');

    const fetchMock = buildFetchMock({
      id: 'doc-1',
      workspace_id: 'ws-1',
      notebook_id: 'nb-1',
      title: 'Nota Legada',
      origin: 'manual',
      current_version: 1,
      content: '# Conteúdo Legado',
      content_format: 'markdown',
      effective_access: 'Leitura e Edição',
    });

    renderBackofficeView({
      container,
      api: new ApiClient(fetchMock),
      user: {
        id: 'u-1',
        email: 'editor@osknow.dev',
        name: 'Editor',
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
      expect(container.textContent).toContain('Nota Legada');
      expect(container.textContent).toContain('Histórico de Versões');
    });

    expect(container.querySelector('[data-testid="download-original-btn"]')).toBeNull();
    expect(container.querySelector('[data-testid="inspector-download-original-btn"]')).toBeNull();
  });
});
