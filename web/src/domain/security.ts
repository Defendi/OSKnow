const HTML_ESCAPE_MAP: Record<string, string> = {
  '&': '&amp;',
  '<': '&lt;',
  '>': '&gt;',
  '"': '&quot;',
  "'": '&#39;',
};

export function escapeHtml(input: string): string {
  return input.replace(/[&<>"']/g, (char) => HTML_ESCAPE_MAP[char] ?? char);
}

/**
 * Garante que return_to aponte exclusivamente para um caminho relativo seguro na mesma origem.
 */
export function sanitizeReturnTo(raw: string | null | undefined): string {
  if (!raw) {
    return '/';
  }
  const trimmed = raw.trim();
  if (!trimmed.startsWith('/') || trimmed.startsWith('//') || trimmed.startsWith('/\\')) {
    return '/';
  }
  if (/^\/[a-zA-Z][a-zA-Z0-9+.-]*:/.test(trimmed)) {
    return '/';
  }
  if (trimmed.startsWith('/login')) {
    return '/';
  }
  return trimmed;
}

/**
 * Renderiza Markdown básico para HTML seguro usando escape integral de entrada antes da formatação.
 * Nenhuma tag HTML arbitrária do conteúdo original é executada.
 */
export function renderSafeMarkdown(markdown: string): string {
  const escaped = escapeHtml(markdown);
  const lines = escaped.split(/\r?\n/);
  const output: string[] = [];
  let inCodeBlock = false;
  let inList = false;

  const closeList = (): void => {
    if (inList) {
      output.push('</ul>');
      inList = false;
    }
  };

  for (const line of lines) {
    if (line.trim().startsWith('```')) {
      closeList();
      if (!inCodeBlock) {
        output.push('<pre class="md-code-block"><code>');
        inCodeBlock = true;
      } else {
        output.push('</code></pre>');
        inCodeBlock = false;
      }
      continue;
    }

    if (inCodeBlock) {
      output.push(`${line}\n`);
      continue;
    }

    const trimmed = line.trim();
    if (trimmed === '') {
      closeList();
      continue;
    }

    if (trimmed.startsWith('### ')) {
      closeList();
      output.push(`<h3>${formatInline(trimmed.slice(4))}</h3>`);
      continue;
    }
    if (trimmed.startsWith('## ')) {
      closeList();
      output.push(`<h2>${formatInline(trimmed.slice(3))}</h2>`);
      continue;
    }
    if (trimmed.startsWith('# ')) {
      closeList();
      output.push(`<h1>${formatInline(trimmed.slice(2))}</h1>`);
      continue;
    }
    if (trimmed.startsWith('&gt; ')) {
      closeList();
      output.push(`<blockquote>${formatInline(trimmed.slice(5))}</blockquote>`);
      continue;
    }
    if (trimmed.startsWith('- ') || trimmed.startsWith('* ')) {
      if (!inList) {
        output.push('<ul>');
        inList = true;
      }
      output.push(`<li>${formatInline(trimmed.slice(2))}</li>`);
      continue;
    }

    closeList();
    output.push(`<p>${formatInline(trimmed)}</p>`);
  }

  closeList();
  if (inCodeBlock) {
    output.push('</code></pre>');
  }

  return output.join('\n');
}

function formatInline(escapedText: string): string {
  return escapedText
    .replace(/`([^`]+)`/g, '<code class="md-inline-code">$1</code>')
    .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
    .replace(/\*([^*]+)\*/g, '<em>$1</em>');
}
