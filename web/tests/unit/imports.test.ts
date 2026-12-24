import { ApiClient } from '@/infrastructure/api-client';
import {
  IMPORT_POLL_INTERVAL_MS,
  IMPORT_POLL_MAX_ATTEMPTS,
  renderBackofficeView,
} from '@/presentation/backoffice-view';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

function jsonResponse(payload: unknown, status = 200): Response {
  return new Response(JSON.stringify(payload), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

async function flushMicrotasks(ticks = 10): Promise<void> {
  for (let i = 0; i < ticks; i += 1) {
    await new Promise<void>((resolve) => {
      setImmediate(resolve);
    });
  }
}

function renderDefaultBackoffice(container: HTMLElement, fetchMock: typeof fetch): void {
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
    },
    initialTheme: 'light',
    onLoggedOut: vi.fn(),
  });
}

function baseWorkspaceRoute(url: string): Response | null {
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
          name: 'Caderno Ativo',
          effective_access: 'Leitura e Edição',
        },
      ],
    });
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
  return null;
}

describe('Importação de Acervos em Lote (Backoffice)', () => {
  beforeEach(() => {
    window.localStorage.clear();
    document.body.innerHTML = '<div id="app"></div>';
  });

  afterEach(() => {
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    vi.useRealTimers();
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

      const base = baseWorkspaceRoute(url);
      if (base) return base;

      if (url === '/api/v1/workspaces/ws-1/notebooks/nb-1/documents') {
        return jsonResponse({ documents: [] });
      }
      if (url === '/api/v1/workspaces/ws-1/imports') {
        return jsonResponse({
          batches: [{ id: 'batch-1', status: 'parcial', total_items: 4 }],
        });
      }
      if (url === '/api/v1/workspaces/ws-1/imports/batch-1') {
        return jsonResponse({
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
        });
      }
      if (
        url === '/api/v1/workspaces/ws-1/imports/batch-1/jobs/job-4/retry' &&
        init?.method === 'POST'
      ) {
        retryCalled = true;
        return jsonResponse({
          job: { id: 'job-4', filename: 'corrompido.docx', status: 'pendente', attempts: 1 },
          requeued: true,
        });
      }
      return jsonResponse({}, 404);
    });

    const container = document.getElementById('app');
    if (!container) throw new Error('Container #app ausente');

    renderDefaultBackoffice(container, fetchMock);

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

  it('atualiza status automaticamente via polling e recarrega documentos e cota ao concluir', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'setInterval', 'clearInterval'] });
    let batchFetchCount = 0;
    let docsFetchCount = 0;
    let quotaFetchCount = 0;

    const fetchMock = vi.fn<typeof fetch>(async (input) => {
      const url =
        typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;

      const base = baseWorkspaceRoute(url);
      if (base) return base;

      if (url === '/api/v1/workspaces/ws-1/notebooks/nb-1/documents') {
        docsFetchCount += 1;
        return jsonResponse({
          documents:
            docsFetchCount >= 2
              ? [
                  {
                    id: 'doc-imported',
                    workspace_id: 'ws-1',
                    notebook_id: 'nb-1',
                    title: 'Manual Importado',
                    origin: 'import',
                    current_version: 1,
                    has_original: true,
                  },
                ]
              : [],
        });
      }
      if (url === '/api/v1/workspaces/ws-1/quota') {
        quotaFetchCount += 1;
        return jsonResponse({
          workspace_id: 'ws-1',
          workspace_status: 'active',
          storage_used_bytes: quotaFetchCount >= 2 ? 2048 : 0,
          storage_limit_bytes: 1048576,
          documents_count: quotaFetchCount >= 2 ? 1 : 0,
          documents_limit: 100,
          storage_percent: 0.2,
          documents_percent: 1,
          alert_80: false,
          blocked_100: false,
        });
      }
      if (url === '/api/v1/workspaces/ws-1/imports') {
        return jsonResponse({
          batches: [{ id: 'batch-1', status: 'processando', total_items: 1 }],
        });
      }
      if (url === '/api/v1/workspaces/ws-1/imports/batch-1') {
        batchFetchCount += 1;
        if (batchFetchCount === 1) {
          return jsonResponse({
            batch: { id: 'batch-1', status: 'processando', total_items: 1 },
            jobs: [{ id: 'job-1', filename: 'manual.pdf', status: 'processando' }],
          });
        }
        return jsonResponse({
          batch: { id: 'batch-1', status: 'concluído', total_items: 1 },
          jobs: [
            {
              id: 'job-1',
              filename: 'manual.pdf',
              status: 'concluído',
              document_id: 'doc-imported',
            },
          ],
        });
      }
      return jsonResponse({}, 404);
    });

    const container = document.getElementById('app');
    if (!container) throw new Error('Container #app ausente');

    renderDefaultBackoffice(container, fetchMock);
    await flushMicrotasks();

    const openBtn = container.querySelector<HTMLButtonElement>('[data-testid="open-import-modal"]');
    expect(openBtn).not.toBeNull();
    openBtn?.click();
    await flushMicrotasks();

    const initialDocsCalls = docsFetchCount;
    const initialQuotaCalls = quotaFetchCount;

    expect(container.querySelector('[data-testid="import-polling-indicator"]')).not.toBeNull();
    expect(container.querySelector('[data-testid="import-modal"]')?.textContent).toContain(
      'processando',
    );
    expect(batchFetchCount).toBe(1);

    await vi.advanceTimersByTimeAsync(IMPORT_POLL_INTERVAL_MS);
    await flushMicrotasks();

    expect(batchFetchCount).toBe(2);
    expect(container.querySelector('[data-testid="import-modal"]')?.textContent).toContain(
      'concluído',
    );
    expect(container.querySelector('[data-testid="import-polling-indicator"]')).toBeNull();
    expect(docsFetchCount).toBe(initialDocsCalls + 1);
    expect(quotaFetchCount).toBe(initialQuotaCalls + 1);
    expect(container.textContent).toContain('Manual Importado');

    await vi.advanceTimersByTimeAsync(5000);
    await flushMicrotasks();
    expect(batchFetchCount).toBe(2);
  });

  it("interrompe polling ao transicionar para estado terminal 'cancelado'", async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'setInterval', 'clearInterval'] });
    let batchFetchCount = 0;
    let docsFetchCount = 0;

    const fetchMock = vi.fn<typeof fetch>(async (input) => {
      const url =
        typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;

      const base = baseWorkspaceRoute(url);
      if (base) return base;

      if (url === '/api/v1/workspaces/ws-1/notebooks/nb-1/documents') {
        docsFetchCount += 1;
        return jsonResponse({ documents: [] });
      }
      if (url === '/api/v1/workspaces/ws-1/imports') {
        return jsonResponse({
          batches: [{ id: 'batch-1', status: 'processando', total_items: 1 }],
        });
      }
      if (url === '/api/v1/workspaces/ws-1/imports/batch-1') {
        batchFetchCount += 1;
        if (batchFetchCount === 1) {
          return jsonResponse({
            batch: { id: 'batch-1', status: 'processando', total_items: 1 },
            jobs: [{ id: 'job-1', filename: 'cancelado.pdf', status: 'pendente' }],
          });
        }
        return jsonResponse({
          batch: { id: 'batch-1', status: 'cancelado', total_items: 1 },
          jobs: [{ id: 'job-1', filename: 'cancelado.pdf', status: 'cancelado' }],
        });
      }
      return jsonResponse({}, 404);
    });

    const container = document.getElementById('app');
    if (!container) throw new Error('Container #app ausente');

    renderDefaultBackoffice(container, fetchMock);
    await flushMicrotasks();

    container.querySelector<HTMLButtonElement>('[data-testid="open-import-modal"]')?.click();
    await flushMicrotasks();

    const docsCallsBeforePoll = docsFetchCount;
    expect(batchFetchCount).toBe(1);
    expect(container.querySelector('[data-testid="import-polling-indicator"]')).not.toBeNull();

    await vi.advanceTimersByTimeAsync(IMPORT_POLL_INTERVAL_MS);
    await flushMicrotasks();

    expect(batchFetchCount).toBe(2);
    expect(container.querySelector('[data-testid="import-modal"]')?.textContent).toContain(
      'cancelado',
    );
    expect(container.querySelector('[data-testid="import-polling-indicator"]')).toBeNull();
    expect(docsFetchCount).toBe(docsCallsBeforePoll);

    await vi.advanceTimersByTimeAsync(5000);
    await flushMicrotasks();
    expect(batchFetchCount).toBe(2);
  });

  it('não dispara requisições sobrepostas enquanto refresh anterior está em voo', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'setInterval', 'clearInterval'] });
    let batchFetchCount = 0;
    const inFlight: { resolve: ((value: Response) => void) | null } = { resolve: null };

    const fetchMock = vi.fn<typeof fetch>(async (input) => {
      const url =
        typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;

      const base = baseWorkspaceRoute(url);
      if (base) return base;

      if (url === '/api/v1/workspaces/ws-1/notebooks/nb-1/documents') {
        return jsonResponse({ documents: [] });
      }
      if (url === '/api/v1/workspaces/ws-1/imports') {
        return jsonResponse({
          batches: [{ id: 'batch-1', status: 'processando', total_items: 1 }],
        });
      }
      if (url === '/api/v1/workspaces/ws-1/imports/batch-1') {
        batchFetchCount += 1;
        if (batchFetchCount === 1) {
          return jsonResponse({
            batch: { id: 'batch-1', status: 'processando', total_items: 1 },
            jobs: [{ id: 'job-1', filename: 'lento.pdf', status: 'processando' }],
          });
        }
        return await new Promise<Response>((resolve) => {
          inFlight.resolve = resolve;
        });
      }
      return jsonResponse({}, 404);
    });

    const container = document.getElementById('app');
    if (!container) throw new Error('Container #app ausente');

    renderDefaultBackoffice(container, fetchMock);
    await flushMicrotasks();

    container.querySelector<HTMLButtonElement>('[data-testid="open-import-modal"]')?.click();
    await flushMicrotasks();
    expect(batchFetchCount).toBe(1);

    await vi.advanceTimersByTimeAsync(IMPORT_POLL_INTERVAL_MS);
    await flushMicrotasks();
    expect(batchFetchCount).toBe(2);

    // Avança mais 3000ms enquanto a 2a requisição ainda está pendente
    await vi.advanceTimersByTimeAsync(3000);
    await flushMicrotasks();
    expect(batchFetchCount).toBe(2);

    // Resolve a requisição em voo
    inFlight.resolve?.(
      jsonResponse({
        batch: { id: 'batch-1', status: 'concluído', total_items: 1 },
        jobs: [{ id: 'job-1', filename: 'lento.pdf', status: 'concluído', document_id: 'doc-1' }],
      }),
    );
    await flushMicrotasks();
    expect(container.querySelector('[data-testid="import-modal"]')?.textContent).toContain(
      'concluído',
    );
  });

  it('cancela polling imediatamente ao fechar o modal ou pressionar Escape', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'setInterval', 'clearInterval'] });
    let batchFetchCount = 0;

    const fetchMock = vi.fn<typeof fetch>(async (input) => {
      const url =
        typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;

      const base = baseWorkspaceRoute(url);
      if (base) return base;

      if (url === '/api/v1/workspaces/ws-1/notebooks/nb-1/documents') {
        return jsonResponse({ documents: [] });
      }
      if (url === '/api/v1/workspaces/ws-1/imports') {
        return jsonResponse({
          batches: [{ id: 'batch-1', status: 'pendente', total_items: 1 }],
        });
      }
      if (url === '/api/v1/workspaces/ws-1/imports/batch-1') {
        batchFetchCount += 1;
        return jsonResponse({
          batch: { id: 'batch-1', status: 'pendente', total_items: 1 },
          jobs: [{ id: 'job-1', filename: 'fila.pdf', status: 'pendente' }],
        });
      }
      return jsonResponse({}, 404);
    });

    const container = document.getElementById('app');
    if (!container) throw new Error('Container #app ausente');

    renderDefaultBackoffice(container, fetchMock);
    await flushMicrotasks();

    // Abre e fecha clicando em Fechar
    container.querySelector<HTMLButtonElement>('[data-testid="open-import-modal"]')?.click();
    await flushMicrotasks();
    expect(batchFetchCount).toBe(1);

    const closeBtn = Array.from(
      container.querySelectorAll<HTMLButtonElement>('[data-testid="import-modal"] button'),
    ).find((btn) => btn.textContent === 'Fechar');
    expect(closeBtn).toBeDefined();
    closeBtn?.click();

    await vi.advanceTimersByTimeAsync(10000);
    await flushMicrotasks();
    expect(batchFetchCount).toBe(1);

    // Abre novamente e fecha pressionando Escape
    container.querySelector<HTMLButtonElement>('[data-testid="open-import-modal"]')?.click();
    await flushMicrotasks();
    expect(batchFetchCount).toBe(2);

    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    await vi.advanceTimersByTimeAsync(10000);
    await flushMicrotasks();
    expect(batchFetchCount).toBe(2);
  });

  it('interrompe polling ao atingir limite máximo de tentativas e exibe aviso', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'setInterval', 'clearInterval'] });
    let batchFetchCount = 0;

    const fetchMock = vi.fn<typeof fetch>(async (input) => {
      const url =
        typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;

      const base = baseWorkspaceRoute(url);
      if (base) return base;

      if (url === '/api/v1/workspaces/ws-1/notebooks/nb-1/documents') {
        return jsonResponse({ documents: [] });
      }
      if (url === '/api/v1/workspaces/ws-1/imports') {
        return jsonResponse({
          batches: [{ id: 'batch-1', status: 'processando', total_items: 1 }],
        });
      }
      if (url === '/api/v1/workspaces/ws-1/imports/batch-1') {
        batchFetchCount += 1;
        return jsonResponse({
          batch: { id: 'batch-1', status: 'processando', total_items: 1 },
          jobs: [{ id: 'job-1', filename: 'eterno.pdf', status: 'processando' }],
        });
      }
      return jsonResponse({}, 404);
    });

    const container = document.getElementById('app');
    if (!container) throw new Error('Container #app ausente');

    renderDefaultBackoffice(container, fetchMock);
    await flushMicrotasks();

    container.querySelector<HTMLButtonElement>('[data-testid="open-import-modal"]')?.click();
    await flushMicrotasks();
    expect(batchFetchCount).toBe(1);

    for (let i = 0; i < IMPORT_POLL_MAX_ATTEMPTS; i += 1) {
      await vi.advanceTimersByTimeAsync(IMPORT_POLL_INTERVAL_MS);
      await flushMicrotasks(4);
    }

    expect(batchFetchCount).toBe(1 + IMPORT_POLL_MAX_ATTEMPTS);
    const notice = container.querySelector('[data-testid="import-polling-notice"]');
    expect(notice).not.toBeNull();
    expect(notice?.textContent).toContain('Atualizar Status');
    expect(container.querySelector('[data-testid="import-polling-indicator"]')).toBeNull();

    // Avançar mais tempo não deve disparar novas chamadas
    await vi.advanceTimersByTimeAsync(10000);
    await flushMicrotasks();
    expect(batchFetchCount).toBe(1 + IMPORT_POLL_MAX_ATTEMPTS);
  });

  it('reinicia polling ao acionar Reprocessar em job com erro', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'setInterval', 'clearInterval'] });
    let batchFetchCount = 0;
    let retried = false;

    const fetchMock = vi.fn<typeof fetch>(async (input, init) => {
      const url =
        typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;

      const base = baseWorkspaceRoute(url);
      if (base) return base;

      if (url === '/api/v1/workspaces/ws-1/notebooks/nb-1/documents') {
        return jsonResponse({ documents: [] });
      }
      if (url === '/api/v1/workspaces/ws-1/imports') {
        return jsonResponse({
          batches: [{ id: 'batch-1', status: 'erro', total_items: 1 }],
        });
      }
      if (url === '/api/v1/workspaces/ws-1/imports/batch-1') {
        batchFetchCount += 1;
        if (!retried) {
          return jsonResponse({
            batch: { id: 'batch-1', status: 'erro', total_items: 1 },
            jobs: [
              {
                id: 'job-err',
                filename: 'falho.pdf',
                status: 'erro',
                error_message: 'Falha transitória',
              },
            ],
          });
        }
        if (batchFetchCount === 2) {
          return jsonResponse({
            batch: { id: 'batch-1', status: 'pendente', total_items: 1 },
            jobs: [{ id: 'job-err', filename: 'falho.pdf', status: 'pendente' }],
          });
        }
        return jsonResponse({
          batch: { id: 'batch-1', status: 'concluído', total_items: 1 },
          jobs: [
            { id: 'job-err', filename: 'falho.pdf', status: 'concluído', document_id: 'doc-ok' },
          ],
        });
      }
      if (
        url === '/api/v1/workspaces/ws-1/imports/batch-1/jobs/job-err/retry' &&
        init?.method === 'POST'
      ) {
        retried = true;
        return jsonResponse({
          job: { id: 'job-err', filename: 'falho.pdf', status: 'pendente', attempts: 1 },
          requeued: true,
        });
      }
      return jsonResponse({}, 404);
    });

    const container = document.getElementById('app');
    if (!container) throw new Error('Container #app ausente');

    renderDefaultBackoffice(container, fetchMock);
    await flushMicrotasks();

    container.querySelector<HTMLButtonElement>('[data-testid="open-import-modal"]')?.click();
    await flushMicrotasks();

    // Lote só tem job em erro -> polling inativo
    expect(batchFetchCount).toBe(1);
    expect(container.querySelector('[data-testid="import-polling-indicator"]')).toBeNull();

    // Avançar timers não deve consultar novamente
    await vi.advanceTimersByTimeAsync(IMPORT_POLL_INTERVAL_MS * 2);
    await flushMicrotasks();
    expect(batchFetchCount).toBe(1);

    // Aciona Reprocessar -> volta para pendente e ativa polling
    const retryBtn = container.querySelector<HTMLButtonElement>(
      '[data-testid="retry-job-job-err"]',
    );
    expect(retryBtn).not.toBeNull();
    retryBtn?.click();
    await flushMicrotasks();

    expect(retried).toBe(true);
    expect(batchFetchCount).toBe(2);
    expect(container.querySelector('[data-testid="import-polling-indicator"]')).not.toBeNull();

    // Próximo ciclo conclui e para o polling
    await vi.advanceTimersByTimeAsync(IMPORT_POLL_INTERVAL_MS);
    await flushMicrotasks();
    expect(batchFetchCount).toBe(3);
    expect(container.querySelector('[data-testid="import-modal"]')?.textContent).toContain(
      'concluído',
    );
    expect(container.querySelector('[data-testid="import-polling-indicator"]')).toBeNull();
  });
});
