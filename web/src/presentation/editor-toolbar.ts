import type { DocumentAttachment } from '../domain/models';

export type EditorViewMode = 'edit' | 'split' | 'read';

export type ToolbarAction =
  | 'h1'
  | 'h2'
  | 'h3'
  | 'bold'
  | 'italic'
  | 'list'
  | 'checklist'
  | 'code'
  | 'callout'
  | 'link'
  | 'table';

const TOOLBAR_ITEMS: ReadonlyArray<{ action: ToolbarAction; label: string; title: string }> = [
  { action: 'h1', label: 'H1', title: 'Título 1' },
  { action: 'h2', label: 'H2', title: 'Título 2' },
  { action: 'h3', label: 'H3', title: 'Título 3' },
  { action: 'bold', label: 'N', title: 'Negrito (**texto**)' },
  { action: 'italic', label: 'I', title: 'Itálico (*texto*)' },
  { action: 'list', label: 'Lista', title: 'Lista com marcadores' },
  { action: 'checklist', label: 'Checklist', title: 'Lista de tarefas (- [ ])' },
  { action: 'code', label: 'Código', title: 'Bloco ou trecho de código' },
  { action: 'callout', label: 'Callout', title: 'Bloco de destaque (> [!NOTE])' },
  { action: 'link', label: 'Link', title: 'Inserir link Markdown' },
  { action: 'table', label: 'Tabela', title: 'Inserir tabela Markdown' },
];

/**
 * Aplica uma ação de formatação Markdown sobre o texto selecionado ou na posição atual do cursor.
 */
export function applyToolbarAction(textarea: HTMLTextAreaElement, action: ToolbarAction): void {
  const start = textarea.selectionStart ?? textarea.value.length;
  const end = textarea.selectionEnd ?? textarea.value.length;
  const value = textarea.value;
  const selected = value.slice(start, end);

  let replacement = '';
  let cursorOffsetStart = 0;
  let cursorOffsetEnd = 0;

  const ensureNewlinePrefix = start > 0 && value[start - 1] !== '\n' ? '\n' : '';

  switch (action) {
    case 'h1': {
      const text = selected || 'Título Principal';
      replacement = `${ensureNewlinePrefix}# ${text}`;
      cursorOffsetStart = ensureNewlinePrefix.length + 2;
      cursorOffsetEnd = replacement.length;
      break;
    }
    case 'h2': {
      const text = selected || 'Subtítulo';
      replacement = `${ensureNewlinePrefix}## ${text}`;
      cursorOffsetStart = ensureNewlinePrefix.length + 3;
      cursorOffsetEnd = replacement.length;
      break;
    }
    case 'h3': {
      const text = selected || 'Seção';
      replacement = `${ensureNewlinePrefix}### ${text}`;
      cursorOffsetStart = ensureNewlinePrefix.length + 4;
      cursorOffsetEnd = replacement.length;
      break;
    }
    case 'bold': {
      const text = selected || 'texto em negrito';
      replacement = `**${text}**`;
      cursorOffsetStart = 2;
      cursorOffsetEnd = 2 + text.length;
      break;
    }
    case 'italic': {
      const text = selected || 'texto em itálico';
      replacement = `*${text}*`;
      cursorOffsetStart = 1;
      cursorOffsetEnd = 1 + text.length;
      break;
    }
    case 'list': {
      const text = selected || 'Item da lista';
      const lines = text.split('\n').map((l) => `- ${l}`);
      replacement = `${ensureNewlinePrefix}${lines.join('\n')}`;
      cursorOffsetStart = ensureNewlinePrefix.length + 2;
      cursorOffsetEnd = replacement.length;
      break;
    }
    case 'checklist': {
      const text = selected || 'Tarefa pendente';
      const lines = text.split('\n').map((l) => `- [ ] ${l}`);
      replacement = `${ensureNewlinePrefix}${lines.join('\n')}`;
      cursorOffsetStart = ensureNewlinePrefix.length + 6;
      cursorOffsetEnd = replacement.length;
      break;
    }
    case 'code': {
      if (selected.includes('\n')) {
        replacement = `${ensureNewlinePrefix}\`\`\`\n${selected}\n\`\`\``;
        cursorOffsetStart = ensureNewlinePrefix.length + 4;
        cursorOffsetEnd = replacement.length - 4;
      } else {
        const text = selected || 'codigo';
        replacement = `\`${text}\``;
        cursorOffsetStart = 1;
        cursorOffsetEnd = 1 + text.length;
      }
      break;
    }
    case 'callout': {
      const text = selected || 'Informação importante.';
      replacement = `${ensureNewlinePrefix}> [!NOTE]\n> ${text}`;
      cursorOffsetStart = ensureNewlinePrefix.length + 12;
      cursorOffsetEnd = replacement.length;
      break;
    }
    case 'link': {
      const text = selected || 'texto do link';
      replacement = `[${text}](https://)`;
      cursorOffsetStart = text.length + 3;
      cursorOffsetEnd = replacement.length - 1;
      break;
    }
    case 'table': {
      replacement = `${ensureNewlinePrefix}| Coluna 1 | Coluna 2 |\n| --- | --- |\n| Valor 1 | Valor 2 |`;
      cursorOffsetStart = ensureNewlinePrefix.length + 2;
      cursorOffsetEnd = ensureNewlinePrefix.length + 10;
      break;
    }
  }

  textarea.value = value.slice(0, start) + replacement + value.slice(end);
  textarea.selectionStart = start + cursorOffsetStart;
  textarea.selectionEnd = start + cursorOffsetEnd;
  textarea.focus();
  textarea.dispatchEvent(new Event('input', { bubbles: true }));
}

