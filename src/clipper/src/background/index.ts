import browser from 'webextension-polyfill';

export interface ClipperMessage {
  type: 'PING' | 'CAPTURE_REQUEST';
  mode?: string;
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
  }
  return undefined;
});
