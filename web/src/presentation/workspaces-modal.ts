import { type Workspace, type WorkspaceMember, isWorkspaceAdmin } from '@/domain/models';
import type { ApiClient } from '@/infrastructure/api-client';

export interface WorkspacesModalState {
  loading: boolean;
  creating: boolean;
  newName: string;
  newDescription: string;
  editingWorkspaceId: string | null;
  editName: string;
  editDescription: string;
  confirmDeleteWorkspace: Workspace | null;
  selectedWorkspaceForMembers: Workspace | null;
  members: WorkspaceMember[];
  memberEmailInput: string;
  memberRoleInput: 'Membro' | 'Administrador';
  feedback: string | null;
  error: string | null;
}

export function createInitialWorkspacesModalState(): WorkspacesModalState {
  return {
    loading: false,
    creating: false,
    newName: '',
    newDescription: '',
    editingWorkspaceId: null,
    editName: '',
    editDescription: '',
    confirmDeleteWorkspace: null,
    selectedWorkspaceForMembers: null,
    members: [],
    memberEmailInput: '',
    memberRoleInput: 'Membro',
    feedback: null,
    error: null,
  };
}

export interface WorkspacesModalOptions {
  api: ApiClient;
  workspaces: Workspace[];
  activeWorkspaceId: string;
  state: WorkspacesModalState;
  onWorkspacesChanged: (options?: {
    selectWorkspaceId?: string;
    deletedWorkspaceId?: string;
  }) => Promise<void>;
  onClose: () => void;
  onRender: () => void;
}

