import type { ThemeMode } from '@/application/theme';
import {
  type DocumentItem,
  type FavoriteDocument,
  type RecentDocument,
  type SearchHit,
  type User,
  type Workspace,
  isPlatformAdmin,
} from '@/domain/models';

export type CommandPaletteItemKind = 'note' | 'workspace' | 'action';

export interface CommandPaletteItem {
  id: string;
  kind: CommandPaletteItemKind;
  group: string;
  label: string;
  subtitle?: string;
  keywords: string;
  onSelect: () => void;
}

export interface CommandPaletteModalState {
  query: string;
  selectedIndex: number;
  remoteHits: SearchHit[];
  searching: boolean;
  previousFocusEl: HTMLElement | null;
}

export function createInitialCommandPaletteState(): CommandPaletteModalState {
  return {
    query: '',
    selectedIndex: 0,
    remoteHits: [],
    searching: false,
    previousFocusEl: null,
  };
}

export interface CommandPaletteModalOptions {
  state: CommandPaletteModalState;
  user: User;
  theme: ThemeMode;
  workspaces: Workspace[];
  activeWorkspaceId: string;
  documents: DocumentItem[];
  favorites: FavoriteDocument[];
  recents: RecentDocument[];
  canCreateNote: boolean;
  onOpenNote: (documentId: string, notebookId: string) => void;
  onSwitchWorkspace: (workspaceId: string) => void;
  onCreateNote: () => void;
  onOpenTrash: () => void;
  onOpenSearch: () => void;
  onOpenImports: () => void;
  onOpenCredentials: () => void;
  onOpenWorkspaces: () => void;
  onOpenWiki: () => void;
  onOpenProfile: () => void;
  onOpenOps: () => void;
  onOpenAdminPanel: () => void;
  onToggleTheme: () => void;
  onSearchRemote: (query: string) => void;
  onClose: () => void;
}

