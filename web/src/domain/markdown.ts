import { escapeHtml } from './security';

const ALLOWED_URL_PREFIXES = ['https://', 'http://', '/api/v1/', '/share/'] as const;

const CALLOUT_LABELS: Record<string, string> = {
  NOTE: 'Nota',
  TIP: 'Dica',
  IMPORTANT: 'Importante',
  WARNING: 'Atenção',
  CAUTION: 'Cuidado',
};

/**
 * Valida e normaliza URLs permitidas em links e imagens Markdown.
 * Bloqueia estritamente javascript:, data:, vbscript:, // e qualquer esquema não autorizado.
 */
export function sanitizeMarkdownUrl(raw: string): string | null {
  const trimmed = raw.trim();
  if (!trimmed) {
    return null;
  }
  // Decodifica entidades HTML básicas produzidas pelo escape inicial (&amp;)
  const unescaped = trimmed.replace(/&amp;/g, '&');
  // Remove caracteres de controle invisíveis que poderiam ofuscar esquemas
  let cleaned = '';
  for (let idx = 0; idx < unescaped.length; idx += 1) {
    const code = unescaped.charCodeAt(idx);
    if (code > 31 && code !== 127) {
      cleaned += unescaped[idx];
    }
  }
  const lower = cleaned.toLowerCase();

  if (
    lower.startsWith('javascript:') ||
    lower.startsWith('vbscript:') ||
    lower.startsWith('data:') ||
    lower.startsWith('//')
  ) {
    return null;
  }

  for (const prefix of ALLOWED_URL_PREFIXES) {
    if (lower.startsWith(prefix)) {
      return escapeHtml(cleaned);
    }
  }
  return null;
}

export interface MarkdownRenderOptions {
  resolvedWikiLinks?: ReadonlySet<string>;
}

/**
 * Converte Markdown em HTML seguro usando whitelist fechada de tags e atributos.
 * Toda a entrada bruta é escapada contra HTML/XSS antes da interpretação de blocos e tokens inline.
 */