export function buildWorkspacesModal(options: WorkspacesModalOptions): HTMLElement {
  const { api, workspaces, activeWorkspaceId, state, onWorkspacesChanged, onClose, onRender } =
    options;

  const backdrop = document.createElement('div');
  backdrop.className = 'modal-backdrop';
  backdrop.addEventListener('click', (e) => {
    if (e.target === backdrop) {
      onClose();
    }
  });

  const card = document.createElement('div');
  card.className = 'modal-card modal-card-workspaces';
  card.setAttribute('role', 'dialog');
  card.setAttribute('aria-modal', 'true');
  card.setAttribute('aria-label', 'Editar Workspaces');
  card.setAttribute('data-testid', 'workspaces-modal');

  const header = document.createElement('div');
  header.className = 'modal-header-row';
  const title = document.createElement('h3');
  title.style.margin = '0';
  title.textContent = 'Editar Workspaces';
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
    errBox.setAttribute('data-testid', 'workspaces-error');
    errBox.textContent = state.error;
    card.appendChild(errBox);
  }

  if (state.feedback) {
    const okBox = document.createElement('div');
    okBox.className = 'alert alert-success';
    okBox.setAttribute('role', 'status');
    okBox.setAttribute('data-testid', 'workspaces-feedback');
    okBox.textContent = state.feedback;
    card.appendChild(okBox);
  }

  // Painel de Vínculos de Usuários do Workspace selecionado (exibido no topo)
  if (state.selectedWorkspaceForMembers) {
    card.appendChild(buildWorkspaceMembersPanel(api, state, onRender));
  }

  // Formulário de criação rápida
  const createForm = document.createElement('form');
  createForm.className = 'ws-create-form';

  const createTitle = document.createElement('h4');
  createTitle.style.margin = '0 0 0.5rem 0';
  createTitle.textContent = 'Criar Novo Workspace';

  const createGrid = document.createElement('div');
  createGrid.className = 'ws-create-grid';

  const newNameInput = document.createElement('input');
  newNameInput.type = 'text';
  newNameInput.className = 'input';
  newNameInput.required = true;
  newNameInput.maxLength = 120;
  newNameInput.placeholder = 'Nome do workspace';
  newNameInput.value = state.newName;
  newNameInput.setAttribute('data-testid', 'ws-create-name');
  newNameInput.addEventListener('input', () => {
    state.newName = newNameInput.value;
  });

  const newDescInput = document.createElement('input');
  newDescInput.type = 'text';
  newDescInput.className = 'input';
  newDescInput.maxLength = 500;
  newDescInput.placeholder = 'Descrição (opcional)';
  newDescInput.value = state.newDescription;
  newDescInput.setAttribute('data-testid', 'ws-create-desc');
  newDescInput.addEventListener('input', () => {
    state.newDescription = newDescInput.value;
  });

  const createBtn = document.createElement('button');
  createBtn.type = 'submit';
  createBtn.className = 'btn btn-primary btn-sm';
  createBtn.disabled = state.creating;
  createBtn.setAttribute('data-testid', 'ws-create-submit');
  createBtn.textContent = state.creating ? 'Criando...' : '+ Criar';

  createGrid.append(newNameInput, newDescInput, createBtn);
  createForm.append(createTitle, createGrid);

  createForm.addEventListener('submit', async (e) => {
    e.preventDefault();
    const trimmed = state.newName.trim();
    if (!trimmed) {
      state.error = 'Informe o nome do workspace.';
      onRender();
      return;
    }
    state.creating = true;
    state.error = null;
    state.feedback = null;
    onRender();
    try {
      const created = await api.createWorkspace(trimmed, state.newDescription.trim());
      state.newName = '';
      state.newDescription = '';
      state.feedback = `Workspace "${created.name}" criado com sucesso.`;
      await onWorkspacesChanged({ selectWorkspaceId: created.id });
    } catch (err: unknown) {
      state.error = err instanceof Error ? err.message : 'Falha ao criar workspace.';
      onRender();
    } finally {
      state.creating = false;
    }
  });

  card.appendChild(createForm);

  // Confirmação explícita de exclusão
  if (state.confirmDeleteWorkspace) {
    const target = state.confirmDeleteWorkspace;
    const isActive = target.id === activeWorkspaceId;

    const confirmBox = document.createElement('div');
    confirmBox.className = 'ws-delete-confirm';
    confirmBox.setAttribute('data-testid', 'ws-delete-confirm-box');

    const msg = document.createElement('p');
    msg.style.margin = '0 0 0.5rem 0';
    msg.textContent = `Tem certeza que deseja excluir permanentemente o workspace "${target.name}"? Todos os cadernos e documentos vinculados serão removidos.`;
    confirmBox.appendChild(msg);

    if (isActive) {
      const activeWarn = document.createElement('p');
      activeWarn.className = 'alert alert-warning';
      activeWarn.setAttribute('data-testid', 'ws-delete-active-warning');
      activeWarn.textContent =
        'Este é o workspace atualmente ativo. Ao confirmar, a aplicação alternará automaticamente para outro workspace válido.';
      confirmBox.appendChild(activeWarn);
    }

    const confirmActions = document.createElement('div');
    confirmActions.className = 'modal-actions';

    const cancelDel = document.createElement('button');
    cancelDel.type = 'button';
    cancelDel.className = 'btn btn-secondary btn-sm';
    cancelDel.textContent = 'Cancelar';
    cancelDel.addEventListener('click', () => {
      state.confirmDeleteWorkspace = null;
      onRender();
    });

    const confirmDel = document.createElement('button');
    confirmDel.type = 'button';
    confirmDel.className = 'btn btn-danger btn-sm';
    confirmDel.disabled = state.loading;
    confirmDel.setAttribute('data-testid', 'ws-delete-confirm-btn');
    confirmDel.textContent = state.loading ? 'Excluindo...' : 'Confirmar Exclusão';
    confirmDel.addEventListener('click', async () => {
      state.loading = true;
      state.error = null;
      state.feedback = null;
      onRender();
      try {
        await api.deleteWorkspace(target.id);
        state.confirmDeleteWorkspace = null;
        state.feedback = `Workspace "${target.name}" excluído com sucesso.`;
        await onWorkspacesChanged({ deletedWorkspaceId: target.id });
      } catch (err: unknown) {
        state.error = err instanceof Error ? err.message : 'Falha ao excluir workspace.';
        onRender();
      } finally {
        state.loading = false;
      }
    });

    confirmActions.append(cancelDel, confirmDel);
    confirmBox.appendChild(confirmActions);
    card.appendChild(confirmBox);
  }

  // Lista de Workspaces
  const listTitle = document.createElement('h4');
  listTitle.style.margin = '0.75rem 0 0.5rem 0';
  listTitle.textContent = `Seus Workspaces (${workspaces.length})`;
  card.appendChild(listTitle);

  const list = document.createElement('div');
  list.className = 'ws-list';

  const isOnlyWorkspace = workspaces.length <= 1;

  for (const ws of workspaces) {
    const item = document.createElement('div');
    item.className = `ws-list-item${ws.id === activeWorkspaceId ? ' is-active' : ''}`;
    item.setAttribute('data-testid', `ws-item-${ws.id}`);

    if (state.editingWorkspaceId === ws.id) {
      const editForm = document.createElement('form');
      editForm.className = 'ws-edit-form';

      const eName = document.createElement('input');
      eName.type = 'text';
      eName.className = 'input';
      eName.required = true;
      eName.maxLength = 120;
      eName.value = state.editName;
      eName.setAttribute('data-testid', 'ws-edit-name');
      eName.addEventListener('input', () => {
        state.editName = eName.value;
      });

      const eDesc = document.createElement('input');
      eDesc.type = 'text';
      eDesc.className = 'input';
      eDesc.maxLength = 500;
      eDesc.placeholder = 'Descrição (opcional)';
      eDesc.value = state.editDescription;
      eDesc.setAttribute('data-testid', 'ws-edit-desc');
      eDesc.addEventListener('input', () => {
        state.editDescription = eDesc.value;
      });

      const editActions = document.createElement('div');
      editActions.className = 'ws-item-actions';

      const cancelEdit = document.createElement('button');
      cancelEdit.type = 'button';
      cancelEdit.className = 'btn btn-secondary btn-sm';
      cancelEdit.textContent = 'Cancelar';
      cancelEdit.addEventListener('click', () => {
        state.editingWorkspaceId = null;
        onRender();
      });

      const saveEdit = document.createElement('button');
      saveEdit.type = 'submit';
      saveEdit.className = 'btn btn-primary btn-sm';
      saveEdit.disabled = state.loading;
      saveEdit.setAttribute('data-testid', 'ws-edit-save-btn');
      saveEdit.textContent = 'Salvar';

      editActions.append(cancelEdit, saveEdit);
      editForm.append(eName, eDesc, editActions);

      editForm.addEventListener('submit', async (e) => {
        e.preventDefault();
        const trimmed = state.editName.trim();
        if (!trimmed) {
          state.error = 'O nome do workspace é obrigatório.';
          onRender();
          return;
        }
        state.loading = true;
        state.error = null;
        state.feedback = null;
        onRender();
        try {
          await api.updateWorkspace(ws.id, trimmed, state.editDescription.trim());
          state.editingWorkspaceId = null;
          state.feedback = 'Workspace atualizado com sucesso.';
          await onWorkspacesChanged();
        } catch (err: unknown) {
          state.error = err instanceof Error ? err.message : 'Falha ao atualizar workspace.';
          onRender();
        } finally {
          state.loading = false;
        }
      });

      item.appendChild(editForm);
    } else {
      const info = document.createElement('div');
      info.className = 'ws-item-info';

      const topRow = document.createElement('div');
      topRow.className = 'ws-item-title-row';

      const nameEl = document.createElement('strong');
      nameEl.textContent = ws.name;
      topRow.appendChild(nameEl);

      if (ws.id === activeWorkspaceId) {
        const activeBadge = document.createElement('span');
        activeBadge.className = 'badge badge-admin';
        activeBadge.textContent = 'Ativo';
        topRow.appendChild(activeBadge);
      }

      if (ws.role) {
        const roleBadge = document.createElement('span');
        roleBadge.className = 'badge';
        roleBadge.textContent = ws.role;
        topRow.appendChild(roleBadge);
      }

      info.appendChild(topRow);

      if (ws.description) {
        const descEl = document.createElement('span');
        descEl.className = 'ws-item-desc';
        descEl.textContent = ws.description;
        info.appendChild(descEl);
      }

      const actions = document.createElement('div');
      actions.className = 'ws-item-actions';

      const canManage = isWorkspaceAdmin(ws) || !ws.role;

      const isMembersSelected = state.selectedWorkspaceForMembers?.id === ws.id;
      const membersBtn = document.createElement('button');
      membersBtn.type = 'button';
      membersBtn.className = `btn btn-sm ${isMembersSelected ? 'btn-primary' : 'btn-secondary'}`;
      membersBtn.setAttribute('data-testid', `ws-members-btn-${ws.id}`);
      membersBtn.textContent = isMembersSelected ? 'Vínculos ✓' : 'Vínculos';
      membersBtn.addEventListener('click', async () => {
        state.error = null;
        state.feedback = null;
        state.confirmDeleteWorkspace = null;
        state.editingWorkspaceId = null;
        state.selectedWorkspaceForMembers = ws;
        state.loading = true;
        onRender();
        try {
          state.members = await api.listWorkspaceMembers(ws.id);
        } catch (err: unknown) {
          state.error = err instanceof Error ? err.message : 'Falha ao carregar vínculos.';
        } finally {
          state.loading = false;
          onRender();
        }
      });

      const editBtn = document.createElement('button');
      editBtn.type = 'button';
      editBtn.className = 'btn btn-secondary btn-sm';
      editBtn.disabled = !canManage;
      editBtn.setAttribute('data-testid', `ws-edit-btn-${ws.id}`);
      editBtn.textContent = 'Editar';
      editBtn.addEventListener('click', () => {
        state.editingWorkspaceId = ws.id;
        state.editName = ws.name;
        state.editDescription = ws.description ?? '';
        state.confirmDeleteWorkspace = null;
        state.error = null;
        onRender();
      });

      const delBtn = document.createElement('button');
      delBtn.type = 'button';
      delBtn.className = 'btn btn-danger btn-sm';
      delBtn.setAttribute('data-testid', `ws-delete-btn-${ws.id}`);
      delBtn.textContent = 'Deletar';
      if (isOnlyWorkspace) {
        delBtn.disabled = true;
        delBtn.title = 'Não é possível excluir o único workspace disponível.';
      } else if (!canManage) {
        delBtn.disabled = true;
        delBtn.title = 'Apenas Administradores do workspace podem excluí-lo.';
      } else {
        delBtn.addEventListener('click', () => {
          state.confirmDeleteWorkspace = ws;
          state.editingWorkspaceId = null;
          state.error = null;
          onRender();
        });
      }

      actions.append(membersBtn, editBtn, delBtn);
      item.append(info, actions);
    }

    list.appendChild(item);
  }

  card.appendChild(list);
  backdrop.appendChild(card);
  return backdrop;
}

