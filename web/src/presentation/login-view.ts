import { type ThemeMode, toggleTheme } from '@/application/theme';
import type { AuthProviders } from '@/domain/models';
import { sanitizeReturnTo } from '@/domain/security';
import { type ApiClient, ApiError } from '@/infrastructure/api-client';
import { getCachedPublicConfig, resolveBrandLogoUrl } from '@/infrastructure/public-config';

export interface LoginViewOptions {
  container: HTMLElement;
  api: ApiClient;
  initialTheme: ThemeMode;
  onAuthenticated: (returnTo: string) => void;
}

type AuthTab = 'lldap' | 'local';

export function renderLoginView(options: LoginViewOptions): void {
  const { container, api, onAuthenticated } = options;
  const publicConfig = getCachedPublicConfig();
  let isRegisterMode = false;
  let currentTheme: ThemeMode = options.initialTheme;
  let providers: AuthProviders & { local_registration?: boolean } = {
    google: publicConfig.auth.google_enabled,
    lldap: publicConfig.auth.lldap_enabled,
    local: publicConfig.auth.local_enabled,
    local_registration: publicConfig.auth.local_registration_enabled,
  };
  let activeTab: AuthTab = providers.lldap ? 'lldap' : 'local';

  const params = new URLSearchParams(window.location.search);
  const returnTo = sanitizeReturnTo(params.get('return_to'));

  const render = (errorMessage = ''): void => {
    container.replaceChildren();

    const shell = document.createElement('main');
    shell.className = 'login-shell';

    const themeBar = document.createElement('div');
    themeBar.className = 'login-theme-bar';
    const themeBtn = document.createElement('button');
    themeBtn.type = 'button';
    themeBtn.className = 'btn btn-secondary btn-sm';
    themeBtn.setAttribute('data-testid', 'theme-toggle');
    themeBtn.textContent = currentTheme === 'dark' ? 'Tema Claro' : 'Tema Escuro';
    themeBtn.addEventListener('click', () => {
      currentTheme = toggleTheme();
      themeBtn.textContent = currentTheme === 'dark' ? 'Tema Claro' : 'Tema Escuro';
      logo.src = resolveBrandLogoUrl(publicConfig, currentTheme);
    });
    themeBar.appendChild(themeBtn);
    shell.appendChild(themeBar);

    const card = document.createElement('section');
    card.className = 'login-card';

    const brand = document.createElement('div');
    brand.className = 'login-brand';
    const logo = document.createElement('img');
    logo.src = resolveBrandLogoUrl(publicConfig, currentTheme);
    logo.alt = publicConfig.app_name || 'OSKnow';
    const subtitle = document.createElement('p');
    subtitle.className = 'login-subtitle';
    subtitle.textContent = isRegisterMode
      ? 'Crie sua conta para organizar seu conhecimento'
      : publicConfig.app_tagline || 'Entre no seu fichário digital de conhecimento';
    brand.append(logo, subtitle);
    card.appendChild(brand);

    if (errorMessage) {
      const alert = document.createElement('div');
      alert.className = 'alert alert-danger';
      alert.setAttribute('role', 'alert');
      alert.setAttribute('data-testid', 'login-error-alert');
      alert.textContent = errorMessage;
      card.appendChild(alert);
    }

    if (providers.google) {
      const googleBtn = document.createElement('a');
      googleBtn.className = 'btn btn-secondary';
      googleBtn.style.width = '100%';
      googleBtn.style.marginTop = errorMessage ? '0.9rem' : '0';
      googleBtn.setAttribute('data-testid', 'google-login-btn');
      googleBtn.href = `/auth/google/login?return_to=${encodeURIComponent(returnTo)}`;
      googleBtn.textContent = 'Entrar com Google';
      card.appendChild(googleBtn);
    }

    const showDivider = providers.google && (providers.lldap || providers.local);
    if (showDivider) {
      const divider = document.createElement('div');
      divider.className = 'divider';
      divider.textContent = isRegisterMode
        ? 'ou crie uma conta local'
        : 'ou acesse com credenciais';
      card.appendChild(divider);
    }

    if (!isRegisterMode && providers.lldap && providers.local) {
      const tabs = document.createElement('div');
      tabs.className = 'login-tabs';
      tabs.setAttribute('role', 'tablist');
      tabs.setAttribute('aria-label', 'Métodos de autenticação');

      const lldapTab = document.createElement('button');
      lldapTab.type = 'button';
      lldapTab.className = `login-tab${activeTab === 'lldap' ? ' active' : ''}`;
      lldapTab.setAttribute('role', 'tab');
      lldapTab.setAttribute('aria-selected', String(activeTab === 'lldap'));
      lldapTab.setAttribute('data-testid', 'login-tab-lldap');
      lldapTab.textContent = publicConfig.corporate_auth_label || 'Conta Corporativa';
      lldapTab.addEventListener('click', () => {
        if (activeTab !== 'lldap') {
          activeTab = 'lldap';
          render('');
        }
      });

      const localTab = document.createElement('button');
      localTab.type = 'button';
      localTab.className = `login-tab${activeTab === 'local' ? ' active' : ''}`;
      localTab.setAttribute('role', 'tab');
      localTab.setAttribute('aria-selected', String(activeTab === 'local'));
      localTab.setAttribute('data-testid', 'login-tab-local');
      localTab.textContent = 'E-mail / Senha';
      localTab.addEventListener('click', () => {
        if (activeTab !== 'local') {
          activeTab = 'local';
          render('');
        }
      });

      tabs.append(lldapTab, localTab);
      card.appendChild(tabs);
    }

    const useLLDAPForm =
      !isRegisterMode && providers.lldap && (activeTab === 'lldap' || !providers.local);

    if (useLLDAPForm) {
      const lldapForm = document.createElement('form');
      lldapForm.setAttribute('data-testid', 'lldap-login-form');

      const userGroup = document.createElement('div');
      userGroup.className = 'form-group';
      const userLabel = document.createElement('label');
      userLabel.htmlFor = 'lldap-username';
      userLabel.textContent = 'Usuário ou e-mail corporativo';
      const userInput = document.createElement('input');
      userInput.id = 'lldap-username';
      userInput.type = 'text';
      userInput.className = 'input';
      userInput.required = true;
      userInput.autocomplete = 'username';
      userInput.placeholder = 'Usuário ou e-mail corporativo';
      userInput.setAttribute('data-testid', 'lldap-username-input');
      userGroup.append(userLabel, userInput);
      lldapForm.appendChild(userGroup);

      const passGroup = document.createElement('div');
      passGroup.className = 'form-group';
      const passLabel = document.createElement('label');
      passLabel.htmlFor = 'lldap-password';
      passLabel.textContent = 'Senha corporativa';
      const passInput = document.createElement('input');
      passInput.id = 'lldap-password';
      passInput.type = 'password';
      passInput.className = 'input';
      passInput.required = true;
      passInput.autocomplete = 'current-password';
      passInput.placeholder = 'Sua senha corporativa';
      passInput.setAttribute('data-testid', 'lldap-password-input');
      passGroup.append(passLabel, passInput);
      lldapForm.appendChild(passGroup);

      const submitBtn = document.createElement('button');
      submitBtn.type = 'submit';
      submitBtn.className = 'btn btn-primary';
      submitBtn.style.width = '100%';
      submitBtn.setAttribute('data-testid', 'lldap-submit-btn');
      submitBtn.textContent = 'Entrar com Conta Corporativa';
      lldapForm.appendChild(submitBtn);

      lldapForm.addEventListener('submit', async (event) => {
        event.preventDefault();
        submitBtn.disabled = true;
        submitBtn.textContent = 'Autenticando...';

        try {
          await api.loginLLDAP(userInput.value.trim(), passInput.value);
          onAuthenticated(returnTo);
        } catch (err: unknown) {
          const message =
            err instanceof ApiError
              ? err.message
              : 'Não foi possível concluir a autenticação corporativa. Tente novamente.';
          render(message);
        }
      });

      card.appendChild(lldapForm);
    } else if (providers.local) {
      const form = document.createElement('form');
      form.setAttribute('data-testid', 'local-login-form');

      let nameInput: HTMLInputElement | null = null;
      if (isRegisterMode) {
        const nameGroup = document.createElement('div');
        nameGroup.className = 'form-group';
        const nameLabel = document.createElement('label');
        nameLabel.htmlFor = 'auth-name';
        nameLabel.textContent = 'Nome completo';
        nameInput = document.createElement('input');
        nameInput.id = 'auth-name';
        nameInput.type = 'text';
        nameInput.className = 'input';
        nameInput.required = true;
        nameInput.autocomplete = 'name';
        nameInput.placeholder = 'Seu nome';
        nameGroup.append(nameLabel, nameInput);
        form.appendChild(nameGroup);
      }

      const emailGroup = document.createElement('div');
      emailGroup.className = 'form-group';
      const emailLabel = document.createElement('label');
      emailLabel.htmlFor = 'auth-email';
      emailLabel.textContent = 'E-mail';
      const emailInput = document.createElement('input');
      emailInput.id = 'auth-email';
      emailInput.type = 'email';
      emailInput.className = 'input';
      emailInput.required = true;
      emailInput.autocomplete = 'email';
      emailInput.placeholder = 'voce@exemplo.com';
      emailGroup.append(emailLabel, emailInput);
      form.appendChild(emailGroup);

      const passGroup = document.createElement('div');
      passGroup.className = 'form-group';
      const passLabel = document.createElement('label');
      passLabel.htmlFor = 'auth-password';
      passLabel.textContent = 'Senha';
      const passInput = document.createElement('input');
      passInput.id = 'auth-password';
      passInput.type = 'password';
      passInput.className = 'input';
      passInput.required = true;
      passInput.minLength = 8;
      passInput.autocomplete = isRegisterMode ? 'new-password' : 'current-password';
      passInput.placeholder = 'Mínimo 8 caracteres';
      passGroup.append(passLabel, passInput);
      form.appendChild(passGroup);

      const submitBtn = document.createElement('button');
      submitBtn.type = 'submit';
      submitBtn.className = 'btn btn-primary';
      submitBtn.style.width = '100%';
      submitBtn.textContent = isRegisterMode ? 'Criar conta' : 'Entrar';
      form.appendChild(submitBtn);

      form.addEventListener('submit', async (event) => {
        event.preventDefault();
        submitBtn.disabled = true;
        submitBtn.textContent = isRegisterMode ? 'Criando conta...' : 'Entrando...';

        try {
          if (isRegisterMode) {
            await api.register(
              nameInput?.value.trim() ?? '',
              emailInput.value.trim(),
              passInput.value,
            );
          } else {
            await api.login(emailInput.value.trim(), passInput.value);
          }
          onAuthenticated(returnTo);
        } catch (err: unknown) {
          const message =
            err instanceof ApiError
              ? err.message
              : 'Não foi possível concluir a autenticação. Tente novamente.';
          render(message);
        }
      });

      card.appendChild(form);
    }

    const canRegister =
      providers.local &&
      (providers.local_registration ?? publicConfig.auth.local_registration_enabled);
    if (canRegister) {
      const switchBox = document.createElement('div');
      switchBox.className = 'login-switch';
      const switchText = document.createElement('span');
      switchText.textContent = isRegisterMode ? 'Já possui uma conta? ' : 'Ainda não tem conta? ';
      const switchBtn = document.createElement('button');
      switchBtn.type = 'button';
      switchBtn.textContent = isRegisterMode ? 'Entrar' : 'Criar conta';
      switchBtn.addEventListener('click', () => {
        isRegisterMode = !isRegisterMode;
        if (!isRegisterMode && providers.lldap) {
          activeTab = 'lldap';
        }
        render('');
      });
      switchBox.append(switchText, switchBtn);
      card.appendChild(switchBox);
    }

    const footer = document.createElement('footer');
    footer.className = 'login-footer';
    const versionEl = document.createElement('span');
    versionEl.className = 'login-version mono';
    versionEl.setAttribute('data-testid', 'login-version');
    versionEl.textContent = `${publicConfig.app_name || 'OSKnow'} v${__APP_VERSION__}`;
    footer.appendChild(versionEl);
    if (publicConfig.support_url) {
      const supportLink = document.createElement('a');
      supportLink.href = publicConfig.support_url;
      supportLink.target = '_blank';
      supportLink.rel = 'noopener noreferrer';
      supportLink.style.marginLeft = '0.75rem';
      supportLink.textContent = 'Suporte';
      footer.appendChild(supportLink);
    }

    shell.append(card, footer);
    container.appendChild(shell);
  };

  render();

  void api
    .getAuthProviders()
    .then((remoteProviders) => {
      providers = remoteProviders;
      if (!providers.lldap && providers.local) {
        activeTab = 'local';
      } else if (providers.lldap && !providers.local) {
        activeTab = 'lldap';
      }
      render('');
    })
    .catch(() => {
      // Mantém fallback padrão caso /auth/providers não responda.
    });
}