export function renderMarkdownToSafeHtml(
  markdown: string,
  options?: MarkdownRenderOptions,
): string {
  const escaped = escapeHtml(markdown);
  const lines = escaped.split(/\r?\n/);
  const output: string[] = [];

  let i = 0;
  let inCodeBlock = false;
  let codeLines: string[] = [];

  const flushCodeBlock = (): void => {
    output.push(`<pre class="md-code-block"><code>${codeLines.join('\n')}</code></pre>`);
    codeLines = [];
    inCodeBlock = false;
  };

  while (i < lines.length) {
    const line = lines[i] ?? '';
    const trimmed = line.trim();

    if (trimmed.startsWith('```') || trimmed.startsWith('~~~')) {
      if (!inCodeBlock) {
        inCodeBlock = true;
        codeLines = [];
      } else {
        flushCodeBlock();
      }
      i += 1;
      continue;
    }

    if (inCodeBlock) {
      codeLines.push(line);
      i += 1;
      continue;
    }

    if (trimmed === '') {
      i += 1;
      continue;
    }

    // Linha horizontal
    if (/^(-{3,}|\*{3,}|_{3,})$/.test(trimmed)) {
      output.push('<hr />');
      i += 1;
      continue;
    }

    // Títulos H1..H6
    const headingMatch = /^(#{1,6})\s+(.+)$/.exec(trimmed);
    if (headingMatch) {
      const level = headingMatch[1]?.length ?? 1;
      const text = headingMatch[2] ?? '';
      output.push(`<h${level}>${formatInlineMarkdown(text, options)}</h${level}>`);
      i += 1;
      continue;
    }

    // Callouts (> [!NOTE], > [!TIP], > [!IMPORTANT], > [!WARNING], > [!CAUTION])
    const calloutMatch = /^&gt;\s*\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\]\s*(.*)$/i.exec(trimmed);
    if (calloutMatch) {
      const kind = (calloutMatch[1] ?? 'NOTE').toUpperCase();
      const titleLine = calloutMatch[2]?.trim() ?? '';
      const bodyLines: string[] = [];
      if (titleLine) {
        bodyLines.push(formatInlineMarkdown(titleLine, options));
      }
      i += 1;
      while (i < lines.length) {
        const nextTrimmed = (lines[i] ?? '').trim();
        if (nextTrimmed.startsWith('&gt;')) {
          const content = nextTrimmed.replace(/^&gt;\s?/, '');
          if (content !== '') {
            bodyLines.push(formatInlineMarkdown(content, options));
          }
          i += 1;
        } else {
          break;
        }
      }
      const label = CALLOUT_LABELS[kind] ?? 'Nota';
      output.push(
        `<div class="callout callout-${kind.toLowerCase()}"><p><strong>${label}</strong></p><p>${bodyLines.join('<br />')}</p></div>`,
      );
      continue;
    }

    // Blockquote simples
    if (trimmed.startsWith('&gt;')) {
      const quoteLines: string[] = [];
      while (i < lines.length) {
        const nextTrimmed = (lines[i] ?? '').trim();
        if (nextTrimmed.startsWith('&gt;')) {
          quoteLines.push(formatInlineMarkdown(nextTrimmed.replace(/^&gt;\s?/, ''), options));
          i += 1;
        } else {
          break;
        }
      }
      output.push(`<blockquote><p>${quoteLines.join('<br />')}</p></blockquote>`);
      continue;
    }

    // Tabela Markdown (cabeçalho + separador | --- |)
    if (trimmed.includes('|') && i + 1 < lines.length && isTableSeparatorLine(lines[i + 1] ?? '')) {
      const headers = splitTableRow(trimmed);
      i += 2;
      const rows: string[][] = [];
      while (i < lines.length) {
        const rowTrimmed = (lines[i] ?? '').trim();
        if (!rowTrimmed || !rowTrimmed.includes('|')) {
          break;
        }
        rows.push(splitTableRow(rowTrimmed));
        i += 1;
      }
      const thead = `<thead><tr>${headers.map((h) => `<th>${formatInlineMarkdown(h, options)}</th>`).join('')}</tr></thead>`;
      const tbody = `<tbody>${rows
        .map(
          (r) =>
            `<tr>${headers.map((_, idx) => `<td>${formatInlineMarkdown(r[idx] ?? '', options)}</td>`).join('')}</tr>`,
        )
        .join('')}</tbody>`;
      output.push(`<table>${thead}${tbody}</table>`);
      continue;
    }

    // Listas não ordenadas e Checklists (- [ ] / - [x] / - / *)
    if (/^[-*]\s+/.test(trimmed)) {
      const items: string[] = [];
      while (i < lines.length) {
        const itemTrimmed = (lines[i] ?? '').trim();
        const checkMatch = /^[-*]\s+\[([ xX])\]\s*(.*)$/.exec(itemTrimmed);
        if (checkMatch) {
          const checked = (checkMatch[1] ?? '').toLowerCase() === 'x';
          const text = checkMatch[2] ?? '';
          items.push(
            `<li class="md-checklist-item"><input type="checkbox" disabled${checked ? ' checked' : ''} /> ${formatInlineMarkdown(text, options)}</li>`,
          );
          i += 1;
          continue;
        }
        const bulletMatch = /^[-*]\s+(.+)$/.exec(itemTrimmed);
        if (bulletMatch) {
          items.push(`<li>${formatInlineMarkdown(bulletMatch[1] ?? '', options)}</li>`);
          i += 1;
          continue;
        }
        break;
      }
      output.push(`<ul>${items.join('')}</ul>`);
      continue;
    }

    // Listas ordenadas (1. ...)
    if (/^\d+\.\s+/.test(trimmed)) {
      const items: string[] = [];
      while (i < lines.length) {
        const itemTrimmed = (lines[i] ?? '').trim();
        const olMatch = /^\d+\.\s+(.+)$/.exec(itemTrimmed);
        if (olMatch) {
          items.push(`<li>${formatInlineMarkdown(olMatch[1] ?? '', options)}</li>`);
          i += 1;
          continue;
        }
        break;
      }
      output.push(`<ol>${items.join('')}</ol>`);
      continue;
    }

    // Parágrafo padrão
    output.push(`<p>${formatInlineMarkdown(trimmed, options)}</p>`);
    i += 1;
  }

  if (inCodeBlock) {
    flushCodeBlock();
  }

  return output.join('\n');
}

