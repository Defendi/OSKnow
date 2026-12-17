export type ThemeMode = 'light' | 'dark';

export const THEME_STORAGE_KEY = 'osknow_theme';

export function getStoredTheme(storage: Pick<Storage, 'getItem'> = window.localStorage): ThemeMode {
  try {
    const raw = storage.getItem(THEME_STORAGE_KEY);
    return raw === 'dark' ? 'dark' : 'light';
  } catch {
    return 'light';
  }
}

export function applyTheme(
  theme: ThemeMode,
  root: HTMLElement = document.documentElement,
  storage: Pick<Storage, 'setItem'> = window.localStorage,
): ThemeMode {
  if (theme === 'dark') {
    root.setAttribute('data-theme', 'dark');
  } else {
    root.removeAttribute('data-theme');
  }

  try {
    storage.setItem(THEME_STORAGE_KEY, theme);
  } catch {
    // Ignora falha de escrita quando armazenamento local está indisponível.
  }

  return theme;
}

export function toggleTheme(
  root: HTMLElement = document.documentElement,
  storage: Storage = window.localStorage,
): ThemeMode {
  const current = root.getAttribute('data-theme') === 'dark' ? 'dark' : getStoredTheme(storage);
  const next: ThemeMode = current === 'dark' ? 'light' : 'dark';
  return applyTheme(next, root, storage);
}

export function initTheme(
  root: HTMLElement = document.documentElement,
  storage: Storage = window.localStorage,
): ThemeMode {
  const theme = getStoredTheme(storage);
  return applyTheme(theme, root, storage);
}
