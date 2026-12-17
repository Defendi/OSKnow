import type { CaptureMode } from '@/extractors/capture';

export interface MarkdownExportInput {
  title: string;
  content: string;
  sourceUrl: string;
  domain: string;
  capturedAt: string;
  mode: CaptureMode;
  tags: string[];
  categories: string[];
  notes: string;
}

function escapeYamlString(value: string): string {
  const normalized = value.replace(/\r?\n/g, ' ').trim();
  return `"${normalized.replace(/\\/g, '\\\\').replace(/"/g, '\\"')}"`;
}

export function buildMarkdownDocument(input: MarkdownExportInput): string {
  const lines: string[] = [
    '---',
    `title: ${escapeYamlString(input.title || 'Sem título')}`,
    `source_url: ${escapeYamlString(input.sourceUrl)}`,
    `domain: ${escapeYamlString(input.domain)}`,
    `captured_at: ${escapeYamlString(input.capturedAt)}`,
    `mode: ${escapeYamlString(input.mode)}`,
    `tags: [${input.tags.map((tag) => escapeYamlString(tag)).join(', ')}]`,
    `categories: [${input.categories.map((cat) => escapeYamlString(cat)).join(', ')}]`,
  ];

  if (input.notes.trim().length > 0) {
    lines.push(`notes: ${escapeYamlString(input.notes)}`);
  }

  lines.push('---', '');

  if (input.notes.trim().length > 0) {
    lines.push('## Anotações', '', input.notes.trim(), '', '---', '');
  }

  lines.push(input.content.trim(), '');
  return lines.join('\n');
}

export function sanitizeFileName(title: string): string {
  const base = title
    .toLowerCase()
    .normalize('NFD')
    .replace(/\p{Diacritic}/gu, '')
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '');
  return `${base || 'captura-osknow'}.md`;
}

export function downloadMarkdownFile(input: MarkdownExportInput): void {
  const markdown = buildMarkdownDocument(input);
  const blob = new Blob([markdown], { type: 'text/markdown;charset=utf-8' });
  const objectUrl = URL.createObjectURL(blob);

  const link = document.createElement('a');
  link.href = objectUrl;
  link.download = sanitizeFileName(input.title);
  document.body.appendChild(link);
  link.click();
  link.remove();
  URL.revokeObjectURL(objectUrl);
}
