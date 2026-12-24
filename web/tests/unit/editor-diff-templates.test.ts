// @vitest-environment jsdom

import { renderMarkdownToSafeHtml, sanitizeMarkdownUrl } from '@/domain/markdown';
import type { DocumentDiff, DocumentVersion, NoteTemplate } from '@/domain/models';
import { buildDiffViewModal, buildSplitRows } from '@/presentation/diff-view';
import {
  applyToolbarAction,
  attachDropAndPasteHandlers,
  buildEditorToolbar,
  insertAttachmentMarkdown,
} from '@/presentation/editor-toolbar';
import { applyTemplatePlaceholders, buildTemplatesModal } from '@/presentation/templates-modal';
import { describe, expect, it, vi } from 'vitest';

describe('OSK-53: Markdown sanitizado (anti-XSS)', () => {
  it('remove scripts, handlers on* e links javascript: / data:', () => {
    const malicious =
      '<script>alert(1)</script><img src=x onerror=alert(2)><svg onload=alert(3)>[x](javascript:alert(4))![y](data:text/html;base64,PHNjcmlwdD4=)';
    const html = renderMarkdownToSafeHtml(malicious);

    const container = document.createElement('div');
    container.innerHTML = html;

    expect(container.querySelector('script')).toBeNull();
    expect(container.querySelector('svg')).toBeNull();
    expect(container.querySelector('iframe')).toBeNull();
    expect(container.querySelector('img')).toBeNull();
    expect(html.toLowerCase()).not.toContain('href="javascript:');
    expect(html.toLowerCase()).not.toContain('src="data:');
    expect(sanitizeMarkdownUrl('javascript:alert(1)')).toBeNull();
    expect(sanitizeMarkdownUrl('data:text/html,<h1>x</h1>')).toBeNull();
    expect(sanitizeMarkdownUrl('/api/v1/workspaces/ws/documents/doc/attachments/1')).toBe(
      '/api/v1/workspaces/ws/documents/doc/attachments/1',
    );
  });

  it('renderiza checklists, callouts, tabelas, imagens inline e links de PDF', () => {
    const md = [
      '# Titulo',
      '- [ ] Pendente',
      '- [x] Concluido',
      '> [!NOTE]',
      '> Aviso importante',
      '| Col A | Col B |',
      '| --- | --- |',
      '| 1 | 2 |',
      '![diagrama.png](/api/v1/workspaces/ws/documents/doc/attachments/img1)',
      '[manual.pdf](/api/v1/workspaces/ws/documents/doc/attachments/pdf1)',
    ].join('\n');

    const html = renderMarkdownToSafeHtml(md);
    const container = document.createElement('div');
    container.innerHTML = html;

    expect(container.querySelector('h1')?.textContent).toBe('Titulo');
    expect(container.querySelectorAll('input[type="checkbox"][disabled]').length).toBe(2);
    expect(container.querySelector('.callout.callout-note')).not.toBeNull();
    expect(container.querySelector('table thead th')?.textContent).toBe('Col A');
    expect(container.querySelector('img.md-inline-image')?.getAttribute('src')).toBe(
      '/api/v1/workspaces/ws/documents/doc/attachments/img1',
    );
    expect(container.querySelector('a.md-attachment-card')?.getAttribute('href')).toBe(
      '/api/v1/workspaces/ws/documents/doc/attachments/pdf1',
    );
  });
});

