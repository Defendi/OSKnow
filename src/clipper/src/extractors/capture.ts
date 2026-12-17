import { htmlToMarkdown, sanitizeHtml } from '@/extractors/sanitize';
import { Readability } from '@mozilla/readability';

export type CaptureMode = 'full_page' | 'article' | 'selection' | 'element' | 'image' | 'table';

export interface CaptureMetadata {
  url: string;
  title: string;
  domain: string;
  capturedAt: string;
  mode: CaptureMode;
}

export interface CaptureResult {
  metadata: CaptureMetadata;
  html: string;
  markdown: string;
  usedFallback?: boolean;
}

export interface CaptureOptions {
  mode: CaptureMode;
  selector?: string;
  doc?: Document;
  win?: Window;
}

export function extractDomain(rawUrl: string): string {
  try {
    return new URL(rawUrl).hostname || 'desconhecido';
  } catch {
    return 'desconhecido';
  }
}

export function buildMetadata(
  mode: CaptureMode,
  doc: Document,
  titleOverride?: string,
): CaptureMetadata {
  const url = doc.location?.href ?? '';
  const rawTitle = (titleOverride ?? doc.title ?? '').trim();
  return {
    url,
    title: rawTitle || 'Sem título',
    domain: extractDomain(url),
    capturedAt: new Date().toISOString(),
    mode,
  };
}

export function captureContent(options: CaptureOptions): CaptureResult {
  const doc = options.doc ?? document;
  const win = options.win ?? doc.defaultView ?? window;

  switch (options.mode) {
    case 'full_page':
      return extractFullPage(doc, win);
    case 'article':
      return extractArticle(doc, win);
    case 'selection':
      return extractSelection(doc, win);
    case 'element':
      return extractElement(doc, win, options.selector);
    case 'image':
      return extractImage(doc, win, options.selector);
    case 'table':
      return extractTable(doc, win, options.selector);
  }
}

function extractFullPage(doc: Document, win: Window): CaptureResult {
  const rawHtml = doc.body?.innerHTML ?? doc.documentElement?.innerHTML ?? '';
  const cleanHtml = sanitizeHtml(rawHtml, win);
  return {
    metadata: buildMetadata('full_page', doc),
    html: cleanHtml,
    markdown: htmlToMarkdown(cleanHtml),
  };
}

function extractArticle(doc: Document, win: Window): CaptureResult {
  try {
    const cloned = doc.cloneNode(true) as Document;
    const reader = new Readability(cloned);
    const parsed = reader.parse();

    if (parsed?.content && parsed.content.trim().length > 0) {
      const cleanHtml = sanitizeHtml(parsed.content, win);
      const md = htmlToMarkdown(cleanHtml);
      if (md.trim().length > 0) {
        return {
          metadata: buildMetadata('article', doc, parsed.title || undefined),
          html: cleanHtml,
          markdown: md,
          usedFallback: false,
        };
      }
    }
  } catch {
    // Segue para o fallback seguro se o Readability falhar em DOM incomum.
  }

  const fallbackRoot = doc.querySelector('main, article') ?? doc.body;
  const rawFallback = fallbackRoot?.innerHTML ?? '';
  const cleanHtml = sanitizeHtml(rawFallback, win);
  const textFallback = cleanHtml ? htmlToMarkdown(cleanHtml) : (doc.body?.textContent ?? '').trim();

  return {
    metadata: buildMetadata('article', doc),
    html: cleanHtml,
    markdown: textFallback,
    usedFallback: true,
  };
}

function extractSelection(doc: Document, win: Window): CaptureResult {
  const selection = win.getSelection?.();
  if (!selection || selection.rangeCount === 0 || selection.isCollapsed) {
    return {
      metadata: buildMetadata('selection', doc),
      html: '',
      markdown: '',
      usedFallback: true,
    };
  }

  const container = doc.createElement('div');
  for (let i = 0; i < selection.rangeCount; i += 1) {
    const range = selection.getRangeAt(i);
    container.appendChild(range.cloneContents());
  }

  const cleanHtml = sanitizeHtml(container.innerHTML, win);
  return {
    metadata: buildMetadata('selection', doc),
    html: cleanHtml,
    markdown: htmlToMarkdown(cleanHtml),
  };
}