function isTableSeparatorLine(line: string): boolean {
  const trimmed = line.trim();
  if (!trimmed.includes('-')) {
    return false;
  }
  const stripped = trimmed.replace(/^\||\|$/g, '');
  const cells = stripped.split('|').map((c) => c.trim());
  return cells.length >= 1 && cells.every((c) => /^:?-{3,}:?$/.test(c));
}

function splitTableRow(line: string): string[] {
  const stripped = line.trim().replace(/^\||\|$/g, '');
  return stripped.split('|').map((c) => c.trim());
}

function formatInlineMarkdown(escapedText: string, options?: MarkdownRenderOptions): string {
  // Protege trechos de código inline para não aplicar formatação dentro deles
  const codePlaceholders: string[] = [];
  let text = escapedText.replace(/`([^`]+)`/g, (_match, code: string) => {
    const token = `\u0000CODE${codePlaceholders.length}\u0000`;
    codePlaceholders.push(`<code class="md-inline-code">${code}</code>`);
    return token;
  });

  // Wikilinks: [[Título da Nota]] ou [[Título da Nota|Alias]]
  text = text.replace(/\[\[([^\][\r\n]+)\]\]/g, (_match, rawInner: string) => {
    const pipeIdx = rawInner.indexOf('|');
    const rawTarget = (pipeIdx >= 0 ? rawInner.slice(0, pipeIdx) : rawInner).trim();
    const label = (pipeIdx >= 0 ? rawInner.slice(pipeIdx + 1) : rawInner).trim() || rawTarget;
    if (!rawTarget) {
      return _match;
    }
    const normalized = rawTarget.toLowerCase();
    const hasResolver = Boolean(options?.resolvedWikiLinks);
    const isResolved = !hasResolver || Boolean(options?.resolvedWikiLinks?.has(normalized));
    const cssClass = isResolved ? 'wikilink' : 'wikilink wikilink-pending';
    return `<a href="#" class="${cssClass}" data-wikilink="${rawTarget}" data-resolved="${isResolved ? 'true' : 'false'}">${label}</a>`;
  });

  // Imagens: ![alt](url)
  text = text.replace(/!\[([^\]]*)\]\(([^)\s]+)\)/g, (_match, alt: string, rawUrl: string) => {
    const safeUrl = sanitizeMarkdownUrl(rawUrl);
    if (!safeUrl) {
      return alt || '';
    }
    return `<img class="md-inline-image" src="${safeUrl}" alt="${alt}" loading="lazy" />`;
  });

  // Links: [label](url)
  text = text.replace(/\[([^\]]+)\]\(([^)\s]+)\)/g, (_match, label: string, rawUrl: string) => {
    const safeUrl = sanitizeMarkdownUrl(rawUrl);
    if (!safeUrl) {
      return label;
    }
    const isPdfAttachment =
      safeUrl.toLowerCase().includes('/attachments/') && label.toLowerCase().endsWith('.pdf');
    const isExternal = safeUrl.startsWith('http://') || safeUrl.startsWith('https://');
    const relAttrs = isExternal ? ' target="_blank" rel="noopener noreferrer"' : '';
    const cssClass = isPdfAttachment ? ' class="md-attachment-card"' : '';
    return `<a href="${safeUrl}"${cssClass}${relAttrs}>${label}</a>`;
  });

  // Negrito e itálico
  text = text
    .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
    .replace(/\*([^*]+)\*/g, '<em>$1</em>');

  // Restaura código inline
  for (let idx = 0; idx < codePlaceholders.length; idx += 1) {
    text = text.replace(`\u0000CODE${idx}\u0000`, codePlaceholders[idx] ?? '');
  }

  return text;
}
