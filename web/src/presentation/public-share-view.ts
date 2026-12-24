import { type ThemeMode, toggleTheme } from '@/application/theme';
import { renderMarkdownToSafeHtml } from '@/domain/markdown';
import type { PublicSharedDocument } from '@/domain/models';
import type { ApiClient } from '@/infrastructure/api-client';

export interface PublicShareViewOptions {
  container: HTMLElement;
  api: ApiClient;
  token: string;
  initialTheme: ThemeMode;
}

/**
 * Garante a presença de <meta name="robots" content="noindex, nofollow"> na página pública /share/:token.
 */
export function ensureNoIndexMetaTag(): void {
  if (typeof document === 'undefined' || !document.head) {
    return;
  }
  let meta = document.head.querySelector<HTMLMetaElement>('meta[name="robots"]');
  if (!meta) {
    meta = document.createElement('meta');
    meta.name = 'robots';
    document.head.appendChild(meta);
  }
  meta.content = 'noindex, nofollow';
}

/**
 * Renderiza a visualização pública somente-leitura (/share/:token) sem exigir autenticação,
 * sem sidebar e sem qualquer acesso ao restante da aplicação.
 */
export async function renderPublicShareView(options: PublicShareViewOptions): Promise<void> {
  const { container, api, token } = options;
  let currentTheme: ThemeMode = options.initialTheme;

  ensureNoIndexMetaTag();

  const renderLoading = (): void => {
    container.innerHTML = '';
    const shell = document.createElement('div');
    shell.className = 'public-share-shell';
    shell.setAttribute('data-testid', 'public-share-view');
    const card = document.createElement('div');
    card.className = 'public-share-status-card';
    card.textContent = 'Carregando documento compartilhado...';
    shell.appendChild(card);
    container.appendChild(shell);
  };

  const renderUnavailable = (message: string): void => {
    container.innerHTML = '';
    const shell = document.createElement('div');
    shell.className = 'public-share-shell';
    shell.setAttribute('data-testid', 'public-share-unavailable');

    const card = document.createElement('div');
    card.className = 'public-share-status-card';
    const heading = document.createElement('h1');
    heading.textContent = 'Link indisponível';
    const desc = document.createElement('p');
    desc.textContent =
      message ||
      'Este link público é inválido, expirou ou foi revogado pelo proprietário do documento.';
    card.append(heading, desc);
    shell.appendChild(card);
    container.appendChild(shell);
  };

  const renderDocument = (doc: PublicSharedDocument): void => {
    container.innerHTML = '';
    if (typeof document !== 'undefined') {
      document.title = `${doc.title} — OSKnow`;
    }

    const shell = document.createElement('div');
    shell.className = 'public-share-shell';
    shell.setAttribute('data-testid', 'public-share-view');

    const topbar = document.createElement('header');
    topbar.className = 'public-share-topbar';

    const brand = document.createElement('div');
    brand.className = 'public-share-brand';
    const brandName = document.createElement('strong');
    brandName.textContent = 'OSKnow';
    const badge = document.createElement('span');
    badge.className = 'badge badge-neutral';
    badge.textContent = 'Somente leitura';
    brand.append(brandName, badge);

    const actions = document.createElement('div');
    actions.className = 'public-share-actions';

    const printBtn = document.createElement('button');
    printBtn.type = 'button';
    printBtn.className = 'btn btn-ghost btn-sm';
    printBtn.textContent = 'Imprimir';
    printBtn.addEventListener('click', () => {
      window.print();
    });

    const themeBtn = document.createElement('button');
    themeBtn.type = 'button';
    themeBtn.className = 'btn btn-ghost btn-sm';
    themeBtn.setAttribute('data-testid', 'public-share-theme-btn');
    themeBtn.textContent = currentTheme === 'dark' ? 'Tema claro' : 'Tema escuro';
    themeBtn.addEventListener('click', () => {
      currentTheme = toggleTheme();
      themeBtn.textContent = currentTheme === 'dark' ? 'Tema claro' : 'Tema escuro';
    });

    actions.append(printBtn, themeBtn);
    topbar.append(brand, actions);

    const article = document.createElement('article');
    article.className = 'public-share-article';

    const docHeader = document.createElement('div');
    docHeader.className = 'public-share-doc-header';

    const h1 = document.createElement('h1');
    h1.setAttribute('data-testid', 'public-share-title');
    h1.textContent = doc.title;

    const meta = document.createElement('p');
    meta.className = 'public-share-meta';
    try {
      const formatted = new Date(doc.updated_at).toLocaleString('pt-BR', {
        day: '2-digit',
        month: '2-digit',
        year: 'numeric',
        hour: '2-digit',
        minute: '2-digit',
      });
      meta.textContent = `Atualizado em ${formatted}`;
    } catch {
      meta.textContent = `Atualizado em ${doc.updated_at}`;
    }
    docHeader.append(h1, meta);

    const contentEl = document.createElement('div');
    contentEl.className = 'public-share-content md-preview-body';
    contentEl.setAttribute('data-testid', 'public-share-content');
    contentEl.innerHTML = renderMarkdownToSafeHtml(doc.content);

    article.append(docHeader, contentEl);

    if (doc.attachments.length > 0) {
      const attSection = document.createElement('section');
      attSection.className = 'public-share-attachments';
      const attTitle = document.createElement('h2');
      attTitle.textContent = `Anexos (${doc.attachments.length})`;
      const attList = document.createElement('ul');
      for (const att of doc.attachments) {
        const li = document.createElement('li');
        const link = document.createElement('a');
        link.href = att.url;
        link.target = '_blank';
        link.rel = 'noopener noreferrer';
        link.textContent = att.filename;
        li.appendChild(link);
        attList.appendChild(li);
      }
      attSection.append(attTitle, attList);
      article.appendChild(attSection);
    }

    shell.append(topbar, article);
    container.appendChild(shell);
  };

  renderLoading();
  try {
    const doc = await api.getPublicSharedDocument(token);
    renderDocument(doc);
  } catch (err) {
    const message =
      err instanceof Error ? err.message : 'Este link público é inválido, expirou ou foi revogado.';
    renderUnavailable(message);
  }
}
