import { THEME_STORAGE_KEY, type ThemeMode, applyTheme } from '@/application/theme';
import { type PublicConfig, PublicConfigSchema } from '@/domain/models';
import type { ApiClient } from '@/infrastructure/api-client';

export const DEFAULT_PUBLIC_CONFIG: PublicConfig = PublicConfigSchema.parse({});

let cachedPublicConfig: PublicConfig = DEFAULT_PUBLIC_CONFIG;

export function getCachedPublicConfig(): PublicConfig {
  return cachedPublicConfig;
}

export function setCachedPublicConfig(config: PublicConfig): void {
  cachedPublicConfig = config;
}

export async function loadPublicConfig(api: ApiClient): Promise<PublicConfig> {
  try {
    const cfg = await api.getPublicConfig();
    cachedPublicConfig = cfg;
    return cfg;
  } catch {
    return cachedPublicConfig;
  }
}

export function resolveBrandLogoUrl(config: PublicConfig, theme: ThemeMode): string {
  if (theme === 'dark') {
    if (config.logo_dark_url) return config.logo_dark_url;
    if (config.logo_light_url) return config.logo_light_url;
    return '/images/osknow-logo-dark.svg';
  }
  if (config.logo_light_url) return config.logo_light_url;
  if (config.logo_dark_url) return config.logo_dark_url;
  return '/images/osknow-logo-light.svg';
}

export function applyPublicConfigBranding(config: PublicConfig): ThemeMode {
  cachedPublicConfig = config;

  if (typeof document !== 'undefined') {
    if (config.app_name) {
      document.title = config.app_name;
    }
    if (config.favicon_url) {
      let link = document.querySelector<HTMLLinkElement>('link[rel="icon"]');
      if (!link) {
        link = document.createElement('link');
        link.rel = 'icon';
        document.head.appendChild(link);
      }
      link.href = config.favicon_url;
    }
  }

  let stored: string | null = null;
  try {
    stored = window.localStorage.getItem(THEME_STORAGE_KEY);
  } catch {
    stored = null;
  }
  const effectiveTheme: ThemeMode =
    stored === 'dark' || stored === 'light'
      ? stored
      : config.defaults.theme === 'dark'
        ? 'dark'
        : 'light';
  applyTheme(effectiveTheme);
  return effectiveTheme;
}
