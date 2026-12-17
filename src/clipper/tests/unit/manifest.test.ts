import { buildManifest } from '@/manifest/build-manifest';
import { describe, expect, it } from 'vitest';

describe('OSKnow Clipper Manifest V3', () => {
  it('gera manifest MV3 válido para Chrome com service_worker e ícones oficiais', () => {
    const manifest = buildManifest('chrome');

    expect(manifest.manifest_version).toBe(3);
    expect(manifest.name).toBe('OSKnow Clipper');
    expect(manifest.action.default_popup).toBe('popup.html');
    expect(manifest.background).toEqual({
      service_worker: 'background.js',
      type: 'module',
    });
    expect(manifest.browser_specific_settings).toBeUndefined();
    expect(manifest.icons['16']).toBe('icons/icon-16.png');
    expect(manifest.icons['48']).toBe('icons/icon-48.png');
    expect(manifest.icons['128']).toBe('icons/icon-128.png');
  });

  it('gera manifest MV3 válido para Firefox com scripts e browser_specific_settings.gecko', () => {
    const manifest = buildManifest('firefox');

    expect(manifest.manifest_version).toBe(3);
    expect(manifest.background).toEqual({
      scripts: ['background.js'],
      type: 'module',
    });
    expect(manifest.browser_specific_settings?.gecko.id).toBe('clipper@osknow.org');
    expect(manifest.browser_specific_settings?.gecko.strict_min_version).toBe('121.0');
  });
});
