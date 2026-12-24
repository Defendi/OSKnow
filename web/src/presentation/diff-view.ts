import type { DiffLine, DocumentDiff, DocumentVersion } from '../domain/models';

export type DiffViewMode = 'unified' | 'split';

export interface DiffModalOptions {
  versions: DocumentVersion[];
  fromVersion: number;
  toVersion: number;
  diffResult: DocumentDiff | null;
  mode: DiffViewMode;
  canRestore: boolean;
  onChangeMode: (mode: DiffViewMode) => void;
  onCompare: (fromVersion: number, toVersion: number) => void;
  onRestore?: (versionNumber: number) => void;
  onClose: () => void;
}

export interface SplitDiffRow {
  left: DiffLine | null;
  right: DiffLine | null;
}

const COLLAPSE_THRESHOLD = 6;
const CONTEXT_KEEP = 2;

function formatMetaDate(iso: string): string {
  if (!iso) return '—';
  const parsed = new Date(iso);
  if (Number.isNaN(parsed.getTime())) return iso;
  return parsed.toLocaleString('pt-BR', {
    day: '2-digit',
    month: '2-digit',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  });
}

/**
 * Converte linhas de diff unificado em pares lado a lado (split),
 * alinhando blocos consecutivos de remoções com adições.
 */
export function buildSplitRows(lines: DiffLine[]): SplitDiffRow[] {
  const rows: SplitDiffRow[] = [];
  let i = 0;
  while (i < lines.length) {
    const line = lines[i];
    if (!line) {
      i += 1;
      continue;
    }
    if (line.type === 'context') {
      rows.push({ left: line, right: line });
      i += 1;
      continue;
    }

    const removed: DiffLine[] = [];
    const added: DiffLine[] = [];
    while (i < lines.length && lines[i]?.type === 'removed') {
      removed.push(lines[i] as DiffLine);
      i += 1;
    }
    while (i < lines.length && lines[i]?.type === 'added') {
      added.push(lines[i] as DiffLine);
      i += 1;
    }
    const maxLen = Math.max(removed.length, added.length);
    for (let k = 0; k < maxLen; k += 1) {
      rows.push({
        left: removed[k] ?? null,
        right: added[k] ?? null,
      });
    }
  }
  return rows;
}

type DiffChunk<T> = { kind: 'visible'; items: T[] } | { kind: 'collapsed'; items: T[] };

function partitionCollapsible<T>(items: T[], isContext: (item: T) => boolean): DiffChunk<T>[] {
  const chunks: DiffChunk<T>[] = [];
  let i = 0;
  while (i < items.length) {
    if (!isContext(items[i] as T)) {
      const start = i;
      while (i < items.length && !isContext(items[i] as T)) {
        i += 1;
      }
      chunks.push({ kind: 'visible', items: items.slice(start, i) });
      continue;
    }

    const start = i;
    while (i < items.length && isContext(items[i] as T)) {
      i += 1;
    }
    const block = items.slice(start, i);
    if (block.length > COLLAPSE_THRESHOLD) {
      chunks.push({ kind: 'visible', items: block.slice(0, CONTEXT_KEEP) });
      chunks.push({
        kind: 'collapsed',
        items: block.slice(CONTEXT_KEEP, block.length - CONTEXT_KEEP),
      });
      chunks.push({ kind: 'visible', items: block.slice(block.length - CONTEXT_KEEP) });
    } else {
      chunks.push({ kind: 'visible', items: block });
    }
  }
  return chunks;
}

/**
 * Renderiza o modal completo de comparação visual de versões (Unificado e Lado a Lado).
 */
