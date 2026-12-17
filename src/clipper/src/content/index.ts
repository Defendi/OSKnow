import { type CaptureMode, type CaptureResult, captureContent } from '@/extractors/capture';
import browser from 'webextension-polyfill';

export interface CaptureRequestMessage {
  type: 'CAPTURE_CONTENT';
  mode: CaptureMode;
  selector?: string;
}

export interface CollectMetadataMessage {
  type: 'COLLECT_METADATA';
}

export type ContentMessage = CaptureRequestMessage | CollectMetadataMessage;

export interface PageMetadata {
  title: string;
  url: string;
  domain: string;
  capturedAt: string;
}

export function collectPageMetadata(doc: Document = document): PageMetadata {
  const url = doc.location?.href ?? '';
  let domain = 'desconhecido';
  try {
    domain = new URL(url).hostname || 'desconhecido';
  } catch {
    domain = 'desconhecido';
  }

  return {
    title: doc.title || 'Sem título',
    url,
    domain,
    capturedAt: new Date().toISOString(),
  };
}

export function handleContentMessage(message: unknown): CaptureResult | PageMetadata | undefined {
  if (typeof message !== 'object' || message === null || !('type' in message)) {
    return undefined;
  }

  const typed = message as ContentMessage;
  if (typed.type === 'COLLECT_METADATA') {
    return collectPageMetadata();
  }

  if (typed.type === 'CAPTURE_CONTENT') {
    return captureContent({
      mode: typed.mode,
      selector: typed.selector,
    });
  }

  return undefined;
}

browser.runtime.onMessage.addListener((message: unknown) => {
  const result = handleContentMessage(message);
  if (result !== undefined) {
    return Promise.resolve(result);
  }
  return undefined;
});
