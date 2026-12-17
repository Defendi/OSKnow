import { THEME_STORAGE_KEY, initTheme, toggleTheme } from '@/application/theme';
import { beforeEach, describe, expect, it } from 'vitest';

describe('Gerenciamento de Tema Digital Binder', () => {
  beforeEach(() => {
    window.localStorage.clear();
    document.documentElement.removeAttribute('data-theme');
  });

  it('inicia no tema Claro por padrão sem atributo data-theme', () => {
    const mode = initTheme();
    expect(mode).toBe('light');
    expect(document.documentElement.getAttribute('data-theme')).toBeNull();
    expect(window.localStorage.getItem(THEME_STORAGE_KEY)).toBe('light');
  });

  it('alterna para Dark e persiste preferência em localStorage', () => {
    initTheme();
    const next = toggleTheme();

    expect(next).toBe('dark');
    expect(document.documentElement.getAttribute('data-theme')).toBe('dark');
    expect(window.localStorage.getItem(THEME_STORAGE_KEY)).toBe('dark');

    const backToLight = toggleTheme();
    expect(backToLight).toBe('light');
    expect(document.documentElement.getAttribute('data-theme')).toBeNull();
    expect(window.localStorage.getItem(THEME_STORAGE_KEY)).toBe('light');
  });
});
