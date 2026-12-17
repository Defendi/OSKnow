import type { CaptureSubmissionPayload } from '@/services/api';

const DB_NAME = 'osknow_clipper_db';
const DB_VERSION = 1;
const STORE_NAME = 'pending_captures';

export interface PendingCaptureRecord {
  id: string;
  workspaceId: string;
  payload: CaptureSubmissionPayload;
  createdAt: string;
  lastError?: string;
}

export interface FlushResult {
  sentCount: number;
  remainingCount: number;
  lastError?: string;
}

function openClipperDb(idbFactory: IDBFactory = indexedDB): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const req = idbFactory.open(DB_NAME, DB_VERSION);
    req.onupgradeneeded = () => {
      const db = req.result;
      if (!db.objectStoreNames.contains(STORE_NAME)) {
        db.createObjectStore(STORE_NAME, { keyPath: 'id' });
      }
    };
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error ?? new Error('Falha ao abrir IndexedDB'));
  });
}

export class OfflineCaptureQueue {
  private readonly idbFactory: IDBFactory;

  constructor(idbFactory: IDBFactory = globalThis.indexedDB) {
    this.idbFactory = idbFactory;
  }

  public async enqueue(record: PendingCaptureRecord): Promise<void> {
    const db = await openClipperDb(this.idbFactory);
    await new Promise<void>((resolve, reject) => {
      const tx = db.transaction(STORE_NAME, 'readwrite');
      tx.objectStore(STORE_NAME).put(record);
      tx.oncomplete = () => resolve();
      tx.onerror = () => reject(tx.error ?? new Error('Falha ao gravar captura offline'));
    });
    db.close();
  }

  public async list(): Promise<PendingCaptureRecord[]> {
    const db = await openClipperDb(this.idbFactory);
    const items = await new Promise<PendingCaptureRecord[]>((resolve, reject) => {
      const tx = db.transaction(STORE_NAME, 'readonly');
      const req = tx.objectStore(STORE_NAME).getAll();
      req.onsuccess = () => resolve((req.result as PendingCaptureRecord[]) ?? []);
      req.onerror = () => reject(req.error ?? new Error('Falha ao listar capturas pendentes'));
    });
    db.close();
    return items;
  }

  public async remove(id: string): Promise<void> {
    const db = await openClipperDb(this.idbFactory);
    await new Promise<void>((resolve, reject) => {
      const tx = db.transaction(STORE_NAME, 'readwrite');
      tx.objectStore(STORE_NAME).delete(id);
      tx.oncomplete = () => resolve();
      tx.onerror = () => reject(tx.error ?? new Error('Falha ao remover captura offline'));
    });
    db.close();
  }

  public async flush(
    sender: (workspaceId: string, payload: CaptureSubmissionPayload) => Promise<unknown>,
  ): Promise<FlushResult> {
    const items = await this.list();
    let sentCount = 0;
    let remainingCount = 0;
    let lastError: string | undefined;

    for (const item of items) {
      try {
        await sender(item.workspaceId, item.payload);
        await this.remove(item.id);
        sentCount += 1;
      } catch (err: unknown) {
        remainingCount += 1;
        lastError = err instanceof Error ? err.message : 'Falha ao reenviar captura';
        await this.enqueue({ ...item, lastError });
      }
    }

    return { sentCount, remainingCount, lastError };
  }
}

export function createCaptureId(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID();
  }
  return `cap-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
}
