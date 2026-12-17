import { renderSafeMarkdown, sanitizeReturnTo } from '@/domain/security';
import { ApiClient } from '@/infrastructure/api-client';
import { renderBackofficeView } from '@/presentation/backoffice-view';
import { beforeEach, describe, expect, it, vi } from 'vitest';

describe('Segurança XSS e Sanitização de return_to', () => {
  it('escapa tags HTML perigosas ao renderizar Markdown', () => {
    const malicious = '# Título\n\n<script>alert("xss")</script>\n<img src=x onerror=alert(1)>';
    const html = renderSafeMarkdown(malicious);

    expect(html).not.toContain('<script>');
    expect(html).not.toContain('<img');
    expect(html).toContain('&lt;script&gt;alert(&quot;xss&quot;)&lt;/script&gt;');
    expect(html).toContain('<h1>Título</h1>');
  });

  it('bloqueia open redirects em return_to', () => {
    expect(sanitizeReturnTo('https://evil.com')).toBe('/');
    expect(sanitizeReturnTo('//evil.com/phish')).toBe('/');
    expect(sanitizeReturnTo('javascript:alert(1)')).toBe('/');
    expect(sanitizeReturnTo('/login?x=1')).toBe('/');
    expect(sanitizeReturnTo('/cadernos/123?tab=docs')).toBe('/cadernos/123?tab=docs');
  });
});

describe('Backoffice Digital Binder - Estado Vazio e Sem Tokens em Storage', () => {
  beforeEach(() => {
    window.localStorage.clear();
    window.sessionStorage.clear();
    document.body.innerHTML = '<div id="app"></div>';
  });

  it('exibe estado vazio informativo quando usuário não possui Coleções autorizadas', async () => {
    const fetchMock = vi.fn<typeof fetch>(async (input) => {
      const url =
        typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;
      if (url === '/api/v1/workspaces') {
        return new Response(
          JSON.stringify({
            workspaces: [{ id: 'ws-1', name: 'Equipe', slug: 'equipe', owner_user_id: 'u-1' }],
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        );
      }
      if (url === '/api/v1/workspaces/ws-1/collections') {
        return new Response(JSON.stringify({ collections: [] }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        });
      }
      if (url === '/api/v1/workspaces/ws-1/notebooks') {
        return new Response(JSON.stringify({ notebooks: [] }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        });
      }
      return new Response('{}', { status: 404 });
    });

    const container = document.getElementById('app');
    if (!container) throw new Error('Container #app ausente');

    const api = new ApiClient(fetchMock);
    renderBackofficeView({
      container,
      api,
      user: {
        id: 'u-1',
        email: 'leitor@osknow.dev',
        name: 'Leitor',
        email_verified: true,
        is_active: true,
      },
      initialWorkspace: {
        id: 'ws-1',
        name: 'Equipe',
        slug: 'equipe',
        is_personal: false,
        owner_user_id: 'u-1',
      },
      initialTheme: 'light',
      onLoggedOut: vi.fn(),
    });

    await vi.waitFor(() => {
      const emptyBox = container.querySelector('[data-testid="empty-collections-state"]');
      expect(emptyBox).not.toBeNull();
      expect(emptyBox?.textContent).toContain('Solicite acesso ao Administrador');
    });

    expect(window.sessionStorage.length).toBe(0);
    expect(window.localStorage.getItem('token')).toBeNull();
  });
});
