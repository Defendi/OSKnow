import { renderMarkdownToSafeHtml } from '@/domain/markdown';
import type {
  DocumentBacklinksResult,
  DocumentItem,
  FavoriteDocument,
  RecentDocument,
  TrashDocument,
  User,
  Workspace,
} from '@/domain/models';
import type { ApiClient } from '@/infrastructure/api-client';
import { buildBacklinksPanel } from '@/presentation/backlinks-panel';
import { renderBackofficeView } from '@/presentation/backoffice-view';
import {
  buildCommandPaletteItems,
  buildCommandPaletteModal,
  createInitialCommandPaletteState,
} from '@/presentation/command-palette-modal';
import { buildTrashModal, createInitialTrashModalState } from '@/presentation/trash-modal';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const flush = (): Promise<void> => new Promise((resolve) => setTimeout(resolve, 20));

const regularUser: User = {
  id: 'u-1',
  email: 'user@osknow.local',
  name: 'Usuário Comum',
  platform_role: 'user',
  email_verified: true,
  is_active: true,
};

const adminUser: User = {
  ...regularUser,
  id: 'u-admin',
  email: 'admin@osknow.local',
  name: 'Admin Plataforma',
  platform_role: 'admin',
};

const sampleWorkspaces: Workspace[] = [
  {
    id: 'ws-1',
    name: 'Engenharia',
    slug: 'engenharia',
    owner_user_id: 'u-1',
    role: 'Administrador',
    status: 'active',
    is_personal: false,
  },
  {
    id: 'ws-2',
    name: 'Produto',
    slug: 'produto',
    owner_user_id: 'u-1',
    role: 'Membro',
    status: 'active',
    is_personal: false,
  },
];

