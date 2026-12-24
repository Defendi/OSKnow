import type { DocumentItem, Notebook, ShareLink } from '@/domain/models';
import { ApiClient, ApiError } from '@/infrastructure/api-client';
import { buildExportModal, createInitialExportModalState } from '@/presentation/export-modal';
import { buildShareModal, createInitialShareModalState } from '@/presentation/share-modal';
import { ensureNoIndexMetaTag, renderPublicShareView } from '@/presentation/share-view';
import { describe, expect, it, vi } from 'vitest';

const sampleDocs: DocumentItem[] = [
  {
    id: 'doc-1',
    workspace_id: 'ws-1',
    notebook_id: 'nb-1',
    title: 'Runbook Produção',
    origin: 'manual',
    categories: [],
    tags: ['ops'],
    current_version: 2,
    content: '# Runbook',
    content_format: 'markdown',
    author_user_id: 'u-1',
  },
  {
    id: 'doc-2',
    workspace_id: 'ws-1',
    notebook_id: 'nb-1',
    title: 'ADR Mensageria',
    origin: 'manual',
    categories: [],
    tags: ['adr'],
    current_version: 1,
    content: '# ADR',
    content_format: 'markdown',
    author_user_id: 'u-1',
  },
];

const sampleNotebooks: Notebook[] = [
  {
    id: 'nb-1',
    workspace_id: 'ws-1',
    collection_id: 'col-1',
    name: 'Runbooks',
    description: '',
  },
];

describe('export-modal (OSK-55)', () => {
  it('permite selecionar múltiplas notas e exportar no formato OneNote', () => {
    const state = createInitialExportModalState('selection', 'nb-1', ['doc-1']);
    const onExport = vi.fn().mockResolvedValue(undefined);
    let modal = buildExportModal({
      state,
      activeDocument: sampleDocs[0] ?? null,
      documents: sampleDocs,
      notebooks: sampleNotebooks,
      workspaceName: 'Engenharia',
      onExport,
      onClose: vi.fn(),
      onRender: () => {
        modal = buildExportModal({
          state,
          activeDocument: sampleDocs[0] ?? null,
          documents: sampleDocs,
          notebooks: sampleNotebooks,
          workspaceName: 'Engenharia',
          onExport,
          onClose: vi.fn(),
          onRender: vi.fn(),
        });
      },
    });

    const cb2 = modal.querySelector<HTMLInputElement>('[data-testid="export-doc-checkbox-doc-2"]');
    expect(cb2).not.toBeNull();
    if (cb2) {
      cb2.checked = true;
      cb2.dispatchEvent(new Event('change'));
    }

    const oneNoteBtn = modal.querySelector<HTMLButtonElement>(
      '[data-testid="export-format-onenote"]',
    );
    expect(oneNoteBtn).not.toBeNull();
    oneNoteBtn?.click();

    const submitBtn = modal.querySelector<HTMLButtonElement>('[data-testid="export-submit-btn"]');
    submitBtn?.click();

    expect(onExport).toHaveBeenCalledTimes(1);
    expect(onExport).toHaveBeenCalledWith({
      scope: 'selection',
      format: 'onenote',
      document_ids: ['doc-1', 'doc-2'],
    });
  });

  it('bloqueia exportação por seleção quando nenhuma nota está marcada', () => {
    const state = createInitialExportModalState('selection', 'nb-1', []);
    const onExport = vi.fn().mockResolvedValue(undefined);
    const onRender = vi.fn();

    const modal = buildExportModal({
      state,
      activeDocument: sampleDocs[0] ?? null,
      documents: sampleDocs,
      notebooks: sampleNotebooks,
      workspaceName: 'Engenharia',
      onExport,
      onClose: vi.fn(),
      onRender,
    });

    const submitBtn = modal.querySelector<HTMLButtonElement>('[data-testid="export-submit-btn"]');
    submitBtn?.click();

    expect(onExport).not.toHaveBeenCalled();
    expect(state.error).toContain('Selecione ao menos uma nota');
    expect(onRender).toHaveBeenCalled();
  });
});

