import type { CaptureMode, CaptureResult } from '@/extractors/capture';
import {
  type CaptureSubmissionPayload,
  ClipperApiClient,
  ClipperApiError,
  type ClipperNotebook,
  type ClipperWorkspace,
  filterWritableNotebooks,
  getStoredInstanceUrl,
  isNotebookWritable,
  setStoredInstanceUrl,
} from '@/services/api';
import { downloadMarkdownFile } from '@/services/markdown-export';
import { OfflineCaptureQueue, createCaptureId } from '@/services/offline-queue';
import { StrictMode, useCallback, useEffect, useMemo, useState } from 'react';
import browser from 'webextension-polyfill';

export type ThemeMode = 'light' | 'dark';

const CAPTURE_MODES: Array<{ id: CaptureMode; label: string }> = [
  { id: 'article', label: 'Artigo' },
  { id: 'full_page', label: 'Página' },
  { id: 'selection', label: 'Trecho' },
  { id: 'element', label: 'Elemento' },
  { id: 'image', label: 'Imagem' },
  { id: 'table', label: 'Tabela' },
];

const THEME_KEY = 'osknow_theme';

function parseCommaList(raw: string): string[] {
  return raw
    .split(',')
    .map((item) => item.trim())
    .filter((item) => item.length > 0);
}

