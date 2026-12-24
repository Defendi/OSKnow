import type { User, UserProfile } from '@/domain/models';
import type { ApiClient } from '@/infrastructure/api-client';
import { getUserInitials } from '@/presentation/user-context-menu';

const MAX_AVATAR_BYTES = 2 * 1024 * 1024; // 2 MiB
const ALLOWED_AVATAR_TYPES = new Set(['image/png', 'image/jpeg', 'image/webp']);
const MAX_BIO_LEN = 300;

export interface ProfileModalState {
  loading: boolean;
  saving: boolean;
  uploadingAvatar: boolean;
  changingPassword: boolean;
  name: string;
  avatarUrl: string;
  contactEmail: string;
  jobTitle: string;
  bio: string;
  authProvider: 'local' | 'google' | 'lldap';
  canChangePassword: boolean;
  currentPassword: string;
  newPassword: string;
  feedback: string | null;
  error: string | null;
}

export function createInitialProfileModalState(user: User): ProfileModalState {
  const provider = user.auth_provider ?? 'local';
  return {
    loading: false,
    saving: false,
    uploadingAvatar: false,
    changingPassword: false,
    name: user.name ?? '',
    avatarUrl: user.avatar_url ?? '',
    contactEmail: user.contact_email ?? '',
    jobTitle: user.job_title ?? '',
    bio: user.bio ?? '',
    authProvider: provider,
    canChangePassword: provider === 'local',
    currentPassword: '',
    newPassword: '',
    feedback: null,
    error: null,
  };
}

export function hydrateProfileState(state: ProfileModalState, profile: UserProfile): void {
  state.name = profile.name ?? '';
  state.avatarUrl = profile.avatar_url ?? '';
  state.contactEmail = profile.contact_email ?? '';
  state.jobTitle = profile.job_title ?? '';
  state.bio = profile.bio ?? '';
  state.authProvider = profile.auth_provider ?? 'local';
  state.canChangePassword =
    profile.can_change_password ?? (profile.auth_provider ?? 'local') === 'local';
}

export interface ProfileModalOptions {
  api: ApiClient;
  user: User;
  state: ProfileModalState;
  onUserUpdated: (profile: UserProfile) => void;
  onClose: () => void;
  onRender: () => void;
}