describe('OSK-53: Comparador Visual de Versões (Diff)', () => {
  const versions: DocumentVersion[] = [
    {
      id: 'v1',
      workspace_id: 'ws-1',
      document_id: 'doc-1',
      version_number: 1,
      title: 'Runbook v1',
      content: 'Linha 1\nAntiga',
      content_format: 'markdown',
      origin: 'manual',
      author_user_id: 'u-1',
      created_at: '2026-12-24T10:00:00Z',
    },
    {
      id: 'v2',
      workspace_id: 'ws-1',
      document_id: 'doc-1',
      version_number: 2,
      title: 'Runbook v2',
      content: 'Linha 1\nNova',
      content_format: 'markdown',
      origin: 'clipper',
      author_user_id: 'u-1',
      created_at: '2026-12-24T11:30:00Z',
    },
  ];

  const diffSample: DocumentDiff = {
    document_id: 'doc-1',
    from_version: 1,
    to_version: 2,
    from_title: 'Runbook v1',
    to_title: 'Runbook v2',
    title_changed: true,
    from_created_at: '2026-12-24T10:00:00Z',
    to_created_at: '2026-12-24T11:30:00Z',
    from_origin: 'manual',
    to_origin: 'clipper',
    from_author_user_id: 'u-1',
    to_author_user_id: 'u-1',
    summary: { added: 1, removed: 1, unchanged: 8 },
    lines: [
      ...Array.from({ length: 8 }, (_, i) => ({
        type: 'context' as const,
        line_number_from: i + 1,
        line_number_to: i + 1,
        content: `Contexto ${i + 1}`,
      })),
      { type: 'removed', line_number_from: 9, content: 'Antiga' },
      { type: 'added', line_number_to: 9, content: 'Nova' },
    ],
  };

  it('renderiza metadados, colapsa blocos > 6 linhas e alterna entre Unificado e Lado a Lado', () => {
    const onChangeMode = vi.fn();
    const unifiedModal = buildDiffViewModal({
      versions,
      fromVersion: 1,
      toVersion: 2,
      diffResult: diffSample,
      mode: 'unified',
      canRestore: true,
      onChangeMode,
      onCompare: vi.fn(),
      onRestore: vi.fn(),
      onClose: vi.fn(),
    });

    expect(unifiedModal.querySelector('[data-testid="diff-meta-grid"]')?.textContent).toContain(
      'clipper',
    );
    expect(unifiedModal.querySelector('[data-testid="diff-viewer-unified"]')).not.toBeNull();
    const expandBtn = unifiedModal.querySelector<HTMLButtonElement>(
      '[data-testid="diff-expand-collapsed"]',
    );
    expect(expandBtn?.textContent).toContain('Mostrar 4 linhas inalteradas');
    expandBtn?.click();
    expect(unifiedModal.querySelector('[data-testid="diff-expand-collapsed"]')).toBeNull();

    unifiedModal.querySelector<HTMLButtonElement>('[data-testid="diff-mode-split"]')?.click();
    expect(onChangeMode).toHaveBeenCalledWith('split');

    const splitRows = buildSplitRows(diffSample.lines);
    expect(splitRows.some((r) => r.left?.type === 'removed' && r.right?.type === 'added')).toBe(
      true,
    );

    const splitModal = buildDiffViewModal({
      versions,
      fromVersion: 1,
      toVersion: 2,
      diffResult: diffSample,
      mode: 'split',
      canRestore: false,
      onChangeMode: vi.fn(),
      onCompare: vi.fn(),
      onClose: vi.fn(),
    });
    expect(splitModal.querySelector('[data-testid="diff-viewer-split"]')).not.toBeNull();
  });

  it('exibe aviso quando documento tem apenas 1 versão ou quando não há diferenças', () => {
    const singleModal = buildDiffViewModal({
      versions: [versions[0] as DocumentVersion],
      fromVersion: 1,
      toVersion: 1,
      diffResult: null,
      mode: 'unified',
      canRestore: false,
      onChangeMode: vi.fn(),
      onCompare: vi.fn(),
      onClose: vi.fn(),
    });
    expect(singleModal.querySelector('[data-testid="diff-single-version-notice"]')).not.toBeNull();

    const noDiffModal = buildDiffViewModal({
      versions,
      fromVersion: 1,
      toVersion: 1,
      diffResult: {
        ...diffSample,
        title_changed: false,
        summary: { added: 0, removed: 0, unchanged: 2 },
        lines: [],
      },
      mode: 'unified',
      canRestore: false,
      onChangeMode: vi.fn(),
      onCompare: vi.fn(),
      onClose: vi.fn(),
    });
    expect(noDiffModal.querySelector('[data-testid="diff-no-changes"]')?.textContent).toContain(
      'Nenhuma diferença textual encontrada',
    );
  });
});

