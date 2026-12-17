import {
  ClipperApiClient,
  type ClipperNotebook,
  filterWritableNotebooks,
  isNotebookWritable,
} from '@/services/api';
import { buildMarkdownDocument, sanitizeFileName } from '@/services/markdown-export';
import { OfflineCaptureQueue } from '@/services/offline-queue';
import { IDBFactory } from 'fake-indexeddb';
import { describe, expect, it, vi } from 'vitest';

describe('Clipper API - Filtro de Permissões de Caderno', () => {
  it('permite seleção apenas de cadernos com permissão Leitura e Edição', () => {
    const notebooks: ClipperNotebook[] = [
      {
        id: 'nb-1',
        workspace_id: 'ws-1',
        collection_id: 'col-1',
        name: 'Caderno Somente Leitura',
        effective_access: 'Leitura',
      },
      {
        id: 'nb-2',
        workspace_id: 'ws-1',
        collection_id: 'col-1',
        name: 'Caderno Editável',
        effective_access: 'Leitura e Edição',
      },
      {
        id: 'nb-3',
        workspace_id: 'ws-1',
        collection_id: 'col-1',
        name: 'Sem Permissão Explícita',
      },
    ];

    const writable = filterWritableNotebooks(notebooks);
    expect(writable).toHaveLength(1);
    expect(writable[0]?.id).toBe('nb-2');
    expect(isNotebookWritable(notebooks[0] as ClipperNotebook)).toBe(false);
    expect(isNotebookWritable(notebooks[1] as ClipperNotebook)).toBe(true);
  });
});

describe('Exportação Markdown (.md)', () => {
  it('gera documento Markdown com frontmatter YAML completo e anotações', () => {
    const md = buildMarkdownDocument({
      title: 'Guia de IndexedDB',
      content: '# Introdução\n\nPersistência local.',
      sourceUrl: 'https://developer.mozilla.org/indexeddb',
      domain: 'developer.mozilla.org',
      capturedAt: '2026-12-17T19:00:00.000Z',
      mode: 'article',
      tags: ['offline', 'web'],
      categories: ['armazenamento'],
      notes: 'Revisar limites de quota',
    });

    expect(md).toContain('---');
    expect(md).toContain('title: "Guia de IndexedDB"');
    expect(md).toContain('source_url: "https://developer.mozilla.org/indexeddb"');
    expect(md).toContain('domain: "developer.mozilla.org"');
    expect(md).toContain('mode: "article"');
    expect(md).toContain('tags: ["offline", "web"]');
    expect(md).toContain('categories: ["armazenamento"]');
    expect(md).toContain('notes: "Revisar limites de quota"');
    expect(md).toContain('## Anotações');
    expect(md).toContain('# Introdução');
    expect(sanitizeFileName('Guia de IndexedDB!')).toBe('guia-de-indexeddb.md');
  });
});

describe('Fila Offline em IndexedDB', () => {
  it('retém captura em falha de rede e reenvia com sucesso após reconexão', async () => {
    const idb = new IDBFactory();
    const queue = new OfflineCaptureQueue(idb);

    const payload = {
      notebook_id: 'nb-2',
      title: 'Nota Offline',
      content: 'Conteúdo salvo sem rede',
      tags: ['offline'],
      categories: ['pesquisa'],
      source_url: 'https://exemplo.org/nota',
      domain: 'exemplo.org',
      captured_at: '2026-12-17T19:15:00.000Z',
      mode: 'article' as const,
    };

    const offlineFetch = vi.fn<typeof fetch>().mockRejectedValue(new TypeError('Failed to fetch'));
    const offlineClient = new ClipperApiClient('http://localhost:8080', offlineFetch);

    await expect(offlineClient.sendCapture('ws-1', payload)).rejects.toMatchObject({
      isNetworkError: true,
    });

    await queue.enqueue({
      id: 'cap-1',
      workspaceId: 'ws-1',
      payload,
      createdAt: '2026-12-17T19:15:00.000Z',
      lastError: 'Sem conexão',
    });

    const pendingBefore = await queue.list();
    expect(pendingBefore).toHaveLength(1);
    expect(pendingBefore[0]?.payload.title).toBe('Nota Offline');

    const onlineFetch = vi.fn<typeof fetch>().mockResolvedValue(
      new Response(JSON.stringify({ document: { id: 'doc-1' } }), {
        status: 201,
        headers: { 'Content-Type': 'application/json' },
      }),
    );
    const onlineClient = new ClipperApiClient('http://localhost:8080', onlineFetch);

    const flushResult = await queue.flush((wsId, item) => onlineClient.sendCapture(wsId, item));

    expect(flushResult.sentCount).toBe(1);
    expect(flushResult.remainingCount).toBe(0);
    expect(await queue.list()).toHaveLength(0);
    expect(onlineFetch).toHaveBeenCalledWith(
      'http://localhost:8080/api/v1/workspaces/ws-1/clipper/captures',
      expect.objectContaining({ method: 'POST', credentials: 'include' }),
    );
  });
});
