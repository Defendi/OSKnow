import { type ThemeMode, toggleTheme } from '@/application/theme';
import { renderMarkdownToSafeHtml } from '@/domain/markdown';
import {
  type Collection,
  type DocumentAttachment,
  type DocumentBacklinksResult,
  type DocumentDiff,
  type DocumentItem,
  type DocumentRelation,
  type DocumentURLSchedule,
  type DocumentVersion,
  type ExportDocumentsInput,
  type ExportScope,
  type FavoriteDocument,
  type ImportBatch,
  type ImportJob,
  type NoteTemplate,
  type Notebook,
  type RecaptureInterval,
  type RecentDocument,
  type SearchHit,
  type SearchMode,
  type TrashDocument,
  type User,
  type Workspace,
  type WorkspaceQuota,
  canEditResource,
  isPlatformAdmin,
  isWorkspaceAdmin,
} from '@/domain/models';
import { type ApiClient, ApiError } from '@/infrastructure/api-client';
import { getCachedPublicConfig } from '@/infrastructure/public-config';
import {
  type AdminImportsModalState,
  buildAdminImportsModal,
  createInitialAdminImportsState,
} from '@/presentation/admin-imports-modal';
import {
  type AdminPanelState,
  type AdminPanelTab,
  buildAdminPanelModal,
  createInitialAdminPanelState,
} from '@/presentation/admin-panel-modal';
import { buildBacklinksPanel } from '@/presentation/backlinks-panel';
import {
  type CommandPaletteModalState,
  buildCommandPaletteModal,
  createInitialCommandPaletteState,
} from '@/presentation/command-palette-modal';
import {
  type CredentialsModalState,
  buildCredentialsModal,
} from '@/presentation/credentials-modal';
import { type DiffViewMode, buildDiffViewModal } from '@/presentation/diff-view';
import {
  type EditorViewMode,
  attachDropAndPasteHandlers,
  buildEditorToolbar,
  insertAttachmentMarkdown,
} from '@/presentation/editor-toolbar';
import {
  type ExportModalState,
  buildExportModal,
  createInitialExportModalState,
} from '@/presentation/export-modal';
import { type OpsModalState, buildOpsModal } from '@/presentation/ops-modal';
import {
  type ProfileModalState,
  buildProfileModal,
  createInitialProfileModalState,
  hydrateProfileState,
} from '@/presentation/profile-modal';
import {
  type ShareModalState,
  buildShareModal,
  createInitialShareModalState,
} from '@/presentation/share-modal';
import { applyTemplatePlaceholders, buildTemplatesModal } from '@/presentation/templates-modal';
import {
  type TrashModalState,
  buildTrashModal,
  createInitialTrashModalState,
} from '@/presentation/trash-modal';
import { buildUserContextMenu, getUserInitials } from '@/presentation/user-context-menu';
import {
  type WikiModalState,
  buildWikiModal,
  createInitialWikiModalState,
} from '@/presentation/wiki-modal';
import {
  type WorkspacesModalState,
  buildWorkspacesModal,
  createInitialWorkspacesModalState,
} from '@/presentation/workspaces-modal';

const UI_STATE_KEY = 'osknow_ui_state';

export const IMPORT_POLL_INTERVAL_MS = 1500;
export const IMPORT_POLL_MAX_ATTEMPTS = 120;
export const IMPORT_POLL_MAX_CONSECUTIVE_ERRORS = 3;

const ACTIVE_IMPORT_JOB_STATUSES = new Set(['pendente', 'processando']);

interface UiCollapseState {
  sidebarCollapsed: boolean;
  inspectorCollapsed: boolean;
}

export interface BackofficeViewOptions {
  container: HTMLElement;
  api: ApiClient;
  user: User;
  initialWorkspace: Workspace | null;
  initialTheme: ThemeMode;
  onLoggedOut: () => void;
}

interface BackofficeState {
  user: User;
  theme: ThemeMode;
  sidebarCollapsed: boolean;
  inspectorCollapsed: boolean;
  userContextMenuOpen: boolean;
  profileModalOpen: boolean;
  profileState: ProfileModalState;
  workspacesModalOpen: boolean;
  workspacesState: WorkspacesModalState;
  wikiModalOpen: boolean;
  wikiState: WikiModalState;
  workspaces: Workspace[];
  activeWorkspaceId: string;
  quota: WorkspaceQuota | null;
  collections: Collection[];
  notebooks: Notebook[];
  activeCollectionId: string;
  activeNotebookId: string;
  documents: DocumentItem[];
  activeDocument: DocumentItem | null;
  versions: DocumentVersion[];
  relations: DocumentRelation[];
  attachments: DocumentAttachment[];
  favorites: FavoriteDocument[];
  recents: RecentDocument[];
  backlinks: DocumentBacklinksResult | null;
  commandPaletteOpen: boolean;
  commandPaletteState: CommandPaletteModalState;
  trashModalOpen: boolean;
  trashState: TrashModalState;
  exportModalOpen: boolean;
  exportState: ExportModalState;
  shareModalOpen: boolean;
  shareState: ShareModalState;
  templates: NoteTemplate[];
  templatesModalMode: 'pick' | 'save' | null;
  templateDraftName: string;
  templateDraftContent: string;
  newDocInitialTitle: string;
  newDocInitialContent: string;
  editorMode: EditorViewMode;
  previewVersion: DocumentVersion | null;
  isEditing: boolean;
  isCreatingDoc: boolean;
  selectedDocIds: string[];
  moveTargetNotebookId: string;
  diffModalOpen: boolean;
  diffMode: DiffViewMode;
  diffFromVersion: number;
  diffToVersion: number;
  diffResult: DocumentDiff | null;
  recaptureSchedule: DocumentURLSchedule | null;
  bannerError: { status: number; message: string } | null;
  conflictNotice: string | null;
  searchOpen: boolean;
  searchQuery: string;
  searchMode: SearchMode;
  searchNotebookId: string;
  searchTag: string;
  searchOrigin: string;
  searchResults: SearchHit[];
  searchTotal: number;
  searchTookMs: number | null;
  searchLoading: boolean;
  importModalOpen: boolean;
  importBatches: ImportBatch[];
  activeImportBatchId: string;
  activeImportJobs: ImportJob[];
  importUploading: boolean;
  importPollingActive: boolean;
  importPollingNotice: string | null;
  credentialsModalOpen: boolean;
  credentialsState: CredentialsModalState;
  opsModalOpen: boolean;
  opsState: OpsModalState;
  adminPanelModalOpen: boolean;
  adminPanelState: AdminPanelState;
  adminImportsModalOpen: boolean;
  adminImportsState: AdminImportsModalState;
  modal:
    | { kind: 'workspace' }
    | { kind: 'collection'; editing?: Collection }
    | { kind: 'notebook'; collectionId: string; editing?: Notebook }
    | { kind: 'confirm-delete-collection'; collection: Collection; notebookCount: number }
    | null;
}

