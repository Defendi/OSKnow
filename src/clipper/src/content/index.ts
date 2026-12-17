import browser from 'webextension-polyfill';

export interface PageMetadata {
  title: string;
  url: string;
  capturedAt: string;
}

export function collectPageMetadata(doc: Document = document): PageMetadata {
  return {
    title: doc.title || 'Sem título',
    url: doc.location?.href ?? '',
    capturedAt: new Date().toISOString(),
  };
}

browser.runtime.onMessage.addListener((message: unknown) => {
  if (
    typeof message === 'object' &&
    message !== null &&
    'type' in message &&
    (message as { type: string }).type === 'COLLECT_METADATA'
  ) {
    return Promise.resolve(collectPageMetadata());
  }
  return undefined;
});