export function buildCommandPaletteItems(
  options: CommandPaletteModalOptions,
): CommandPaletteItem[] {
  const {
    state,
    user,
    theme,
    workspaces,
    activeWorkspaceId,
    documents,
    favorites,
    recents,
    canCreateNote,
  } = options;

  const isAdmin = isPlatformAdmin(user);
  const query = state.query.trim().toLowerCase();
  const items: CommandPaletteItem[] = [];

  // 1. Ações rápidas
  const actions: CommandPaletteItem[] = [];
  if (canCreateNote) {
    actions.push({
      id: 'action:new-note',
      kind: 'action',
      group: 'Ações',
      label: 'Criar nova nota',
      subtitle: 'Abrir editor de nova nota no caderno atual',
      keywords: 'nova nota criar documento editor',
      onSelect: options.onCreateNote,
    });
  }
  actions.push(
    {
      id: 'action:toggle-theme',
      kind: 'action',
      group: 'Ações',
      label: theme === 'dark' ? 'Alternar para tema claro' : 'Alternar para tema escuro',
      subtitle: 'Preferência de aparência do Backoffice',
      keywords: 'tema claro escuro dark light aparencia',
      onSelect: options.onToggleTheme,
    },
    {
      id: 'action:open-trash',
      kind: 'action',
      group: 'Ações',
      label: 'Abrir Lixeira (30 dias)',
      subtitle: 'Restaurar ou excluir permanentemente notas arquivadas',
      keywords: 'lixeira trash restaurar excluir',
      onSelect: options.onOpenTrash,
    },
    {
      id: 'action:open-search',
      kind: 'action',
      group: 'Ações',
      label: 'Abrir Busca Avançada',
      subtitle: 'Busca híbrida, textual, semântica e por metadados',
      keywords: 'buscar pesquisa hibrida semantica',
      onSelect: options.onOpenSearch,
    },
    {
      id: 'action:open-imports',
      kind: 'action',
      group: 'Ações',
      label: 'Abrir Importações',
      subtitle: 'Gerenciar lotes de importação de arquivos',
      keywords: 'importar upload lote pdf markdown',
      onSelect: options.onOpenImports,
    },
    {
      id: 'action:open-credentials',
      kind: 'action',
      group: 'Ações',
      label: 'Abrir Credenciais e Tokens MCP',
      subtitle: 'API Keys e MCP Tokens do workspace',
      keywords: 'credenciais api key mcp token seguranca',
      onSelect: options.onOpenCredentials,
    },
    {
      id: 'action:open-workspaces',
      kind: 'action',
      group: 'Ações',
      label: 'Gerenciar Workspaces',
      subtitle: 'Criar, editar ou configurar membros de workspaces',
      keywords: 'workspaces espacos membros convites',
      onSelect: options.onOpenWorkspaces,
    },
    {
      id: 'action:open-wiki',
      kind: 'action',
      group: 'Ações',
      label: 'Abrir Wiki / Documentação',
      subtitle: 'Guia de uso da plataforma',
      keywords: 'wiki ajuda documentacao guia',
      onSelect: options.onOpenWiki,
    },
    {
      id: 'action:open-profile',
      kind: 'action',
      group: 'Ações',
      label: 'Abrir Meu Perfil',
      subtitle: 'Dados pessoais e senha',
      keywords: 'perfil conta usuario senha',
      onSelect: options.onOpenProfile,
    },
  );

  // RBAC estrito: nunca exibir Observabilidade ou Painel Administrativo para platform_role !== 'admin'.
  if (isAdmin) {
    actions.push(
      {
        id: 'action:open-ops',
        kind: 'action',
        group: 'Administração',
        label: 'Observabilidade',
        subtitle: 'Saúde dos serviços, filas e DLQ',
        keywords: 'observabilidade ops saude dlq filas admin',
        onSelect: options.onOpenOps,
      },
      {
        id: 'action:open-admin-panel',
        kind: 'action',
        group: 'Administração',
        label: 'Painel Administrativo',
        subtitle: 'Usuários, quotas, workspaces, conexões e usabilidade',
        keywords: 'painel administrativo admin governanca quotas usuarios',
        onSelect: options.onOpenAdminPanel,
      },
    );
  }

  // 2. Notas (remotas quando há busca + locais/favoritas/recentes deduplicadas)
  const seenNoteIds = new Set<string>();
  const noteItems: CommandPaletteItem[] = [];

  for (const hit of state.remoteHits) {
    if (seenNoteIds.has(hit.document_id)) continue;
    seenNoteIds.add(hit.document_id);
    noteItems.push({
      id: `note:${hit.document_id}`,
      kind: 'note',
      group: 'Notas',
      label: hit.title,
      subtitle: hit.snippet || 'Resultado da busca no workspace',
      keywords: `${hit.title} ${hit.tags.join(' ')} ${hit.snippet}`,
      onSelect: () => options.onOpenNote(hit.document_id, hit.notebook_id),
    });
  }

  for (const doc of documents) {
    if (seenNoteIds.has(doc.id)) continue;
    seenNoteIds.add(doc.id);
    noteItems.push({
      id: `note:${doc.id}`,
      kind: 'note',
      group: 'Notas',
      label: doc.title,
      subtitle: `v${doc.current_version} • ${doc.tags.join(', ') || 'Caderno atual'}`,
      keywords: `${doc.title} ${doc.tags.join(' ')}`,
      onSelect: () => options.onOpenNote(doc.id, doc.notebook_id),
    });
  }

  for (const fav of favorites) {
    if (seenNoteIds.has(fav.document_id)) continue;
    seenNoteIds.add(fav.document_id);
    noteItems.push({
      id: `note:${fav.document_id}`,
      kind: 'note',
      group: 'Notas',
      label: fav.title,
      subtitle: '★ Favorita',
      keywords: `${fav.title} favorita`,
      onSelect: () => options.onOpenNote(fav.document_id, fav.notebook_id),
    });
  }

  for (const rec of recents) {
    if (seenNoteIds.has(rec.document_id)) continue;
    seenNoteIds.add(rec.document_id);
    noteItems.push({
      id: `note:${rec.document_id}`,
      kind: 'note',
      group: 'Notas',
      label: rec.title,
      subtitle: 'Recente',
      keywords: `${rec.title} recente`,
      onSelect: () => options.onOpenNote(rec.document_id, rec.notebook_id),
    });
  }

  // 3. Workspaces disponíveis
  const wsItems: CommandPaletteItem[] = workspaces.map((ws) => ({
    id: `workspace:${ws.id}`,
    kind: 'workspace',
    group: 'Workspaces',
    label: ws.name,
    subtitle: ws.id === activeWorkspaceId ? 'Workspace ativo' : 'Trocar para este workspace',
    keywords: `workspace ${ws.name} ${ws.slug}`,
    onSelect: () => options.onSwitchWorkspace(ws.id),
  }));

  const matches = (item: CommandPaletteItem): boolean => {
    if (!query) return true;
    const haystack = `${item.label} ${item.subtitle ?? ''} ${item.keywords}`.toLowerCase();
    return haystack.includes(query);
  };

  for (const n of noteItems) {
    if (matches(n)) items.push(n);
  }
  for (const a of actions) {
    if (matches(a)) items.push(a);
  }
  for (const w of wsItems) {
    if (matches(w)) items.push(w);
  }

  return items;
}