export function renderBackofficeView(options: BackofficeViewOptions): void {
  const { container, api, onLoggedOut } = options;
  const savedCollapse = loadCollapseState();

  const state: BackofficeState = {
    user: { ...options.user },
    theme: options.initialTheme,
    sidebarCollapsed: savedCollapse.sidebarCollapsed,
    inspectorCollapsed: savedCollapse.inspectorCollapsed,
    userContextMenuOpen: false,
    profileModalOpen: false,
    profileState: createInitialProfileModalState(options.user),
    workspacesModalOpen: false,
    workspacesState: createInitialWorkspacesModalState(),
    wikiModalOpen: false,
    wikiState: createInitialWikiModalState(),
    workspaces: [],
    activeWorkspaceId: options.initialWorkspace?.id ?? '',
    quota: null,
    collections: [],
    notebooks: [],
    activeCollectionId: '',
    activeNotebookId: '',
    documents: [],
    activeDocument: null,
    versions: [],
    relations: [],
    attachments: [],
    favorites: [],
    recents: [],
    backlinks: null,
    commandPaletteOpen: false,
    commandPaletteState: createInitialCommandPaletteState(),
    trashModalOpen: false,
    trashState: createInitialTrashModalState(),
    exportModalOpen: false,
    exportState: createInitialExportModalState(),
    shareModalOpen: false,
    shareState: createInitialShareModalState(),
    templates: [],
    templatesModalMode: null,
    templateDraftName: '',
    templateDraftContent: '',
    newDocInitialTitle: '',
    newDocInitialContent: '',
    editorMode: 'split',
    previewVersion: null,
    isEditing: false,
    isCreatingDoc: false,
    selectedDocIds: [],
    moveTargetNotebookId: '',
    diffModalOpen: false,
    diffMode: 'unified',
    diffFromVersion: 1,
    diffToVersion: 1,
    diffResult: null,
    recaptureSchedule: null,
    bannerError: null,
    conflictNotice: null,
    searchOpen: false,
    searchQuery: '',
    searchMode: 'hybrid',
    searchNotebookId: '',
    searchTag: '',
    searchOrigin: '',
    searchResults: [],
    searchTotal: 0,
    searchTookMs: null,
    searchLoading: false,
    importModalOpen: false,
    importBatches: [],
    activeImportBatchId: '',
    activeImportJobs: [],
    importUploading: false,
    importPollingActive: false,
    importPollingNotice: null,
    credentialsModalOpen: false,
    credentialsState: {
      activeTab: 'mcp-tokens',
      apiKeys: [],
      mcpTokens: [],
      oneTimeSecret: null,
      copiedFeedback: false,
    },
    opsModalOpen: false,
    opsState: {
      overview: null,
      dlqInspect: null,
      feedback: null,
      loading: false,
    },
    adminPanelModalOpen: false,
    adminPanelState: createInitialAdminPanelState(),
    adminImportsModalOpen: false,
    adminImportsState: createInitialAdminImportsState(),
    modal: null,
  };

  let importPollTimer: ReturnType<typeof setTimeout> | null = null;
  let importPollInFlight = false;
  let importPollAttempts = 0;
  let importPollConsecutiveErrors = 0;
  let importPollGeneration = 0;

  const hasActiveImportJobs = (jobs: ImportJob[]): boolean =>
    jobs.some((job) => ACTIVE_IMPORT_JOB_STATUSES.has(job.status));

  const stopImportPolling = (preserveNotice = false): void => {
    importPollGeneration += 1;
    if (importPollTimer !== null) {
      clearTimeout(importPollTimer);
      importPollTimer = null;
    }
    importPollInFlight = false;
    importPollAttempts = 0;
    importPollConsecutiveErrors = 0;
    state.importPollingActive = false;
    if (!preserveNotice) {
      state.importPollingNotice = null;
    }
  };

  const loadAdminTabData = async (tab: AdminPanelTab): Promise<void> => {
    const st = state.adminPanelState;
    st.loading = true;
    st.error = null;
    render();
    try {
      switch (tab) {
        case 'users': {
          const res = await api.listAdminUsers({
            q: st.usersSearch || undefined,
            provider: st.usersProvider || undefined,
            role: st.usersRole || undefined,
            status: st.usersStatus || undefined,
          });
          st.users = res.users;
          st.usersTotal = res.total;
          break;
        }
        case 'quotas': {
          st.quotas = await api.listAdminQuotas();
          for (const q of st.quotas) {
            st.quotaDrafts[q.workspace_id] = String(q.max_documents);
          }
          break;
        }
        case 'workspaces': {
          st.workspaces = await api.listAdminWorkspaces({
            q: st.workspacesSearch || undefined,
            status: st.workspacesStatus || undefined,
          });
          break;
        }
        case 'connections': {
          const [conns, wsList] = await Promise.all([
            api.listAdminConnections({
              type: st.connectionsType || undefined,
              workspace_id: st.connectionsWorkspaceId || undefined,
              status: st.connectionsStatus || undefined,
              scope: st.connectionsScope || undefined,
            }),
            st.workspaces.length > 0 ? Promise.resolve(st.workspaces) : api.listAdminWorkspaces(),
          ]);
          st.connections = conns;
          st.workspaces = wsList;
          break;
        }
        case 'webhooks': {
          st.webhooks = await api.listAdminWebhooks();
          break;
        }
        case 'usability': {
          const [analytics, wsList] = await Promise.all([
            api.getAdminUsabilityAnalytics({
              from: st.usabilityFrom || undefined,
              to: st.usabilityTo || undefined,
              workspace_id: st.usabilityWorkspaceId || undefined,
            }),
            st.workspaces.length > 0 ? Promise.resolve(st.workspaces) : api.listAdminWorkspaces(),
          ]);
          st.usability = analytics;
          st.workspaces = wsList;
          break;
        }
      }
    } catch (err: unknown) {
      if (err instanceof ApiError && err.isUnauthorized) {
        stopImportPolling();
        onLoggedOut();
        return;
      }
      st.error = err instanceof Error ? err.message : 'Erro ao carregar dados administrativos.';
    } finally {
      st.loading = false;
      render();
    }
  };

  const handleApiError = (err: unknown): void => {
    if (err instanceof ApiError) {
      if (err.isUnauthorized) {
        stopImportPolling();
        onLoggedOut();
        return;
      }
      if (err.isForbidden) {
        state.bannerError = {
          status: 403,
          message: 'Acesso negado (403): você não possui permissão para acessar este recurso.',
        };
      } else if (err.isNotFound) {
        state.bannerError = {
          status: 404,
          message: 'Recurso não encontrado ou indisponível (404).',
        };
      } else if (err.isConflict) {
        state.conflictNotice =
          'Conflito de versão (409): este documento foi atualizado por outra sessão. Recarregue a versão atual antes de salvar.';
      } else {
        state.bannerError = { status: err.status, message: err.message };
      }
    } else {
      state.bannerError = { status: 500, message: 'Erro inesperado ao comunicar com o servidor.' };
    }
    render();
  };

  const loadWorkspaceData = async (workspaceId: string): Promise<void> => {
    stopImportPolling();
    state.activeWorkspaceId = workspaceId;
    state.bannerError = null;
    state.conflictNotice = null;
    state.activeCollectionId = '';
    state.activeNotebookId = '';
    state.documents = [];
    state.activeDocument = null;
    state.versions = [];
    state.backlinks = null;
    state.favorites = [];
    state.recents = [];
    state.trashState = createInitialTrashModalState();
    state.previewVersion = null;
    state.isEditing = false;
    state.isCreatingDoc = false;

    try {
      const loadFavorites =
        typeof api.listFavorites === 'function'
          ? api.listFavorites(workspaceId).catch(() => [])
          : Promise.resolve([]);
      const loadRecents =
        typeof api.listRecents === 'function'
          ? api.listRecents(workspaceId, 10).catch(() => [])
          : Promise.resolve([]);
      const loadTrash =
        typeof api.listTrash === 'function'
          ? api.listTrash(workspaceId).catch(() => ({ retention_days: 30, items: [] }))
          : Promise.resolve({ retention_days: 30, items: [] });

      const [collections, notebooks, quota, favorites, recents, trashRes] = await Promise.all([
        api.listCollections(workspaceId),
        api.listNotebooks(workspaceId),
        api.getWorkspaceQuota(workspaceId).catch(() => null),
        loadFavorites,
        loadRecents,
        loadTrash,
      ]);
      state.collections = collections;
      state.notebooks = notebooks;
      state.quota = quota;
      state.favorites = favorites;
      state.recents = recents;
      state.trashState.retentionDays = trashRes.retention_days;
      state.trashState.items = trashRes.items;

      if (collections.length > 0 && collections[0]) {
        state.activeCollectionId = collections[0].id;
        const firstNb = notebooks.find((nb) => nb.collection_id === state.activeCollectionId);
        if (firstNb) {
          await selectNotebook(firstNb.id);
          return;
        }
      }
      render();
    } catch (err: unknown) {
      handleApiError(err);
    }
  };

  const selectNotebook = async (notebookId: string): Promise<void> => {
    stopImportPolling();
    state.activeNotebookId = notebookId;
    const nb = state.notebooks.find((item) => item.id === notebookId);
    if (nb) {
      state.activeCollectionId = nb.collection_id;
    }
    state.bannerError = null;
    state.conflictNotice = null;
    state.activeDocument = null;
    state.versions = [];
    state.relations = [];
    state.backlinks = null;
    state.selectedDocIds = [];
    state.previewVersion = null;
    state.isEditing = false;
    state.isCreatingDoc = false;

    try {
      state.documents = await api.listDocuments(state.activeWorkspaceId, notebookId);
      if (state.documents.length > 0 && state.documents[0]) {
        await selectDocument(state.documents[0].id);
        return;
      }
      render();
    } catch (err: unknown) {
      handleApiError(err);
    }
  };

  const selectDocument = async (documentId: string): Promise<void> => {
    state.bannerError = null;
    state.conflictNotice = null;
    state.previewVersion = null;
    state.isEditing = false;
    state.isCreatingDoc = false;

    try {
      const loadAttachments =
        typeof api.listDocumentAttachments === 'function'
          ? api.listDocumentAttachments(state.activeWorkspaceId, documentId).catch(() => [])
          : Promise.resolve([]);
      const loadBacklinks =
        typeof api.listBacklinks === 'function'
          ? api.listBacklinks(state.activeWorkspaceId, documentId).catch(() => null)
          : Promise.resolve(null);
      const loadSchedule =
        typeof api.getDocumentRecaptureSchedule === 'function'
          ? api.getDocumentRecaptureSchedule(state.activeWorkspaceId, documentId).catch(() => null)
          : Promise.resolve(null);
      const [doc, versions, relations, attachments, backlinks, schedule] = await Promise.all([
        api.getDocument(state.activeWorkspaceId, documentId),
        api.listDocumentVersions(state.activeWorkspaceId, documentId),
        api.listDocumentRelations(state.activeWorkspaceId, documentId).catch(() => []),
        loadAttachments,
        loadBacklinks,
        loadSchedule,
      ]);
      state.activeDocument = doc;
      state.versions = versions;
      state.relations = relations;
      state.attachments = attachments;
      state.backlinks = backlinks;
      state.recaptureSchedule = schedule;
      if (typeof api.listRecents === 'function') {
        api
          .listRecents(state.activeWorkspaceId, 10)
          .then((items) => {
            state.recents = items;
            render();
          })
          .catch(() => undefined);
      }
      render();
    } catch (err: unknown) {
      handleApiError(err);
    }
  };

  const triggerOriginalDownload = async (documentId: string): Promise<void> => {
    try {
      const { blob, filename } = await api.downloadDocumentOriginal(
        state.activeWorkspaceId,
        documentId,
      );
      const url = URL.createObjectURL(blob);
      const anchor = document.createElement('a');
      anchor.href = url;
      anchor.download = filename;
      document.body.appendChild(anchor);
      anchor.click();
      anchor.remove();
      URL.revokeObjectURL(url);
    } catch (err: unknown) {
      handleApiError(err);
    }
  };

  const loadOpsData = async (): Promise<void> => {
    state.opsState.loading = true;
    render();
    try {
      state.opsState.overview = await api.getOpsOverview();
    } catch (err: unknown) {
      handleApiError(err);
    } finally {
      state.opsState.loading = false;
      render();
    }
  };

  const loadAdminImportsData = async (): Promise<void> => {
    const st = state.adminImportsState;
    st.loading = true;
    st.error = null;
    render();
    try {
      const [res, wsList] = await Promise.all([
        api.listAdminImports({
          q: st.search.trim() || undefined,
          status: st.statusFilter || undefined,
          workspace_id: st.workspaceFilter || undefined,
          limit: st.limit,
          offset: st.offset,
        }),
        state.adminPanelState.workspaces.length > 0
          ? Promise.resolve(state.adminPanelState.workspaces)
          : typeof api.listAdminWorkspaces === 'function'
            ? api.listAdminWorkspaces().catch(() => [])
            : Promise.resolve([]),
      ]);
      st.imports = res.imports;
      st.total = res.total;
      if (wsList.length > 0) {
        state.adminPanelState.workspaces = wsList;
      }
    } catch (err: unknown) {
      if (err instanceof ApiError && err.isUnauthorized) {
        stopImportPolling();
        onLoggedOut();
        return;
      }
      st.error = err instanceof Error ? err.message : 'Erro ao carregar importações.';
    } finally {
      st.loading = false;
      render();
    }
  };

  const loadCredentialsData = async (): Promise<void> => {
    if (!state.activeWorkspaceId) return;
    const activeWs = state.workspaces.find((w) => w.id === state.activeWorkspaceId);
    const admin = isWorkspaceAdmin(activeWs);
    try {
      const mcpTokens = await api.listMCPTokens(state.activeWorkspaceId);
      state.credentialsState.mcpTokens = mcpTokens;
      if (admin) {
        state.credentialsState.apiKeys = await api.listAPIKeys(state.activeWorkspaceId);
      } else {
        state.credentialsState.apiKeys = [];
      }
      if (typeof api.listWebhooks === 'function') {
        state.credentialsState.webhooks = await api
          .listWebhooks(state.activeWorkspaceId)
          .catch(() => []);
      }
      render();
    } catch (err: unknown) {
      handleApiError(err);
    }
  };

  const openDiffModal = async (): Promise<void> => {
    if (!state.activeDocument || state.versions.length < 2) return;
    const sorted = [...state.versions].sort((a, b) => a.version_number - b.version_number);
    const prevVer = sorted[sorted.length - 2]?.version_number ?? 1;
    const latestVer = sorted[sorted.length - 1]?.version_number ?? 2;
    state.diffFromVersion = prevVer;
    state.diffToVersion = latestVer;
    state.diffModalOpen = true;
    state.diffResult = null;
    render();
    try {
      state.diffResult = await api.diffDocumentVersions(
        state.activeWorkspaceId,
        state.activeDocument.id,
        prevVer,
        latestVer,
      );
      render();
    } catch (err: unknown) {
      handleApiError(err);
    }
  };

  const executeRestoreVersion = async (versionNumber: number): Promise<void> => {
    if (!state.activeDocument) return;
    try {
      const res = await api.restoreDocumentVersion(
        state.activeWorkspaceId,
        state.activeDocument.id,
        versionNumber,
      );
      state.diffModalOpen = false;
      state.previewVersion = null;
      state.activeDocument = res.document;
      if (state.activeNotebookId) {
        state.documents = await api.listDocuments(state.activeWorkspaceId, state.activeNotebookId);
      }
      state.versions = await api.listDocumentVersions(state.activeWorkspaceId, res.document.id);
      render();
    } catch (err: unknown) {
      handleApiError(err);
    }
  };

  const loadVersionPreview = async (versionNumber: number): Promise<void> => {
    if (!state.activeDocument) return;
    try {
      state.previewVersion = await api.getDocumentVersion(
        state.activeWorkspaceId,
        state.activeDocument.id,
        versionNumber,
      );
      state.isEditing = false;
      render();
    } catch (err: unknown) {
      handleApiError(err);
    }
  };

  const openNoteByReference = async (documentId: string, notebookId: string): Promise<void> => {
    if (notebookId && notebookId !== state.activeNotebookId) {
      state.activeNotebookId = notebookId;
      const nb = state.notebooks.find((n) => n.id === notebookId);
      if (nb) {
        state.activeCollectionId = nb.collection_id;
      }
      state.documents = await api.listDocuments(state.activeWorkspaceId, notebookId);
    }
    await selectDocument(documentId);
  };

  const refreshTrash = async (): Promise<void> => {
    if (typeof api.listTrash !== 'function' || !state.activeWorkspaceId) {
      return;
    }
    state.trashState.loading = true;
    state.trashState.error = null;
    render();
    try {
      const res = await api.listTrash(state.activeWorkspaceId);
      state.trashState.retentionDays = res.retention_days;
      state.trashState.items = res.items;
    } catch (err: unknown) {
      state.trashState.error = err instanceof Error ? err.message : 'Erro ao carregar Lixeira.';
    } finally {
      state.trashState.loading = false;
      render();
    }
  };

  const openTrashModal = async (): Promise<void> => {
    state.trashModalOpen = true;
    state.trashState.confirmPurgeDocId = null;
    await refreshTrash();
  };

  const toggleFavoriteDocument = async (doc: DocumentItem): Promise<void> => {
    if (!state.activeWorkspaceId) return;
    const isFav = state.favorites.some((f) => f.document_id === doc.id);
    try {
      if (isFav && typeof api.removeFavorite === 'function') {
        await api.removeFavorite(state.activeWorkspaceId, doc.id);
        state.favorites = state.favorites.filter((f) => f.document_id !== doc.id);
      } else if (!isFav && typeof api.addFavorite === 'function') {
        await api.addFavorite(state.activeWorkspaceId, doc.id);
        if (typeof api.listFavorites === 'function') {
          state.favorites = await api.listFavorites(state.activeWorkspaceId);
        } else {
          state.favorites = [
            {
              document_id: doc.id,
              notebook_id: doc.notebook_id,
              title: doc.title,
              updated_at: doc.updated_at ?? '',
              favorited_at: new Date().toISOString(),
            },
            ...state.favorites,
          ];
        }
      }
      render();
    } catch (err: unknown) {
      handleApiError(err);
    }
  };

  const openCommandPalette = (): void => {
    const activeEl = document.activeElement;
    state.commandPaletteState = createInitialCommandPaletteState();
    state.commandPaletteState.previousFocusEl = activeEl instanceof HTMLElement ? activeEl : null;
    state.commandPaletteOpen = true;
    render();
  };

  const onKeyDown = (event: KeyboardEvent): void => {
    if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'k') {
      event.preventDefault();
      if (state.commandPaletteOpen) {
        const prev = state.commandPaletteState.previousFocusEl;
        state.commandPaletteOpen = false;
        state.commandPaletteState.previousFocusEl = null;
        render();
        if (prev && typeof prev.focus === 'function') {
          prev.focus();
        }
      } else {
        openCommandPalette();
      }
    } else if (
      event.key === 'Escape' &&
      (state.commandPaletteOpen ||
        state.trashModalOpen ||
        state.userContextMenuOpen ||
        state.profileModalOpen ||
        state.workspacesModalOpen ||
        state.wikiModalOpen ||
        state.searchOpen ||
        state.importModalOpen ||
        state.diffModalOpen ||
        state.templatesModalMode !== null ||
        state.credentialsModalOpen ||
        state.adminPanelModalOpen ||
        state.adminImportsModalOpen ||
        state.opsModalOpen ||
        state.modal)
    ) {
      const prevFocus = state.commandPaletteOpen ? state.commandPaletteState.previousFocusEl : null;
      state.commandPaletteOpen = false;
      state.commandPaletteState.previousFocusEl = null;
      state.trashModalOpen = false;
      state.trashState.confirmPurgeDocId = null;
      state.userContextMenuOpen = false;
      state.profileModalOpen = false;
      state.workspacesModalOpen = false;
      state.wikiModalOpen = false;
      state.searchOpen = false;
      if (state.importModalOpen) {
        stopImportPolling();
      }
      state.importModalOpen = false;
      state.diffModalOpen = false;
      state.templatesModalMode = null;
      state.credentialsModalOpen = false;
      state.opsModalOpen = false;
      state.adminPanelModalOpen = false;
      state.adminImportsModalOpen = false;
      state.adminImportsState.cancelTarget = null;
      state.adminImportsState.deleteTarget = null;
      state.modal = null;
      render();
      if (prevFocus && typeof prevFocus.focus === 'function') {
        prevFocus.focus();
      }
    }
  };
  window.addEventListener('keydown', onKeyDown);

  const onDocumentClick = (event: MouseEvent): void => {
    if (!state.userContextMenuOpen) return;
    const target = event.target as Node | null;
    if (!target) return;
    const menuEl = container.querySelector('[data-testid="user-context-menu"]');
    const triggerEl = container.querySelector('[data-testid="sidebar-user-trigger"]');
    if (menuEl?.contains(target) || triggerEl?.contains(target)) {
      return;
    }
    state.userContextMenuOpen = false;
    render();
  };
  document.addEventListener('click', onDocumentClick);

  const render = (): void => {
    container.replaceChildren();
    const layout = document.createElement('div');
    layout.className = 'binder-layout';

    layout.appendChild(buildSidebar());
    layout.appendChild(buildMainColumn());
    layout.appendChild(buildInspector());

    container.appendChild(layout);

    if (state.commandPaletteOpen) {
      const activeNb = state.notebooks.find((n) => n.id === state.activeNotebookId);
      const canCreate = Boolean(activeNb && canEditResource(activeNb.effective_access));
      container.appendChild(
        buildCommandPaletteModal({
          state: state.commandPaletteState,
          user: state.user,
          theme: state.theme,
          workspaces: state.workspaces,
          activeWorkspaceId: state.activeWorkspaceId,
          documents: state.documents,
          favorites: state.favorites,
          recents: state.recents,
          canCreateNote: canCreate,
          onOpenNote: (docId, nbId) => {
            void openNoteByReference(docId, nbId);
          },
          onSwitchWorkspace: (wsId) => {
            void loadWorkspaceData(wsId);
          },
          onCreateNote: () => {
            state.isCreatingDoc = true;
            state.isEditing = false;
            state.previewVersion = null;
            state.newDocInitialTitle = '';
            state.newDocInitialContent = '';
            render();
          },
          onOpenTrash: () => {
            void openTrashModal();
          },
          onOpenSearch: () => {
            state.searchOpen = true;
            render();
          },
          onOpenImports: () => {
            void openImportModal();
          },
          onOpenCredentials: () => {
            state.credentialsModalOpen = true;
            void loadCredentialsData();
          },
          onOpenWorkspaces: () => {
            state.workspacesModalOpen = true;
            render();
          },
          onOpenWiki: () => {
            state.wikiModalOpen = true;
            render();
          },
          onOpenProfile: () => {
            state.profileModalOpen = true;
            render();
          },
          onOpenOps: () => {
            state.opsModalOpen = true;
            void loadOpsData();
          },
          onOpenAdminPanel: () => {
            state.adminPanelModalOpen = true;
            void loadAdminTabData(state.adminPanelState.activeTab);
          },
          onToggleTheme: () => {
            state.theme = toggleTheme();
            render();
          },
          onSearchRemote: (query) => {
            if (typeof api.searchDocuments !== 'function' || !state.activeWorkspaceId) {
              return;
            }
            state.commandPaletteState.searching = true;
            api
              .searchDocuments(state.activeWorkspaceId, {
                query,
                mode: 'hybrid',
                limit: 8,
              })
              .then((res) => {
                if (state.commandPaletteState.query.trim() === query) {
                  state.commandPaletteState.remoteHits = res.items;
                  state.commandPaletteState.searching = false;
                  if (state.commandPaletteOpen) {
                    render();
                  }
                }
              })
              .catch(() => {
                state.commandPaletteState.searching = false;
              });
          },
          onClose: () => {
            state.commandPaletteOpen = false;
            render();
          },
        }),
      );
    }
    if (state.trashModalOpen) {
      container.appendChild(
        buildTrashModal({
          state: state.trashState,
          onRestore: async (item: TrashDocument) => {
            if (typeof api.restoreTrashDocument !== 'function') return;
            state.trashState.error = null;
            try {
              const restored = await api.restoreTrashDocument(
                state.activeWorkspaceId,
                item.document_id,
              );
              state.trashState.items = state.trashState.items.filter(
                (t) => t.document_id !== item.document_id,
              );
              state.trashModalOpen = false;
              state.quota = await api
                .getWorkspaceQuota(state.activeWorkspaceId)
                .catch(() => state.quota);
              await openNoteByReference(restored.id, restored.notebook_id);
            } catch (err: unknown) {
              state.trashState.error =
                err instanceof Error ? err.message : 'Não foi possível restaurar o documento.';
              render();
            }
          },
          onPurge: async (item: TrashDocument) => {
            if (typeof api.purgeTrashDocument !== 'function') return;
            state.trashState.error = null;
            try {
              await api.purgeTrashDocument(state.activeWorkspaceId, item.document_id);
              state.trashState.items = state.trashState.items.filter(
                (t) => t.document_id !== item.document_id,
              );
              state.trashState.confirmPurgeDocId = null;
              render();
            } catch (err: unknown) {
              state.trashState.error =
                err instanceof Error
                  ? err.message
                  : 'Não foi possível excluir permanentemente o documento.';
              render();
            }
          },
          onRefresh: refreshTrash,
          onClose: () => {
            state.trashModalOpen = false;
            state.trashState.confirmPurgeDocId = null;
            render();
          },
          onRender: render,
        }),
      );
    }
    if (state.exportModalOpen) {
      const activeWs = state.workspaces.find((w) => w.id === state.activeWorkspaceId);
      container.appendChild(
        buildExportModal({
          state: state.exportState,
          activeDocument: state.activeDocument,
          documents: state.documents,
          notebooks: state.notebooks,
          workspaceName: activeWs?.name ?? '',
          onExport: async (payload: ExportDocumentsInput) => {
            if (typeof api.exportDocuments !== 'function') return;
            state.exportState.loading = true;
            state.exportState.error = null;
            state.exportState.successMessage = null;
            render();
            try {
              const result = await api.exportDocuments(state.activeWorkspaceId, payload);
              const blobUrl = URL.createObjectURL(result.blob);
              const anchor = document.createElement('a');
              anchor.href = blobUrl;
              anchor.download = result.filename;
              document.body.appendChild(anchor);
              anchor.click();
              anchor.remove();
              URL.revokeObjectURL(blobUrl);
              state.exportState.successMessage = `Arquivo "${result.filename}" gerado com sucesso.`;
            } catch (err: unknown) {
              state.exportState.error =
                err instanceof Error ? err.message : 'Não foi possível concluir a exportação.';
            } finally {
              state.exportState.loading = false;
              render();
            }
          },
          onPrintCurrent: () => {
            state.exportModalOpen = false;
            render();
            window.print();
          },
          onClose: () => {
            state.exportModalOpen = false;
            render();
          },
          onRender: render,
        }),
      );
    }
    if (state.shareModalOpen && state.activeDocument) {
      const targetDoc = state.activeDocument;
      const canManageShare = canEditResource(targetDoc.effective_access);
      container.appendChild(
        buildShareModal({
          state: state.shareState,
          documentTitle: targetDoc.title,
          canManage: canManageShare,
          onCreate: async (payload) => {
            if (typeof api.createShareLink !== 'function') return;
            state.shareState.creating = true;
            state.shareState.error = null;
            state.shareState.copiedFeedback = false;
            render();
            try {
              const created = await api.createShareLink(
                state.activeWorkspaceId,
                targetDoc.id,
                payload,
              );
              state.shareState.newlyCreated = created;
              state.shareState.labelInput = '';
              state.shareState.links = [created.share_link, ...state.shareState.links];
            } catch (err: unknown) {
              state.shareState.error =
                err instanceof Error ? err.message : 'Não foi possível criar o link público.';
            } finally {
              state.shareState.creating = false;
              render();
            }
          },
          onRevoke: async (linkId) => {
            if (typeof api.revokeShareLink !== 'function') return;
            state.shareState.revokingId = linkId;
            state.shareState.error = null;
            render();
            try {
              await api.revokeShareLink(state.activeWorkspaceId, targetDoc.id, linkId);
              const revokedAt = new Date().toISOString();
              state.shareState.links = state.shareState.links.map((item) =>
                item.id === linkId ? { ...item, is_active: false, revoked_at: revokedAt } : item,
              );
            } catch (err: unknown) {
              state.shareState.error =
                err instanceof Error ? err.message : 'Não foi possível revogar o link.';
            } finally {
              state.shareState.revokingId = null;
              render();
            }
          },
          onClose: () => {
            state.shareModalOpen = false;
            state.shareState.newlyCreated = null;
            render();
          },
          onRender: render,
        }),
      );
    }
    if (state.searchOpen) {
      container.appendChild(buildSearchModal());
    }
    if (state.importModalOpen) {
      container.appendChild(buildImportModal());
    }
    if (state.diffModalOpen) {
      container.appendChild(buildDiffModal());
    }
    if (state.templatesModalMode) {
      const activeWs = state.workspaces.find((w) => w.id === state.activeWorkspaceId);
      container.appendChild(
        buildTemplatesModal({
          templates: state.templates,
          mode: state.templatesModalMode,
          initialName: state.templateDraftName,
          initialContent: state.templateDraftContent,
          isWorkspaceSuspended: activeWs?.status === 'suspended',
          onSelectTemplate: (tpl) => {
            state.templatesModalMode = null;
            state.newDocInitialTitle = tpl.name;
            state.newDocInitialContent = applyTemplatePlaceholders(tpl.content, tpl.name);
            state.isCreatingDoc = true;
            state.isEditing = false;
            state.previewVersion = null;
            render();
          },
          onCreateTemplate: async (payload) => {
            try {
              await api.createTemplate(state.activeWorkspaceId, payload);
              state.templates = await api.listTemplates(state.activeWorkspaceId);
              state.templatesModalMode = null;
              render();
            } catch (err: unknown) {
              handleApiError(err);
            }
          },
          onDeleteTemplate: async (templateId) => {
            try {
              await api.deleteTemplate(state.activeWorkspaceId, templateId);
              state.templates = await api.listTemplates(state.activeWorkspaceId);
              render();
            } catch (err: unknown) {
              handleApiError(err);
            }
          },
          onClose: () => {
            state.templatesModalMode = null;
            render();
          },
        }),
      );
    }
    if (state.credentialsModalOpen) {
      const activeWs = state.workspaces.find((w) => w.id === state.activeWorkspaceId);
      container.appendChild(
        buildCredentialsModal({
          api,
          workspace: activeWs,
          collections: state.collections,
          notebooks: state.notebooks,
          state: state.credentialsState,
          onClose: () => {
            state.credentialsModalOpen = false;
            render();
          },
          onRefresh: loadCredentialsData,
          onError: handleApiError,
          onRender: render,
        }),
      );
    }
    if (state.opsModalOpen) {
      container.appendChild(
        buildOpsModal({
          api,
          state: state.opsState,
          onClose: () => {
            state.opsModalOpen = false;
            render();
          },
          onRefresh: loadOpsData,
          onError: handleApiError,
          onRender: render,
        }),
      );
    }
    if (state.adminPanelModalOpen) {
      container.appendChild(
        buildAdminPanelModal({
          api,
          currentUserId: state.user.id,
          state: state.adminPanelState,
          onClose: () => {
            const shouldReloadQuota = state.adminPanelState.quotasModified;
            state.adminPanelModalOpen = false;
            state.adminPanelState.quotasModified = false;
            state.adminPanelState.oneTimeSecret = null;
            render();
            if (shouldReloadQuota && state.activeWorkspaceId) {
              void api
                .getWorkspaceQuota(state.activeWorkspaceId)
                .then((q) => {
                  state.quota = q;
                  render();
                })
                .catch(() => {});
            }
          },
          onOpenImports: () => {
            state.adminPanelModalOpen = false;
            state.adminImportsState.feedback = null;
            state.adminImportsState.error = null;
            state.adminImportsState.cancelTarget = null;
            state.adminImportsState.deleteTarget = null;
            state.adminImportsState.deleteAlsoDocument = false;
            state.adminImportsModalOpen = true;
            void loadAdminImportsData();
          },
          onOpenOps: () => {
            state.adminPanelModalOpen = false;
            state.opsState.feedback = null;
            state.opsState.dlqInspect = null;
            state.opsModalOpen = true;
            void loadOpsData();
          },
          onLoadTab: loadAdminTabData,
          onRender: render,
        }),
      );
    }
    if (state.adminImportsModalOpen) {
      container.appendChild(
        buildAdminImportsModal({
          api,
          state: state.adminImportsState,
          workspaces: state.adminPanelState.workspaces,
          onClose: () => {
            const shouldReloadDocs = state.adminImportsState.documentsModified;
            state.adminImportsModalOpen = false;
            state.adminImportsState.documentsModified = false;
            state.adminImportsState.cancelTarget = null;
            state.adminImportsState.deleteTarget = null;
            state.adminImportsState.deleteAlsoDocument = false;
            render();
            if (shouldReloadDocs && state.activeWorkspaceId) {
              void (async () => {
                try {
                  const quota = await api
                    .getWorkspaceQuota(state.activeWorkspaceId)
                    .catch(() => state.quota);
                  state.quota = quota;
                  if (state.activeNotebookId) {
                    state.documents = await api.listDocuments(
                      state.activeWorkspaceId,
                      state.activeNotebookId,
                    );
                    if (
                      state.activeDocument &&
                      !state.documents.some((d) => d.id === state.activeDocument?.id)
                    ) {
                      state.activeDocument = state.documents[0] ?? null;
                    }
                  }
                  render();
                } catch {
                  // Mantém o estado atual caso a atualização em segundo plano falhe.
                }
              })();
            }
          },
          onReload: loadAdminImportsData,
          onRender: render,
        }),
      );
    }
    if (state.profileModalOpen) {
      container.appendChild(
        buildProfileModal({
          api,
          user: state.user,
          state: state.profileState,
          onUserUpdated: (updatedProfile) => {
            state.user = {
              ...state.user,
              name: updatedProfile.name,
              avatar_url: updatedProfile.avatar_url,
              contact_email: updatedProfile.contact_email,
              job_title: updatedProfile.job_title,
              bio: updatedProfile.bio,
              auth_provider: updatedProfile.auth_provider ?? state.user.auth_provider,
              platform_role: updatedProfile.platform_role ?? state.user.platform_role,
            };
            render();
          },
          onClose: () => {
            state.profileModalOpen = false;
            render();
          },
          onRender: render,
        }),
      );
    }
    if (state.workspacesModalOpen) {
      container.appendChild(
        buildWorkspacesModal({
          api,
          workspaces: state.workspaces,
          activeWorkspaceId: state.activeWorkspaceId,
          state: state.workspacesState,
          onWorkspacesChanged: async (changeOpts) => {
            state.workspaces = await api.listWorkspaces();
            if (changeOpts?.selectWorkspaceId) {
              await loadWorkspaceData(changeOpts.selectWorkspaceId);
              return;
            }
            if (
              changeOpts?.deletedWorkspaceId &&
              changeOpts.deletedWorkspaceId === state.activeWorkspaceId
            ) {
              const fallback = state.workspaces[0];
              if (fallback) {
                await loadWorkspaceData(fallback.id);
                return;
              }
            }
            render();
          },
          onClose: () => {
            state.workspacesModalOpen = false;
            state.workspacesState.confirmDeleteWorkspace = null;
            state.workspacesState.editingWorkspaceId = null;
            render();
          },
          onRender: render,
        }),
      );
    }
    if (state.wikiModalOpen) {
      container.appendChild(
        buildWikiModal({
          state: state.wikiState,
          onClose: () => {
            state.wikiModalOpen = false;
            render();
          },
          onRender: render,
        }),
      );
    }
    if (state.modal) {
      container.appendChild(buildActionModal(state.modal));
    }
  };

  const buildSidebar = (): HTMLElement => {
    const sidebar = document.createElement('aside');
    sidebar.className = `sidebar${state.sidebarCollapsed ? ' collapsed' : ''}`;

    const header = document.createElement('div');
    header.className = 'sidebar-header';
    const brand = document.createElement('div');
    brand.className = 'brand-row';
    const publicConfig = getCachedPublicConfig();
    const mark = document.createElement('img');
    const customLogo =
      state.theme === 'dark'
        ? publicConfig.logo_dark_url || publicConfig.logo_light_url
        : publicConfig.logo_light_url || publicConfig.logo_dark_url;
    mark.src =
      customLogo ||
      (state.theme === 'dark' ? '/images/osknow-mark-dark.svg' : '/images/osknow-mark.svg');
    mark.alt = publicConfig.app_name || 'OSKnow';
    const title = document.createElement('span');
    title.textContent = publicConfig.app_name || 'OSKnow';
    brand.append(mark, title);
    header.appendChild(brand);
    sidebar.appendChild(header);

    const wsBox = document.createElement('div');
    wsBox.className = 'workspace-box';
    const wsHeader = document.createElement('div');
    wsHeader.className = 'workspace-box-header';
    const wsLabel = document.createElement('span');
    wsLabel.textContent = 'Workspace';
    const newWsBtn = document.createElement('button');
    newWsBtn.type = 'button';
    newWsBtn.className = 'btn btn-ghost btn-sm';
    newWsBtn.textContent = '+ Novo';
    newWsBtn.addEventListener('click', () => {
      state.modal = { kind: 'workspace' };
      render();
    });
    wsHeader.append(wsLabel, newWsBtn);

    const wsSelect = document.createElement('select');
    wsSelect.className = 'select';
    wsSelect.setAttribute('aria-label', 'Selecionar Workspace');
    for (const ws of state.workspaces) {
      const opt = document.createElement('option');
      opt.value = ws.id;
      opt.textContent = ws.name;
      opt.selected = ws.id === state.activeWorkspaceId;
      wsSelect.appendChild(opt);
    }
    wsSelect.addEventListener('change', () => {
      void loadWorkspaceData(wsSelect.value);
    });
    wsBox.append(wsHeader, wsSelect);
    sidebar.appendChild(wsBox);

    const scroll = document.createElement('div');
    scroll.className = 'sidebar-scroll';

    // Seção Favoritos
    const favSection = document.createElement('div');
    favSection.className = 'sidebar-quick-section';
    favSection.setAttribute('data-testid', 'sidebar-favorites-section');
    const favHeader = document.createElement('div');
    favHeader.className = 'section-header';
    const favTitle = document.createElement('span');
    favTitle.textContent = `★ Favoritos (${state.favorites.length})`;
    favHeader.appendChild(favTitle);
    favSection.appendChild(favHeader);

    if (state.favorites.length === 0) {
      const noFav = document.createElement('p');
      noFav.className = 'sidebar-quick-empty';
      noFav.textContent = 'Nenhuma nota favoritada.';
      favSection.appendChild(noFav);
    } else {
      for (const fav of state.favorites) {
        const favBtn = document.createElement('button');
        favBtn.type = 'button';
        favBtn.className = `tree-item sidebar-quick-item${state.activeDocument?.id === fav.document_id ? ' active' : ''}`;
        favBtn.setAttribute('data-testid', `sidebar-favorite-${fav.document_id}`);
        favBtn.textContent = fav.title;
        favBtn.addEventListener('click', () => {
          void openNoteByReference(fav.document_id, fav.notebook_id);
        });
        favSection.appendChild(favBtn);
      }
    }
    scroll.appendChild(favSection);

    // Seção Recentes
    const recSection = document.createElement('div');
    recSection.className = 'sidebar-quick-section';
    recSection.setAttribute('data-testid', 'sidebar-recents-section');
    const recHeader = document.createElement('div');
    recHeader.className = 'section-header';
    const recTitle = document.createElement('span');
    recTitle.textContent = 'Recentes';
    recHeader.appendChild(recTitle);
    recSection.appendChild(recHeader);

    if (state.recents.length === 0) {
      const noRec = document.createElement('p');
      noRec.className = 'sidebar-quick-empty';
      noRec.textContent = 'Nenhum acesso recente.';
      recSection.appendChild(noRec);
    } else {
      for (const rec of state.recents.slice(0, 10)) {
        const recBtn = document.createElement('button');
        recBtn.type = 'button';
        recBtn.className = `tree-item sidebar-quick-item${state.activeDocument?.id === rec.document_id ? ' active' : ''}`;
        recBtn.setAttribute('data-testid', `sidebar-recent-${rec.document_id}`);
        recBtn.textContent = rec.title;
        recBtn.addEventListener('click', () => {
          void openNoteByReference(rec.document_id, rec.notebook_id);
        });
        recSection.appendChild(recBtn);
      }
    }
    scroll.appendChild(recSection);

    // Atalho Lixeira (30 dias)
    const trashSection = document.createElement('div');
    trashSection.className = 'sidebar-quick-section';
    const trashBtn = document.createElement('button');
    trashBtn.type = 'button';
    trashBtn.className = 'tree-item sidebar-trash-btn';
    trashBtn.setAttribute('data-testid', 'sidebar-trash-btn');
    trashBtn.textContent = `Lixeira (${state.trashState.items.length})`;
    trashBtn.addEventListener('click', () => {
      void openTrashModal();
    });
    trashSection.appendChild(trashBtn);
    scroll.appendChild(trashSection);

    const colHeader = document.createElement('div');
    colHeader.className = 'section-header';
    const colTitle = document.createElement('span');
    colTitle.textContent = 'Coleções & Cadernos';
    const addColBtn = document.createElement('button');
    addColBtn.type = 'button';
    addColBtn.className = 'btn btn-ghost btn-sm';
    addColBtn.textContent = '+ Coleção';
    addColBtn.addEventListener('click', () => {
      state.modal = { kind: 'collection' };
      render();
    });
    colHeader.append(colTitle, addColBtn);
    scroll.appendChild(colHeader);

    if (state.collections.length === 0) {
      const noCol = document.createElement('p');
      noCol.style.fontSize = '0.8rem';
      noCol.style.color = 'var(--text-secondary)';
      noCol.style.padding = '0.4rem';
      noCol.textContent = 'Nenhuma coleção visível neste workspace.';
      scroll.appendChild(noCol);
    }

    for (const col of state.collections) {
      const colRow = document.createElement('div');
      colRow.className = `tree-item${col.id === state.activeCollectionId ? ' active' : ''}`;

      const colLabel = document.createElement('span');
      colLabel.className = 'tree-item-label';
      colLabel.textContent = col.name;
      colRow.addEventListener('click', () => {
        state.activeCollectionId = col.id;
        render();
      });
      colRow.appendChild(colLabel);

      if (canEditResource(col.effective_access)) {
        const actions = document.createElement('span');
        actions.style.display = 'inline-flex';
        actions.style.gap = '2px';

        const addNbBtn = document.createElement('button');
        addNbBtn.type = 'button';
        addNbBtn.className = 'btn btn-ghost btn-sm';
        addNbBtn.title = 'Novo Caderno';
        addNbBtn.textContent = '+';
        addNbBtn.addEventListener('click', (e) => {
          e.stopPropagation();
          state.modal = { kind: 'notebook', collectionId: col.id };
          render();
        });

        const editColBtn = document.createElement('button');
        editColBtn.type = 'button';
        editColBtn.className = 'btn btn-ghost btn-sm';
        editColBtn.title = 'Editar Coleção';
        editColBtn.textContent = '✎';
        editColBtn.addEventListener('click', (e) => {
          e.stopPropagation();
          state.modal = { kind: 'collection', editing: col };
          render();
        });

        const delColBtn = document.createElement('button');
        delColBtn.type = 'button';
        delColBtn.className = 'btn btn-ghost btn-sm';
        delColBtn.title = 'Excluir Coleção';
        delColBtn.textContent = '×';
        delColBtn.addEventListener('click', (e) => {
          e.stopPropagation();
          const childCount = state.notebooks.filter((n) => n.collection_id === col.id).length;
          state.modal = {
            kind: 'confirm-delete-collection',
            collection: col,
            notebookCount: childCount,
          };
          render();
        });

        actions.append(addNbBtn, editColBtn, delColBtn);
        colRow.appendChild(actions);
      }

      scroll.appendChild(colRow);

      const childNotebooks = state.notebooks.filter((nb) => nb.collection_id === col.id);
      if (childNotebooks.length > 0) {
        const nbContainer = document.createElement('div');
        nbContainer.className = 'tree-children';
        for (const nb of childNotebooks) {
          const nbRow = document.createElement('div');
          nbRow.className = `tree-item${nb.id === state.activeNotebookId ? ' active' : ''}`;
          const nbLabel = document.createElement('span');
          nbLabel.className = 'tree-item-label';
          nbLabel.textContent = nb.name;
          nbRow.addEventListener('click', () => {
            void selectNotebook(nb.id);
          });
          nbRow.appendChild(nbLabel);

          if (canEditResource(nb.effective_access)) {
            const editNbBtn = document.createElement('button');
            editNbBtn.type = 'button';
            editNbBtn.className = 'btn btn-ghost btn-sm';
            editNbBtn.title = 'Editar Caderno';
            editNbBtn.textContent = '✎';
            editNbBtn.addEventListener('click', (e) => {
              e.stopPropagation();
              state.modal = { kind: 'notebook', collectionId: col.id, editing: nb };
              render();
            });
            nbRow.appendChild(editNbBtn);
          }

          nbContainer.appendChild(nbRow);
        }
        scroll.appendChild(nbContainer);
      }
    }

    sidebar.appendChild(scroll);

    if (state.quota) {
      const q = state.quota;
      const pct = Math.min(100, Math.round(Math.max(q.storage_percent, q.documents_percent)));
      const meter = document.createElement('div');
      meter.className = 'quota-meter';
      meter.setAttribute('data-testid', 'sidebar-quota-meter');

      const labelRow = document.createElement('div');
      labelRow.style.display = 'flex';
      labelRow.style.justifyContent = 'space-between';
      const lbl = document.createElement('span');
      lbl.textContent = `Uso do Workspace (${pct}%)`;
      const docsInfo = document.createElement('span');
      docsInfo.className = 'mono';
      docsInfo.textContent = `${q.documents_count}/${q.documents_limit} docs`;
      labelRow.append(lbl, docsInfo);

      const track = document.createElement('div');
      track.className = 'quota-bar-track';
      const fill = document.createElement('div');
      fill.className = `quota-bar-fill${q.blocked_100 ? ' danger' : q.alert_80 ? ' warning' : ''}`;
      fill.style.width = `${pct}%`;
      track.appendChild(fill);

      meter.append(labelRow, track);
      sidebar.appendChild(meter);
    }

    const footer = document.createElement('div');
    footer.className = 'sidebar-footer';

    if (state.userContextMenuOpen) {
      footer.appendChild(
        buildUserContextMenu({
          user: state.user,
          onEditUser: () => {
            state.profileState = createInitialProfileModalState(state.user);
            state.profileModalOpen = true;
            render();
            void api
              .getProfile()
              .then((profile) => {
                state.user = {
                  ...state.user,
                  name: profile.name,
                  avatar_url: profile.avatar_url,
                  contact_email: profile.contact_email,
                  job_title: profile.job_title,
                  bio: profile.bio,
                  auth_provider: profile.auth_provider ?? state.user.auth_provider,
                  platform_role: profile.platform_role ?? state.user.platform_role,
                };
                if (state.profileModalOpen) {
                  hydrateProfileState(state.profileState, profile);
                  render();
                }
              })
              .catch(() => {});
          },
          onEditWorkspaces: () => {
            state.workspacesState = createInitialWorkspacesModalState();
            state.workspacesModalOpen = true;
            render();
          },
          onOpenIntegrations: () => {
            const activeWs = state.workspaces.find((w) => w.id === state.activeWorkspaceId);
            state.credentialsState.activeTab = isWorkspaceAdmin(activeWs)
              ? 'api-keys'
              : 'mcp-tokens';
            state.credentialsState.oneTimeSecret = null;
            state.credentialsModalOpen = true;
            render();
            void loadCredentialsData();
          },
          onOpenObservability: () => {
            state.opsState.feedback = null;
            state.opsState.dlqInspect = null;
            state.opsModalOpen = true;
            void loadOpsData();
          },
          onOpenAdminPanel: () => {
            state.adminPanelState.feedback = null;
            state.adminPanelState.error = null;
            state.adminPanelModalOpen = true;
            render();
            void loadAdminTabData(state.adminPanelState.activeTab);
          },
          onOpenHelp: () => {
            state.wikiState = createInitialWikiModalState();
            state.wikiModalOpen = true;
            render();
          },
          onClose: () => {
            state.userContextMenuOpen = false;
            render();
          },
        }),
      );
    }

    const userTrigger = document.createElement('button');
    userTrigger.type = 'button';
    userTrigger.className = 'sidebar-user-trigger';
    userTrigger.setAttribute('data-testid', 'sidebar-user-trigger');
    userTrigger.setAttribute('aria-haspopup', 'menu');
    userTrigger.setAttribute('aria-expanded', String(state.userContextMenuOpen));
    userTrigger.addEventListener('click', (e) => {
      e.stopPropagation();
      state.userContextMenuOpen = !state.userContextMenuOpen;
      render();
    });

    const avatarEl = document.createElement('span');
    avatarEl.className = 'sidebar-user-avatar';
    if (state.user.avatar_url) {
      const img = document.createElement('img');
      img.src = state.user.avatar_url;
      img.alt = state.user.name || state.user.email;
      avatarEl.appendChild(img);
    } else {
      avatarEl.textContent = getUserInitials(state.user.name, state.user.email);
    }

    const userMeta = document.createElement('span');
    userMeta.className = 'sidebar-user-meta';

    const userLabel = document.createElement('span');
    userLabel.className = 'sidebar-user-name';
    userLabel.textContent = state.user.name || state.user.email;

    const isAdmin = isPlatformAdmin(state.user);
    const roleBadge = document.createElement('span');
    roleBadge.className = isAdmin ? 'badge badge-admin' : 'badge badge-user';
    roleBadge.setAttribute('data-testid', 'sidebar-user-role-badge');
    roleBadge.textContent = isAdmin ? 'Administrador' : 'Usuário';

    userMeta.append(userLabel, roleBadge);
    userTrigger.append(avatarEl, userMeta);

    const logoutBtn = document.createElement('button');
    logoutBtn.type = 'button';
    logoutBtn.className = 'btn btn-ghost btn-sm sidebar-logout-btn';
    logoutBtn.setAttribute('data-testid', 'sidebar-logout-btn');
    logoutBtn.textContent = 'Sair';
    logoutBtn.addEventListener('click', async () => {
      try {
        await api.logout();
      } finally {
        stopImportPolling();
        onLoggedOut();
      }
    });
    footer.append(userTrigger, logoutBtn);
    sidebar.appendChild(footer);

    return sidebar;
  };

  const buildMainColumn = (): HTMLElement => {
    const main = document.createElement('main');
    main.className = 'main-column';

    const topbar = document.createElement('header');
    topbar.className = 'topbar';

    const left = document.createElement('div');
    left.className = 'topbar-left';

    const toggleSidebarBtn = document.createElement('button');
    toggleSidebarBtn.type = 'button';
    toggleSidebarBtn.className = 'btn btn-ghost btn-sm';
    toggleSidebarBtn.textContent = state.sidebarCollapsed ? '☰ Abrir' : '☰';
    toggleSidebarBtn.title = 'Alternar barra lateral';
    toggleSidebarBtn.addEventListener('click', () => {
      state.sidebarCollapsed = !state.sidebarCollapsed;
      saveCollapseState({
        sidebarCollapsed: state.sidebarCollapsed,
        inspectorCollapsed: state.inspectorCollapsed,
      });
      render();
    });

    const activeWs = state.workspaces.find((w) => w.id === state.activeWorkspaceId);
    const activeCol = state.collections.find((c) => c.id === state.activeCollectionId);
    const activeNb = state.notebooks.find((n) => n.id === state.activeNotebookId);

    const breadcrumb = document.createElement('div');
    breadcrumb.className = 'breadcrumb';
    const parts = [activeWs?.name ?? 'Workspace'];
    if (activeCol) parts.push(activeCol.name);
    if (activeNb) parts.push(activeNb.name);
    breadcrumb.textContent = parts.join(' / ');

    left.append(toggleSidebarBtn, breadcrumb);

    const right = document.createElement('div');
    right.className = 'topbar-right';

    const paletteBtn = document.createElement('button');
    paletteBtn.type = 'button';
    paletteBtn.className = 'btn btn-ghost btn-sm';
    paletteBtn.setAttribute('data-testid', 'open-command-palette-btn');
    paletteBtn.title = 'Abrir Paleta de Comandos (Ctrl+K / Cmd+K)';
    paletteBtn.textContent = '⌘K Paleta';
    paletteBtn.addEventListener('click', () => {
      openCommandPalette();
    });

    const searchBtn = document.createElement('button');
    searchBtn.type = 'button';
    searchBtn.className = 'btn btn-secondary btn-sm';
    searchBtn.textContent = 'Buscar (Ctrl+K)';
    searchBtn.addEventListener('click', () => {
      state.searchOpen = true;
      render();
    });

    const themeBtn = document.createElement('button');
    themeBtn.type = 'button';
    themeBtn.className = 'btn btn-secondary btn-sm';
    themeBtn.setAttribute('data-testid', 'theme-toggle');
    themeBtn.textContent = state.theme === 'dark' ? 'Tema Claro' : 'Tema Escuro';
    themeBtn.addEventListener('click', () => {
      state.theme = toggleTheme();
      render();
    });

    const toggleInspectorBtn = document.createElement('button');
    toggleInspectorBtn.type = 'button';
    toggleInspectorBtn.className = 'btn btn-ghost btn-sm';
    toggleInspectorBtn.textContent = state.inspectorCollapsed ? 'Inspetor' : 'Ocultar';
    toggleInspectorBtn.addEventListener('click', () => {
      state.inspectorCollapsed = !state.inspectorCollapsed;
      saveCollapseState({
        sidebarCollapsed: state.sidebarCollapsed,
        inspectorCollapsed: state.inspectorCollapsed,
      });
      render();
    });

    right.append(paletteBtn, searchBtn, themeBtn, toggleInspectorBtn);
    topbar.append(left, right);
    main.appendChild(topbar);

    const scroll = document.createElement('div');
    scroll.className = 'editorial-scroll';
    const containerEl = document.createElement('div');
    containerEl.className = 'editorial-container';

    if (state.quota?.blocked_100) {
      const blockedBanner = document.createElement('div');
      blockedBanner.className = 'alert alert-danger';
      blockedBanner.setAttribute('role', 'alert');
      blockedBanner.setAttribute('data-testid', 'quota-blocked-banner');
      blockedBanner.textContent =
        'Limite de quota atingido (100%): novas escritas, criações e uploads estão bloqueados. Leitura, busca e exclusão de documentos continuam disponíveis para liberar espaço.';
      containerEl.appendChild(blockedBanner);
    } else if (state.quota?.alert_80) {
      const warnBanner = document.createElement('div');
      warnBanner.className = 'alert alert-warning';
      warnBanner.setAttribute('role', 'status');
      warnBanner.setAttribute('data-testid', 'quota-warning-banner');
      warnBanner.textContent =
        'Alerta preventivo de quota (80%): este Workspace está próximo do limite de armazenamento ou documentos.';
      containerEl.appendChild(warnBanner);
    }

    if (state.bannerError) {
      const alert = document.createElement('div');
      alert.className = 'alert alert-danger';
      alert.setAttribute('role', 'alert');
      const msg = document.createElement('span');
      msg.textContent = state.bannerError.message;
      const closeBtn = document.createElement('button');
      closeBtn.type = 'button';
      closeBtn.className = 'btn btn-ghost btn-sm';
      closeBtn.textContent = 'Fechar';
      closeBtn.addEventListener('click', () => {
        state.bannerError = null;
        render();
      });
      alert.append(msg, closeBtn);
      containerEl.appendChild(alert);
    }

    if (state.conflictNotice) {
      const conflictAlert = document.createElement('div');
      conflictAlert.className = 'alert alert-warning';
      conflictAlert.setAttribute('role', 'alert');
      const msg = document.createElement('span');
      msg.textContent = state.conflictNotice;
      const reloadBtn = document.createElement('button');
      reloadBtn.type = 'button';
      reloadBtn.className = 'btn btn-secondary btn-sm';
      reloadBtn.textContent = 'Recarregar versão atual';
      reloadBtn.addEventListener('click', () => {
        if (state.activeDocument) {
          void selectDocument(state.activeDocument.id);
        }
      });
      conflictAlert.append(msg, reloadBtn);
      containerEl.appendChild(conflictAlert);
    }

    if (state.collections.length === 0) {
      containerEl.appendChild(buildEmptyCollectionsState());
    } else if (!activeNb) {
      const emptyNb = document.createElement('div');
      emptyNb.className = 'empty-state';
      const h2 = document.createElement('h2');
      h2.textContent = 'Selecione ou crie um Caderno';
      const p = document.createElement('p');
      p.textContent = 'Escolha um caderno na barra lateral para visualizar seus documentos.';
      emptyNb.append(h2, p);
      containerEl.appendChild(emptyNb);
    } else {
      containerEl.appendChild(buildNotebookSection(activeNb));
      if (state.isCreatingDoc) {
        containerEl.appendChild(buildDocumentEditor(activeNb, null));
      } else if (state.activeDocument) {
        if (
          state.isEditing &&
          canEditResource(state.activeDocument.effective_access ?? activeNb.effective_access)
        ) {
          containerEl.appendChild(buildDocumentEditor(activeNb, state.activeDocument));
        } else {
          containerEl.appendChild(buildDocumentReader(activeNb, state.activeDocument));
        }
      }
    }

    scroll.appendChild(containerEl);
    main.appendChild(scroll);
    return main;
  };

  const buildEmptyCollectionsState = (): HTMLElement => {
    const box = document.createElement('section');
    box.className = 'empty-state';
    box.setAttribute('data-testid', 'empty-collections-state');

    const title = document.createElement('h2');
    title.textContent = 'Nenhuma Coleção autorizada neste Workspace';
    const desc = document.createElement('p');
    desc.textContent =
      'Você ainda não possui permissão em nenhuma Coleção deste workspace. Solicite acesso ao Administrador ou crie uma nova Coleção caso seja gestor.';
    const createBtn = document.createElement('button');
    createBtn.type = 'button';
    createBtn.className = 'btn btn-primary';
    createBtn.textContent = 'Nova Coleção';
    createBtn.addEventListener('click', () => {
      state.modal = { kind: 'collection' };
      render();
    });

    box.append(title, desc, createBtn);
    return box;
  };

  const buildNotebookSection = (notebook: Notebook): HTMLElement => {
    const section = document.createElement('section');
    const header = document.createElement('div');
    header.style.display = 'flex';
    header.style.alignItems = 'center';
    header.style.justifyContent = 'space-between';
    header.style.marginBottom = '0.85rem';
    header.style.gap = '0.75rem';

    const titleGroup = document.createElement('div');
    const h2 = document.createElement('h2');
    h2.style.margin = '0';
    h2.style.fontSize = '1.25rem';
    h2.textContent = notebook.name;

    const canWrite = canEditResource(notebook.effective_access);
    const permBadge = document.createElement('span');
    permBadge.className = `badge${canWrite ? '' : ' badge-neutral'}`;
    permBadge.textContent = canWrite ? 'Leitura e Edição' : 'Somente leitura';
    titleGroup.append(h2, permBadge);

    header.appendChild(titleGroup);

    if (canWrite) {
      const actionsWrap = document.createElement('div');
      actionsWrap.style.display = 'flex';
      actionsWrap.style.gap = '0.5rem';
      const quotaBlocked = state.quota?.blocked_100 === true;

      const importBtn = document.createElement('button');
      importBtn.type = 'button';
      importBtn.className = 'btn btn-secondary btn-sm';
      importBtn.setAttribute('data-testid', 'open-import-modal');
      importBtn.disabled = quotaBlocked;
      importBtn.textContent = 'Importar Arquivos';
      importBtn.addEventListener('click', () => {
        void openImportModal();
      });

      const templatesBtn = document.createElement('button');
      templatesBtn.type = 'button';
      templatesBtn.className = 'btn btn-secondary btn-sm';
      templatesBtn.setAttribute('data-testid', 'open-templates-btn');
      templatesBtn.disabled = quotaBlocked;
      templatesBtn.textContent = 'Templates';
      templatesBtn.addEventListener('click', () => {
        void (async () => {
          try {
            if (typeof api.listTemplates === 'function') {
              state.templates = await api.listTemplates(state.activeWorkspaceId);
            }
            state.templatesModalMode = 'pick';
            render();
          } catch (err: unknown) {
            handleApiError(err);
          }
        })();
      });

      const newDocBtn = document.createElement('button');
      newDocBtn.type = 'button';
      newDocBtn.className = 'btn btn-primary btn-sm';
      newDocBtn.setAttribute('data-testid', 'new-document-btn');
      newDocBtn.disabled = quotaBlocked;
      newDocBtn.textContent = '+ Novo Documento';
      newDocBtn.addEventListener('click', () => {
        state.newDocInitialTitle = '';
        state.newDocInitialContent = '';
        state.isCreatingDoc = true;
        state.isEditing = false;
        state.previewVersion = null;
        render();
      });

      actionsWrap.append(importBtn, templatesBtn, newDocBtn);
      header.appendChild(actionsWrap);
    }

    section.appendChild(header);

    if (state.documents.length === 0 && !state.isCreatingDoc) {
      const emptyDocs = document.createElement('div');
      emptyDocs.className = 'empty-state';
      const h3 = document.createElement('h2');
      h3.textContent = 'Caderno vazio';
      const p = document.createElement('p');
      p.textContent = canWrite
        ? 'Crie o primeiro documento Markdown neste caderno.'
        : 'Ainda não existem documentos neste caderno.';
      emptyDocs.append(h3, p);
      section.appendChild(emptyDocs);
      return section;
    }

    if (state.selectedDocIds.length > 0) {
      const targetNotebooks = state.notebooks.filter(
        (nb) => nb.id !== notebook.id && canEditResource(nb.effective_access),
      );
      const batchBar = document.createElement('div');
      batchBar.className = 'batch-bar';
      batchBar.setAttribute('data-testid', 'batch-move-bar');

      const countLabel = document.createElement('span');
      countLabel.style.fontSize = '0.85rem';
      countLabel.style.fontWeight = '600';
      countLabel.textContent = `${state.selectedDocIds.length} documento(s) selecionado(s)`;

      const controls = document.createElement('div');
      controls.style.display = 'flex';
      controls.style.alignItems = 'center';
      controls.style.gap = '0.5rem';

      const batchExportBtn = document.createElement('button');
      batchExportBtn.type = 'button';
      batchExportBtn.className = 'btn btn-secondary btn-sm';
      batchExportBtn.setAttribute('data-testid', 'batch-export-btn');
      batchExportBtn.textContent = 'Exportar selecionadas';
      batchExportBtn.addEventListener('click', () => {
        state.exportState = createInitialExportModalState(
          'selection',
          state.activeNotebookId,
          state.selectedDocIds,
        );
        state.exportModalOpen = true;
        render();
      });
      controls.appendChild(batchExportBtn);

      if (canWrite) {
        const targetSelect = document.createElement('select');
        targetSelect.className = 'select';
        targetSelect.style.width = 'auto';
        targetSelect.setAttribute('data-testid', 'batch-target-notebook');
        for (const nb of targetNotebooks) {
          const opt = document.createElement('option');
          opt.value = nb.id;
          opt.textContent = nb.name;
          if (nb.id === state.moveTargetNotebookId) opt.selected = true;
          targetSelect.appendChild(opt);
        }
        if (!state.moveTargetNotebookId && targetNotebooks[0]) {
          state.moveTargetNotebookId = targetNotebooks[0].id;
        }
        targetSelect.addEventListener('change', () => {
          state.moveTargetNotebookId = targetSelect.value;
        });

        const moveBtn = document.createElement('button');
        moveBtn.type = 'button';
        moveBtn.className = 'btn btn-primary btn-sm';
        moveBtn.setAttribute('data-testid', 'batch-move-submit');
        moveBtn.disabled = targetNotebooks.length === 0;
        moveBtn.textContent = 'Mover selecionados';
        moveBtn.addEventListener('click', async () => {
          const targetId = targetSelect.value || state.moveTargetNotebookId;
          if (!targetId || state.selectedDocIds.length === 0) return;
          try {
            await api.moveDocuments(state.activeWorkspaceId, state.selectedDocIds, targetId);
            state.selectedDocIds = [];
            await selectNotebook(notebook.id);
          } catch (err: unknown) {
            handleApiError(err);
          }
        });
        controls.append(targetSelect, moveBtn);
      }

      const clearBtn = document.createElement('button');
      clearBtn.type = 'button';
      clearBtn.className = 'btn btn-ghost btn-sm';
      clearBtn.textContent = 'Limpar';
      clearBtn.addEventListener('click', () => {
        state.selectedDocIds = [];
        render();
      });

      controls.appendChild(clearBtn);
      batchBar.append(countLabel, controls);
      section.appendChild(batchBar);
    }

    const grid = document.createElement('div');
    grid.className = 'doc-grid';
    for (const doc of state.documents) {
      const card = document.createElement('div');
      card.className = `doc-card${state.activeDocument?.id === doc.id ? ' active' : ''}`;
      card.setAttribute('role', 'button');
      card.tabIndex = 0;

      const titleRow = document.createElement('div');
      titleRow.className = 'doc-card-select';

      {
        const checkbox = document.createElement('input');
        checkbox.type = 'checkbox';
        checkbox.checked = state.selectedDocIds.includes(doc.id);
        checkbox.setAttribute('aria-label', `Selecionar ${doc.title}`);
        checkbox.setAttribute('data-testid', `select-doc-${doc.id}`);
        checkbox.addEventListener('click', (e) => {
          e.stopPropagation();
        });
        checkbox.addEventListener('change', () => {
          if (checkbox.checked) {
            if (!state.selectedDocIds.includes(doc.id)) {
              state.selectedDocIds = [...state.selectedDocIds, doc.id];
            }
          } else {
            state.selectedDocIds = state.selectedDocIds.filter((id) => id !== doc.id);
          }
          render();
        });
        titleRow.appendChild(checkbox);
      }

      const docTitle = document.createElement('h3');
      docTitle.className = 'doc-card-title';
      docTitle.textContent = doc.title;
      titleRow.appendChild(docTitle);

      const meta = document.createElement('div');
      meta.className = 'doc-card-meta';
      const verBadge = document.createElement('span');
      verBadge.className = 'badge';
      verBadge.textContent = `v${doc.current_version}`;
      const origin = document.createElement('span');
      origin.textContent = doc.origin;
      meta.append(verBadge, origin);

      card.append(titleRow, meta);
      card.addEventListener('click', () => {
        void selectDocument(doc.id);
      });
      card.addEventListener('keydown', (e) => {
        if (e.key === 'Enter' || e.key === ' ') {
          e.preventDefault();
          void selectDocument(doc.id);
        }
      });
      grid.appendChild(card);
    }
    section.appendChild(grid);
    return section;
  };

  const buildDocumentReader = (notebook: Notebook, doc: DocumentItem): HTMLElement => {
    const card = document.createElement('article');
    card.className = 'editorial-card';

    const viewingVersion = state.previewVersion;
    const displayTitle = viewingVersion ? viewingVersion.title : doc.title;
    const displayContent = viewingVersion ? viewingVersion.content : doc.content;
    const displayVersion = viewingVersion ? viewingVersion.version_number : doc.current_version;

    const top = document.createElement('div');
    top.style.display = 'flex';
    top.style.alignItems = 'center';
    top.style.justifyContent = 'space-between';
    top.style.gap = '0.75rem';
    top.style.marginBottom = '1rem';

    const badgeRow = document.createElement('div');
    badgeRow.style.display = 'flex';
    badgeRow.style.alignItems = 'center';
    badgeRow.style.gap = '0.5rem';

    const verBadge = document.createElement('span');
    verBadge.className = 'badge';
    verBadge.textContent = `v${displayVersion}`;
    badgeRow.appendChild(verBadge);

    if (viewingVersion) {
      const histLabel = document.createElement('span');
      histLabel.className = 'badge badge-neutral';
      histLabel.textContent = 'Visualizando histórico imutável';
      const backBtn = document.createElement('button');
      backBtn.type = 'button';
      backBtn.className = 'btn btn-ghost btn-sm';
      backBtn.textContent = 'Voltar para versão atual';
      backBtn.addEventListener('click', () => {
        state.previewVersion = null;
        render();
      });
      badgeRow.append(histLabel, backBtn);
    }

    const canWrite = canEditResource(doc.effective_access ?? notebook.effective_access);
    if (viewingVersion && canWrite) {
      const restoreBtn = document.createElement('button');
      restoreBtn.type = 'button';
      restoreBtn.className = 'btn btn-primary btn-sm';
      restoreBtn.setAttribute('data-testid', 'restore-version-btn');
      restoreBtn.textContent = `Restaurar v${viewingVersion.version_number}`;
      restoreBtn.addEventListener('click', () => {
        void executeRestoreVersion(viewingVersion.version_number);
      });
      badgeRow.appendChild(restoreBtn);
    }

    top.appendChild(badgeRow);

    const actionRow = document.createElement('div');
    actionRow.style.display = 'flex';
    actionRow.style.gap = '0.5rem';

    const isFavorited = state.favorites.some((f) => f.document_id === doc.id);
    const favBtn = document.createElement('button');
    favBtn.type = 'button';
    favBtn.className = `btn btn-ghost btn-sm favorite-toggle-btn${isFavorited ? ' favorited' : ''}`;
    favBtn.setAttribute('data-testid', 'toggle-favorite-btn');
    favBtn.setAttribute('aria-pressed', isFavorited ? 'true' : 'false');
    favBtn.title = isFavorited ? 'Remover dos Favoritos' : 'Adicionar aos Favoritos';
    favBtn.textContent = isFavorited ? '★ Favorito' : '☆ Favoritar';
    favBtn.addEventListener('click', () => {
      void toggleFavoriteDocument(doc);
    });
    actionRow.appendChild(favBtn);

    const exportBtn = document.createElement('button');
    exportBtn.type = 'button';
    exportBtn.className = 'btn btn-secondary btn-sm';
    exportBtn.setAttribute('data-testid', 'open-export-btn');
    exportBtn.textContent = 'Exportar';
    exportBtn.addEventListener('click', () => {
      const initialScope: ExportScope = state.selectedDocIds.length > 0 ? 'selection' : 'document';
      state.exportState = createInitialExportModalState(
        initialScope,
        state.activeNotebookId,
        state.selectedDocIds,
      );
      state.exportModalOpen = true;
      render();
    });
    actionRow.appendChild(exportBtn);

    const shareBtn = document.createElement('button');
    shareBtn.type = 'button';
    shareBtn.className = 'btn btn-secondary btn-sm';
    shareBtn.setAttribute('data-testid', 'open-share-btn');
    shareBtn.textContent = 'Compartilhar';
    shareBtn.addEventListener('click', () => {
      state.shareState = createInitialShareModalState();
      state.shareState.loading = true;
      state.shareModalOpen = true;
      render();
      if (typeof api.listShareLinks === 'function') {
        api
          .listShareLinks(state.activeWorkspaceId, doc.id)
          .then((links) => {
            state.shareState.links = links;
          })
          .catch((err: unknown) => {
            state.shareState.error =
              err instanceof Error ? err.message : 'Não foi possível listar links públicos.';
          })
          .finally(() => {
            state.shareState.loading = false;
            render();
          });
      } else {
        state.shareState.loading = false;
        render();
      }
    });
    actionRow.appendChild(shareBtn);

    if (doc.has_original === true) {
      const originalBtn = document.createElement('button');
      originalBtn.type = 'button';
      originalBtn.className = 'btn btn-secondary btn-sm';
      originalBtn.setAttribute('data-testid', 'download-original-btn');
      originalBtn.textContent = 'Baixar Original';
      originalBtn.addEventListener('click', () => {
        void triggerOriginalDownload(doc.id);
      });
      actionRow.appendChild(originalBtn);
    }

    if (canWrite && !viewingVersion) {
      const editBtn = document.createElement('button');
      editBtn.type = 'button';
      editBtn.className = 'btn btn-secondary btn-sm';
      editBtn.textContent = 'Editar';
      editBtn.addEventListener('click', () => {
        state.isEditing = true;
        render();
      });

      const delBtn = document.createElement('button');
      delBtn.type = 'button';
      delBtn.className = 'btn btn-danger btn-sm';
      delBtn.textContent = 'Excluir';
      delBtn.addEventListener('click', async () => {
        try {
          await api.deleteDocument(state.activeWorkspaceId, doc.id);
          state.favorites = state.favorites.filter((f) => f.document_id !== doc.id);
          state.recents = state.recents.filter((r) => r.document_id !== doc.id);
          if (typeof api.listTrash === 'function') {
            api
              .listTrash(state.activeWorkspaceId)
              .then((res) => {
                state.trashState.retentionDays = res.retention_days;
                state.trashState.items = res.items;
              })
              .catch(() => undefined);
          }
          await selectNotebook(notebook.id);
        } catch (err: unknown) {
          handleApiError(err);
        }
      });

      actionRow.append(editBtn, delBtn);
    }
    top.appendChild(actionRow);

    card.appendChild(top);

    const h1 = document.createElement('h1');
    h1.style.marginTop = '0';
    h1.style.marginBottom = '0.5rem';
    h1.textContent = displayTitle;
    card.appendChild(h1);

    const readingBar = document.createElement('div');
    readingBar.className = 'reading-meta-bar';
    const metaInfo = document.createElement('span');
    metaInfo.textContent = `Conteúdo Processado (${doc.content_format}) • Origem: ${doc.origin}`;
    const updatedInfo = document.createElement('span');
    updatedInfo.textContent = doc.updated_at
      ? `Atualizado em ${formatShortDate(doc.updated_at)}`
      : '';
    readingBar.append(metaInfo, updatedInfo);
    card.appendChild(readingBar);

    const prose = document.createElement('div');
    prose.className = 'doc-prose';
    const resolvedTargets = state.backlinks
      ? new Set(
          state.backlinks.outgoing
            .filter((o) => o.resolved)
            .map((o) => o.raw_target.trim().toLowerCase()),
        )
      : undefined;
    prose.innerHTML = renderMarkdownToSafeHtml(displayContent, {
      resolvedWikiLinks: resolvedTargets,
    });
    prose.addEventListener('click', (e) => {
      const target = e.target as HTMLElement | null;
      const link = target?.closest<HTMLAnchorElement>('a.wikilink');
      if (!link) return;
      e.preventDefault();
      const rawTarget = link.getAttribute('data-wikilink')?.trim() ?? '';
      if (!rawTarget) return;
      const normalized = rawTarget.toLowerCase();
      const outgoingMatch = state.backlinks?.outgoing.find(
        (o) =>
          o.resolved && o.target_document_id && o.raw_target.trim().toLowerCase() === normalized,
      );
      if (outgoingMatch?.target_document_id) {
        void (async () => {
          const targetDoc = await api
            .getDocument(state.activeWorkspaceId, outgoingMatch.target_document_id as string)
            .catch(() => null);
          if (targetDoc) {
            await openNoteByReference(targetDoc.id, targetDoc.notebook_id);
          }
        })();
        return;
      }
      const localMatch = state.documents.find((d) => d.title.trim().toLowerCase() === normalized);
      if (localMatch) {
        void openNoteByReference(localMatch.id, localMatch.notebook_id);
      }
    });
    card.appendChild(prose);

    return card;
  };

  const buildDocumentEditor = (notebook: Notebook, doc: DocumentItem | null): HTMLElement => {
    const card = document.createElement('section');
    card.className = 'editorial-card editor-card';

    const form = document.createElement('form');

    const titleGroup = document.createElement('div');
    titleGroup.className = 'form-group';
    const titleLabel = document.createElement('label');
    titleLabel.htmlFor = 'doc-title-input';
    titleLabel.textContent = doc
      ? `Título (editando base v${doc.current_version})`
      : 'Título do novo documento';
    const titleInput = document.createElement('input');
    titleInput.id = 'doc-title-input';
    titleInput.type = 'text';
    titleInput.className = 'input';
    titleInput.required = true;
    titleInput.value = doc?.title ?? state.newDocInitialTitle;
    titleGroup.append(titleLabel, titleInput);

    const contentGroup = document.createElement('div');
    contentGroup.className = 'form-group';
    const contentLabel = document.createElement('label');
    contentLabel.htmlFor = 'doc-content-input';
    contentLabel.textContent = 'Conteúdo (Markdown / Texto)';

    const contentInput = document.createElement('textarea');
    contentInput.id = 'doc-content-input';
    contentInput.className = 'textarea editor-textarea';
    contentInput.required = true;
    contentInput.value = doc?.content ?? state.newDocInitialContent;

    const previewPane = document.createElement('div');
    previewPane.className = 'doc-prose editor-preview-pane';
    previewPane.setAttribute('data-testid', 'editor-preview-pane');
    previewPane.innerHTML = renderMarkdownToSafeHtml(contentInput.value);

    const updatePreview = (): void => {
      previewPane.innerHTML = renderMarkdownToSafeHtml(contentInput.value);
    };
    contentInput.addEventListener('input', updatePreview);

    const uploadNotice = document.createElement('div');
    uploadNotice.className = 'editor-upload-status';
    uploadNotice.setAttribute('data-testid', 'editor-upload-status');
    uploadNotice.style.display = 'none';

    const handleUploadFiles = (files: File[]): void => {
      if (!doc || typeof api.uploadDocumentAttachment !== 'function') {
        uploadNotice.style.display = 'block';
        uploadNotice.textContent = 'Salve o documento primeiro para anexar imagens ou PDFs.';
        return;
      }
      void (async () => {
        uploadNotice.style.display = 'block';
        uploadNotice.textContent = `Enviando ${files.length} anexo(s)...`;
        let uploadedCount = 0;
        for (const file of files) {
          try {
            const att = await api.uploadDocumentAttachment(state.activeWorkspaceId, doc.id, file);
            insertAttachmentMarkdown(contentInput, att);
            state.attachments = [att, ...state.attachments.filter((a) => a.id !== att.id)];
            uploadedCount += 1;
          } catch (err: unknown) {
            const msg = err instanceof ApiError ? err.message : 'Falha ao enviar anexo.';
            uploadNotice.textContent = `Erro no upload de ${file.name}: ${msg}`;
            return;
          }
        }
        uploadNotice.textContent = `${uploadedCount} anexo(s) enviado(s) e inserido(s) no editor.`;
      })();
    };

    const workspaceGrid = document.createElement('div');
    workspaceGrid.className = `editor-workspace editor-mode-${state.editorMode}`;
    workspaceGrid.setAttribute('data-testid', 'editor-workspace');

    const applyModeLayout = (mode: EditorViewMode): void => {
      state.editorMode = mode;
      workspaceGrid.className = `editor-workspace editor-mode-${mode}`;
      contentInput.style.display = mode === 'read' ? 'none' : '';
      previewPane.style.display = mode === 'edit' ? 'none' : '';
      updatePreview();
    };

    const toolbar = buildEditorToolbar({
      textarea: contentInput,
      mode: state.editorMode,
      canUploadAttachment: Boolean(doc),
      onModeChange: (mode) => {
        applyModeLayout(mode);
        const modeButtons = toolbar.querySelectorAll<HTMLButtonElement>(
          '[data-testid^="editor-mode-"]',
        );
        for (const btn of modeButtons) {
          const isCurrent = btn.getAttribute('data-testid') === `editor-mode-${mode}`;
          btn.className = `btn btn-sm ${isCurrent ? 'btn-primary' : 'btn-ghost'}`;
        }
      },
      onUploadFiles: handleUploadFiles,
      onSaveAsTemplate: () => {
        state.templateDraftName = titleInput.value.trim();
        state.templateDraftContent = contentInput.value;
        state.templatesModalMode = 'save';
        render();
      },
    });

    attachDropAndPasteHandlers(workspaceGrid, contentInput, handleUploadFiles);
    workspaceGrid.append(contentInput, previewPane);
    applyModeLayout(state.editorMode);

    contentGroup.append(contentLabel, toolbar, uploadNotice, workspaceGrid);

    const actions = document.createElement('div');
    actions.className = 'modal-actions';

    const cancelBtn = document.createElement('button');
    cancelBtn.type = 'button';
    cancelBtn.className = 'btn btn-secondary';
    cancelBtn.textContent = 'Cancelar';
    cancelBtn.addEventListener('click', () => {
      state.isCreatingDoc = false;
      state.isEditing = false;
      state.newDocInitialTitle = '';
      state.newDocInitialContent = '';
      render();
    });

    const saveBtn = document.createElement('button');
    saveBtn.type = 'submit';
    saveBtn.className = 'btn btn-primary';
    saveBtn.textContent = doc ? 'Salvar nova versão' : 'Criar documento';

    actions.append(cancelBtn, saveBtn);
    form.append(titleGroup, contentGroup, actions);

    form.addEventListener('submit', async (e) => {
      e.preventDefault();
      saveBtn.disabled = true;
      state.conflictNotice = null;
      try {
        if (doc) {
          const updated = await api.updateDocument(state.activeWorkspaceId, doc.id, {
            base_version: doc.current_version,
            title: titleInput.value.trim(),
            content: contentInput.value,
          });
          state.isEditing = false;
          state.activeDocument = updated;
          state.documents = await api.listDocuments(state.activeWorkspaceId, notebook.id);
          state.versions = await api.listDocumentVersions(state.activeWorkspaceId, updated.id);
          render();
        } else {
          const created = await api.createDocument(state.activeWorkspaceId, notebook.id, {
            title: titleInput.value.trim(),
            content: contentInput.value,
          });
          state.isCreatingDoc = false;
          state.newDocInitialTitle = '';
          state.newDocInitialContent = '';
          state.documents = await api.listDocuments(state.activeWorkspaceId, notebook.id);
          await selectDocument(created.id);
        }
      } catch (err: unknown) {
        saveBtn.disabled = false;
        handleApiError(err);
      }
    });

    card.appendChild(form);
    return card;
  };

  const buildInspector = (): HTMLElement => {
    const inspector = document.createElement('aside');
    inspector.className = `inspector${state.inspectorCollapsed ? ' collapsed' : ''}`;

    const metaSection = document.createElement('section');
    metaSection.className = 'inspector-section';
    const metaHeading = document.createElement('h3');
    metaHeading.textContent = 'Metadados do Documento';
    metaSection.appendChild(metaHeading);

    if (!state.activeDocument) {
      const emptyMeta = document.createElement('p');
      emptyMeta.style.fontSize = '0.82rem';
      emptyMeta.style.color = 'var(--text-secondary)';
      emptyMeta.textContent = 'Selecione um documento para inspecionar metadados e versões.';
      metaSection.appendChild(emptyMeta);
      inspector.appendChild(metaSection);
      return inspector;
    }

    const doc = state.activeDocument;
    const list = document.createElement('div');
    list.className = 'meta-list';

    const rows: Array<[string, string]> = [
      ['Versão atual', `v${doc.current_version}`],
      ['Formato', doc.content_format],
      ['Origem', doc.origin],
      ['Permissão', doc.effective_access ?? 'Herdada'],
    ];

    for (const [label, value] of rows) {
      const row = document.createElement('div');
      row.className = 'meta-row';
      const k = document.createElement('span');
      k.className = 'meta-label';
      k.textContent = label;
      const v = document.createElement('span');
      v.className = label === 'Versão atual' ? 'badge' : 'mono';
      v.textContent = value;
      row.append(k, v);
      list.appendChild(row);
    }

    metaSection.appendChild(list);

    if (doc.has_original === true) {
      const origBtn = document.createElement('button');
      origBtn.type = 'button';
      origBtn.className = 'btn btn-secondary btn-sm';
      origBtn.style.marginTop = '0.6rem';
      origBtn.style.width = '100%';
      origBtn.setAttribute('data-testid', 'inspector-download-original-btn');
      origBtn.textContent = 'Baixar Arquivo Original';
      origBtn.addEventListener('click', () => {
        void triggerOriginalDownload(doc.id);
      });
      metaSection.appendChild(origBtn);
    }

    inspector.appendChild(metaSection);

    const verSection = document.createElement('section');
    verSection.className = 'inspector-section';
    const verHeader = document.createElement('div');
    verHeader.style.display = 'flex';
    verHeader.style.alignItems = 'center';
    verHeader.style.justifyContent = 'space-between';
    verHeader.style.marginBottom = '0.6rem';
    const verHeading = document.createElement('h3');
    verHeading.style.margin = '0';
    verHeading.textContent = 'Histórico de Versões';
    verHeader.appendChild(verHeading);

    if (state.versions.length >= 2) {
      const diffBtn = document.createElement('button');
      diffBtn.type = 'button';
      diffBtn.className = 'btn btn-ghost btn-sm';
      diffBtn.setAttribute('data-testid', 'open-diff-modal');
      diffBtn.textContent = 'Comparar';
      diffBtn.addEventListener('click', () => {
        void openDiffModal();
      });
      verHeader.appendChild(diffBtn);
    }
    verSection.appendChild(verHeader);

    for (const ver of state.versions) {
      const item = document.createElement('button');
      item.type = 'button';
      const isSelected = state.previewVersion?.version_number === ver.version_number;
      item.className = `version-item${isSelected ? ' active' : ''}`;

      const top = document.createElement('div');
      top.style.display = 'flex';
      top.style.justifyContent = 'space-between';
      top.style.alignItems = 'center';
      const vBadge = document.createElement('span');
      vBadge.className = 'badge';
      vBadge.textContent = `v${ver.version_number}`;
      const dateSpan = document.createElement('span');
      dateSpan.style.fontSize = '0.72rem';
      dateSpan.style.color = 'var(--text-secondary)';
      dateSpan.textContent = formatShortDate(ver.created_at);
      top.append(vBadge, dateSpan);

      const vTitle = document.createElement('span');
      vTitle.style.fontSize = '0.82rem';
      vTitle.style.fontWeight = '500';
      vTitle.textContent = ver.title;

      item.append(top, vTitle);
      item.addEventListener('click', () => {
        void loadVersionPreview(ver.version_number);
      });
      verSection.appendChild(item);
    }

    inspector.appendChild(verSection);

    const relSection = document.createElement('section');
    relSection.className = 'inspector-section';
    const relHeading = document.createElement('h3');
    relHeading.textContent = 'Documentos Relacionados';
    relSection.appendChild(relHeading);

    if (state.relations.length === 0) {
      const noRel = document.createElement('p');
      noRel.style.fontSize = '0.8rem';
      noRel.style.color = 'var(--text-secondary)';
      noRel.style.margin = '0 0 0.5rem 0';
      noRel.textContent = 'Nenhum documento relacionado.';
      relSection.appendChild(noRel);
    }

    const canWriteDoc = canEditResource(doc.effective_access);
    for (const rel of state.relations) {
      const row = document.createElement('div');
      row.className = 'relation-row';

      const linkBtn = document.createElement('button');
      linkBtn.type = 'button';
      linkBtn.className = 'btn btn-ghost btn-sm';
      linkBtn.style.flex = '1';
      linkBtn.style.justifyContent = 'flex-start';
      linkBtn.textContent = `${rel.related_title} (${rel.relation_type})`;
      linkBtn.addEventListener('click', () => {
        void (async () => {
          state.activeNotebookId = rel.related_notebook_id;
          state.documents = await api.listDocuments(
            state.activeWorkspaceId,
            rel.related_notebook_id,
          );
          await selectDocument(rel.related_document_id);
        })();
      });
      row.appendChild(linkBtn);

      if (canWriteDoc) {
        const delRelBtn = document.createElement('button');
        delRelRelAttributes(delRelBtn, rel.id);
        delRelBtn.addEventListener('click', async () => {
          try {
            await api.deleteDocumentRelation(state.activeWorkspaceId, doc.id, rel.id);
            state.relations = await api.listDocumentRelations(state.activeWorkspaceId, doc.id);
            render();
          } catch (err: unknown) {
            handleApiError(err);
          }
        });
        row.appendChild(delRelBtn);
      }
      relSection.appendChild(row);
    }

    if (canWriteDoc) {
      const otherDocs = state.documents.filter((d) => d.id !== doc.id);
      if (otherDocs.length > 0) {
        const relForm = document.createElement('form');
        relForm.style.display = 'flex';
        relForm.style.gap = '0.35rem';
        relForm.style.marginTop = '0.45rem';

        const relSelect = document.createElement('select');
        relSelect.className = 'select';
        relSelect.setAttribute('data-testid', 'relation-target-select');
        for (const other of otherDocs) {
          const opt = document.createElement('option');
          opt.value = other.id;
          opt.textContent = other.title;
          relSelect.appendChild(opt);
        }

        const addRelBtn = document.createElement('button');
        addRelBtn.type = 'submit';
        addRelBtn.className = 'btn btn-secondary btn-sm';
        addRelBtn.setAttribute('data-testid', 'add-relation-btn');
        addRelBtn.textContent = 'Vincular';

        relForm.addEventListener('submit', async (e) => {
          e.preventDefault();
          if (!relSelect.value) return;
          try {
            await api.createDocumentRelation(state.activeWorkspaceId, doc.id, relSelect.value);
            state.relations = await api.listDocumentRelations(state.activeWorkspaceId, doc.id);
            render();
          } catch (err: unknown) {
            handleApiError(err);
          }
        });

        relForm.append(relSelect, addRelBtn);
        relSection.appendChild(relForm);
      }
    }

    inspector.appendChild(relSection);

    inspector.appendChild(
      buildBacklinksPanel({
        data: state.backlinks,
        onOpenDocument: (docId, nbId) => {
          void openNoteByReference(docId, nbId);
        },
      }),
    );

    if (doc.source_url) {
      const recSection = document.createElement('section');
      recSection.className = 'inspector-section';
      recSection.setAttribute('data-testid', 'inspector-recapture-section');

      const recHeading = document.createElement('h3');
      recHeading.textContent = 'Recaptura Agendada';
      recSection.appendChild(recHeading);

      const urlNote = document.createElement('div');
      urlNote.style.fontSize = '0.76rem';
      urlNote.style.color = 'var(--text-secondary)';
      urlNote.style.wordBreak = 'break-all';
      urlNote.style.marginBottom = '0.4rem';
      urlNote.textContent = doc.source_url;
      recSection.appendChild(urlNote);

      const recSelect = document.createElement('select');
      recSelect.className = 'input';
      recSelect.setAttribute('data-testid', 'recapture-interval-select');
      recSelect.disabled = !canEditResource(doc.effective_access);
      const currentVal = state.recaptureSchedule?.is_active
        ? state.recaptureSchedule.interval_unit
        : 'off';
      for (const opt of [
        { value: 'off', label: 'Desativada' },
        { value: 'daily', label: 'Diária' },
        { value: 'weekly', label: 'Semanal' },
        { value: 'monthly', label: 'Mensal' },
      ]) {
        const optionEl = document.createElement('option');
        optionEl.value = opt.value;
        optionEl.textContent = opt.label;
        optionEl.selected = opt.value === currentVal;
        recSelect.appendChild(optionEl);
      }

      recSelect.addEventListener('change', () => {
        const nextVal = recSelect.value;
        void (async () => {
          try {
            if (nextVal === 'off') {
              if (state.recaptureSchedule) {
                await api.deleteDocumentRecaptureSchedule(state.activeWorkspaceId, doc.id);
              }
              state.recaptureSchedule = null;
            } else {
              state.recaptureSchedule = await api.upsertDocumentRecaptureSchedule(
                state.activeWorkspaceId,
                doc.id,
                { interval_unit: nextVal as RecaptureInterval, is_active: true },
              );
            }
            render();
          } catch (err: unknown) {
            handleApiError(err);
          }
        })();
      });
      recSection.appendChild(recSelect);

      if (state.recaptureSchedule) {
        const meta = document.createElement('p');
        meta.style.fontSize = '0.75rem';
        meta.style.color = 'var(--text-secondary)';
        meta.style.margin = '0.35rem 0 0';
        meta.textContent = `Status: ${state.recaptureSchedule.last_status} • Próxima: ${formatShortDate(state.recaptureSchedule.next_run_at)}`;
        recSection.appendChild(meta);
      }

      inspector.appendChild(recSection);
    }

    const attSection = document.createElement('section');
    attSection.className = 'inspector-section';
    attSection.setAttribute('data-testid', 'inspector-attachments-section');
    const attHeading = document.createElement('h3');
    attHeading.textContent = `Anexos (${state.attachments.length})`;
    attSection.appendChild(attHeading);

    if (state.attachments.length === 0) {
      const noAtt = document.createElement('p');
      noAtt.style.fontSize = '0.8rem';
      noAtt.style.color = 'var(--text-secondary)';
      noAtt.style.margin = '0';
      noAtt.textContent = 'Nenhum anexo enviado. Arraste imagens ou PDFs no editor.';
      attSection.appendChild(noAtt);
    } else {
      for (const att of state.attachments) {
        const row = document.createElement('div');
        row.className = 'relation-row attachment-row';
        row.setAttribute('data-testid', `attachment-item-${att.id}`);

        const link = document.createElement('a');
        link.href = att.url;
        link.target = '_blank';
        link.rel = 'noopener noreferrer';
        link.className = 'attachment-link';
        link.textContent = `${att.is_image ? 'IMG' : 'PDF'} • ${att.filename}`;
        row.appendChild(link);

        if (canWriteDoc && typeof api.deleteDocumentAttachment === 'function') {
          const delAttBtn = document.createElement('button');
          delAttBtn.type = 'button';
          delAttBtn.className = 'btn btn-ghost btn-sm';
          delAttBtn.title = 'Remover anexo';
          delAttBtn.setAttribute('data-testid', `delete-attachment-${att.id}`);
          delAttBtn.textContent = '×';
          delAttBtn.addEventListener('click', async () => {
            try {
              await api.deleteDocumentAttachment(state.activeWorkspaceId, doc.id, att.id);
              state.attachments = state.attachments.filter((a) => a.id !== att.id);
              render();
            } catch (err: unknown) {
              handleApiError(err);
            }
          });
          row.appendChild(delAttBtn);
        }
        attSection.appendChild(row);
      }
    }

    inspector.appendChild(attSection);
    return inspector;
  };

  const delRelRelAttributes = (btn: HTMLButtonElement, relId: string): void => {
    btn.type = 'button';
    btn.className = 'btn btn-ghost btn-sm';
    btn.title = 'Remover vínculo';
    btn.setAttribute('data-testid', `delete-relation-${relId}`);
    btn.textContent = '×';
  };

  const reloadAfterImportCompletion = async (
    workspaceId: string,
    notebookId: string,
  ): Promise<void> => {
    if (!workspaceId || state.activeWorkspaceId !== workspaceId) return;
    const shouldReloadDocs = Boolean(notebookId && state.activeNotebookId === notebookId);
    const [docsResult, quotaResult] = await Promise.all([
      shouldReloadDocs
        ? api.listDocuments(workspaceId, notebookId).catch(() => null)
        : Promise.resolve(null),
      api.getWorkspaceQuota(workspaceId).catch(() => null),
    ]);
    if (state.activeWorkspaceId !== workspaceId) return;
    if (shouldReloadDocs && state.activeNotebookId === notebookId && docsResult !== null) {
      state.documents = docsResult;
    }
    if (quotaResult !== null) {
      state.quota = quotaResult;
    }
  };

  const scheduleNextImportPoll = (generation: number): void => {
    if (
      generation !== importPollGeneration ||
      !state.importModalOpen ||
      !state.activeImportBatchId ||
      !hasActiveImportJobs(state.activeImportJobs)
    ) {
      return;
    }
    if (importPollTimer !== null) {
      clearTimeout(importPollTimer);
    }
    importPollTimer = setTimeout(() => {
      importPollTimer = null;
      if (generation !== importPollGeneration) return;
      void refreshActiveImportBatch({ fromPolling: true, generation });
    }, IMPORT_POLL_INTERVAL_MS);
  };

  const startImportPolling = (): void => {
    stopImportPolling();
    if (
      !state.importModalOpen ||
      !state.activeImportBatchId ||
      !hasActiveImportJobs(state.activeImportJobs)
    ) {
      return;
    }
    state.importPollingActive = true;
    state.importPollingNotice = null;
    importPollAttempts = 0;
    importPollConsecutiveErrors = 0;
    const generation = importPollGeneration;
    scheduleNextImportPoll(generation);
  };

  const openImportModal = async (): Promise<void> => {
    stopImportPolling();
    state.importModalOpen = true;
    render();
    const workspaceId = state.activeWorkspaceId;
    try {
      const batches = await api.listImportBatches(workspaceId);
      if (!state.importModalOpen || state.activeWorkspaceId !== workspaceId) return;
      state.importBatches = batches;
      if (batches[0]) {
        state.activeImportBatchId = batches[0].id;
        const detail = await api.getImportBatch(workspaceId, batches[0].id);
        if (!state.importModalOpen || state.activeWorkspaceId !== workspaceId) return;
        state.activeImportJobs = detail.jobs;
      } else {
        state.activeImportBatchId = '';
        state.activeImportJobs = [];
      }
      if (hasActiveImportJobs(state.activeImportJobs)) {
        startImportPolling();
      } else {
        stopImportPolling();
      }
      render();
    } catch (err: unknown) {
      handleApiError(err);
    }
  };

  const refreshActiveImportBatch = async (options?: {
    fromPolling?: boolean;
    generation?: number;
  }): Promise<void> => {
    if (!state.activeImportBatchId) return;
    if (importPollInFlight) return;
    const fromPolling = options?.fromPolling === true;
    if (
      fromPolling &&
      options?.generation !== undefined &&
      options.generation !== importPollGeneration
    ) {
      return;
    }

    const workspaceId = state.activeWorkspaceId;
    const batchId = state.activeImportBatchId;
    const notebookId = state.activeNotebookId;
    const currentGen = options?.generation ?? importPollGeneration;

    if (!fromPolling) {
      importPollAttempts = 0;
      importPollConsecutiveErrors = 0;
      state.importPollingNotice = null;
    }

    importPollInFlight = true;
    const prevCompletedIds = new Set(
      state.activeImportJobs.filter((job) => job.status === 'concluído').map((job) => job.id),
    );

    try {
      const detail = await api.getImportBatch(workspaceId, batchId);
      if (fromPolling) {
        if (
          currentGen !== importPollGeneration ||
          !state.importModalOpen ||
          state.activeWorkspaceId !== workspaceId ||
          state.activeImportBatchId !== batchId
        ) {
          return;
        }
      } else if (state.activeWorkspaceId !== workspaceId || state.activeImportBatchId !== batchId) {
        return;
      }

      state.activeImportJobs = detail.jobs;
      importPollConsecutiveErrors = 0;
      if (fromPolling) {
        importPollAttempts += 1;
      }

      const hasNewCompleted = detail.jobs.some(
        (job) => job.status === 'concluído' && !prevCompletedIds.has(job.id),
      );
      if (hasNewCompleted) {
        await reloadAfterImportCompletion(workspaceId, notebookId);
      }

      if (fromPolling && (currentGen !== importPollGeneration || !state.importModalOpen)) {
        return;
      }

      if (!state.importModalOpen || !hasActiveImportJobs(state.activeImportJobs)) {
        stopImportPolling();
      } else if (fromPolling && importPollAttempts >= IMPORT_POLL_MAX_ATTEMPTS) {
        state.importPollingNotice =
          'A atualização automática atingiu o tempo limite. Clique em "Atualizar Status" para verificar novamente.';
        stopImportPolling(true);
      } else if (fromPolling) {
        state.importPollingActive = true;
        scheduleNextImportPoll(currentGen);
      } else {
        startImportPolling();
      }

      render();
    } catch (err: unknown) {
      if (fromPolling) {
        if (currentGen !== importPollGeneration || !state.importModalOpen) {
          return;
        }
        if (err instanceof ApiError && err.isUnauthorized) {
          stopImportPolling();
          handleApiError(err);
          return;
        }
        importPollConsecutiveErrors += 1;
        if (importPollConsecutiveErrors >= IMPORT_POLL_MAX_CONSECUTIVE_ERRORS) {
          stopImportPolling();
          handleApiError(err);
          return;
        }
        importPollAttempts += 1;
        if (importPollAttempts >= IMPORT_POLL_MAX_ATTEMPTS) {
          state.importPollingNotice =
            'A atualização automática atingiu o tempo limite. Clique em "Atualizar Status" para verificar novamente.';
          stopImportPolling(true);
          render();
          return;
        }
        scheduleNextImportPoll(currentGen);
      } else {
        handleApiError(err);
      }
    } finally {
      if (currentGen === importPollGeneration) {
        importPollInFlight = false;
      }
    }
  };

  const buildImportModal = (): HTMLElement => {
    const backdrop = document.createElement('div');
    backdrop.className = 'modal-backdrop';
    backdrop.addEventListener('click', (e) => {
      if (e.target === backdrop) {
        stopImportPolling();
        state.importModalOpen = false;
        render();
      }
    });

    const card = document.createElement('div');
    card.className = 'modal-card';
    card.style.maxWidth = '680px';
    card.setAttribute('data-testid', 'import-modal');

    const headerRow = document.createElement('div');
    headerRow.style.display = 'flex';
    headerRow.style.justifyContent = 'space-between';
    headerRow.style.alignItems = 'center';
    const h3 = document.createElement('h3');
    h3.style.margin = '0';
    h3.textContent = 'Importação de Acervos em Lote';
    const closeBtn = document.createElement('button');
    closeBtn.type = 'button';
    closeBtn.className = 'btn btn-ghost btn-sm';
    closeBtn.textContent = 'Fechar';
    closeBtn.addEventListener('click', () => {
      stopImportPolling();
      state.importModalOpen = false;
      render();
    });
    headerRow.append(h3, closeBtn);
    card.appendChild(headerRow);

    const form = document.createElement('form');
    form.style.display = 'flex';
    form.style.flexDirection = 'column';
    form.style.gap = '0.65rem';

    const fileLabel = document.createElement('label');
    fileLabel.htmlFor = 'import-files-input';
    fileLabel.style.fontSize = '0.82rem';
    fileLabel.style.color = 'var(--text-secondary)';
    fileLabel.textContent =
      'Selecione um ou mais arquivos (.enex, .pdf, .docx, .doc, .md, .txt, .html)';

    const fileInput = document.createElement('input');
    fileInput.id = 'import-files-input';
    fileInput.type = 'file';
    fileInput.multiple = true;
    fileInput.accept = '.enex,.pdf,.docx,.doc,.md,.txt,.html';
    fileInput.className = 'input';

    const btnRow = document.createElement('div');
    btnRow.style.display = 'flex';
    btnRow.style.justifyContent = 'space-between';
    btnRow.style.alignItems = 'center';

    const refreshBtn = document.createElement('button');
    refreshBtn.type = 'button';
    refreshBtn.className = 'btn btn-secondary btn-sm';
    refreshBtn.textContent = 'Atualizar Status';
    refreshBtn.disabled = !state.activeImportBatchId;
    refreshBtn.addEventListener('click', () => {
      void refreshActiveImportBatch();
    });

    const uploadBtn = document.createElement('button');
    uploadBtn.type = 'submit';
    uploadBtn.className = 'btn btn-primary btn-sm';
    uploadBtn.disabled = state.importUploading;
    uploadBtn.textContent = state.importUploading ? 'Enviando...' : 'Enviar Lote';

    btnRow.append(refreshBtn, uploadBtn);
    form.append(fileLabel, fileInput, btnRow);

    form.addEventListener('submit', async (e) => {
      e.preventDefault();
      const selected = fileInput.files ? Array.from(fileInput.files) : [];
      if (selected.length === 0 || !state.activeNotebookId) return;

      state.importUploading = true;
      render();
      try {
        const detail = await api.uploadImportBatch(
          state.activeWorkspaceId,
          state.activeNotebookId,
          selected,
        );
        state.activeImportBatchId = detail.batch.id;
        state.activeImportJobs = detail.jobs;
        state.importBatches = [detail.batch, ...state.importBatches];
        if (hasActiveImportJobs(state.activeImportJobs)) {
          startImportPolling();
        } else {
          stopImportPolling();
        }
      } catch (err: unknown) {
        handleApiError(err);
      } finally {
        state.importUploading = false;
        render();
      }
    });

    card.appendChild(form);

    if (state.importPollingActive) {
      const indicator = document.createElement('p');
      indicator.style.margin = '0.25rem 0 0 0';
      indicator.style.fontSize = '0.78rem';
      indicator.style.color = 'var(--text-secondary)';
      indicator.setAttribute('data-testid', 'import-polling-indicator');
      indicator.textContent = 'Atualizando status automaticamente...';
      card.appendChild(indicator);
    }

    if (state.importPollingNotice) {
      const notice = document.createElement('div');
      notice.className = 'alert alert-warning';
      notice.style.marginTop = '0.5rem';
      notice.setAttribute('data-testid', 'import-polling-notice');
      notice.textContent = state.importPollingNotice;
      card.appendChild(notice);
    }

    if (state.activeImportJobs.length > 0) {
      const tableWrap = document.createElement('div');
      tableWrap.className = 'import-table-wrap';
      const table = document.createElement('table');
      table.className = 'import-table';

      const thead = document.createElement('thead');
      const headRow = document.createElement('tr');
      for (const colTitle of ['Arquivo', 'Status', 'Detalhes', 'Ação']) {
        const th = document.createElement('th');
        th.textContent = colTitle;
        headRow.appendChild(th);
      }
      thead.appendChild(headRow);
      table.appendChild(thead);

      const tbody = document.createElement('tbody');
      for (const job of state.activeImportJobs) {
        const tr = document.createElement('tr');

        const nameTd = document.createElement('td');
        nameTd.textContent = job.filename;

        const statusTd = document.createElement('td');
        const badge = document.createElement('span');
        const normalizedClass =
          job.status === 'concluído'
            ? 'concluido'
            : job.status === 'processando' || job.status === 'erro' || job.status === 'cancelado'
              ? job.status
              : 'pendente';
        badge.className = `badge badge-status-${normalizedClass}`;
        badge.textContent = job.status;
        statusTd.appendChild(badge);

        const errTd = document.createElement('td');
        errTd.style.color =
          job.status === 'erro' ? 'var(--status-danger)' : 'var(--text-secondary)';
        errTd.textContent = job.error_message || (job.document_id ? 'Documento gerado' : '-');

        const actionTd = document.createElement('td');
        if (job.status === 'erro') {
          const retryBtn = document.createElement('button');
          retryBtn.type = 'button';
          retryBtn.className = 'btn btn-secondary btn-sm';
          retryBtn.setAttribute('data-testid', `retry-job-${job.id}`);
          retryBtn.textContent = 'Reprocessar';
          retryBtn.addEventListener('click', async () => {
            try {
              await api.retryImportJob(state.activeWorkspaceId, state.activeImportBatchId, job.id);
              await refreshActiveImportBatch();
            } catch (err: unknown) {
              handleApiError(err);
            }
          });
          actionTd.appendChild(retryBtn);
        }

        tr.append(nameTd, statusTd, errTd, actionTd);
        tbody.appendChild(tr);
      }

      table.appendChild(tbody);
      tableWrap.appendChild(table);
      card.appendChild(tableWrap);
    }

    backdrop.appendChild(card);
    return backdrop;
  };

  const buildDiffModal = (): HTMLElement => {
    const canRestore = Boolean(
      state.activeDocument && canEditResource(state.activeDocument.effective_access),
    );
    return buildDiffViewModal({
      versions: state.versions,
      fromVersion: state.diffFromVersion,
      toVersion: state.diffToVersion,
      diffResult: state.diffResult,
      mode: state.diffMode,
      canRestore,
      onChangeMode: (mode) => {
        state.diffMode = mode;
        render();
      },
      onCompare: (fromVer, toVer) => {
        if (!state.activeDocument) return;
        state.diffFromVersion = fromVer;
        state.diffToVersion = toVer;
        void (async () => {
          try {
            state.diffResult = await api.diffDocumentVersions(
              state.activeWorkspaceId,
              state.activeDocument?.id ?? '',
              fromVer,
              toVer,
            );
            render();
          } catch (err: unknown) {
            handleApiError(err);
          }
        })();
      },
      onRestore: canRestore
        ? (ver) => {
            void executeRestoreVersion(ver);
          }
        : undefined,
      onClose: () => {
        state.diffModalOpen = false;
        render();
      },
    });
  };

  const buildSearchModal = (): HTMLElement => {
    const backdrop = document.createElement('div');
    backdrop.className = 'modal-backdrop';
    backdrop.addEventListener('click', (e) => {
      if (e.target === backdrop) {
        state.searchOpen = false;
        render();
      }
    });

    const card = document.createElement('div');
    card.className = 'modal-card';
    card.style.maxWidth = '640px';
    card.setAttribute('data-testid', 'search-modal');

    const form = document.createElement('form');
    form.style.display = 'flex';
    form.style.flexDirection = 'column';
    form.style.gap = '0.6rem';

    const topRow = document.createElement('div');
    topRow.style.display = 'flex';
    topRow.style.gap = '0.5rem';

    const input = document.createElement('input');
    input.type = 'search';
    input.className = 'input';
    input.value = state.searchQuery;
    input.placeholder = 'Buscar documentos (Híbrida, Textual, Semântica ou Metadados)...';
    input.setAttribute('data-testid', 'search-query-input');

    const modeSelect = document.createElement('select');
    modeSelect.className = 'select';
    modeSelect.style.width = 'auto';
    modeSelect.setAttribute('data-testid', 'search-mode-select');
    for (const [val, label] of [
      ['hybrid', 'Híbrida'],
      ['textual', 'Textual'],
      ['semantic', 'Semântica'],
      ['metadata', 'Metadados'],
    ] as const) {
      const opt = document.createElement('option');
      opt.value = val;
      opt.textContent = label;
      opt.selected = state.searchMode === val;
      modeSelect.appendChild(opt);
    }

    const searchSubmit = document.createElement('button');
    searchSubmit.type = 'submit';
    searchSubmit.className = 'btn btn-primary btn-sm';
    searchSubmit.setAttribute('data-testid', 'search-submit-btn');
    searchSubmit.disabled = state.searchLoading;
    searchSubmit.textContent = state.searchLoading ? 'Buscando...' : 'Buscar';

    topRow.append(input, modeSelect, searchSubmit);

    const filtersGrid = document.createElement('div');
    filtersGrid.className = 'search-filters-grid';

    const nbFilter = document.createElement('select');
    nbFilter.className = 'select';
    const allNbOpt = document.createElement('option');
    allNbOpt.value = '';
    allNbOpt.textContent = 'Todos os Cadernos';
    nbFilter.appendChild(allNbOpt);
    for (const nb of state.notebooks) {
      const opt = document.createElement('option');
      opt.value = nb.id;
      opt.textContent = nb.name;
      opt.selected = state.searchNotebookId === nb.id;
      nbFilter.appendChild(opt);
    }

    const tagFilter = document.createElement('input');
    tagFilter.type = 'text';
    tagFilter.className = 'input';
    tagFilter.placeholder = 'Filtrar por tag (opcional)';
    tagFilter.value = state.searchTag;

    const originFilter = document.createElement('input');
    originFilter.type = 'text';
    originFilter.className = 'input';
    originFilter.placeholder = 'Origem (manual, clipper, pdf...)';
    originFilter.value = state.searchOrigin;

    filtersGrid.append(nbFilter, tagFilter, originFilter);
    form.append(topRow, filtersGrid);

    form.addEventListener('submit', async (e) => {
      e.preventDefault();
      state.searchQuery = input.value;
      state.searchMode = modeSelect.value as SearchMode;
      state.searchNotebookId = nbFilter.value;
      state.searchTag = tagFilter.value.trim();
      state.searchOrigin = originFilter.value.trim();
      state.searchLoading = true;
      render();
      try {
        const res = await api.searchDocuments(state.activeWorkspaceId, {
          query: state.searchQuery,
          mode: state.searchMode,
          notebook_id: state.searchNotebookId || undefined,
          tag: state.searchTag || undefined,
          origin: state.searchOrigin || undefined,
        });
        state.searchResults = res.items;
        state.searchTotal = res.total;
        state.searchTookMs = res.took_ms;
      } catch (err: unknown) {
        handleApiError(err);
      } finally {
        state.searchLoading = false;
        render();
      }
    });

    const resultsBox = document.createElement('div');
    resultsBox.style.maxHeight = '300px';
    resultsBox.style.overflowY = 'auto';

    if (state.searchTookMs !== null) {
      const stats = document.createElement('p');
      stats.style.fontSize = '0.75rem';
      stats.style.color = 'var(--text-secondary)';
      stats.style.margin = '0 0 0.5rem 0';
      stats.textContent = `${state.searchTotal} resultado(s) em ${state.searchTookMs} ms (${state.searchMode})`;
      resultsBox.appendChild(stats);
    }

    for (const hit of state.searchResults) {
      const itemBtn = document.createElement('button');
      itemBtn.type = 'button';
      itemBtn.className = 'search-hit-item';
      itemBtn.setAttribute('data-testid', `search-hit-${hit.document_id}`);

      const hitTop = document.createElement('div');
      hitTop.style.display = 'flex';
      hitTop.style.justifyContent = 'space-between';
      hitTop.style.alignItems = 'center';
      const hitTitle = document.createElement('strong');
      hitTitle.textContent = hit.title;
      const hitMeta = document.createElement('span');
      hitMeta.className = 'badge';
      hitMeta.textContent = `v${hit.current_version} • ${hit.score.toFixed(2)}`;
      hitTop.append(hitTitle, hitMeta);

      const snippet = document.createElement('span');
      snippet.style.fontSize = '0.8rem';
      snippet.style.color = 'var(--text-secondary)';
      snippet.textContent = hit.snippet || `Origem: ${hit.origin}`;

      itemBtn.append(hitTop, snippet);
      itemBtn.addEventListener('click', () => {
        state.searchOpen = false;
        void (async () => {
          state.activeNotebookId = hit.notebook_id;
          state.documents = await api.listDocuments(state.activeWorkspaceId, hit.notebook_id);
          await selectDocument(hit.document_id);
        })();
      });
      resultsBox.appendChild(itemBtn);
    }

    card.append(form, resultsBox);
    backdrop.appendChild(card);
    setTimeout(() => input.focus(), 0);
    return backdrop;
  };

  const buildActionModal = (modal: NonNullable<BackofficeState['modal']>): HTMLElement => {
    const backdrop = document.createElement('div');
    backdrop.className = 'modal-backdrop';
    backdrop.addEventListener('click', (e) => {
      if (e.target === backdrop) {
        state.modal = null;
        render();
      }
    });

    const card = document.createElement('div');
    card.className = 'modal-card';

    if (modal.kind === 'confirm-delete-collection') {
      const h3 = document.createElement('h3');
      h3.style.margin = '0';
      h3.textContent = 'Excluir Coleção';
      const p = document.createElement('p');
      p.style.margin = '0';
      p.style.fontSize = '0.9rem';
      p.textContent =
        modal.notebookCount > 0
          ? `A coleção "${modal.collection.name}" possui ${modal.notebookCount} caderno(s). Deseja realmente tentar excluí-la?`
          : `Confirma a exclusão da coleção "${modal.collection.name}"?`;

      const actions = document.createElement('div');
      actions.className = 'modal-actions';
      const cancel = document.createElement('button');
      cancel.type = 'button';
      cancel.className = 'btn btn-secondary';
      cancel.textContent = 'Cancelar';
      cancel.addEventListener('click', () => {
        state.modal = null;
        render();
      });
      const confirm = document.createElement('button');
      confirm.type = 'button';
      confirm.className = 'btn btn-danger';
      confirm.textContent = 'Confirmar exclusão';
      confirm.addEventListener('click', async () => {
        state.modal = null;
        try {
          await api.deleteCollection(state.activeWorkspaceId, modal.collection.id);
          await loadWorkspaceData(state.activeWorkspaceId);
        } catch (err: unknown) {
          handleApiError(err);
        }
      });
      actions.append(cancel, confirm);
      card.append(h3, p, actions);
      backdrop.appendChild(card);
      return backdrop;
    }

    const form = document.createElement('form');
    const h3 = document.createElement('h3');
    h3.style.margin = '0';
    if (modal.kind === 'workspace') {
      h3.textContent = 'Novo Workspace';
    } else if (modal.kind === 'collection') {
      h3.textContent = modal.editing ? 'Editar Coleção' : 'Nova Coleção';
    } else {
      h3.textContent = modal.editing ? 'Editar Caderno' : 'Novo Caderno';
    }

    const nameGroup = document.createElement('div');
    nameGroup.className = 'form-group';
    const nameLabel = document.createElement('label');
    nameLabel.textContent = 'Nome';
    const nameInput = document.createElement('input');
    nameInput.className = 'input';
    nameInput.required = true;
    nameInput.value =
      modal.kind === 'collection' || modal.kind === 'notebook' ? (modal.editing?.name ?? '') : '';
    nameGroup.append(nameLabel, nameInput);

    form.append(h3, nameGroup);

    const actions = document.createElement('div');
    actions.className = 'modal-actions';
    const cancel = document.createElement('button');
    cancel.type = 'button';
    cancel.className = 'btn btn-secondary';
    cancel.textContent = 'Cancelar';
    cancel.addEventListener('click', () => {
      state.modal = null;
      render();
    });
    const save = document.createElement('button');
    save.type = 'submit';
    save.className = 'btn btn-primary';
    save.textContent = 'Salvar';
    actions.append(cancel, save);
    form.appendChild(actions);

    form.addEventListener('submit', async (e) => {
      e.preventDefault();
      const name = nameInput.value.trim();
      if (!name) return;
      state.modal = null;
      try {
        if (modal.kind === 'workspace') {
          const ws = await api.createWorkspace(name);
          state.workspaces = await api.listWorkspaces();
          await loadWorkspaceData(ws.id);
        } else if (modal.kind === 'collection') {
          if (modal.editing) {
            await api.updateCollection(state.activeWorkspaceId, modal.editing.id, name);
          } else {
            await api.createCollection(state.activeWorkspaceId, name);
          }
          await loadWorkspaceData(state.activeWorkspaceId);
        } else {
          if (modal.editing) {
            await api.updateNotebook(state.activeWorkspaceId, modal.editing.id, name);
          } else {
            await api.createNotebook(state.activeWorkspaceId, modal.collectionId, name);
          }
          await loadWorkspaceData(state.activeWorkspaceId);
        }
      } catch (err: unknown) {
        handleApiError(err);
      }
    });

    card.appendChild(form);
    backdrop.appendChild(card);
    setTimeout(() => nameInput.focus(), 0);
    return backdrop;
  };

  const bootstrap = async (): Promise<void> => {
    try {
      state.workspaces = await api.listWorkspaces();
      if (!state.activeWorkspaceId && state.workspaces[0]) {
        state.activeWorkspaceId = state.workspaces[0].id;
      }
      if (state.activeWorkspaceId) {
        await loadWorkspaceData(state.activeWorkspaceId);
      } else {
        render();
      }
    } catch (err: unknown) {
      handleApiError(err);
    }
  };

  void bootstrap();
}

function loadCollapseState(): UiCollapseState {
  try {
    const raw = window.localStorage.getItem(UI_STATE_KEY);
    if (!raw) return { sidebarCollapsed: false, inspectorCollapsed: false };
    const parsed: unknown = JSON.parse(raw);
    if (typeof parsed === 'object' && parsed !== null) {
      const record = parsed as Record<string, unknown>;
      return {
        sidebarCollapsed: record.sidebarCollapsed === true,
        inspectorCollapsed: record.inspectorCollapsed === true,
      };
    }
  } catch {
    // Ignora estado inválido no armazenamento local.
  }
  return { sidebarCollapsed: false, inspectorCollapsed: false };
}

function saveCollapseState(state: UiCollapseState): void {
  try {
    window.localStorage.setItem(UI_STATE_KEY, JSON.stringify(state));
  } catch {
    // Ignora falha de escrita no armazenamento local.
  }
}

function formatShortDate(iso: string): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  return date.toLocaleDateString('pt-BR');
}
