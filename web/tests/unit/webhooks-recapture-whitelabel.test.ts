import { THEME_STORAGE_KEY } from '@/application/theme';
import { PublicConfigSchema } from '@/domain/models';
import type { ApiClient } from '@/infrastructure/api-client';
import {
  DEFAULT_PUBLIC_CONFIG,
  applyPublicConfigBranding,
  resolveBrandLogoUrl,
  setCachedPublicConfig,
} from '@/infrastructure/public-config';
import { renderLoginView } from '@/presentation/login-view';
import {
  buildAdminWebhooksPanel,
  buildWorkspaceWebhooksPanel,
} from '@/presentation/webhooks-panel';
import { beforeEach, describe, expect, it, vi } from 'vitest';

describe('OSK-56: White-Label, Webhooks e Recaptura', () => {
  beforeEach(() => {
    document.body.innerHTML = '';
    document.head.innerHTML = '';
    window.localStorage.clear();
    setCachedPublicConfig(DEFAULT_PUBLIC_CONFIG);
  });

  it('aplica White-Label (título, favicon, logo e tema padrão) a partir de /config/public', () => {
    const cfg = PublicConfigSchema.parse({
      app_name: 'MinhaBase Corp',
      app_tagline: 'Base Interna de Conhecimento',
      logo_light_url: 'https://cdn.example.com/logo-light.svg',
      logo_dark_url: 'https://cdn.example.com/logo-dark.svg',
      favicon_url: 'https://cdn.example.com/favicon.ico',
      corporate_auth_label: 'SSO Corporativo',
      auth: {
        local_enabled: true,
        local_registration_enabled: false,
        google_enabled: false,
        lldap_enabled: true,
      },
      defaults: {
        theme: 'dark',
      },
    });

    const theme = applyPublicConfigBranding(cfg);
    expect(theme).toBe('dark');
    expect(document.title).toBe('MinhaBase Corp');
    const favicon = document.querySelector<HTMLLinkElement>('link[rel="icon"]');
    expect(favicon?.href).toContain('favicon.ico');
    expect(resolveBrandLogoUrl(cfg, 'dark')).toBe('https://cdn.example.com/logo-dark.svg');
    expect(resolveBrandLogoUrl(cfg, 'light')).toBe('https://cdn.example.com/logo-light.svg');

    // Se o usuário já salvou tema claro no localStorage, a preferência do usuário prevalece.
    window.localStorage.setItem(THEME_STORAGE_KEY, 'light');
    expect(applyPublicConfigBranding(cfg)).toBe('light');
  });

  it('oculta botão de cadastro local na tela de login quando local_registration_enabled=false', () => {
    const cfg = PublicConfigSchema.parse({
      app_name: 'MinhaBase',
      corporate_auth_label: 'Acesso Diretório',
      auth: {
        local_enabled: true,
        local_registration_enabled: false,
        google_enabled: false,
        lldap_enabled: true,
      },
    });
    setCachedPublicConfig(cfg);

    const apiMock = {
      getAuthProviders: vi.fn().mockResolvedValue({ google: false, lldap: true, local: true }),
    } as unknown as ApiClient;

    const root = document.createElement('div');
    document.body.appendChild(root);

    renderLoginView({
      container: root,
      api: apiMock,
      initialTheme: 'light',
      onAuthenticated: vi.fn(),
    });

    expect(root.querySelector('[data-testid="login-tab-lldap"]')?.textContent).toBe(
      'Acesso Diretório',
    );
    expect(root.querySelector('[data-testid="google-login-btn"]')).toBeNull();
    expect(root.querySelector('.login-switch')).toBeNull();
  });

  it('renderiza painel de Webhooks do workspace com envio de teste e entregas', async () => {
    const testWebhook = vi.fn().mockResolvedValue({
      id: 'del-1',
      webhook_id: 'wh-1',
      workspace_id: 'ws-1',
      event_type: 'webhook.test',
      status_code: 200,
      attempt: 1,
      duration_ms: 42,
      error_message: '',
      delivered_at: '2026-12-24T12:00:00Z',
    });
    const listWebhookDeliveries = vi.fn().mockResolvedValue([
      {
        id: 'del-1',
        webhook_id: 'wh-1',
        workspace_id: 'ws-1',
        event_type: 'webhook.test',
        status_code: 200,
        attempt: 1,
        duration_ms: 42,
        error_message: '',
        delivered_at: '2026-12-24T12:00:00Z',
      },
    ]);

    const apiMock = {
      testWebhook,
      listWebhookDeliveries,
    } as unknown as ApiClient;

    const state = {
      webhooks: [
        {
          id: 'wh-1',
          workspace_id: 'ws-1',
          name: 'Automação n8n',
          target_url: 'https://hooks.example.com/osknow',
          secret_prefix: 'whsec_123456',
          events: ['document.created'],
          custom_headers: {},
          is_active: true,
          created_by: 'u-1',
          created_at: '2026-12-24T12:00:00Z',
        },
      ],
      oneTimeSecret: 'whsec_secret_once',
      copiedFeedback: false,
      selectedWebhookIdForDeliveries: null as string | null,
      deliveries: [],
      testFeedback: null as string | null,
    };

    const onRender = vi.fn();
    const panel = buildWorkspaceWebhooksPanel({
      api: apiMock,
      workspaceId: 'ws-1',
      canManage: true,
      state,
      onRefresh: vi.fn().mockResolvedValue(undefined),
      onError: vi.fn(),
      onRender,
    });

    expect(panel.querySelector('[data-testid="webhook-secret-banner"]')?.textContent).toContain(
      'whsec_secret_once',
    );

    const testBtn = panel.querySelector<HTMLButtonElement>('[data-testid="webhook-test-btn-wh-1"]');
    testBtn?.click();
    await vi.waitFor(() => {
      expect(testWebhook).toHaveBeenCalledWith('ws-1', 'wh-1');
    });
    expect(state.testFeedback).toContain('HTTP 200');
  });

  it('renderiza painel administrativo global de Webhooks', () => {
    const apiMock = {} as unknown as ApiClient;
    const panel = buildAdminWebhooksPanel({
      api: apiMock,
      webhooks: [
        {
          id: 'wh-admin-1',
          workspace_id: 'ws-1',
          workspace_name: 'Engenharia',
          name: 'Hook Global',
          target_url: 'https://hooks.example.com/global',
          secret_prefix: 'whsec_abcdef',
          events: ['document.created'],
          is_active: true,
          last_delivery_status: 200,
          last_delivered_at: '2026-12-24T12:00:00Z',
          created_at: '2026-12-24T10:00:00Z',
        },
      ],
      selectedWebhookId: null,
      deliveries: [],
      onSelectDeliveries: vi.fn(),
      onRefresh: vi.fn().mockResolvedValue(undefined),
      onError: vi.fn(),
      onRender: vi.fn(),
    });

    expect(panel.textContent).toContain('Hook Global (Engenharia)');
    expect(panel.textContent).toContain('HTTP 200');
  });
});
