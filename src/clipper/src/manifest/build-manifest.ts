export type BrowserTarget = 'chrome' | 'firefox';

export interface ExtensionManifest {
  manifest_version: 3;
  name: string;
  version: string;
  description: string;
  icons: Record<'16' | '32' | '48' | '128', string>;
  action: {
    default_title: string;
    default_popup: string;
    default_icon: Record<'16' | '32' | '48', string>;
  };
  permissions: string[];
  host_permissions: string[];
  background:
    | {
        service_worker: string;
        type: 'module';
      }
    | {
        scripts: string[];
        type: 'module';
      };
  content_scripts: Array<{
    matches: string[];
    js: string[];
    run_at: 'document_idle';
  }>;
  browser_specific_settings?: {
    gecko: {
      id: string;
      strict_min_version: string;
    };
  };
}

export function buildManifest(target: BrowserTarget): ExtensionManifest {
  const base = {
    manifest_version: 3 as const,
    name: 'OSKnow Clipper',
    version: '0.1.0',
    description:
      'Capture páginas web, artigos, trechos e tabelas diretamente para o seu fichário OSKnow.',
    icons: {
      '16': 'icons/icon-16.png',
      '32': 'icons/icon-32.png',
      '48': 'icons/icon-48.png',
      '128': 'icons/icon-128.png',
    },
    action: {
      default_title: 'OSKnow Clipper',
      default_popup: 'popup.html',
      default_icon: {
        '16': 'icons/icon-16.png',
        '32': 'icons/icon-32.png',
        '48': 'icons/icon-48.png',
      },
    },
    permissions: ['activeTab', 'scripting', 'storage'],
    host_permissions: ['http://localhost/*', 'http://127.0.0.1/*', 'https://*/*'],
    content_scripts: [
      {
        matches: ['http://*/*', 'https://*/*'],
        js: ['content.js'],
        run_at: 'document_idle' as const,
      },
    ],
  };

  if (target === 'firefox') {
    return {
      ...base,
      background: {
        scripts: ['background.js'],
        type: 'module',
      },
      browser_specific_settings: {
        gecko: {
          id: 'clipper@osknow.org',
          strict_min_version: '121.0',
        },
      },
    };
  }

  return {
    ...base,
    background: {
      service_worker: 'background.js',
      type: 'module',
    },
  };
}
