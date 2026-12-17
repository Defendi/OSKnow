import { ApiClient } from '@/infrastructure/api-client';
import { renderBackofficeView } from '@/presentation/backoffice-view';
import { beforeEach, describe, expect, it, vi } from 'vitest';

describe('Importação de Acervos em Lote (Backoffice)', () => {
  beforeEach(() => {
    window.localStorage.clear();
    document.body.innerHTML = '<div id="app"></div>';
  });

  it('envia lote multipart via FormData sem setar Content-Type application/json', async () => {
    const fetchMock = vi.fn<typeof fetch>().mockResolvedValue(
      new Response(
        JSON.stringify({
          batch: { id: 'batch-1', status: 'processando', total_items: 2 },
          jobs: [
            { id: 'job-1', filename: 'notas.enex', status: 'pendente', attempts: 0 },
            { id: 'job-2', filename: 'manual.pdf', status: 'processando', attempts: 1 },
          ],
        }),
        { status: 202, headers: { 'Content-Type': 'application/json' } },
      ),
    );

    const api = new ApiClient(fetchMock);
    const file1 = new File(['<en-export></en-export>'], 'notas.enex', { type: 'application/xml' });
    const file2 = new File(['%PDF-1.4'], 'manual.pdf', { type: 'application/pdf' });

    const res = await api.uploadImportBatch('ws-1', 'nb-1', [file1, file2]);
    expect(res.batch.id).toBe('batch-1');
    expect(res.jobs).toHaveLength(2);

    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe('/api/v1/workspaces/ws-1/notebooks/nb-1/imports');
    expect(init.method).toBe('POST');
    expect(init.credentials).toBe('include');
    expect(init.body).toBeInstanceOf(FormData);
    const headers = new Headers(init.headers);
    expect(headers.has('Content-Type')).toBe(false);
  });

  it('exibe status por item (pendente, processando, concluído, erro) e aciona retry em item falho', async () => {
    let retryCalled = false;

    const fetchMock = vi.fn<typeof fetch>(async (input, init) => {
      const url =
        typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;

      if (url === '/api/v1/workspaces') {
        return new Response(
          JSON.stringify({
            workspaces: [
              {
                id: 'ws-1',
                name: 'Equipe',
                slug: 'equipe',
                is_personal: false,
                owner_user_id: 'u-1',
              },
            ],
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        );
      }
      if (url === '/api/v1/workspaces/ws-1/collections') {
        return new Response(
          JSON.stringify({
            collections: [
              {
                id: 'col-1',
                workspace_id: 'ws-1',
                name: 'Pesquisa',
                effective_access: 'Leitura e Edição',
              },
            ],
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        );
      }
      if (url === '/api/v1/workspaces/ws-1/notebooks') {
        return new Response(
          JSON.stringify({
            notebooks: [
              {
                id: 'nb-1',
                workspace_id: 'ws-1',
                collection_id: 'col-1',
                name: 'Caderno Ativo',
                effective_access: 'Leitura e Edição',
              },
            ],
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        );
      }
      if (url === '/api/v1/workspaces/ws-1/notebooks/nb-1/documents') {
        return new Response(JSON.stringify({ documents: [] }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        });
      }
      if (url === '/api/v1/workspaces/ws-1/imports') {
        return new Response(
          JSON.stringify({
            batches: [{ id: 'batch-1', status: 'parcial', total_items: 4 }],
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        );
      }
      if (url === '/api/v1/workspaces/ws-1/imports/batch-1') {
        return new Response(
          JSON.stringify({
            batch: { id: 'batch-1', status: 'parcial', total_items: 4 },
            jobs: [
              { id: 'job-1', filename: 'a.md', status: 'pendente' },
              { id: 'job-2', filename: 'b.pdf', status: 'processando' },
              { id: 'job-3', filename: 'c.txt', status: 'concluído', document_id: 'doc-9' },
              {
                id: 'job-4',
                filename: 'corrompido.docx',
                status: 'erro',
                error_message: 'ZIP inválido',
              },
            ],
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        );
      }
      if (
        url === '/api/v1/workspaces/ws-1/imports/batch-1/jobs/job-4/retry' &&
        init?.method === 'POST'
      ) {
        retryCalled = true;
        return new Response(
          JSON.stringify({
            job: { id: 'job-4', filename: 'corrompido.docx', status: 'pendente', attempts: 1 },
            requeued: true,
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        );
      }
      return new Response('{}', { status: 404 });
    });

    const container = document.getElementById('app');
    if (!container) throw new Error('Container #app ausente');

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

    const openBtn = await vi.waitFor(() => {
      const btn = container.querySelector<HTMLButtonElement>('[data-testid="open-import-modal"]');
      expect(btn).not.toBeNull();
      return btn as HTMLButtonElement;
    });

    openBtn.click();

    await vi.waitFor(() => {
      const modal = container.querySelector('[data-testid="import-modal"]');
      expect(modal).not.toBeNull();
      expect(modal?.textContent).toContain('pendente');
      expect(modal?.textContent).toContain('processando');
      expect(modal?.textContent).toContain('concluído');
      expect(modal?.textContent).toContain('erro');
      expect(modal?.textContent).toContain('ZIP inválido');
    });

    const retryBtn = container.querySelector<HTMLButtonElement>('[data-testid="retry-job-job-4"]');
    expect(retryBtn).not.toBeNull();
    retryBtn?.click();

    await vi.waitFor(() => {
      expect(retryCalled).toBe(true);
    });
  });
});
