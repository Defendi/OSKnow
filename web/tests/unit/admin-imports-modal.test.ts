import type { AdminImportJob, AdminWorkspace } from '@/domain/models';
import { ApiClient } from '@/infrastructure/api-client';
import {
  buildAdminImportsModal,
  createInitialAdminImportsState,
} from '@/presentation/admin-imports-modal';
import { renderBackofficeView } from '@/presentation/backoffice-view';
import { beforeEach, describe, expect, it, vi } from 'vitest';

function jsonResponse(payload: unknown, status = 200): Response {
  return new Response(JSON.stringify(payload), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

function makeJob(overrides: Partial<AdminImportJob> = {}): AdminImportJob {
  return {
    id: 'job-1',
    batch_id: 'batch-1',
    workspace_id: 'ws-1',
    workspace_name: 'Engenharia',
    notebook_id: 'nb-1',
    notebook_name: 'Arquitetura',
    owner_id: 'u-maria',
    owner_name: 'Maria Silva',
    owner_email: 'maria@empresa.com',
    document_id: 'doc-1',
    filename: 'Arquitetura_2026.pdf',
    extension: '.pdf',
    size_bytes: 184320,
    status: 'concluído',
    error_message: '',
    attempts: 1,
    created_at: '2026-12-24T01:00:00Z',
    updated_at: '2026-12-24T01:00:05Z',
    ...overrides,
  };
}

const SAMPLE_WORKSPACES: AdminWorkspace[] = [
  {
    id: 'ws-1',
    name: 'Engenharia',
    slug: 'engenharia',
    description: '',
    status: 'active',
    owner_user_id: 'u-admin',
    members_count: 3,
    documents_count: 10,
    max_documents: 100,
    created_at: '2026-01-01T00:00:00Z',
  },
  {
    id: 'ws-2',
    name: 'Produto',
    slug: 'produto',
    description: '',
    status: 'active',
    owner_user_id: 'u-admin',
    members_count: 2,
    documents_count: 5,
    max_documents: 100,
    created_at: '2026-01-02T00:00:00Z',
  },
];

describe('Modal Administrativo de Importações (OSK-63)', () => {
  beforeEach(() => {
    window.localStorage.clear();
    document.body.innerHTML = '<div id="app"></div>';
  });

  it('renderiza coluna Dono, todos os status (incluindo cancelado) e regras condicionais de Cancelar/Excluir', () => {
    const state = createInitialAdminImportsState();
    state.imports = [
      makeJob({ id: 'j-pend', filename: 'pendente.pdf', status: 'pendente', document_id: null }),
      makeJob({
        id: 'j-proc',
        filename: 'processando.docx',
        status: 'processando',
        document_id: null,
        owner_name: 'João Souza',
        owner_email: 'joao@empresa.com',
      }),
      makeJob({
        id: 'j-done',
        filename: 'concluido.md',
        status: 'concluído',
        document_id: 'doc-9',
      }),
      makeJob({
        id: 'j-err',
        filename: 'erro.pdf',
        status: 'erro',
        error_message: 'Arquivo corrompido',
        document_id: null,
      }),
      makeJob({
        id: 'j-canc',
        filename: 'cancelado.txt',
        status: 'cancelado',
        error_message: 'Cancelado pelo administrador',
        document_id: null,
      }),
    ];
    state.total = state.imports.length;

    const api = new ApiClient(vi.fn<typeof fetch>());
    const modal = buildAdminImportsModal({
      api,
      state,
      workspaces: SAMPLE_WORKSPACES,
      onClose: vi.fn(),
      onReload: vi.fn(async () => {}),
      onRender: vi.fn(),
    });
    document.body.appendChild(modal);

    // Coluna Dono
    const ownerCell = modal.querySelector('[data-testid="admin-import-owner-j-proc"]');
    expect(ownerCell?.textContent).toContain('João Souza');
    expect(ownerCell?.textContent).toContain('joao@empresa.com');

    // Badges de todos os 5 status
    expect(modal.querySelector('[data-testid="admin-import-status-j-pend"]')?.className).toContain(
      'badge-status-pendente',
    );
    expect(modal.querySelector('[data-testid="admin-import-status-j-proc"]')?.className).toContain(
      'badge-status-processando',
    );
    expect(modal.querySelector('[data-testid="admin-import-status-j-done"]')?.className).toContain(
      'badge-status-concluido',
    );
    expect(modal.querySelector('[data-testid="admin-import-status-j-err"]')?.className).toContain(
      'badge-status-erro',
    );
    expect(modal.querySelector('[data-testid="admin-import-status-j-canc"]')?.className).toContain(
      'badge-status-cancelado',
    );

    // Mensagem de erro exibida
    expect(modal.querySelector('[data-testid="admin-import-row-j-err"]')?.textContent).toContain(
      'Arquivo corrompido',
    );

    // Botão Cancelar exibido apenas em pendente e processando
    expect(modal.querySelector('[data-testid="admin-import-cancel-j-pend"]')).not.toBeNull();
    expect(modal.querySelector('[data-testid="admin-import-cancel-j-proc"]')).not.toBeNull();
    expect(modal.querySelector('[data-testid="admin-import-cancel-j-done"]')).toBeNull();
    expect(modal.querySelector('[data-testid="admin-import-cancel-j-err"]')).toBeNull();
    expect(modal.querySelector('[data-testid="admin-import-cancel-j-canc"]')).toBeNull();

    // Botão Excluir desabilitado apenas em processando
    const delProc = modal.querySelector<HTMLButtonElement>(
      '[data-testid="admin-import-delete-j-proc"]',
    );
    const delDone = modal.querySelector<HTMLButtonElement>(
      '[data-testid="admin-import-delete-j-done"]',
    );
    const delCanc = modal.querySelector<HTMLButtonElement>(
      '[data-testid="admin-import-delete-j-canc"]',
    );
    expect(delProc?.disabled).toBe(true);
    expect(delDone?.disabled).toBe(false);
    expect(delCanc?.disabled).toBe(false);
  });

  it('aplica filtros (q, status, workspace) e botão Atualizar', async () => {
    const state = createInitialAdminImportsState();
    state.imports = [makeJob()];
    state.total = 1;

    const onReload = vi.fn(async () => {});
    const api = new ApiClient(vi.fn<typeof fetch>());

    const modal = buildAdminImportsModal({
      api,
      state,
      workspaces: SAMPLE_WORKSPACES,
      onClose: vi.fn(),
      onReload,
      onRender: vi.fn(),
    });
    document.body.appendChild(modal);

    const searchInput = modal.querySelector<HTMLInputElement>(
      '[data-testid="admin-imports-search"]',
    );
    const statusSel = modal.querySelector<HTMLSelectElement>(
      '[data-testid="admin-imports-filter-status"]',
    );
    const wsSel = modal.querySelector<HTMLSelectElement>(
      '[data-testid="admin-imports-filter-workspace"]',
    );
    const filterBtn = modal.querySelector<HTMLButtonElement>(
      '[data-testid="admin-imports-filter-btn"]',
    );
    const refreshBtn = modal.querySelector<HTMLButtonElement>(
      '[data-testid="admin-imports-refresh-btn"]',
    );

    if (!searchInput || !statusSel || !wsSel || !filterBtn || !refreshBtn) {
      throw new Error('Controles de filtro ausentes');
    }

    searchInput.value = 'maria';
    searchInput.dispatchEvent(new Event('input'));
    expect(state.search).toBe('maria');

    statusSel.value = 'cancelado';
    statusSel.dispatchEvent(new Event('change'));
    expect(state.statusFilter).toBe('cancelado');
    expect(onReload).toHaveBeenCalledTimes(1);

    wsSel.value = 'ws-2';
    wsSel.dispatchEvent(new Event('change'));
    expect(state.workspaceFilter).toBe('ws-2');
    expect(onReload).toHaveBeenCalledTimes(2);

    filterBtn.click();
    expect(onReload).toHaveBeenCalledTimes(3);

    refreshBtn.click();
    expect(onReload).toHaveBeenCalledTimes(4);
  });

  it('confirma cancelamento de job pendente chamando POST /api/v1/admin/imports/{id}/cancel', async () => {
    const calls: Array<{ url: string; method: string }> = [];
    const fetchMock = vi.fn<typeof fetch>(async (input, init) => {
      const url =
        typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;
      calls.push({ url, method: init?.method ?? 'GET' });
      if (url === '/api/v1/admin/imports/job-pend/cancel' && init?.method === 'POST') {
        return jsonResponse({
          job: {
            id: 'job-pend',
            batch_id: 'batch-1',
            status: 'cancelado',
            error_message: 'Cancelado pelo administrador',
          },
          batch_status: 'cancelado',
        });
      }
      return jsonResponse({ error: 'not found' }, 404);
    });

    const api = new ApiClient(fetchMock);
    const state = createInitialAdminImportsState();
    state.imports = [makeJob({ id: 'job-pend', status: 'pendente', document_id: null })];
    state.total = 1;

    const root = document.getElementById('app');
    if (!root) throw new Error('#app ausente');

    const onReload = vi.fn(async () => {});
    const rerender = (): void => {
      root.replaceChildren(
        buildAdminImportsModal({
          api,
          state,
          workspaces: SAMPLE_WORKSPACES,
          onClose: vi.fn(),
          onReload,
          onRender: rerender,
        }),
      );
    };
    rerender();

    const cancelBtn = root.querySelector<HTMLButtonElement>(
      '[data-testid="admin-import-cancel-job-pend"]',
    );
    expect(cancelBtn).not.toBeNull();
    cancelBtn?.click();

    // Diálogo de confirmação deve aparecer
    const confirmPanel = root.querySelector('[data-testid="admin-imports-cancel-confirm"]');
    expect(confirmPanel).not.toBeNull();

    const confirmBtn = root.querySelector<HTMLButtonElement>(
      '[data-testid="admin-imports-cancel-confirm-btn"]',
    );
    confirmBtn?.click();

    await vi.waitFor(() => {
      expect(onReload).toHaveBeenCalledTimes(1);
    });

    expect(calls).toContainEqual({
      url: '/api/v1/admin/imports/job-pend/cancel',
      method: 'POST',
    });
    expect(state.cancelTarget).toBeNull();
    expect(state.feedback).toContain('cancelada com sucesso');
  });

  it('confirma exclusão com e sem checkbox delete_document=true|false', async () => {
    const deleteCalls: string[] = [];
    const fetchMock = vi.fn<typeof fetch>(async (input, init) => {
      const url =
        typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;
      if (init?.method === 'DELETE') {
        deleteCalls.push(url);
        const withDoc = url.includes('delete_document=true');
        return jsonResponse({
          deleted: true,
          job_id: 'job-del',
          storage_deleted: true,
          document_deleted: withDoc,
        });
      }
      return jsonResponse({ error: 'not found' }, 404);
    });

    const api = new ApiClient(fetchMock);
    const state = createInitialAdminImportsState();
    state.imports = [
      makeJob({ id: 'job-del', status: 'concluído', document_id: 'doc-123' }),
      makeJob({ id: 'job-nodoc', status: 'erro', document_id: null }),
    ];
    state.total = 2;

    const root = document.getElementById('app');
    if (!root) throw new Error('#app ausente');

    const onReload = vi.fn(async () => {});
    const rerender = (): void => {
      root.replaceChildren(
        buildAdminImportsModal({
          api,
          state,
          workspaces: SAMPLE_WORKSPACES,
          onClose: vi.fn(),
          onReload,
          onRender: rerender,
        }),
      );
    };
    rerender();

    // 1) Exclusão de job com document_id marcando delete_document=true
    root.querySelector<HTMLButtonElement>('[data-testid="admin-import-delete-job-del"]')?.click();
    const checkbox = root.querySelector<HTMLInputElement>(
      '[data-testid="admin-imports-delete-doc-checkbox"]',
    );
    expect(checkbox).not.toBeNull();
    expect(checkbox?.checked).toBe(false);
    if (checkbox) {
      checkbox.checked = true;
      checkbox.dispatchEvent(new Event('change'));
    }

    root
      .querySelector<HTMLButtonElement>('[data-testid="admin-imports-delete-confirm-btn"]')
      ?.click();

    await vi.waitFor(() => {
      expect(onReload).toHaveBeenCalledTimes(1);
    });
    expect(deleteCalls).toHaveLength(1);
    expect(deleteCalls[0]).toBe('/api/v1/admin/imports/job-del?delete_document=true');
    expect(state.documentsModified).toBe(true);

    // 2) Exclusão de job sem document_id (não exibe checkbox e envia delete_document=false)
    root.querySelector<HTMLButtonElement>('[data-testid="admin-import-delete-job-nodoc"]')?.click();
    expect(root.querySelector('[data-testid="admin-imports-delete-doc-checkbox"]')).toBeNull();
    root
      .querySelector<HTMLButtonElement>('[data-testid="admin-imports-delete-confirm-btn"]')
      ?.click();

    await vi.waitFor(() => {
      expect(onReload).toHaveBeenCalledTimes(2);
    });
    expect(deleteCalls).toHaveLength(2);
    expect(deleteCalls[1]).toBe('/api/v1/admin/imports/job-nodoc?delete_document=false');
  });

  it('abre modal de Importações a partir do botão no Painel Administrativo em backoffice-view', async () => {
    const requestedUrls: string[] = [];
    const fetchMock = vi.fn<typeof fetch>(async (input) => {
      const url =
        typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;
      requestedUrls.push(url);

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
      if (url === '/api/v1/workspaces/ws-1/collections') {
        return jsonResponse({ collections: [] });
      }
      if (url === '/api/v1/workspaces/ws-1/notebooks') {
        return jsonResponse({ notebooks: [] });
      }
      if (url === '/api/v1/workspaces/ws-1/quota') {
        return jsonResponse({
          workspace_id: 'ws-1',
          storage_used_bytes: 100,
          storage_limit_bytes: 10000,
          documents_count: 1,
          documents_limit: 100,
          storage_percent: 1,
          documents_percent: 1,
          alert_80: false,
          blocked_100: false,
        });
      }
      if (url.startsWith('/api/v1/admin/users')) {
        return jsonResponse({ users: [], total: 0 });
      }
      if (url.startsWith('/api/v1/admin/workspaces')) {
        return jsonResponse({ workspaces: SAMPLE_WORKSPACES });
      }
      if (url.startsWith('/api/v1/admin/imports')) {
        return jsonResponse({
          imports: [makeJob({ id: 'job-global-1', filename: 'Contrato.pdf' })],
          total: 1,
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
        email: 'admin@empresa.com',
        name: 'Admin Global',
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
      initialTheme: 'light',
      onLoggedOut: vi.fn(),
    });

    await vi.waitFor(() => {
      expect(container.querySelector('[data-testid="sidebar-user-trigger"]')).not.toBeNull();
    });

    // Abre menu de contexto do usuário e entra no Painel Administrativo
    container.querySelector<HTMLButtonElement>('[data-testid="sidebar-user-trigger"]')?.click();
    await vi.waitFor(() => {
      expect(container.querySelector('[data-testid="ctx-menu-admin-panel"]')).not.toBeNull();
    });
    container.querySelector<HTMLButtonElement>('[data-testid="ctx-menu-admin-panel"]')?.click();

    await vi.waitFor(() => {
      expect(container.querySelector('[data-testid="admin-open-imports-btn"]')).not.toBeNull();
    });

    // Clica no botão "Importações" no cabeçalho do Painel Administrativo
    container.querySelector<HTMLButtonElement>('[data-testid="admin-open-imports-btn"]')?.click();

    await vi.waitFor(() => {
      expect(container.querySelector('[data-testid="admin-imports-modal"]')).not.toBeNull();
      expect(
        container.querySelector('[data-testid="admin-import-row-job-global-1"]'),
      ).not.toBeNull();
    });

    expect(
      container.querySelector('[data-testid="admin-import-owner-job-global-1"]')?.textContent,
    ).toContain('Maria Silva');
    expect(requestedUrls.some((u) => u.startsWith('/api/v1/admin/imports'))).toBe(true);
  });
});