describe('OSK-53: Toolbar visual e Drag & Drop de anexos', () => {
  it('aplica formatações Markdown sobre seleção e insere imagem/PDF no cursor', () => {
    const ta = document.createElement('textarea');
    ta.value = 'Texto importante';
    ta.selectionStart = 6;
    ta.selectionEnd = 16;

    applyToolbarAction(ta, 'bold');
    expect(ta.value).toBe('Texto **importante**');

    ta.selectionStart = ta.value.length;
    ta.selectionEnd = ta.value.length;
    insertAttachmentMarkdown(ta, {
      filename: 'diagrama.png',
      url: '/api/v1/workspaces/ws/documents/doc/attachments/1',
      is_image: true,
    });
    expect(ta.value).toContain(
      '![diagrama.png](/api/v1/workspaces/ws/documents/doc/attachments/1)',
    );

    insertAttachmentMarkdown(ta, {
      filename: 'especificacao.pdf',
      url: '/api/v1/workspaces/ws/documents/doc/attachments/2',
      is_image: false,
    });
    expect(ta.value).toContain(
      '[especificacao.pdf](/api/v1/workspaces/ws/documents/doc/attachments/2)',
    );
  });

  it('alterna modos Editar/Dividido/Leitura e captura arquivos via drop', () => {
    const ta = document.createElement('textarea');
    const onModeChange = vi.fn();
    const toolbar = buildEditorToolbar({
      textarea: ta,
      mode: 'split',
      canUploadAttachment: true,
      onModeChange,
      onUploadFiles: vi.fn(),
    });

    toolbar.querySelector<HTMLButtonElement>('[data-testid="editor-mode-read"]')?.click();
    expect(onModeChange).toHaveBeenCalledWith('read');

    const dropTarget = document.createElement('div');
    const onFiles = vi.fn();
    attachDropAndPasteHandlers(dropTarget, ta, onFiles);

    const file = new File(['png'], 'foto.png', { type: 'image/png' });
    const dropEvent = new Event('drop') as DragEvent;
    Object.defineProperty(dropEvent, 'dataTransfer', {
      value: { files: [file] },
    });
    dropTarget.dispatchEvent(dropEvent);
    expect(onFiles).toHaveBeenCalledWith([file]);
  });
});

describe('OSK-53: Modal de Templates de Notas', () => {
  const templates: NoteTemplate[] = [
    {
      id: 'builtin:runbook',
      workspace_id: '',
      name: 'Runbook',
      category: 'operacoes',
      description: 'Guia operacional',
      content: '# Runbook — {{titulo}} ({{data}})',
      is_builtin: true,
      created_by: '',
      created_at: '2026-01-01T00:00:00Z',
    },
    {
      id: 'custom-1',
      workspace_id: 'ws-1',
      name: 'Postmortem',
      category: 'operacoes',
      description: 'Análise de causa raiz',
      content: '# Postmortem',
      is_builtin: false,
      created_by: 'u-1',
      created_at: '2026-12-24T10:00:00Z',
    },
  ];

  it('protege templates embutidos sem botão de exclusão e permite selecionar ou excluir personalizados', () => {
    const onSelect = vi.fn();
    const onDelete = vi.fn().mockResolvedValue(undefined);
    const modal = buildTemplatesModal({
      templates,
      mode: 'pick',
      onSelectTemplate: onSelect,
      onCreateTemplate: vi.fn().mockResolvedValue(undefined),
      onDeleteTemplate: onDelete,
      onClose: vi.fn(),
    });

    expect(modal.querySelector('[data-testid="delete-template-builtin:runbook"]')).toBeNull();
    expect(modal.querySelector('[data-testid="delete-template-custom-1"]')).not.toBeNull();

    modal.querySelector<HTMLButtonElement>('[data-testid="use-template-builtin:runbook"]')?.click();
    expect(onSelect).toHaveBeenCalledWith(templates[0]);

    modal.querySelector<HTMLButtonElement>('[data-testid="delete-template-custom-1"]')?.click();
    expect(onDelete).toHaveBeenCalledWith('custom-1');

    const expanded = applyTemplatePlaceholders('# {{titulo}} em {{data}}', 'Incidente DB');
    expect(expanded).toContain('# Incidente DB em ');
  });
});