describe('OSK-54: Command Palette, Favoritos, Recentes, Lixeira e Backlinks', () => {
  beforeEach(() => {
    document.body.innerHTML = '';
    window.localStorage.clear();
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('Command Palette respeita RBAC (oculta Observabilidade e Painel Administrativo para usuário comum) e navega 100% por teclado', () => {
    const onClose = vi.fn();
    const onToggleTheme = vi.fn();
    const prevBtn = document.createElement('button');
    document.body.appendChild(prevBtn);
    prevBtn.focus();

    const state = createInitialCommandPaletteState();
    state.previousFocusEl = prevBtn;

    const modal = buildCommandPaletteModal({
      state,
      user: regularUser,
      theme: 'light',
      workspaces: sampleWorkspaces,
      activeWorkspaceId: 'ws-1',
      documents: [],
      favorites: [],
      recents: [],
      canCreateNote: true,
      onOpenNote: vi.fn(),
      onSwitchWorkspace: vi.fn(),
      onCreateNote: vi.fn(),
      onOpenTrash: vi.fn(),
      onOpenSearch: vi.fn(),
      onOpenImports: vi.fn(),
      onOpenCredentials: vi.fn(),
      onOpenWorkspaces: vi.fn(),
      onOpenWiki: vi.fn(),
      onOpenProfile: vi.fn(),
      onOpenOps: vi.fn(),
      onOpenAdminPanel: vi.fn(),
      onToggleTheme,
      onSearchRemote: vi.fn(),
      onClose,
    });
    document.body.appendChild(modal);

    const input = modal.querySelector<HTMLInputElement>('[data-testid="command-palette-input"]');
    expect(input).not.toBeNull();

    // Filtra por "admin" como usuário comum — não pode exibir Observabilidade nem Painel Administrativo
    if (input) {
      input.value = 'admin';
      input.dispatchEvent(new Event('input'));
    }
    expect(modal.textContent).not.toContain('Observabilidade');
    expect(modal.textContent).not.toContain('Painel Administrativo');

    // Esc fecha e restaura foco ao elemento anterior
    input?.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    expect(onClose).toHaveBeenCalledTimes(1);
    expect(document.activeElement).toBe(prevBtn);

    // Para admin, ambos aparecem
    const adminItems = buildCommandPaletteItems({
      state: { ...createInitialCommandPaletteState(), query: 'admin' },
      user: adminUser,
      theme: 'light',
      workspaces: sampleWorkspaces,
      activeWorkspaceId: 'ws-1',
      documents: [],
      favorites: [],
      recents: [],
      canCreateNote: true,
      onOpenNote: vi.fn(),
      onSwitchWorkspace: vi.fn(),
      onCreateNote: vi.fn(),
      onOpenTrash: vi.fn(),
      onOpenSearch: vi.fn(),
      onOpenImports: vi.fn(),
      onOpenCredentials: vi.fn(),
      onOpenWorkspaces: vi.fn(),
      onOpenWiki: vi.fn(),
      onOpenProfile: vi.fn(),
      onOpenOps: vi.fn(),
      onOpenAdminPanel: vi.fn(),
      onToggleTheme: vi.fn(),
      onSearchRemote: vi.fn(),
      onClose: vi.fn(),
    });
    const labels = adminItems.map((i) => i.label);
    expect(labels).toContain('Observabilidade');
    expect(labels).toContain('Painel Administrativo');
  });

  it('Command Palette seleciona ação com setas e Enter', () => {
    const onToggleTheme = vi.fn();
    const onClose = vi.fn();
    const state = createInitialCommandPaletteState();

    const modal = buildCommandPaletteModal({
      state,
      user: regularUser,
      theme: 'light',
      workspaces: [],
      activeWorkspaceId: 'ws-1',
      documents: [],
      favorites: [],
      recents: [],
      canCreateNote: false,
      onOpenNote: vi.fn(),
      onSwitchWorkspace: vi.fn(),
      onCreateNote: vi.fn(),
      onOpenTrash: vi.fn(),
      onOpenSearch: vi.fn(),
      onOpenImports: vi.fn(),
      onOpenCredentials: vi.fn(),
      onOpenWorkspaces: vi.fn(),
      onOpenWiki: vi.fn(),
      onOpenProfile: vi.fn(),
      onOpenOps: vi.fn(),
      onOpenAdminPanel: vi.fn(),
      onToggleTheme,
      onSearchRemote: vi.fn(),
      onClose,
    });
    document.body.appendChild(modal);

    const input = modal.querySelector<HTMLInputElement>('[data-testid="command-palette-input"]');
    expect(input).not.toBeNull();
    if (input) {
      input.value = 'tema escuro';
      input.dispatchEvent(new Event('input'));
      input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
    }
    expect(onToggleTheme).toHaveBeenCalledTimes(1);
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it('Modal da Lixeira exige confirmação explícita antes de excluir permanentemente e permite restaurar', async () => {
    const trashItem: TrashDocument = {
      document_id: 'doc-trash-1',
      notebook_id: 'nb-1',
      notebook_name: 'Geral',
      title: 'Nota Arquivada',
      deleted_at: '2026-12-20T10:00:00Z',
      expires_at: '2027-01-19T10:00:00Z',
      days_remaining: 26,
    };
    const state = createInitialTrashModalState();
    state.items = [trashItem];

    const onRestore = vi.fn().mockResolvedValue(undefined);
    const onPurge = vi.fn().mockResolvedValue(undefined);

    const renderModal = (): HTMLElement => {
      document.body.innerHTML = '';
      const el = buildTrashModal({
        state,
        onRestore,
        onPurge,
        onRefresh: vi.fn().mockResolvedValue(undefined),
        onClose: vi.fn(),
        onRender: () => {
          renderModal();
        },
      });
      document.body.appendChild(el);
      return el;
    };

    const modal = renderModal();
    expect(modal.textContent).toContain('Nota Arquivada');
    expect(modal.textContent).toContain('26 dias restantes');

    // Restaurar
    modal.querySelector<HTMLButtonElement>('[data-testid="trash-restore-doc-trash-1"]')?.click();
    expect(onRestore).toHaveBeenCalledWith(trashItem);

    // Excluir permanentemente exige 2 passos (confirmação explícita)
    modal.querySelector<HTMLButtonElement>('[data-testid="trash-purge-doc-trash-1"]')?.click();
    expect(onPurge).not.toHaveBeenCalled();

    const confirmBtn = document.querySelector<HTMLButtonElement>(
      '[data-testid="trash-confirm-purge-doc-trash-1"]',
    );
    expect(confirmBtn).not.toBeNull();
    confirmBtn?.click();
    expect(onPurge).toHaveBeenCalledWith(trashItem);
  });

  it('renderMarkdownToSafeHtml renderiza [[Título]] como wikilink e ignora inline code / blocos cercados', () => {
    const html = renderMarkdownToSafeHtml(
      'Consulte [[Nota B]], [[Nota Pendente]] e ignore `[[Nota Inline]]`.\n```\n[[Nota Bloco]]\n```',
      { resolvedWikiLinks: new Set(['nota b']) },
    );

    expect(html).toContain('class="wikilink" data-wikilink="Nota B" data-resolved="true"');
    expect(html).toContain(
      'class="wikilink wikilink-pending" data-wikilink="Nota Pendente" data-resolved="false"',
    );
    expect(html).toContain('<code class="md-inline-code">[[Nota Inline]]</code>');
    expect(html).toContain('<pre class="md-code-block"><code>[[Nota Bloco]]</code></pre>');
  });

  it('Painel de Backlinks exibe notas relacionadas e navega ao clicar', () => {
    const onOpenDocument = vi.fn();
    const data: DocumentBacklinksResult = {
      document_id: 'doc-b',
      backlinks: [
        {
          source_document_id: 'doc-a',
          source_notebook_id: 'nb-1',
          source_title: 'Índice do Projeto',
          raw_target: 'Arquitetura OSKnow',
          snippet: '...detalhado em [[Arquitetura OSKnow]] na seção 2...',
          updated_at: '2026-12-24T12:00:00Z',
        },
      ],
      outgoing: [],
    };

    const panel = buildBacklinksPanel({ data, onOpenDocument });
    document.body.appendChild(panel);

    expect(panel.textContent).toContain('Notas Relacionadas (Backlinks) (1)');
    expect(panel.textContent).toContain('Índice do Projeto');

    panel.querySelector<HTMLButtonElement>('[data-testid="backlink-item-doc-a"]')?.click();
    expect(onOpenDocument).toHaveBeenCalledWith('doc-a', 'nb-1');
  });

  it('Backoffice integra botão Favoritar, seções Favoritos/Recentes/Lixeira, Backlinks e atalho Ctrl+K', async () => {
    const doc1: DocumentItem = {
      id: 'doc-1',
      workspace_id: 'ws-1',
      notebook_id: 'nb-1',
      title: 'Arquitetura OSKnow',
      origin: 'manual',
      categories: [],
      tags: [],
      current_version: 1,
      content: 'Referência [[Guia Operacional]]',
      content_format: 'markdown',
      author_user_id: 'u-1',
      effective_access: 'Leitura e Edição',
      updated_at: '2026-12-24T12:00:00Z',
    };

    const favs: FavoriteDocument[] = [];
    const recents: RecentDocument[] = [
      {
        document_id: 'doc-1',
        notebook_id: 'nb-1',
        title: 'Arquitetura OSKnow',
        accessed_at: '2026-12-24T12:00:00Z',
      },
    ];

    const addFavorite = vi.fn().mockImplementation(async () => {
      favs.push({
        document_id: 'doc-1',
        notebook_id: 'nb-1',
        title: 'Arquitetura OSKnow',
        updated_at: '2026-12-24T12:00:00Z',
        favorited_at: '2026-12-24T12:05:00Z',
      });
    });

    const apiMock = {
      listWorkspaces: vi.fn().mockResolvedValue(sampleWorkspaces),
      listCollections: vi.fn().mockResolvedValue([
        {
          id: 'col-1',
          workspace_id: 'ws-1',
          name: 'Docs',
          description: '',
          effective_access: 'Leitura e Edição',
        },
      ]),
      listNotebooks: vi.fn().mockResolvedValue([
        {
          id: 'nb-1',
          workspace_id: 'ws-1',
          collection_id: 'col-1',
          name: 'Geral',
          description: '',
          effective_access: 'Leitura e Edição',
        },
      ]),
      getWorkspaceQuota: vi.fn().mockResolvedValue(null),
      listDocuments: vi.fn().mockResolvedValue([doc1]),
      getDocument: vi.fn().mockResolvedValue(doc1),
      listDocumentVersions: vi.fn().mockResolvedValue([]),
      listDocumentRelations: vi.fn().mockResolvedValue([]),
      listDocumentAttachments: vi.fn().mockResolvedValue([]),
      listFavorites: vi.fn().mockImplementation(async () => [...favs]),
      addFavorite,
      removeFavorite: vi.fn().mockResolvedValue(undefined),
      listRecents: vi.fn().mockResolvedValue(recents),
      listTrash: vi.fn().mockResolvedValue({ retention_days: 30, items: [] }),
      listBacklinks: vi.fn().mockResolvedValue({
        document_id: 'doc-1',
        backlinks: [
          {
            source_document_id: 'doc-9',
            source_notebook_id: 'nb-1',
            source_title: 'Nota Mãe',
            raw_target: 'Arquitetura OSKnow',
            snippet: 'Veja [[Arquitetura OSKnow]]',
            updated_at: '2026-12-24T12:00:00Z',
          },
        ],
        outgoing: [],
      }),
    } as unknown as ApiClient;

    const root = document.createElement('div');
    document.body.appendChild(root);

    renderBackofficeView({
      container: root,
      api: apiMock,
      user: regularUser,
      initialWorkspace: sampleWorkspaces[0] ?? null,
      initialTheme: 'light',
      onLoggedOut: vi.fn(),
    });

    await flush();
    await flush();

    // Seções na sidebar e backlinks na coluna direita
    expect(root.querySelector('[data-testid="sidebar-favorites-section"]')).not.toBeNull();
    expect(root.querySelector('[data-testid="sidebar-recents-section"]')).not.toBeNull();
    expect(root.querySelector('[data-testid="sidebar-trash-btn"]')).not.toBeNull();
    expect(
      root.querySelector('[data-testid="inspector-backlinks-section"]')?.textContent,
    ).toContain('Nota Mãe');

    // Favoritar documento ativo
    root.querySelector<HTMLButtonElement>('[data-testid="toggle-favorite-btn"]')?.click();
    await flush();
    expect(addFavorite).toHaveBeenCalledWith('ws-1', 'doc-1');
    expect(root.querySelector('[data-testid="sidebar-favorite-doc-1"]')).not.toBeNull();

    // Atalho global Ctrl+K abre Command Palette
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'k', ctrlKey: true, bubbles: true }));
    await flush();
    expect(root.querySelector('[data-testid="command-palette-modal"]')).not.toBeNull();
  });
});