/**
 * Insere a referência Markdown do anexo (imagem inline ou link de PDF) na posição atual do cursor.
 */
export function insertAttachmentMarkdown(
  textarea: HTMLTextAreaElement,
  attachment: Pick<DocumentAttachment, 'filename' | 'url' | 'is_image'>,
): void {
  const start = textarea.selectionStart ?? textarea.value.length;
  const end = textarea.selectionEnd ?? textarea.value.length;
  const value = textarea.value;
  const prefix = start > 0 && value[start - 1] !== '\n' ? '\n' : '';
  const safeAlt = attachment.filename.replace(/[\[\]]/g, '');
  const snippet = attachment.is_image
    ? `${prefix}![${safeAlt}](${attachment.url})\n`
    : `${prefix}[${safeAlt}](${attachment.url})\n`;

  textarea.value = value.slice(0, start) + snippet + value.slice(end);
  const nextCursor = start + snippet.length;
  textarea.selectionStart = nextCursor;
  textarea.selectionEnd = nextCursor;
  textarea.focus();
  textarea.dispatchEvent(new Event('input', { bubbles: true }));
}

export interface EditorToolbarOptions {
  textarea: HTMLTextAreaElement;
  mode: EditorViewMode;
  canUploadAttachment: boolean;
  onModeChange: (mode: EditorViewMode) => void;
  onUploadFiles?: (files: File[]) => void;
  onSaveAsTemplate?: () => void;
}

/**
 * Constrói a toolbar visual do editor com formatação em 1 clique, seletor de modo e upload de anexos.
 */
