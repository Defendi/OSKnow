import createDOMPurify from 'dompurify';
import TurndownService from 'turndown';

const FORBIDDEN_TAGS = ['script', 'iframe', 'object', 'embed', 'form', 'style', 'noscript'];

/**
 * Sanitiza HTML arbitrário removendo scripts, handlers inline (on*), iframes e URIs perigosas.
 */
export function sanitizeHtml(dirtyHtml: string, win: Window = window): string {
  const purifier = createDOMPurify(win as unknown as Parameters<typeof createDOMPurify>[0]);

  const clean = purifier.sanitize(dirtyHtml, {
    FORBID_TAGS: FORBIDDEN_TAGS,
    FORBID_ATTR: ['onerror', 'onload', 'onclick', 'onmouseover', 'onfocus', 'onblur', 'style'],
    ALLOW_DATA_ATTR: false,
    ALLOWED_URI_REGEXP: /^(?:(?:https?|mailto|tel):|[^a-z]|[a-z+.-]+(?:[^a-z+.:-]|$))/i,
  });

  // Segunda camada defensiva para garantir zero javascript:/vbscript: ou handlers residuais.
  const doc = win.document.implementation.createHTMLDocument('sanitized');
  const container = doc.createElement('div');
  container.innerHTML = clean;

  for (const tag of FORBIDDEN_TAGS) {
    for (const el of Array.from(container.querySelectorAll(tag))) {
      el.remove();
    }
  }

  for (const el of Array.from(container.querySelectorAll('*'))) {
    for (const attr of Array.from(el.attributes)) {
      const name = attr.name.toLowerCase();
      const val = attr.value.trim().toLowerCase();
      if (name.startsWith('on')) {
        el.removeAttribute(attr.name);
        continue;
      }
      if (
        (name === 'href' || name === 'src' || name === 'xlink:href' || name === 'action') &&
        (val.startsWith('javascript:') ||
          val.startsWith('vbscript:') ||
          val.startsWith('data:text/html'))
      ) {
        el.removeAttribute(attr.name);
      }
    }
  }

  return container.innerHTML;
}

/**
 * Converte HTML sanitizado para Markdown limpo.
 */
export function htmlToMarkdown(cleanHtml: string): string {
  const service = new TurndownService({
    headingStyle: 'atx',
    codeBlockStyle: 'fenced',
    bulletListMarker: '-',
  });

  service.addRule('tableCell', {
    filter: ['th', 'td'],
    replacement(content) {
      return ` ${content.replace(/\s+/g, ' ').trim()} |`;
    },
  });

  service.addRule('tableRow', {
    filter: 'tr',
    replacement(content, node) {
      const row = `|${content}`;
      const parent = node.parentNode;
      const isHeader =
        parent?.nodeName === 'THEAD' ||
        (parent?.nodeName === 'TBODY' &&
          node === parent.firstChild &&
          node.querySelectorAll('th').length > 0);
      if (isHeader) {
        const cols = Array.from(node.childNodes).filter(
          (c) => c.nodeName === 'TH' || c.nodeName === 'TD',
        ).length;
        const sep = `|${' --- |'.repeat(Math.max(cols, 1))}`;
        return `${row}\n${sep}\n`;
      }
      return `${row}\n`;
    },
  });

  service.addRule('table', {
    filter: 'table',
    replacement(content) {
      return `\n\n${content.trim()}\n\n`;
    },
  });

  return service.turndown(cleanHtml).trim();
}
