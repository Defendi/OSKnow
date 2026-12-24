import { ApiClient } from '@/infrastructure/api-client';
import { renderLoginView } from '@/presentation/login-view';
import { beforeEach, describe, expect, it, vi } from 'vitest';

describe('LoginView — Coexistência LLDAP (GoTryx) e Google SSO', () => {
  beforeEach(() => {
    document.body.innerHTML = '<div id="app"></div>';
    window.history.replaceState({}, '', '/login');
  });

  it('consulta /auth/providers, exibe LLDAP coexistindo com Google e autentica via POST /auth/lldap/login', async () => {
    const fetchMock = vi.fn<typeof fetch>(async (input, init) => {
      const url =
        typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;
      if (url === '/auth/providers') {
        return new Response(JSON.stringify({ google: true, lldap: true, local: true }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        });
      }
      if (url === '/auth/lldap/login' && init?.method === 'POST') {
        return new Response(
          JSON.stringify({
            user: {
              id: 'u-1',
              email: 'admin@gotryx.local',
              name: 'Admin GoTryx',
              auth_provider: 'lldap',
              platform_role: 'admin',
              email_verified: true,
              is_active: true,
            },
            workspace: {
              id: 'ws-1',
              name: 'Workspace de Admin GoTryx',
              slug: 'workspace-admin',
              is_personal: true,
              owner_user_id: 'u-1',
              role: 'Administrador',
            },
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        );
      }
      return new Response('{}', { status: 404 });
    });

    const container = document.getElementById('app');
    if (!container) throw new Error('Container #app ausente');

    const onAuthenticated = vi.fn();
    const api = new ApiClient(fetchMock);
    renderLoginView({
      container,
      api,
      initialTheme: 'light',
      onAuthenticated,
    });

    await vi.waitFor(() => {
      expect(container.querySelector('[data-testid="google-login-btn"]')).not.toBeNull();
      const corpTab = container.querySelector('[data-testid="login-tab-lldap"]');
      const corpBtn = container.querySelector('[data-testid="lldap-submit-btn"]');
      expect(corpTab?.textContent).toBe('Conta Corporativa');
      expect(corpBtn?.textContent).toBe('Entrar com Conta Corporativa');
      expect(container.querySelector('[data-testid="login-version"]')?.textContent).toBe(
        'OSKnow v1.0.3',
      );
      expect(container.querySelector('[data-testid="lldap-username-input"]')).not.toBeNull();
    });

    const userInput = container.querySelector<HTMLInputElement>(
      '[data-testid="lldap-username-input"]',
    );
    const passInput = container.querySelector<HTMLInputElement>(
      '[data-testid="lldap-password-input"]',
    );
    const form = container.querySelector<HTMLFormElement>('[data-testid="lldap-login-form"]');
    if (!userInput || !passInput || !form) throw new Error('Elementos LLDAP ausentes');

    userInput.value = 'admin.gotryx';
    passInput.value = 'Admin@123456';
    form.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));

    await vi.waitFor(() => {
      expect(onAuthenticated).toHaveBeenCalledWith('/');
    });
  });

  it('exibe erro 503 quando LLDAP está indisponível mantendo botão Google SSO clicável', async () => {
    const fetchMock = vi.fn<typeof fetch>(async (input) => {
      const url =
        typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;
      if (url === '/auth/providers') {
        return new Response(JSON.stringify({ google: true, lldap: true, local: true }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        });
      }
      if (url === '/auth/lldap/login') {
        return new Response(
          JSON.stringify({ error: 'Diretório LLDAP temporariamente indisponível' }),
          {
            status: 503,
            headers: { 'Content-Type': 'application/json' },
          },
        );
      }
      return new Response('{}', { status: 404 });
    });

    const container = document.getElementById('app');
    if (!container) throw new Error('Container #app ausente');

    renderLoginView({
      container,
      api: new ApiClient(fetchMock),
      initialTheme: 'dark',
      onAuthenticated: vi.fn(),
    });

    await vi.waitFor(() => {
      expect(container.querySelector('[data-testid="lldap-login-form"]')).not.toBeNull();
    });

    const userInput = container.querySelector<HTMLInputElement>(
      '[data-testid="lldap-username-input"]',
    );
    const passInput = container.querySelector<HTMLInputElement>(
      '[data-testid="lldap-password-input"]',
    );
    const form = container.querySelector<HTMLFormElement>('[data-testid="lldap-login-form"]');
    if (!userInput || !passInput || !form) throw new Error('Elementos LLDAP ausentes');

    userInput.value = 'cliente.gotryx';
    passInput.value = 'Cliente@123456';
    form.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));

    await vi.waitFor(() => {
      const alert = container.querySelector('[data-testid="login-error-alert"]');
      expect(alert?.textContent).toContain('Diretório LLDAP temporariamente indisponível');
    });

    const googleBtn = container.querySelector<HTMLAnchorElement>(
      '[data-testid="google-login-btn"]',
    );
    expect(googleBtn).not.toBeNull();
    expect(googleBtn?.getAttribute('href')).toContain('/auth/google/login');
  });
});