export function App() {
  const [theme, setTheme] = useState<ThemeMode>(() => {
    try {
      return window.localStorage.getItem(THEME_KEY) === 'dark' ? 'dark' : 'light';
    } catch {
      return 'light';
    }
  });
  const [instanceUrl, setInstanceUrl] = useState<string>(() => getStoredInstanceUrl());
  const [showSettings, setShowSettings] = useState(false);
  const [urlDraft, setUrlDraft] = useState<string>(() => getStoredInstanceUrl());

  const [mode, setMode] = useState<CaptureMode>('article');
  const [title, setTitle] = useState('');
  const [content, setContent] = useState('');
  const [notes, setNotes] = useState('');
  const [tagsText, setTagsText] = useState('');
  const [categoriesText, setCategoriesText] = useState('');
  const [sourceUrl, setSourceUrl] = useState('');
  const [domain, setDomain] = useState('');
  const [capturedAt, setCapturedAt] = useState<string>(() => new Date().toISOString());

  const [authenticated, setAuthenticated] = useState<boolean>(false);
  const [workspaces, setWorkspaces] = useState<ClipperWorkspace[]>([]);
  const [selectedWorkspaceId, setSelectedWorkspaceId] = useState<string>('');
  const [notebooks, setNotebooks] = useState<ClipperNotebook[]>([]);
  const [selectedNotebookId, setSelectedNotebookId] = useState<string>('');

  const [pendingCount, setPendingCount] = useState<number>(0);
  const [isSending, setIsSending] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);

  const api = useMemo(() => new ClipperApiClient(instanceUrl), [instanceUrl]);
  const offlineQueue = useMemo(() => new OfflineCaptureQueue(), []);

  useEffect(() => {
    if (theme === 'dark') {
      document.documentElement.setAttribute('data-theme', 'dark');
    } else {
      document.documentElement.removeAttribute('data-theme');
    }
    try {
      window.localStorage.setItem(THEME_KEY, theme);
    } catch {
      // Ignora indisponibilidade de localStorage em contexto restrito.
    }
  }, [theme]);

  const refreshPendingCount = useCallback(async () => {
    try {
      const items = await offlineQueue.list();
      setPendingCount(items.length);
    } catch {
      setPendingCount(0);
    }
  }, [offlineQueue]);

  const loadNotebooks = useCallback(
    async (workspaceId: string) => {
      if (!workspaceId) return;
      try {
        const list = await api.listNotebooks(workspaceId);
        setNotebooks(list);
        const writable = filterWritableNotebooks(list);
        setSelectedNotebookId(writable[0]?.id ?? '');
      } catch {
        setNotebooks([]);
        setSelectedNotebookId('');
      }
    },
    [api],
  );

  const loadSessionAndTargets = useCallback(async () => {
    try {
      const session = await api.checkSession();
      setAuthenticated(true);
      const wsList = await api.listWorkspaces();
      setWorkspaces(wsList);
      const initialWs = session.workspace?.id ?? wsList[0]?.id ?? '';
      setSelectedWorkspaceId(initialWs);
      if (initialWs) {
        await loadNotebooks(initialWs);
      }
    } catch (err: unknown) {
      if (err instanceof ClipperApiError && err.isUnauthorized) {
        setAuthenticated(false);
      }
    }
  }, [api, loadNotebooks]);

  const requestCapture = useCallback(async (selectedMode: CaptureMode) => {
    setMode(selectedMode);
    setNotice(null);

    try {
      const tabs = await browser.tabs.query({ active: true, currentWindow: true });
      const activeTab = tabs[0];
      if (!activeTab?.id) {
        setNotice('Nenhuma aba ativa encontrada. Você pode escrever uma nota manual abaixo.');
        return;
      }

      const tabUrl = activeTab.url ?? '';
      if (
        tabUrl.startsWith('chrome://') ||
        tabUrl.startsWith('about:') ||
        tabUrl.startsWith('moz-extension://') ||
        tabUrl.startsWith('chrome-extension://')
      ) {
        setNotice(
          'Esta página interna do navegador é protegida contra scripts. Você pode criar uma nota manual rápida abaixo.',
        );
        setTitle(activeTab.title ?? 'Nota rápida');
        setSourceUrl(tabUrl);
        setCapturedAt(new Date().toISOString());
        return;
      }

      const result = (await browser.tabs.sendMessage(activeTab.id, {
        type: 'CAPTURE_CONTENT',
        mode: selectedMode,
      })) as CaptureResult | undefined;

      if (result) {
        setTitle(result.metadata.title);
        setContent(result.markdown);
        setSourceUrl(result.metadata.url);
        setDomain(result.metadata.domain);
        setCapturedAt(result.metadata.capturedAt);
        if (result.usedFallback) {
          setNotice('Conteúdo extraído com fallback seguro para esta página.');
        }
      }
    } catch {
      setNotice(
        'Não foi possível acessar o conteúdo desta página. Use o campo abaixo para uma nota manual.',
      );
    }
  }, []);

  const handleFlushQueue = useCallback(async () => {
    const res = await offlineQueue.flush((wsId, payload) => api.sendCapture(wsId, payload));
    await refreshPendingCount();
    if (res.sentCount > 0) {
      setNotice(`${res.sentCount} captura(s) pendente(s) sincronizada(s) com sucesso.`);
    } else if (res.remainingCount > 0 && res.lastError) {
      setNotice(`Pendências mantidas offline: ${res.lastError}`);
    }
  }, [api, offlineQueue, refreshPendingCount]);

  useEffect(() => {
    void requestCapture('article');
    void loadSessionAndTargets();
    void refreshPendingCount();
  }, [requestCapture, loadSessionAndTargets, refreshPendingCount]);

  useEffect(() => {
    const onOnline = (): void => {
      void handleFlushQueue();
    };
    window.addEventListener('online', onOnline);
    return () => window.removeEventListener('online', onOnline);
  }, [handleFlushQueue]);

  const handleExportMarkdown = (): void => {
    downloadMarkdownFile({
      title: title.trim() || 'Sem título',
      content,
      sourceUrl,
      domain,
      capturedAt,
      mode,
      tags: parseCommaList(tagsText),
      categories: parseCommaList(categoriesText),
      notes,
    });
    setNotice('Arquivo Markdown exportado localmente.');
  };

  const handleSaveToOSKnow = async (): Promise<void> => {
    if (!selectedWorkspaceId || !selectedNotebookId) {
      setNotice('Selecione um Workspace e um Caderno com permissão de edição.');
      return;
    }

    const payload: CaptureSubmissionPayload = {
      notebook_id: selectedNotebookId,
      title: title.trim() || 'Sem título',
      content,
      notes: notes.trim() || undefined,
      tags: parseCommaList(tagsText),
      categories: parseCommaList(categoriesText),
      source_url: sourceUrl,
      domain,
      captured_at: capturedAt,
      mode,
    };

    setIsSending(true);
    setNotice(null);

    try {
      await api.sendCapture(selectedWorkspaceId, payload);
      setNotice('Captura salva no OSKnow com sucesso!');
    } catch (err: unknown) {
      const shouldQueue =
        !navigator.onLine ||
        (err instanceof ClipperApiError && (err.isNetworkError || err.isUnauthorized));

      if (shouldQueue) {
        await offlineQueue.enqueue({
          id: createCaptureId(),
          workspaceId: selectedWorkspaceId,
          payload,
          createdAt: new Date().toISOString(),
          lastError: err instanceof Error ? err.message : 'Sem conexão',
        });
        await refreshPendingCount();
        setNotice(
          err instanceof ClipperApiError && err.isUnauthorized
            ? 'Sessão expirada. Captura salva no cache offline; faça login para sincronizar.'
            : 'Sem conexão. Captura salva no cache offline (IndexedDB) para reenvio automático.',
        );
      } else {
        setNotice(err instanceof Error ? err.message : 'Falha ao salvar captura.');
      }
    } finally {
      setIsSending(false);
    }
  };

  const writableNotebooks = filterWritableNotebooks(notebooks);

  return (
    <div
      className="flex min-h-[540px] w-[400px] flex-col"
      style={{ backgroundColor: 'var(--bg-canvas)', color: 'var(--text-primary)' }}
    >
      <header
        className="flex items-center justify-between border-b px-3 py-2.5"
        style={{ backgroundColor: 'var(--bg-surface)', borderColor: 'var(--border-subtle)' }}
      >
        <div className="flex items-center gap-2">
          <img
            src={theme === 'dark' ? '/images/osknow-mark-dark.svg' : '/images/osknow-mark.svg'}
            alt="OSKnow"
            className="h-5 w-5"
          />
          <span className="text-sm font-bold tracking-tight">OSKnow Clipper</span>
        </div>
        <div className="flex items-center gap-1.5">
          {pendingCount > 0 && (
            <button
              type="button"
              onClick={() => void handleFlushQueue()}
              className="rounded-md border px-2 py-1 text-[11px] font-medium cursor-pointer"
              style={{
                backgroundColor: 'var(--accent-subtle)',
                borderColor: 'var(--accent-primary)',
                color: 'var(--accent-primary)',
              }}
            >
              Reenviar ({pendingCount})
            </button>
          )}
          <button
            type="button"
            onClick={() => setShowSettings((prev) => !prev)}
            className="rounded-md border px-2 py-1 text-xs font-medium cursor-pointer"
            style={{
              backgroundColor: 'var(--bg-sidebar)',
              borderColor: 'var(--border-subtle)',
              color: 'var(--text-secondary)',
            }}
          >
            Config
          </button>
          <button
            type="button"
            data-testid="clipper-theme-toggle"
            onClick={() => setTheme((prev) => (prev === 'dark' ? 'light' : 'dark'))}
            className="rounded-md border px-2 py-1 text-xs font-medium cursor-pointer"
            style={{
              backgroundColor: 'var(--bg-sidebar)',
              borderColor: 'var(--border-subtle)',
              color: 'var(--text-secondary)',
            }}
          >
            {theme === 'dark' ? 'Claro' : 'Escuro'}
          </button>
        </div>
      </header>

      {showSettings && (
        <section
          className="flex flex-col gap-2 border-b p-3"
          style={{ backgroundColor: 'var(--bg-sidebar)', borderColor: 'var(--border-subtle)' }}
        >
          <label
            htmlFor="instance-url"
            className="text-xs font-medium"
            style={{ color: 'var(--text-secondary)' }}
          >
            URL da instância OSKnow
          </label>
          <div className="flex gap-1.5">
            <input
              id="instance-url"
              type="url"
              value={urlDraft}
              onChange={(e) => setUrlDraft(e.target.value)}
              className="flex-1 rounded-md border px-2 py-1 text-xs"
              style={{ backgroundColor: 'var(--bg-surface)', borderColor: 'var(--border-subtle)' }}
            />
            <button
              type="button"
              onClick={() => {
                try {
                  const saved = setStoredInstanceUrl(urlDraft);
                  setInstanceUrl(saved);
                  setShowSettings(false);
                  void loadSessionAndTargets();
                } catch (err: unknown) {
                  setNotice(err instanceof Error ? err.message : 'URL inválida.');
                }
              }}
              className="rounded-md px-2.5 py-1 text-xs font-medium text-white cursor-pointer"
              style={{ backgroundColor: 'var(--accent-primary)' }}
            >
              Salvar
            </button>
          </div>
        </section>
      )}

      <nav
        className="grid grid-cols-3 gap-1 border-b p-2"
        style={{ backgroundColor: 'var(--bg-sidebar)', borderColor: 'var(--border-subtle)' }}
      >
        {CAPTURE_MODES.map((item) => {
          const active = mode === item.id;
          return (
            <button
              key={item.id}
              type="button"
              onClick={() => void requestCapture(item.id)}
              className="rounded-md px-2 py-1.5 text-xs font-medium cursor-pointer transition-colors"
              style={{
                backgroundColor: active ? 'var(--accent-subtle)' : 'transparent',
                color: active ? 'var(--accent-primary)' : 'var(--text-secondary)',
              }}
            >
              {item.label}
            </button>
          );
        })}
      </nav>

      <main className="flex flex-1 flex-col gap-2.5 p-3">
        {!authenticated && (
          <div
            className="flex items-center justify-between gap-2 rounded-md border px-2.5 py-2 text-xs"
            style={{ backgroundColor: 'var(--bg-surface)', borderColor: 'var(--border-subtle)' }}
          >
            <span>Faça login para salvar na nuvem.</span>
            <button
              type="button"
              onClick={() => void browser.tabs.create({ url: api.getLoginUrl() })}
              className="rounded-md px-2.5 py-1 text-xs font-semibold text-white cursor-pointer"
              style={{ backgroundColor: 'var(--accent-primary)' }}
            >
              Entrar
            </button>
          </div>
        )}

        {notice && (
          <output
            className="block rounded-md border px-2.5 py-1.5 text-xs"
            style={{
              backgroundColor: 'var(--bg-sidebar)',
              borderColor: 'var(--border-subtle)',
              color: 'var(--text-secondary)',
            }}
          >
            {notice}
          </output>
        )}

        {authenticated && (
          <div className="grid grid-cols-2 gap-2">
            <div className="flex flex-col gap-1">
              <label
                htmlFor="clipper-workspace"
                className="text-[11px] font-medium"
                style={{ color: 'var(--text-secondary)' }}
              >
                Workspace
              </label>
              <select
                id="clipper-workspace"
                value={selectedWorkspaceId}
                onChange={(e) => {
                  const nextWs = e.target.value;
                  setSelectedWorkspaceId(nextWs);
                  void loadNotebooks(nextWs);
                }}
                className="rounded-md border px-2 py-1 text-xs"
                style={{
                  backgroundColor: 'var(--bg-surface)',
                  borderColor: 'var(--border-subtle)',
                }}
              >
                {workspaces.map((ws) => (
                  <option key={ws.id} value={ws.id}>
                    {ws.name}
                  </option>
                ))}
              </select>
            </div>

            <div className="flex flex-col gap-1">
              <label
                htmlFor="clipper-notebook"
                className="text-[11px] font-medium"
                style={{ color: 'var(--text-secondary)' }}
              >
                Caderno ({writableNotebooks.length} editáveis)
              </label>
              <select
                id="clipper-notebook"
                value={selectedNotebookId}
                onChange={(e) => setSelectedNotebookId(e.target.value)}
                className="rounded-md border px-2 py-1 text-xs"
                style={{
                  backgroundColor: 'var(--bg-surface)',
                  borderColor: 'var(--border-subtle)',
                }}
              >
                {notebooks.map((nb) => {
                  const writable = isNotebookWritable(nb);
                  return (
                    <option key={nb.id} value={nb.id} disabled={!writable}>
                      {writable ? nb.name : `${nb.name} (Somente leitura)`}
                    </option>
                  );
                })}
              </select>
            </div>
          </div>
        )}

        <div className="flex flex-col gap-1">
          <label
            htmlFor="clipper-title"
            className="text-xs font-medium"
            style={{ color: 'var(--text-secondary)' }}
          >
            Título
          </label>
          <input
            id="clipper-title"
            type="text"
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            placeholder="Título da captura..."
            className="rounded-md border px-2.5 py-1.5 text-sm"
            style={{
              backgroundColor: 'var(--bg-surface)',
              borderColor: 'var(--border-subtle)',
            }}
          />
        </div>

        <div className="flex flex-1 flex-col gap-1">
          <label
            htmlFor="clipper-content"
            className="text-xs font-medium"
            style={{ color: 'var(--text-secondary)' }}
          >
            Preview Markdown ({mode})
          </label>
          <textarea
            id="clipper-content"
            value={content}
            onChange={(e) => setContent(e.target.value)}
            placeholder="O conteúdo capturado será exibido aqui para edição antes do envio..."
            className="min-h-[140px] flex-1 resize-none rounded-md border p-2.5 text-xs leading-relaxed"
            style={{
              backgroundColor: 'var(--bg-surface)',
              borderColor: 'var(--border-subtle)',
            }}
          />
        </div>

        <div className="flex flex-col gap-1">
          <label
            htmlFor="clipper-notes"
            className="text-xs font-medium"
            style={{ color: 'var(--text-secondary)' }}
          >
            Anotações pessoais
          </label>
          <input
            id="clipper-notes"
            type="text"
            value={notes}
            onChange={(e) => setNotes(e.target.value)}
            placeholder="Observações rápidas sobre esta captura..."
            className="rounded-md border px-2.5 py-1.5 text-xs"
            style={{ backgroundColor: 'var(--bg-surface)', borderColor: 'var(--border-subtle)' }}
          />
        </div>

        <div className="grid grid-cols-2 gap-2">
          <div className="flex flex-col gap-1">
            <label
              htmlFor="clipper-tags"
              className="text-[11px] font-medium"
              style={{ color: 'var(--text-secondary)' }}
            >
              Tags (vírgula)
            </label>
            <input
              id="clipper-tags"
              type="text"
              value={tagsText}
              onChange={(e) => setTagsText(e.target.value)}
              placeholder="pesquisa, go"
              className="rounded-md border px-2 py-1 text-xs"
              style={{ backgroundColor: 'var(--bg-surface)', borderColor: 'var(--border-subtle)' }}
            />
          </div>
          <div className="flex flex-col gap-1">
            <label
              htmlFor="clipper-categories"
              className="text-[11px] font-medium"
              style={{ color: 'var(--text-secondary)' }}
            >
              Categorias (vírgula)
            </label>
            <input
              id="clipper-categories"
              type="text"
              value={categoriesText}
              onChange={(e) => setCategoriesText(e.target.value)}
              placeholder="arquitetura"
              className="rounded-md border px-2 py-1 text-xs"
              style={{ backgroundColor: 'var(--bg-surface)', borderColor: 'var(--border-subtle)' }}
            />
          </div>
        </div>
      </main>

      <footer
        className="flex items-center justify-between gap-2 border-t px-3 py-2.5"
        style={{ backgroundColor: 'var(--bg-surface)', borderColor: 'var(--border-subtle)' }}
      >
        <button
          type="button"
          onClick={handleExportMarkdown}
          className="rounded-md border px-3 py-1.5 text-xs font-medium cursor-pointer"
          style={{
            backgroundColor: 'var(--bg-surface)',
            borderColor: 'var(--border-subtle)',
          }}
        >
          Exportar .md
        </button>
        <button
          type="button"
          disabled={isSending || !selectedNotebookId}
          onClick={() => void handleSaveToOSKnow()}
          className="rounded-md px-3 py-1.5 text-xs font-semibold text-white cursor-pointer disabled:opacity-50"
          style={{ backgroundColor: 'var(--accent-primary)' }}
        >
          {isSending ? 'Salvando...' : 'Salvar no OSKnow'}
        </button>
      </footer>
    </div>
  );
}

export function RootApp() {
  return (
    <StrictMode>
      <App />
    </StrictMode>
  );
}
