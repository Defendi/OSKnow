import { StrictMode, useEffect, useState } from 'react';

export type CaptureMode = 'full' | 'article' | 'excerpt' | 'element' | 'image' | 'table';
export type ThemeMode = 'light' | 'dark';

const CAPTURE_MODES: Array<{ id: CaptureMode; label: string }> = [
  { id: 'article', label: 'Artigo' },
  { id: 'full', label: 'Página' },
  { id: 'excerpt', label: 'Trecho' },
  { id: 'element', label: 'Elemento' },
  { id: 'image', label: 'Imagem' },
  { id: 'table', label: 'Tabela' },
];

const THEME_KEY = 'osknow_theme';

export function App() {
  const [theme, setTheme] = useState<ThemeMode>(() => {
    try {
      return window.localStorage.getItem(THEME_KEY) === 'dark' ? 'dark' : 'light';
    } catch {
      return 'light';
    }
  });
  const [mode, setMode] = useState<CaptureMode>('article');
  const [title, setTitle] = useState('');
  const [content, setContent] = useState('');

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

  return (
    <div
      className="flex min-h-[480px] w-[400px] flex-col"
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
      </header>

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
              onClick={() => setMode(item.id)}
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

      <main className="flex flex-1 flex-col gap-3 p-3">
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
            className="min-h-[180px] flex-1 resize-none rounded-md border p-2.5 text-xs leading-relaxed"
            style={{
              backgroundColor: 'var(--bg-surface)',
              borderColor: 'var(--border-subtle)',
            }}
          />
        </div>
      </main>

      <footer
        className="flex items-center justify-between gap-2 border-t px-3 py-2.5"
        style={{ backgroundColor: 'var(--bg-surface)', borderColor: 'var(--border-subtle)' }}
      >
        <button
          type="button"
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
          className="rounded-md px-3 py-1.5 text-xs font-semibold text-white cursor-pointer"
          style={{ backgroundColor: 'var(--accent-primary)' }}
        >
          Salvar no OSKnow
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