function buildWorkspaceMembersPanel(
  api: ApiClient,
  state: WorkspacesModalState,
  onRender: () => void,
): HTMLElement {
  const target = state.selectedWorkspaceForMembers;
  const panel = document.createElement('div');
  panel.className = 'admin-subpanel';
  panel.style.borderColor = 'var(--accent)';
  panel.style.marginBottom = '0.75rem';
  panel.setAttribute('data-testid', 'ws-members-panel');

  if (!target) {
    return panel;
  }

  const canManage = isWorkspaceAdmin(target) || !target.role;

  const headerRow = document.createElement('div');
  headerRow.style.display = 'flex';
  headerRow.style.justifyContent = 'space-between';
  headerRow.style.alignItems = 'center';
  headerRow.style.gap = '0.5rem';

  const title = document.createElement('h4');
  title.style.margin = '0';
  title.textContent = `Vínculos de Usuários — ${target.name}`;

  const closePanelBtn = document.createElement('button');
  closePanelBtn.type = 'button';
  closePanelBtn.className = 'btn btn-ghost btn-sm';
  closePanelBtn.textContent = 'Fechar';
  closePanelBtn.addEventListener('click', () => {
    state.selectedWorkspaceForMembers = null;
    state.members = [];
    onRender();
  });

  headerRow.append(title, closePanelBtn);
  panel.appendChild(headerRow);

  if (state.members.length === 0) {
    const empty = document.createElement('p');
    empty.style.margin = '0.25rem 0';
    empty.style.color = 'var(--text-secondary)';
    empty.textContent = state.loading ? 'Carregando vínculos...' : 'Nenhum usuário vinculado.';
    panel.appendChild(empty);
  } else {
    for (const m of state.members) {
      const row = document.createElement('div');
      row.className = 'admin-membership-row';

      const userInfo = document.createElement('div');
      const nameEl = document.createElement('strong');
      nameEl.textContent = m.name || m.email || m.user_id;
      userInfo.appendChild(nameEl);
      if (m.email && m.name) {
        const emailEl = document.createElement('span');
        emailEl.className = 'mono';
        emailEl.style.marginLeft = '0.4rem';
        emailEl.style.fontSize = '0.78rem';
        emailEl.style.color = 'var(--text-secondary)';
        emailEl.textContent = m.email;
        userInfo.appendChild(emailEl);
      }

      const controls = document.createElement('div');
      controls.style.display = 'flex';
      controls.style.gap = '0.4rem';
      controls.style.alignItems = 'center';

      const roleSel = document.createElement('select');
      roleSel.className = 'input';
      roleSel.style.width = 'auto';
      roleSel.disabled = !canManage;
      roleSel.setAttribute('data-testid', `ws-member-role-${m.user_id}`);
      const opts: ReadonlyArray<readonly ['Membro' | 'Administrador', string]> = [
        ['Membro', 'Membro'],
        ['Administrador', 'Administrador'],
      ];
      for (const [val, label] of opts) {
        const opt = document.createElement('option');
        opt.value = val;
        opt.textContent = label;
        opt.selected = m.role === val;
        roleSel.appendChild(opt);
      }
      roleSel.addEventListener('change', async () => {
        try {
          state.error = null;
          const nextRole = roleSel.value as 'Administrador' | 'Membro';
          await api.updateWorkspaceMemberRole(target.id, m.user_id, nextRole);
          state.members = await api.listWorkspaceMembers(target.id);
          state.feedback = `Papel de ${m.name || m.email} atualizado para ${nextRole}.`;
          onRender();
        } catch (err: unknown) {
          state.error = err instanceof Error ? err.message : 'Falha ao atualizar papel.';
          onRender();
        }
      });

      controls.appendChild(roleSel);

      if (canManage) {
        const rmBtn = document.createElement('button');
        rmBtn.type = 'button';
        rmBtn.className = 'btn btn-danger btn-sm';
        rmBtn.setAttribute('data-testid', `ws-member-remove-${m.user_id}`);
        rmBtn.textContent = 'Remover';
        rmBtn.addEventListener('click', async () => {
          try {
            state.error = null;
            await api.removeWorkspaceMember(target.id, m.user_id);
            state.members = await api.listWorkspaceMembers(target.id);
            state.feedback = `Vínculo de ${m.name || m.email} removido.`;
            onRender();
          } catch (err: unknown) {
            state.error = err instanceof Error ? err.message : 'Falha ao remover vínculo.';
            onRender();
          }
        });
        controls.appendChild(rmBtn);
      }

      row.append(userInfo, controls);
      panel.appendChild(row);
    }
  }

  if (canManage) {
    const addForm = document.createElement('form');
    addForm.className = 'admin-filters-row';
    addForm.style.marginTop = '0.4rem';

    const emailIn = document.createElement('input');
    emailIn.type = 'email';
    emailIn.className = 'input';
    emailIn.required = true;
    emailIn.placeholder = 'E-mail do usuário para vincular';
    emailIn.value = state.memberEmailInput;
    emailIn.setAttribute('data-testid', 'ws-member-email-input');
    emailIn.addEventListener('input', () => {
      state.memberEmailInput = emailIn.value;
    });

    const roleIn = document.createElement('select');
    roleIn.className = 'input';
    roleIn.setAttribute('data-testid', 'ws-member-role-select');
    const roleOpts: ReadonlyArray<readonly ['Membro' | 'Administrador', string]> = [
      ['Membro', 'Membro'],
      ['Administrador', 'Administrador'],
    ];
    for (const [val, label] of roleOpts) {
      const opt = document.createElement('option');
      opt.value = val;
      opt.textContent = label;
      opt.selected = state.memberRoleInput === val;
      roleIn.appendChild(opt);
    }
    roleIn.addEventListener('change', () => {
      state.memberRoleInput = roleIn.value as 'Membro' | 'Administrador';
    });

    const addBtn = document.createElement('button');
    addBtn.type = 'submit';
    addBtn.className = 'btn btn-primary btn-sm';
    addBtn.setAttribute('data-testid', 'ws-member-add-btn');
    addBtn.textContent = '+ Vincular Usuário';

    addForm.append(emailIn, roleIn, addBtn);
    addForm.addEventListener('submit', async (e) => {
      e.preventDefault();
      const email = state.memberEmailInput.trim();
      if (!email) return;
      try {
        state.error = null;
        await api.addWorkspaceMember(target.id, email, state.memberRoleInput);
        state.memberEmailInput = '';
        state.members = await api.listWorkspaceMembers(target.id);
        state.feedback = `Usuário ${email} vinculado ao workspace "${target.name}".`;
        onRender();
      } catch (err: unknown) {
        state.error = err instanceof Error ? err.message : 'Falha ao vincular usuário.';
        onRender();
      }
    });
    panel.appendChild(addForm);
  }

  return panel;
}
