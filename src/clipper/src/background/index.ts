import { ClipperApiClient, DEFAULT_INSTANCE_URL } from '@/services/api';
import { OfflineCaptureQueue } from '@/services/offline-queue';
import browser from 'webextension-polyfill';

export interface ClipperMessage {
  type: 'PING' | 'FLUSH_OFFLINE_QUEUE';
  instanceUrl?: string;
}

browser.runtime.onInstalled.addListener(() => {
  // Inicialização base da extensão OSKnow Clipper.
});

browser.runtime.onMessage.addListener((message: unknown) => {
  if (typeof message === 'object' && message !== null && 'type' in message) {
    const typed = message as ClipperMessage;
    if (typed.type === 'PING') {
      return Promise.resolve({ ok: true, service: 'osknow-clipper-background' });
    }
    if (typed.type === 'FLUSH_OFFLINE_QUEUE') {
      const api = new ClipperApiClient(typed.instanceUrl ?? DEFAULT_INSTANCE_URL);
      const queue = new OfflineCaptureQueue();
      return queue.flush((wsId, payload) => api.sendCapture(wsId, payload));
    }
  }
  return undefined;
});
