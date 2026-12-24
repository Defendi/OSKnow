import { OpsQueueStatusSchema } from '@/domain/models';
import { ApiClient } from '@/infrastructure/api-client';
import { renderBackofficeView } from '@/presentation/backoffice-view';
import { beforeEach, describe, expect, it, vi } from 'vitest';

function jsonResponse(payload: unknown, status = 200): Response {
  return new Response(JSON.stringify(payload), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

describe('Observabilidade e Gerenciamento de DLQ (Backoffice)', () => {
  beforeEach(() => {
    window.localStorage.clear();
    document.body.innerHTML = '<div id="app"></div>';
  });

  it('exibe painel de observabilidade para Admin, inspeciona e reprocessa DLQ', async () => {
    let reprocessedPayload: unknown = null;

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
      if (url === '/api/v1/ops/overview') {
        return jsonResponse({
          generated_at: '2026-12-23T15:30:00Z',
          services: [
            {
              name: 'gateway',
              status: 'healthy',
              latency_ms: 12.4,
              requests_total: 1250,
              errors_total: 2,
            },
            {
              name: 'ingestion-worker',
              status: 'degraded',
              latency_ms: 85.0,
              requests_total: 140,
              errors_total: 5,
            },
          ],
          queues: [
            { name: 'ingestion.jobs', messages: 0, consumers: 2, is_dlq: false },
            { name: 'ingestion.dlq', messages: 3, consumers: 0, is_dlq: true },
          ],
        });
      }
      if (url === '/api/v1/ops/dlq?queue=ingestion.dlq&limit=10') {
        return jsonResponse({
          queue: 'ingestion.dlq',
          messages: [
            {
              message_id: 'msg-99',
              routing_key: 'ingestion.pdf',
              payload_preview: '{"job_id":"j-99"}',
              error_reason: 'Timeout no parser',
              redelivered: true,
            },
          ],
        });
      }
      if (url === '/api/v1/ops/dlq/reprocess' && init?.method === 'POST') {
        reprocessedPayload = JSON.parse(String(init.body));
        return jsonResponse({ queue: 'ingestion.dlq', reprocessed_count: 3 });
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
        platform_role: 'admin',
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
        '[data-testid="ctx-menu-observability"]',
      );
      expect(btn).not.toBeNull();
      return btn as HTMLButtonElement;
    });
    openBtn.click();

    await vi.waitFor(() => {
      const modal = container.querySelector('[data-testid="ops-modal"]');
      expect(modal).not.toBeNull();
      expect(modal?.textContent).toContain('gateway');
      expect(modal?.textContent).toContain('12.4 ms');
      expect(modal?.textContent).toContain('ingestion.dlq');
      expect(modal?.textContent).toContain('DLQ');
      expect(modal?.textContent).toContain('Principal');
      expect(modal?.querySelector('[data-testid="inspect-dlq-ingestion.dlq"]')?.textContent).toBe(
        'Inspecionar DLQ',
      );
      expect(modal?.querySelector('[data-testid="reprocess-dlq-ingestion.dlq"]')?.textContent).toBe(
        'Reprocessar DLQ',
      );
    });

    container
      .querySelector<HTMLButtonElement>('[data-testid="inspect-dlq-ingestion.dlq"]')
      ?.click();
    await vi.waitFor(() => {
      const panel = container.querySelector('[data-testid="dlq-inspect-panel"]');
      expect(panel).not.toBeNull();
      expect(panel?.textContent).toContain('msg-99');
      expect(panel?.textContent).toContain('Timeout no parser');
    });

    container
      .querySelector<HTMLButtonElement>('[data-testid="reprocess-dlq-ingestion.dlq"]')
      ?.click();
    await vi.waitFor(() => {
      expect(reprocessedPayload).toEqual({ queue: 'ingestion.dlq', count: 3 });
      const fb = container.querySelector('[data-testid="ops-feedback-banner"]');
      expect(fb?.textContent).toContain('3 mensagem(ns) reprocessada(s)');
    });
  });

  it('oculta botão de Observabilidade para usuário não-Administrador', async () => {
    const fetchMock = vi.fn<typeof fetch>(async (input) => {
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
      if (url === '/api/v1/workspaces/ws-1/collections') return jsonResponse({ collections: [] });
      if (url === '/api/v1/workspaces/ws-1/notebooks') return jsonResponse({ notebooks: [] });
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
        platform_role: 'user',
        email_verified: true,
        is_active: true,
      },
      initialWorkspace: {
        id: 'ws-1',
        name: 'Equipe',
        slug: 'equipe',
        is_personal: false,
        owner_user_id: 'u-admin',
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

    await vi.waitFor(() => {
      expect(container.querySelector('[data-testid="ctx-menu-integrations"]')).not.toBeNull();
    });

    expect(container.querySelector('[data-testid="ctx-menu-observability"]')).toBeNull();
    expect(container.querySelector('[data-testid="open-ops-modal"]')).toBeNull();
  });

  it('normaliza is_dlq e fallback legado dlq no OpsQueueStatusSchema', () => {
    const canonical = OpsQueueStatusSchema.parse({
      name: 'osknow.ingestion.dlq',
      messages: 2,
      consumers: 0,
      is_dlq: true,
    });
    expect(canonical.is_dlq).toBe(true);

    const legacy = OpsQueueStatusSchema.parse({
      name: 'osknow.ingestion.dlq',
      messages: 1,
      consumers: 0,
      dlq: true,
    });
    expect(legacy.is_dlq).toBe(true);

    const standard = OpsQueueStatusSchema.parse({
      name: 'osknow.ingestion.jobs',
    });
    expect(standard.is_dlq).toBe(false);
    expect(standard.messages).toBe(0);
    expect(standard.consumers).toBe(0);
  });
});
