import { ApiClient } from '@/infrastructure/api-client';
import { renderBackofficeView } from '@/presentation/backoffice-view';
import { beforeEach, describe, expect, it, vi } from 'vitest';

function jsonResponse(payload: unknown, status = 200): Response {
  return new Response(JSON.stringify(payload), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

describe('OSKnow Library & Busca Híbrida (Etapa 3)', () => {
  beforeEach(() => {
    window.localStorage.clear();
    document.body.innerHTML = '<div id="app"></div>';
  });

  it('executa movimentação em lote, diff/restauração de versão, relações e busca híbrida', async () => {
    let movedPayload: unknown = null;
    let restoredVersion: number | null = null;
    let searchPayload: unknown = null;
    let createdRelation: unknown = null;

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
              name: 'Caderno Origem',
              effective_access: 'Leitura e Edição',
            },
            {
              id: 'nb-2',
              workspace_id: 'ws-1',
              collection_id: 'col-1',
              name: 'Caderno Destino',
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
              title: 'Documento Alpha',
              origin: 'manual',
              current_version: 2,
              content: 'Linha 1\nLinha 2 atualizada',
              content_format: 'markdown',
              effective_access: 'Leitura e Edição',
            },
            {
              id: 'doc-2',
              workspace_id: 'ws-1',
              notebook_id: 'nb-1',
              title: 'Documento Beta',
              origin: 'clipper',
              current_version: 1,
              content: 'Conteúdo Beta',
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
            title: 'Documento Alpha',
            origin: 'manual',
            current_version: 2,
            content: 'Linha 1\nLinha 2 atualizada',
            content_format: 'markdown',
            effective_access: 'Leitura e Edição',
          },
        });
      }
      if (url === '/api/v1/workspaces/ws-1/documents/doc-1/versions') {
        return jsonResponse({
          versions: [
            {
              id: 'ver-2',
              workspace_id: 'ws-1',
              document_id: 'doc-1',
              version_number: 2,
              title: 'Documento Alpha',
              content: 'Linha 1\nLinha 2 atualizada',
              created_at: '2026-12-20T10:00:00Z',
            },
            {
              id: 'ver-1',
              workspace_id: 'ws-1',
              document_id: 'doc-1',
              version_number: 1,
              title: 'Documento Alpha',
              content: 'Linha 1\nLinha 2 original',
              created_at: '2026-12-19T10:00:00Z',
            },
          ],
        });
      }
      if (
        url === '/api/v1/workspaces/ws-1/documents/doc-1/relations' &&
        (!init?.method || init.method === 'GET')
      ) {
        return jsonResponse({ relations: [] });
      }
      if (url === '/api/v1/workspaces/ws-1/documents/doc-1/relations' && init?.method === 'POST') {
        createdRelation = JSON.parse(String(init.body));
        return jsonResponse(
          {
            relation: {
              id: 'rel-1',
              workspace_id: 'ws-1',
              source_document_id: 'doc-1',
              target_document_id: 'doc-2',
              relation_type: 'related',
              related_document_id: 'doc-2',
              related_title: 'Documento Beta',
              related_notebook_id: 'nb-1',
            },
          },
          201,
        );
      }
      if (url === '/api/v1/workspaces/ws-1/documents/doc-1/versions/diff?from=1&to=2') {
        return jsonResponse({
          document_id: 'doc-1',
          from_version: 1,
          to_version: 2,
          from_title: 'Documento Alpha',
          to_title: 'Documento Alpha',
          title_changed: false,
          summary: { added: 1, removed: 1, unchanged: 1 },
          lines: [
            { type: 'context', line_number_from: 1, line_number_to: 1, content: 'Linha 1' },
            { type: 'removed', line_number_from: 2, content: 'Linha 2 original' },
            { type: 'added', line_number_to: 2, content: 'Linha 2 atualizada' },
          ],
        });
      }
      if (
        url === '/api/v1/workspaces/ws-1/documents/doc-1/versions/1/restore' &&
        init?.method === 'POST'
      ) {
        restoredVersion = 1;
        return jsonResponse(
          {
            document: {
              id: 'doc-1',
              workspace_id: 'ws-1',
              notebook_id: 'nb-1',
              title: 'Documento Alpha',
              origin: 'manual',
              current_version: 3,
              content: 'Linha 1\nLinha 2 original',
              content_format: 'markdown',
              effective_access: 'Leitura e Edição',
            },
            restored_from_version: 1,
          },
          201,
        );
      }
      if (url === '/api/v1/workspaces/ws-1/documents/move' && init?.method === 'POST') {
        movedPayload = JSON.parse(String(init.body));
        return jsonResponse({ target_notebook_id: 'nb-2', moved_count: 1, documents: [] });
      }
      if (url === '/api/v1/workspaces/ws-1/search' && init?.method === 'POST') {
        searchPayload = JSON.parse(String(init.body));
        return jsonResponse({
          mode: 'hybrid',
          query: 'Alpha',
          total: 1,
          took_ms: 4.2,
          items: [
            {
              document_id: 'doc-1',
              workspace_id: 'ws-1',
              notebook_id: 'nb-1',
              title: 'Documento Alpha',
              origin: 'manual',
              current_version: 2,
              score: 0.91,
              snippet: 'Trecho com <script>alert(1)</script> escapado',
              tags: ['arq'],
              updated_at: '2026-12-20T10:00:00Z',
            },
          ],
        });
      }
      return jsonResponse({ error: 'not found' }, 404);
    });

    const container = document.getElementById('app');
    if (!container) throw new Error('#app ausente');

    const api = new ApiClient(fetchMock);
    renderBackofficeView({
      container,
      api,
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
      },
      initialTheme: 'light',
      onLoggedOut: vi.fn(),
    });

    // 1. Vincular documento relacionado
    const addRelBtn = await vi.waitFor(() => {
      const btn = container.querySelector<HTMLButtonElement>('[data-testid="add-relation-btn"]');
      expect(btn).not.toBeNull();
      return btn as HTMLButtonElement;
    });
    addRelBtn.click();
    await vi.waitFor(() => {
      expect(createdRelation).toEqual({ target_document_id: 'doc-2', relation_type: 'related' });
    });

    // 2. Comparar versões (diff) e restaurar v1
    const diffBtn = container.querySelector<HTMLButtonElement>('[data-testid="open-diff-modal"]');
    expect(diffBtn).not.toBeNull();
    diffBtn?.click();

    await vi.waitFor(() => {
      const diffModal = container.querySelector('[data-testid="diff-modal"]');
      expect(diffModal).not.toBeNull();
      expect(diffModal?.textContent).toContain('Linha 2 original');
      expect(diffModal?.textContent).toContain('Linha 2 atualizada');
    });

    const restoreBtn = container.querySelector<HTMLButtonElement>(
      '[data-testid="diff-restore-btn"]',
    );
    expect(restoreBtn).not.toBeNull();
    restoreBtn?.click();
    await vi.waitFor(() => {
      expect(restoredVersion).toBe(1);
    });

    // 3. Seleção em lote e mover para Caderno Destino
    const checkbox = await vi.waitFor(() => {
      const el = container.querySelector<HTMLInputElement>('[data-testid="select-doc-doc-1"]');
      expect(el).not.toBeNull();
      return el as HTMLInputElement;
    });
    checkbox.checked = true;
    checkbox.dispatchEvent(new Event('change'));

    const moveBtn = await vi.waitFor(() => {
      const btn = container.querySelector<HTMLButtonElement>('[data-testid="batch-move-submit"]');
      expect(btn).not.toBeNull();
      return btn as HTMLButtonElement;
    });
    moveBtn.click();
    await vi.waitFor(() => {
      expect(movedPayload).toEqual({ document_ids: ['doc-1'], target_notebook_id: 'nb-2' });
    });

    // 4. Busca Híbrida e proteção contra XSS no snippet
    const searchTrigger = Array.from(container.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('Buscar (Ctrl+K)'),
    );
    searchTrigger?.click();

    const queryInput = await vi.waitFor(() => {
      const el = container.querySelector<HTMLInputElement>('[data-testid="search-query-input"]');
      expect(el).not.toBeNull();
      return el as HTMLInputElement;
    });
    queryInput.value = 'Alpha';

    const searchSubmit = container.querySelector<HTMLButtonElement>(
      '[data-testid="search-submit-btn"]',
    );
    searchSubmit?.click();

    await vi.waitFor(() => {
      expect(searchPayload).toMatchObject({ query: 'Alpha', mode: 'hybrid' });
      const hit = container.querySelector('[data-testid="search-hit-doc-1"]');
      expect(hit).not.toBeNull();
      expect(hit?.querySelector('script')).toBeNull();
      expect(hit?.textContent).toContain('0.91');
    });
  });

  it('baixa arquivo original via fetch autenticado', async () => {
    const fetchMock = vi.fn<typeof fetch>().mockResolvedValue(
      new Response(new Blob(['pdf-bytes']), {
        status: 200,
        headers: { 'Content-Disposition': 'attachment; filename="artigo.pdf"' },
      }),
    );

    const api = new ApiClient(fetchMock);
    const res = await api.downloadDocumentOriginal('ws-1', 'doc-1');
    expect(res.filename).toBe('artigo.pdf');
    expect(res.blob.size).toBeGreaterThan(0);
  });
});
