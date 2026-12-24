import { type User, isPlatformAdmin } from '@/domain/models';

export interface UserContextMenuOptions {
  user: User;
  onEditUser: () => void;
  onEditWorkspaces: () => void;
  onOpenIntegrations: () => void;
  onOpenObservability: () => void;
  onOpenAdminPanel: () => void;
  onOpenHelp: () => void;
  onClose: () => void;
}

export function getUserInitials(name?: string, email?: string): string {
  const source = (name ?? '').trim() || (email ?? '').trim();
  if (!source) return 'U';
  const parts = source.split(/[\s@._-]+/).filter((p) => p.length > 0);
  if (parts.length >= 2 && parts[0] && parts[1]) {
    return `${parts[0][0] ?? ''}${parts[1][0] ?? ''}`.toUpperCase();
  }
  return source.slice(0, 2).toUpperCase();
}

export function buildUserContextMenu(options: UserContextMenuOptions): HTMLElement {
  const { user } = options;
  const admin = isPlatformAdmin(user);

  const menu = document.createElement('div');
  menu.className = 'user-context-menu';
  menu.setAttribute('role', 'menu');
  menu.setAttribute('aria-label', 'Menu de contexto do usuário');
  menu.setAttribute('data-testid', 'user-context-menu');

  const header = document.createElement('div');
  header.className = 'user-context-menu-header';

  const nameRow = document.createElement('div');
  nameRow.className = 'user-context-menu-name-row';

  const nameEl = document.createElement('strong');
  nameEl.className = 'user-context-menu-name';
  nameEl.textContent = user.name || user.email;

  const roleBadge = document.createElement('span');
  roleBadge.className = admin ? 'badge badge-admin' : 'badge badge-user';
  roleBadge.textContent = admin ? 'Administrador' : 'Usuário';

  nameRow.append(nameEl, roleBadge);

  const emailEl = document.createElement('span');
  emailEl.className = 'user-context-menu-email';
  emailEl.textContent = user.email;

  header.append(nameRow, emailEl);
  menu.appendChild(header);

  const dividerTop = document.createElement('div');
  dividerTop.className = 'user-context-menu-divider';
  menu.appendChild(dividerTop);

  const addItem = (
    testId: string,
    label: string,
    icon: string,
    handler: () => void,
    highlight = false,
  ): void => {
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = `user-context-menu-item${highlight ? ' is-admin-item' : ''}`;
    btn.setAttribute('role', 'menuitem');
    btn.setAttribute('data-testid', testId);

    const iconSpan = document.createElement('span');
    iconSpan.className = 'user-context-menu-icon';
    iconSpan.setAttribute('aria-hidden', 'true');
    iconSpan.textContent = icon;

    const labelSpan = document.createElement('span');
    labelSpan.textContent = label;

    btn.append(iconSpan, labelSpan);
    btn.addEventListener('click', (e) => {
      e.stopPropagation();
      options.onClose();
      handler();
    });
    menu.appendChild(btn);
  };

  addItem('ctx-menu-edit-user', 'Editar o Usuário', '👤', options.onEditUser);
  addItem('ctx-menu-edit-workspaces', 'Editar Workspaces', '🗂', options.onEditWorkspaces);
  addItem('ctx-menu-integrations', 'Integrações / Chaves', '🔑', options.onOpenIntegrations);

  if (admin) {
    const adminDivider = document.createElement('div');
    adminDivider.className = 'user-context-menu-divider';
    menu.appendChild(adminDivider);

    addItem('ctx-menu-observability', 'Observabilidade', '📊', options.onOpenObservability, true);
    addItem('ctx-menu-admin-panel', 'Painel Administrativo', '🛡', options.onOpenAdminPanel, true);
  }

  const helpDivider = document.createElement('div');
  helpDivider.className = 'user-context-menu-divider';
  menu.appendChild(helpDivider);

  addItem('ctx-menu-help', 'Ajuda', '❓', options.onOpenHelp);

  return menu;
}