export function buildProfileModal(options: ProfileModalOptions): HTMLElement {
  const { api, user, state, onUserUpdated, onClose, onRender } = options;

  const backdrop = document.createElement('div');
  backdrop.className = 'modal-backdrop';
  backdrop.addEventListener('click', (e) => {
    if (e.target === backdrop) {
      onClose();
    }
  });

  const card = document.createElement('div');
  card.className = 'modal-card modal-card-profile';
  card.setAttribute('role', 'dialog');
  card.setAttribute('aria-modal', 'true');
  card.setAttribute('aria-label', 'Editar o Usuário');
  card.setAttribute('data-testid', 'profile-modal');

  const header = document.createElement('div');
  header.className = 'modal-header-row';
  const title = document.createElement('h3');
  title.style.margin = '0';
  title.textContent = 'Editar o Usuário';
  const closeBtn = document.createElement('button');
  closeBtn.type = 'button';
  closeBtn.className = 'btn btn-ghost btn-sm';
  closeBtn.textContent = 'Fechar';
  closeBtn.addEventListener('click', onClose);
  header.append(title, closeBtn);
  card.appendChild(header);

  if (state.error) {
    const errBox = document.createElement('div');
    errBox.className = 'alert alert-danger';
    errBox.setAttribute('role', 'alert');
    errBox.setAttribute('data-testid', 'profile-error');
    errBox.textContent = state.error;
    card.appendChild(errBox);
  }

  if (state.feedback) {
    const okBox = document.createElement('div');
    okBox.className = 'alert alert-success';
    okBox.setAttribute('role', 'status');
    okBox.setAttribute('data-testid', 'profile-feedback');
    okBox.textContent = state.feedback;
    card.appendChild(okBox);
  }

  // Seção de Avatar
  const avatarSection = document.createElement('div');
  avatarSection.className = 'profile-avatar-row';

  const avatarPreview = document.createElement('div');
  avatarPreview.className = 'profile-avatar-preview';
  if (state.avatarUrl) {
    const img = document.createElement('img');
    img.src = state.avatarUrl;
    img.alt = state.name || user.email;
    avatarPreview.appendChild(img);
  } else {
    avatarPreview.textContent = getUserInitials(state.name, user.email);
  }

  const avatarControls = document.createElement('div');
  avatarControls.className = 'profile-avatar-controls';

  const uploadLabel = document.createElement('label');
  uploadLabel.className = 'btn btn-secondary btn-sm';
  uploadLabel.textContent = state.uploadingAvatar
    ? 'Enviando foto...'
    : 'Enviar Foto (PNG/JPEG/WebP)';
  const fileInput = document.createElement('input');
  fileInput.type = 'file';
  fileInput.accept = 'image/png,image/jpeg,image/webp';
  fileInput.style.display = 'none';
  fileInput.setAttribute('data-testid', 'profile-avatar-file');
  fileInput.addEventListener('change', async () => {
    const file = fileInput.files?.[0];
    if (!file) return;
    if (!ALLOWED_AVATAR_TYPES.has(file.type)) {
      state.error = 'Formato de imagem não suportado. Envie PNG, JPEG ou WebP.';
      state.feedback = null;
      onRender();
      return;
    }
    if (file.size > MAX_AVATAR_BYTES) {
      state.error = 'A imagem de avatar excede o limite máximo de 2 MB.';
      state.feedback = null;
      onRender();
      return;
    }
    state.uploadingAvatar = true;
    state.error = null;
    state.feedback = null;
    onRender();
    try {
      const savedUrl = await api.uploadAvatar(file);
      state.avatarUrl = savedUrl;
      state.feedback = 'Foto de avatar atualizada.';
      onUserUpdated({
        ...user,
        name: state.name || user.name,
        avatar_url: savedUrl,
        contact_email: state.contactEmail,
        job_title: state.jobTitle,
        bio: state.bio,
        can_change_password: state.canChangePassword,
      });
    } catch (err: unknown) {
      state.error = err instanceof Error ? err.message : 'Falha ao enviar avatar.';
    } finally {
      state.uploadingAvatar = false;
      onRender();
    }
  });
  uploadLabel.appendChild(fileInput);

  const avatarUrlInput = document.createElement('input');
  avatarUrlInput.type = 'url';
  avatarUrlInput.className = 'input';
  avatarUrlInput.placeholder = 'Ou cole uma URL de imagem (https://...)';
  avatarUrlInput.value = state.avatarUrl.startsWith('data:') ? '' : state.avatarUrl;
  avatarUrlInput.setAttribute('data-testid', 'profile-input-avatar-url');
  avatarUrlInput.addEventListener('input', () => {
    state.avatarUrl = avatarUrlInput.value.trim();
  });

  const avatarHint = document.createElement('span');
  avatarHint.className = 'form-hint';
  avatarHint.textContent = 'Formatos aceitos: PNG, JPEG ou WebP até 2 MB.';

  avatarControls.append(uploadLabel, avatarUrlInput, avatarHint);
  avatarSection.append(avatarPreview, avatarControls);

  const form = document.createElement('form');
  form.className = 'profile-form';

  const makeField = (
    labelText: string,
    inputEl: HTMLInputElement | HTMLTextAreaElement,
    hintEl?: HTMLElement,
  ): HTMLElement => {
    const group = document.createElement('div');
    group.className = 'form-group';
    const label = document.createElement('label');
    label.textContent = labelText;
    group.append(label, inputEl);
    if (hintEl) group.appendChild(hintEl);
    return group;
  };

  const nameInput = document.createElement('input');
  nameInput.type = 'text';
  nameInput.className = 'input';
  nameInput.required = true;
  nameInput.maxLength = 120;
  nameInput.value = state.name;
  nameInput.setAttribute('data-testid', 'profile-input-name');
  nameInput.addEventListener('input', () => {
    state.name = nameInput.value;
  });

  const emailReadOnly = document.createElement('input');
  emailReadOnly.type = 'email';
  emailReadOnly.className = 'input';
  emailReadOnly.value = user.email;
  emailReadOnly.disabled = true;

  const contactInput = document.createElement('input');
  contactInput.type = 'email';
  contactInput.className = 'input';
  contactInput.placeholder = 'contato@empresa.com.br';
  contactInput.value = state.contactEmail;
  contactInput.setAttribute('data-testid', 'profile-input-contact-email');
  contactInput.addEventListener('input', () => {
    state.contactEmail = contactInput.value;
  });

  const jobInput = document.createElement('input');
  jobInput.type = 'text';
  jobInput.className = 'input';
  jobInput.maxLength = 120;
  jobInput.placeholder = 'Ex.: Arquiteta de Software';
  jobInput.value = state.jobTitle;
  jobInput.setAttribute('data-testid', 'profile-input-job-title');
  jobInput.addEventListener('input', () => {
    state.jobTitle = jobInput.value;
  });

  const bioInput = document.createElement('textarea');
  bioInput.className = 'textarea';
  bioInput.rows = 3;
  bioInput.maxLength = MAX_BIO_LEN;
  bioInput.placeholder = 'Breve descrição profissional (até 300 caracteres)';
  bioInput.value = state.bio;
  bioInput.setAttribute('data-testid', 'profile-input-bio');

  const bioCounter = document.createElement('span');
  bioCounter.className = 'form-hint';
  bioCounter.setAttribute('data-testid', 'profile-bio-counter');
  bioCounter.textContent = `${state.bio.length}/${MAX_BIO_LEN}`;
  bioInput.addEventListener('input', () => {
    state.bio = bioInput.value;
    bioCounter.textContent = `${state.bio.length}/${MAX_BIO_LEN}`;
  });

  form.append(
    avatarSection,
    makeField('Nome completo *', nameInput),
    makeField('E-mail da conta', emailReadOnly),
    makeField('E-mail de contato', contactInput),
    makeField('Cargo / Função', jobInput),
    makeField('Biografia curta', bioInput, bioCounter),
  );

  // Seção de Senha
  const pwdBox = document.createElement('div');
  pwdBox.className = 'profile-password-section';
  const pwdTitle = document.createElement('h4');
  pwdTitle.style.margin = '0 0 0.5rem 0';
  pwdTitle.textContent = 'Segurança e Senha';
  pwdBox.appendChild(pwdTitle);

  if (!state.canChangePassword) {
    const notice = document.createElement('div');
    notice.className = 'alert alert-info';
    notice.setAttribute('data-testid', 'profile-sso-password-notice');
    notice.textContent =
      state.authProvider === 'google'
        ? 'A senha desta conta é gerenciada pelo Google. Altere sua senha diretamente na sua conta Google.'
        : 'Senha gerenciada pela sua Conta Corporativa. Altere sua senha diretamente no diretório corporativo.';
    pwdBox.appendChild(notice);
  } else {
    const pwdGrid = document.createElement('div');
    pwdGrid.className = 'profile-password-grid';

    const curPwd = document.createElement('input');
    curPwd.type = 'password';
    curPwd.className = 'input';
    curPwd.placeholder = 'Senha atual';
    curPwd.value = state.currentPassword;
    curPwd.setAttribute('data-testid', 'profile-input-current-password');
    curPwd.addEventListener('input', () => {
      state.currentPassword = curPwd.value;
    });

    const newPwd = document.createElement('input');
    newPwd.type = 'password';
    newPwd.className = 'input';
    newPwd.placeholder = 'Nova senha (mín. 8 caracteres)';
    newPwd.value = state.newPassword;
    newPwd.setAttribute('data-testid', 'profile-input-new-password');
    newPwd.addEventListener('input', () => {
      state.newPassword = newPwd.value;
    });

    const changePwdBtn = document.createElement('button');
    changePwdBtn.type = 'button';
    changePwdBtn.className = 'btn btn-secondary btn-sm';
    changePwdBtn.disabled = state.changingPassword;
    changePwdBtn.setAttribute('data-testid', 'profile-change-password-btn');
    changePwdBtn.textContent = state.changingPassword ? 'Alterando...' : 'Alterar Senha';
    changePwdBtn.addEventListener('click', async () => {
      if (!state.currentPassword || !state.newPassword) {
        state.error = 'Informe a senha atual e a nova senha.';
        state.feedback = null;
        onRender();
        return;
      }
      state.changingPassword = true;
      state.error = null;
      state.feedback = null;
      onRender();
      try {
        await api.changePassword(state.currentPassword, state.newPassword);
        state.currentPassword = '';
        state.newPassword = '';
        state.feedback = 'Senha alterada com sucesso.';
      } catch (err: unknown) {
        state.error = err instanceof Error ? err.message : 'Falha ao alterar senha.';
      } finally {
        state.changingPassword = false;
        onRender();
      }
    });

    pwdGrid.append(curPwd, newPwd, changePwdBtn);
    pwdBox.appendChild(pwdGrid);
  }

  form.appendChild(pwdBox);

  const actions = document.createElement('div');
  actions.className = 'modal-actions';

  const cancelBtn = document.createElement('button');
  cancelBtn.type = 'button';
  cancelBtn.className = 'btn btn-secondary';
  cancelBtn.setAttribute('data-testid', 'profile-cancel-btn');
  cancelBtn.textContent = 'Cancelar';
  cancelBtn.addEventListener('click', onClose);

  const saveBtn = document.createElement('button');
  saveBtn.type = 'submit';
  saveBtn.className = 'btn btn-primary';
  saveBtn.disabled = state.saving;
  saveBtn.setAttribute('data-testid', 'profile-save-btn');
  saveBtn.textContent = state.saving ? 'Salvando...' : 'Salvar';

  actions.append(cancelBtn, saveBtn);
  form.appendChild(actions);

  form.addEventListener('submit', async (e) => {
    e.preventDefault();
    const trimmedName = state.name.trim();
    if (!trimmedName) {
      state.error = 'O nome completo é obrigatório.';
      state.feedback = null;
      onRender();
      return;
    }
    if (state.bio.length > MAX_BIO_LEN) {
      state.error = `A biografia deve ter no máximo ${MAX_BIO_LEN} caracteres.`;
      state.feedback = null;
      onRender();
      return;
    }

    state.saving = true;
    state.error = null;
    state.feedback = null;
    onRender();
    try {
      const updated = await api.updateProfile({
        name: trimmedName,
        avatar_url: state.avatarUrl,
        contact_email: state.contactEmail.trim(),
        job_title: state.jobTitle.trim(),
        bio: state.bio.trim(),
      });
      hydrateProfileState(state, updated);
      onUserUpdated(updated);
      onClose();
    } catch (err: unknown) {
      state.error = err instanceof Error ? err.message : 'Erro ao salvar perfil.';
      onRender();
    } finally {
      state.saving = false;
    }
  });

  card.appendChild(form);
  backdrop.appendChild(card);
  return backdrop;
}
