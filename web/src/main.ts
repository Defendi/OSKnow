import { initTheme } from '@/application/theme';
import { sanitizeReturnTo } from '@/domain/security';
import { ApiClient } from '@/infrastructure/api-client';
import { renderBackofficeView } from '@/presentation/backoffice-view';
import { renderLoginView } from '@/presentation/login-view';
import '@/presentation/styles.css';

async function bootstrap(): Promise<void> {
  const rootEl = document.getElementById('app');
  if (!rootEl) {
    return;
  }

  const theme = initTheme();
  const api = new ApiClient();
  const path = window.location.pathname;

  if (path === '/login' || path === '/login/') {
    try {
      await api.getSession();
      const params = new URLSearchParams(window.location.search);
      window.location.replace(sanitizeReturnTo(params.get('return_to')));
      return;
    } catch {
      renderLoginView({
        container: rootEl,
        api,
        initialTheme: theme,
        onAuthenticated: (returnTo) => {
          window.location.replace(sanitizeReturnTo(returnTo));
        },
      });
      return;
    }
  }

  try {
    const session = await api.getSession();
    renderBackofficeView({
      container: rootEl,
      api,
      user: session.user,
      initialWorkspace: session.workspace ?? null,
      initialTheme: theme,
      onLoggedOut: () => {
        const currentTarget = sanitizeReturnTo(
          `${window.location.pathname}${window.location.search}`,
        );
        window.location.replace(`/login?return_to=${encodeURIComponent(currentTarget)}`);
      },
    });
  } catch {
    const currentTarget = sanitizeReturnTo(`${window.location.pathname}${window.location.search}`);
    window.location.replace(`/login?return_to=${encodeURIComponent(currentTarget)}`);
  }
}

void bootstrap();