export function buildCommandPaletteModal(options: CommandPaletteModalOptions): HTMLElement {
  const { state, onClose } = options;

  const backdrop = document.createElement('div');
  backdrop.className = 'modal-backdrop command-palette-backdrop';
  backdrop.setAttribute('data-testid', 'command-palette-modal');

  const card = document.createElement('div');
  card.className = 'modal-card command-palette-card';
  card.setAttribute('role', 'dialog');
  card.setAttribute('aria-modal', 'true');
  card.setAttribute('aria-label', 'Paleta de Comandos');

  const inputWrap = document.createElement('div');
  inputWrap.className = 'command-palette-input-wrap';

  const input = document.createElement('input');
  input.type = 'text';
  input.className = 'input command-palette-input';
  input.placeholder = 'Buscar notas, trocar workspace ou executar comando...';
  input.value = state.query;
  input.setAttribute('data-testid', 'command-palette-input');
  input.setAttribute('aria-label', 'Buscar na Paleta de Comandos');

  const kbdHint = document.createElement('kbd');
  kbdHint.className = 'kbd-badge';
  kbdHint.textContent = 'ESC';

  inputWrap.append(input, kbdHint);
  card.appendChild(inputWrap);

  const list = document.createElement('div');
  list.className = 'command-palette-list';
  list.setAttribute('role', 'listbox');
  list.setAttribute('data-testid', 'command-palette-list');
  card.appendChild(list);

  const footer = document.createElement('div');
  footer.className = 'command-palette-footer';
  footer.textContent = '↑↓ Navegar • Enter Selecionar • Esc Fechar';
  card.appendChild(footer);

  backdrop.appendChild(card);

  const closeAndRestoreFocus = (): void => {
    const prev = state.previousFocusEl;
    state.previousFocusEl = null;
    onClose();
    if (prev && typeof prev.focus === 'function') {
      prev.focus();
    }
  };

  let currentItems: CommandPaletteItem[] = [];

  const renderList = (): void => {
    currentItems = buildCommandPaletteItems(options);
    if (state.selectedIndex >= currentItems.length) {
      state.selectedIndex = Math.max(0, currentItems.length - 1);
    }
    if (state.selectedIndex < 0) {
      state.selectedIndex = 0;
    }

    list.innerHTML = '';

    if (currentItems.length === 0) {
      const empty = document.createElement('p');
      empty.className = 'command-palette-empty';
      empty.textContent = state.searching
        ? 'Buscando notas no workspace...'
        : 'Nenhum resultado encontrado.';
      list.appendChild(empty);
      return;
    }

    let lastGroup = '';
    currentItems.forEach((item, index) => {
      if (item.group !== lastGroup) {
        lastGroup = item.group;
        const groupEl = document.createElement('div');
        groupEl.className = 'command-palette-group';
        groupEl.textContent = item.group;
        list.appendChild(groupEl);
      }

      const row = document.createElement('button');
      row.type = 'button';
      row.className = `command-palette-item${index === state.selectedIndex ? ' selected' : ''}`;
      row.setAttribute('role', 'option');
      row.setAttribute('aria-selected', index === state.selectedIndex ? 'true' : 'false');
      row.setAttribute('data-testid', `palette-item-${item.id}`);

      const titleSpan = document.createElement('span');
      titleSpan.className = 'command-palette-item-title';
      titleSpan.textContent = item.label;
      row.appendChild(titleSpan);

      if (item.subtitle) {
        const subSpan = document.createElement('span');
        subSpan.className = 'command-palette-item-sub';
        subSpan.textContent = item.subtitle;
        row.appendChild(subSpan);
      }

      row.addEventListener('mouseenter', () => {
        state.selectedIndex = index;
        updateSelectedClasses();
      });

      row.addEventListener('click', () => {
        onClose();
        item.onSelect();
      });

      list.appendChild(row);
    });
  };

  const updateSelectedClasses = (): void => {
    const buttons = list.querySelectorAll<HTMLButtonElement>('.command-palette-item');
    buttons.forEach((btn, idx) => {
      const isSelected = idx === state.selectedIndex;
      btn.classList.toggle('selected', isSelected);
      btn.setAttribute('aria-selected', isSelected ? 'true' : 'false');
    });
  };

  let debounceTimer: ReturnType<typeof setTimeout> | null = null;

  input.addEventListener('input', () => {
    state.query = input.value;
    state.selectedIndex = 0;
    renderList();

    if (debounceTimer !== null) {
      clearTimeout(debounceTimer);
    }
    const trimmed = state.query.trim();
    if (trimmed.length >= 2) {
      debounceTimer = setTimeout(() => {
        options.onSearchRemote(trimmed);
      }, 160);
    } else if (state.remoteHits.length > 0) {
      state.remoteHits = [];
      renderList();
    }
  });

  input.addEventListener('keydown', (e: KeyboardEvent) => {
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      if (currentItems.length > 0) {
        state.selectedIndex = (state.selectedIndex + 1) % currentItems.length;
        updateSelectedClasses();
      }
      return;
    }
    if (e.key === 'ArrowUp') {
      e.preventDefault();
      if (currentItems.length > 0) {
        state.selectedIndex = (state.selectedIndex - 1 + currentItems.length) % currentItems.length;
        updateSelectedClasses();
      }
      return;
    }
    if (e.key === 'Enter') {
      e.preventDefault();
      const active = currentItems[state.selectedIndex];
      if (active) {
        onClose();
        active.onSelect();
      }
      return;
    }
    if (e.key === 'Escape') {
      e.preventDefault();
      closeAndRestoreFocus();
    }
  });

  backdrop.addEventListener('click', (e) => {
    if (e.target === backdrop) {
      closeAndRestoreFocus();
    }
  });

  renderList();

  // Foca o campo de busca imediatamente ao abrir
  queueMicrotask(() => {
    input.focus();
  });

  return backdrop;
}