export function buildEditorToolbar(options: EditorToolbarOptions): HTMLElement {
  const bar = document.createElement('div');
  bar.className = 'editor-toolbar';
  bar.setAttribute('data-testid', 'editor-toolbar');

  const formatGroup = document.createElement('div');
  formatGroup.className = 'editor-toolbar-group';

  for (const item of TOOLBAR_ITEMS) {
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = 'btn btn-ghost btn-sm editor-toolbar-btn';
    btn.title = item.title;
    btn.setAttribute('data-testid', `toolbar-${item.action}`);
    btn.textContent = item.label;
    btn.addEventListener('click', () => {
      applyToolbarAction(options.textarea, item.action);
    });
    formatGroup.appendChild(btn);
  }

  if (options.canUploadAttachment && options.onUploadFiles) {
    const fileInput = document.createElement('input');
    fileInput.type = 'file';
    fileInput.accept = '.png,.jpg,.jpeg,.webp,.pdf,image/png,image/jpeg,image/webp,application/pdf';
    fileInput.multiple = true;
    fileInput.style.display = 'none';
    fileInput.setAttribute('data-testid', 'toolbar-attachment-input');
    fileInput.addEventListener('change', () => {
      const files = fileInput.files ? Array.from(fileInput.files) : [];
      if (files.length > 0) {
        options.onUploadFiles?.(files);
      }
      fileInput.value = '';
    });

    const uploadBtn = document.createElement('button');
    uploadBtn.type = 'button';
    uploadBtn.className = 'btn btn-ghost btn-sm editor-toolbar-btn';
    uploadBtn.title = 'Anexar imagem (PNG, JPEG, WebP) ou PDF';
    uploadBtn.setAttribute('data-testid', 'toolbar-upload-attachment');
    uploadBtn.textContent = 'Anexar';
    uploadBtn.addEventListener('click', () => fileInput.click());

    formatGroup.append(uploadBtn, fileInput);
  }

  if (options.onSaveAsTemplate) {
    const tplBtn = document.createElement('button');
    tplBtn.type = 'button';
    tplBtn.className = 'btn btn-ghost btn-sm editor-toolbar-btn';
    tplBtn.title = 'Salvar conteúdo atual como template do workspace';
    tplBtn.setAttribute('data-testid', 'toolbar-save-template');
    tplBtn.textContent = 'Salvar Template';
    tplBtn.addEventListener('click', () => options.onSaveAsTemplate?.());
    formatGroup.appendChild(tplBtn);
  }

  const modeGroup = document.createElement('div');
  modeGroup.className = 'editor-mode-toggle';
  modeGroup.setAttribute('role', 'group');
  modeGroup.setAttribute('aria-label', 'Modo de visualização do editor');

  const modes: ReadonlyArray<{ id: EditorViewMode; label: string }> = [
    { id: 'edit', label: 'Editar' },
    { id: 'split', label: 'Dividido' },
    { id: 'read', label: 'Leitura' },
  ];

  for (const m of modes) {
    const mBtn = document.createElement('button');
    mBtn.type = 'button';
    mBtn.className = `btn btn-sm ${options.mode === m.id ? 'btn-primary' : 'btn-ghost'}`;
    mBtn.setAttribute('data-testid', `editor-mode-${m.id}`);
    mBtn.textContent = m.label;
    mBtn.addEventListener('click', () => options.onModeChange(m.id));
    modeGroup.appendChild(mBtn);
  }

  bar.append(formatGroup, modeGroup);
  return bar;
}

/**
 * Conecta handlers de Drag & Drop e Paste de arquivos no container/textarea do editor.
 */
export function attachDropAndPasteHandlers(
  dropTarget: HTMLElement,
  textarea: HTMLTextAreaElement,
  onFiles: (files: File[]) => void,
): void {
  dropTarget.addEventListener('dragover', (e) => {
    e.preventDefault();
    dropTarget.classList.add('dropzone-active');
  });

  dropTarget.addEventListener('dragleave', (e) => {
    if (e.target === dropTarget) {
      dropTarget.classList.remove('dropzone-active');
    }
  });

  dropTarget.addEventListener('drop', (e) => {
    e.preventDefault();
    dropTarget.classList.remove('dropzone-active');
    const dt = e.dataTransfer;
    if (!dt || !dt.files || dt.files.length === 0) {
      return;
    }
    onFiles(Array.from(dt.files));
  });

  textarea.addEventListener('paste', (e) => {
    const dt = e.clipboardData;
    if (!dt || !dt.files || dt.files.length === 0) {
      return;
    }
    e.preventDefault();
    onFiles(Array.from(dt.files));
  });
}