export function buildDiffViewModal(options: DiffModalOptions): HTMLElement {
  const backdrop = document.createElement('div');
  backdrop.className = 'modal-backdrop';
  backdrop.addEventListener('click', (e) => {
    if (e.target === backdrop) {
      options.onClose();
    }
  });

  const card = document.createElement('div');
  card.className = 'modal-card diff-modal-card';
  card.setAttribute('data-testid', 'diff-modal');

  const headerRow = document.createElement('div');
  headerRow.className = 'diff-modal-header';

  const h3 = document.createElement('h3');
  h3.style.margin = '0';
  h3.textContent = 'Comparador de Versões (Diff)';

  const closeBtn = document.createElement('button');
  closeBtn.type = 'button';
  closeBtn.className = 'btn btn-ghost btn-sm';
  closeBtn.textContent = 'Fechar';
  closeBtn.addEventListener('click', () => options.onClose());

  headerRow.append(h3, closeBtn);
  card.appendChild(headerRow);

  if (options.versions.length < 2) {
    const notice = document.createElement('div');
    notice.className = 'diff-empty-state';
    notice.setAttribute('data-testid', 'diff-single-version-notice');
    notice.textContent =
      'Este documento possui apenas 1 versão. Salve uma nova edição para comparar alterações.';
    card.appendChild(notice);
    backdrop.appendChild(card);
    return backdrop;
  }

  const controls = document.createElement('div');
  controls.className = 'diff-controls';

  const fromSelect = document.createElement('select');
  fromSelect.className = 'select';
  fromSelect.style.width = 'auto';
  fromSelect.setAttribute('data-testid', 'diff-from-select');

  const toSelect = document.createElement('select');
  toSelect.className = 'select';
  toSelect.style.width = 'auto';
  toSelect.setAttribute('data-testid', 'diff-to-select');

  const sortedVers = [...options.versions].sort((a, b) => a.version_number - b.version_number);
  for (const ver of sortedVers) {
    const optFrom = document.createElement('option');
    optFrom.value = String(ver.version_number);
    optFrom.textContent = `Base v${ver.version_number}`;
    optFrom.selected = ver.version_number === options.fromVersion;
    fromSelect.appendChild(optFrom);

    const optTo = document.createElement('option');
    optTo.value = String(ver.version_number);
    optTo.textContent = `Alvo v${ver.version_number}`;
    optTo.selected = ver.version_number === options.toVersion;
    toSelect.appendChild(optTo);
  }

  const compareBtn = document.createElement('button');
  compareBtn.type = 'button';
  compareBtn.className = 'btn btn-secondary btn-sm';
  compareBtn.setAttribute('data-testid', 'diff-compare-btn');
  compareBtn.textContent = 'Comparar';
  compareBtn.addEventListener('click', () => {
    options.onCompare(Number(fromSelect.value), Number(toSelect.value));
  });

  // Alternador de modo: Unificado | Lado a Lado
  const modeGroup = document.createElement('div');
  modeGroup.className = 'diff-mode-toggle';
  modeGroup.setAttribute('role', 'group');
  modeGroup.setAttribute('aria-label', 'Modo de visualização do Diff');

  const unifiedBtn = document.createElement('button');
  unifiedBtn.type = 'button';
  unifiedBtn.className = `btn btn-sm ${options.mode === 'unified' ? 'btn-primary' : 'btn-ghost'}`;
  unifiedBtn.setAttribute('data-testid', 'diff-mode-unified');
  unifiedBtn.textContent = 'Unificado';
  unifiedBtn.addEventListener('click', () => options.onChangeMode('unified'));

  const splitBtn = document.createElement('button');
  splitBtn.type = 'button';
  splitBtn.className = `btn btn-sm ${options.mode === 'split' ? 'btn-primary' : 'btn-ghost'}`;
  splitBtn.setAttribute('data-testid', 'diff-mode-split');
  splitBtn.textContent = 'Lado a Lado';
  splitBtn.addEventListener('click', () => options.onChangeMode('split'));

  modeGroup.append(unifiedBtn, splitBtn);
  controls.append(fromSelect, toSelect, compareBtn, modeGroup);

  if (options.canRestore && options.onRestore) {
    const restoreBtn = document.createElement('button');
    restoreBtn.type = 'button';
    restoreBtn.className = 'btn btn-primary btn-sm';
    restoreBtn.setAttribute('data-testid', 'diff-restore-btn');
    restoreBtn.textContent = `Restaurar v${options.fromVersion}`;
    restoreBtn.addEventListener('click', () => {
      options.onRestore?.(Number(fromSelect.value));
    });
    controls.appendChild(restoreBtn);
  }

  card.appendChild(controls);

  if (options.diffResult) {
    const diff = options.diffResult;

    // Metadados das duas versões
    const metaGrid = document.createElement('div');
    metaGrid.className = 'diff-meta-grid';
    metaGrid.setAttribute('data-testid', 'diff-meta-grid');

    const fromMeta = document.createElement('div');
    fromMeta.className = 'diff-meta-card';
    fromMeta.textContent = `Base v${diff.from_version} • ${diff.from_title} • ${formatMetaDate(diff.from_created_at)} • Origem: ${diff.from_origin || 'manual'}`;

    const toMeta = document.createElement('div');
    toMeta.className = 'diff-meta-card';
    toMeta.textContent = `Alvo v${diff.to_version} • ${diff.to_title} • ${formatMetaDate(diff.to_created_at)} • Origem: ${diff.to_origin || 'manual'}`;

    metaGrid.append(fromMeta, toMeta);
    card.appendChild(metaGrid);

    const summary = document.createElement('div');
    summary.className = 'diff-summary-bar';
    const addB = document.createElement('span');
    addB.className = 'badge badge-status-concluido';
    addB.textContent = `+${diff.summary.added} adicionadas`;
    const remB = document.createElement('span');
    remB.className = 'badge badge-status-erro';
    remB.textContent = `-${diff.summary.removed} removidas`;
    const uncB = document.createElement('span');
    uncB.className = 'badge badge-neutral';
    uncB.textContent = `${diff.summary.unchanged} inalteradas`;
    summary.append(addB, remB, uncB);
    card.appendChild(summary);

    const hasNoChanges =
      diff.summary.added === 0 && diff.summary.removed === 0 && !diff.title_changed;

    if (hasNoChanges) {
      const noDiff = document.createElement('div');
      noDiff.className = 'diff-empty-state';
      noDiff.setAttribute('data-testid', 'diff-no-changes');
      noDiff.textContent = 'Nenhuma diferença textual encontrada entre as versões selecionadas.';
      card.appendChild(noDiff);
    } else if (options.mode === 'unified') {
      card.appendChild(renderUnifiedDiff(diff.lines));
    } else {
      card.appendChild(renderSplitDiff(diff.lines));
    }
  }

  backdrop.appendChild(card);
  return backdrop;
}