function extractElement(doc: Document, win: Window, selector?: string): CaptureResult {
  const target = selector
    ? doc.querySelector(selector)
    : (doc.querySelector('[data-osknow-selected="true"]') ?? doc.querySelector('main, article'));

  if (!target) {
    return {
      metadata: buildMetadata('element', doc),
      html: '',
      markdown: '',
      usedFallback: true,
    };
  }

  const cleanHtml = sanitizeHtml(target.outerHTML, win);
  return {
    metadata: buildMetadata('element', doc),
    html: cleanHtml,
    markdown: htmlToMarkdown(cleanHtml),
  };
}

function extractImage(doc: Document, win: Window, selector?: string): CaptureResult {
  const img = (
    selector ? doc.querySelector(selector) : doc.querySelector('img[src]')
  ) as HTMLImageElement | null;

  if (!img) {
    return {
      metadata: buildMetadata('image', doc),
      html: '',
      markdown: '',
      usedFallback: true,
    };
  }

  const rawSrc = img.getAttribute('src') ?? '';
  let absoluteSrc = rawSrc;
  try {
    absoluteSrc = new URL(rawSrc, doc.location?.href || 'https://localhost').toString();
  } catch {
    absoluteSrc = rawSrc;
  }

  const alt = (img.getAttribute('alt') ?? '').trim();
  const width = img.naturalWidth || Number(img.getAttribute('width') ?? 0);
  const height = img.naturalHeight || Number(img.getAttribute('height') ?? 0);
  const figcaption = img.closest('figure')?.querySelector('figcaption')?.textContent?.trim() ?? '';

  const imgWrapper = doc.createElement('figure');
  const cleanImg = doc.createElement('img');
  cleanImg.setAttribute('src', absoluteSrc);
  if (alt) cleanImg.setAttribute('alt', alt);
  if (width > 0) cleanImg.setAttribute('width', String(width));
  if (height > 0) cleanImg.setAttribute('height', String(height));
  imgWrapper.appendChild(cleanImg);

  if (figcaption) {
    const cap = doc.createElement('figcaption');
    cap.textContent = figcaption;
    imgWrapper.appendChild(cap);
  }

  const cleanHtml = sanitizeHtml(imgWrapper.outerHTML, win);
  const dimensions = width > 0 && height > 0 ? `\n\nDimensões: ${width}x${height}` : '';
  const captionMd = figcaption ? `\n\n_${figcaption}_` : '';
  const markdown = `![${alt || 'Imagem'}](${absoluteSrc})${captionMd}${dimensions}`;

  return {
    metadata: buildMetadata('image', doc, alt || undefined),
    html: cleanHtml,
    markdown,
  };
}

function extractTable(doc: Document, win: Window, selector?: string): CaptureResult {
  const table = (
    selector ? doc.querySelector(selector) : doc.querySelector('table')
  ) as HTMLTableElement | null;

  if (!table) {
    return {
      metadata: buildMetadata('table', doc),
      html: '',
      markdown: '',
      usedFallback: true,
    };
  }

  const cleanHtml = sanitizeHtml(table.outerHTML, win);
  const rows = Array.from(table.querySelectorAll('tr'));
  const mdLines: string[] = [];

  rows.forEach((row, index) => {
    const cells = Array.from(row.querySelectorAll('th, td')).map((cell) =>
      (cell.textContent ?? '').replace(/\s+/g, ' ').trim().replace(/\|/g, '\\|'),
    );
    if (cells.length === 0) return;

    mdLines.push(`| ${cells.join(' | ')} |`);
    if (index === 0) {
      mdLines.push(`| ${cells.map(() => '---').join(' | ')} |`);
    }
  });

  return {
    metadata: buildMetadata('table', doc),
    html: cleanHtml,
    markdown: mdLines.join('\n'),
  };
}