describe('share-modal (OSK-55)', () => {
  it('cria link com rótulo e expiração, exibe URL única e permite revogar link ativo', () => {
    const activeLink: ShareLink = {
      id: 'link-1',
      document_id: 'doc-1',
      label: 'Revisão cliente',
      expires_at: '2027-01-01T00:00:00Z',
      revoked_at: null,
      is_active: true,
      created_at: '2026-12-24T12:00:00Z',
      last_accessed_at: null,
    };

    const state = createInitialShareModalState();
    state.links = [activeLink];
    state.newlyCreated = {
      share_link: activeLink,
      token: 'tok-secreto-256bit',
      share_url: '/share/tok-secreto-256bit',
    };

    const onCreate = vi.fn().mockResolvedValue(undefined);
    const onRevoke = vi.fn().mockResolvedValue(undefined);

    const modal = buildShareModal({
      state,
      documentTitle: 'Runbook Produção',
      canManage: true,
      onCreate,
      onRevoke,
      onClose: vi.fn(),
      onRender: vi.fn(),
    });

    const urlInput = modal.querySelector<HTMLInputElement>('[data-testid="share-created-url"]');
    expect(urlInput?.value).toContain('/share/tok-secreto-256bit');

    const labelInput = modal.querySelector<HTMLInputElement>('[data-testid="share-label-input"]');
    if (labelInput) {
      labelInput.value = 'Auditoria';
      labelInput.dispatchEvent(new Event('input'));
    }

    const form = modal.querySelector<HTMLFormElement>('[data-testid="share-create-form"]');
    form?.dispatchEvent(new Event('submit', { cancelable: true }));
    expect(onCreate).toHaveBeenCalledWith({
      label: 'Auditoria',
      expires_in_hours: 168,
    });

    const revokeBtn = modal.querySelector<HTMLButtonElement>(
      '[data-testid="share-revoke-btn-link-1"]',
    );
    revokeBtn?.click();
    expect(onRevoke).toHaveBeenCalledWith('link-1');
  });
});

describe('public-share-view (OSK-55)', () => {
  it('renderiza nota sanitizada sem XSS, sem sidebar e injeta meta noindex, nofollow', async () => {
    const container = document.createElement('div');
    const mockApi = {
      getPublicSharedDocument: vi.fn().mockResolvedValue({
        title: 'Nota Pública',
        content: '# Olá\n\n<script>alert("xss")</script>\n\n[Clique](javascript:alert(1))',
        updated_at: '2026-12-24T12:00:00Z',
        attachments: [
          {
            id: 'att-1',
            filename: 'diagrama.png',
            content_type: 'image/png',
            url: '/api/v1/public/share/tok/attachments/att-1',
          },
        ],
      }),
    } as unknown as ApiClient;

    await renderPublicShareView({
      container,
      api: mockApi,
      token: 'tok-valido',
      initialTheme: 'light',
    });

    const robotsMeta = document.head.querySelector<HTMLMetaElement>('meta[name="robots"]');
    expect(robotsMeta?.content).toBe('noindex, nofollow');

    const titleEl = container.querySelector('[data-testid="public-share-title"]');
    expect(titleEl?.textContent).toBe('Nota Pública');

    const contentEl = container.querySelector('[data-testid="public-share-content"]');
    expect(contentEl?.innerHTML).not.toContain('<script>');
    expect(contentEl?.innerHTML).not.toContain('javascript:');
    expect(container.querySelector('.sidebar')).toBeNull();
  });

  it('exibe tela amigável para links revogados ou expirados', async () => {
    ensureNoIndexMetaTag();
    const container = document.createElement('div');
    const mockApi = {
      getPublicSharedDocument: vi
        .fn()
        .mockRejectedValue(new ApiError(404, 'link indisponível ou expirado', 'NOT_FOUND')),
    } as unknown as ApiClient;

    await renderPublicShareView({
      container,
      api: mockApi,
      token: 'tok-revogado',
      initialTheme: 'dark',
    });

    const unavailable = container.querySelector('[data-testid="public-share-unavailable"]');
    expect(unavailable).not.toBeNull();
    expect(unavailable?.textContent).toContain('Link indisponível');
  });
});

describe('ApiClient export & share (OSK-55)', () => {
  it('extrai filename do Content-Disposition em exportDocuments', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(new Blob(['# Nota'], { type: 'text/markdown' }), {
        status: 200,
        headers: {
          'Content-Type': 'text/markdown; charset=utf-8',
          'Content-Disposition': 'attachment; filename="Runbook.md"',
        },
      }),
    );

    const client = new ApiClient(fetchMock as unknown as typeof fetch, '');
    const res = await client.exportDocuments('ws-1', {
      scope: 'document',
      format: 'markdown',
      document_id: 'doc-1',
    });

    expect(res.filename).toBe('Runbook.md');
    expect(res.contentType).toContain('text/markdown');
  });
});