function renderUnifiedDiff(lines: DiffLine[]): HTMLElement {
  const viewer = document.createElement('div');
  viewer.className = 'diff-viewer diff-viewer-unified';
  viewer.setAttribute('data-testid', 'diff-viewer-unified');

  const chunks = partitionCollapsible(lines, (l) => l.type === 'context');

  const buildRow = (line: DiffLine): HTMLElement => {
    const row = document.createElement('div');
    row.className = `diff-line diff-line-${line.type}`;

    const numFrom = document.createElement('span');
    numFrom.className = 'diff-line-num';
    numFrom.textContent = line.line_number_from != null ? String(line.line_number_from) : '';

    const numTo = document.createElement('span');
    numTo.className = 'diff-line-num';
    numTo.textContent = line.line_number_to != null ? String(line.line_number_to) : '';

    const preSpan = document.createElement('span');
    preSpan.className = 'diff-line-prefix';
    preSpan.textContent = line.type === 'added' ? '+' : line.type === 'removed' ? '-' : ' ';

    const textSpan = document.createElement('span');
    textSpan.className = 'diff-line-content';
    textSpan.textContent = line.content;

    row.append(numFrom, numTo, preSpan, textSpan);
    return row;
  };

  for (const chunk of chunks) {
    if (chunk.kind === 'visible') {
      for (const line of chunk.items) {
        viewer.appendChild(buildRow(line));
      }
    } else {
      const placeholder = document.createElement('div');
      placeholder.className = 'diff-collapsed-block';
      const expandBtn = document.createElement('button');
      expandBtn.type = 'button';
      expandBtn.className = 'btn btn-ghost btn-sm diff-expand-btn';
      expandBtn.setAttribute('data-testid', 'diff-expand-collapsed');
      expandBtn.textContent = `Mostrar ${chunk.items.length} linhas inalteradas`;
      expandBtn.addEventListener('click', () => {
        const frag = document.createDocumentFragment();
        for (const line of chunk.items) {
          frag.appendChild(buildRow(line));
        }
        placeholder.replaceWith(frag);
      });
      placeholder.appendChild(expandBtn);
      viewer.appendChild(placeholder);
    }
  }

  return viewer;
}

function renderSplitDiff(lines: DiffLine[]): HTMLElement {
  const viewer = document.createElement('div');
  viewer.className = 'diff-viewer diff-viewer-split';
  viewer.setAttribute('data-testid', 'diff-viewer-split');

  const splitRows = buildSplitRows(lines);
  const chunks = partitionCollapsible(
    splitRows,
    (r) => r.left?.type === 'context' && r.right?.type === 'context',
  );

  const buildCell = (line: DiffLine | null): HTMLElement => {
    const cell = document.createElement('div');
    cell.className = line
      ? `diff-split-cell diff-line-${line.type}`
      : 'diff-split-cell diff-line-empty';

    const num = document.createElement('span');
    num.className = 'diff-line-num';
    const lineNo = line ? (line.line_number_from ?? line.line_number_to) : null;
    num.textContent = lineNo != null ? String(lineNo) : '';

    const prefix = document.createElement('span');
    prefix.className = 'diff-line-prefix';
    prefix.textContent =
      line?.type === 'added' ? '+' : line?.type === 'removed' ? '-' : line ? ' ' : '';

    const content = document.createElement('span');
    content.className = 'diff-line-content';
    content.textContent = line?.content ?? '';

    cell.append(num, prefix, content);
    return cell;
  };

  const buildSplitRowEl = (pair: SplitDiffRow): HTMLElement => {
    const row = document.createElement('div');
    row.className = 'diff-split-row';
    row.append(buildCell(pair.left), buildCell(pair.right));
    return row;
  };

  for (const chunk of chunks) {
    if (chunk.kind === 'visible') {
      for (const pair of chunk.items) {
        viewer.appendChild(buildSplitRowEl(pair));
      }
    } else {
      const placeholder = document.createElement('div');
      placeholder.className = 'diff-collapsed-block';
      const expandBtn = document.createElement('button');
      expandBtn.type = 'button';
      expandBtn.className = 'btn btn-ghost btn-sm diff-expand-btn';
      expandBtn.setAttribute('data-testid', 'diff-expand-collapsed');
      expandBtn.textContent = `Mostrar ${chunk.items.length} linhas inalteradas`;
      expandBtn.addEventListener('click', () => {
        const frag = document.createDocumentFragment();
        for (const pair of chunk.items) {
          frag.appendChild(buildSplitRowEl(pair));
        }
        placeholder.replaceWith(frag);
      });
      placeholder.appendChild(expandBtn);
      viewer.appendChild(placeholder);
    }
  }

  return viewer;
}
