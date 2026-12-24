---
type: openspec
version: 1.0.0
id: SPEC-OSK-49-001
jira: "OSK-49"
prd_ref: "docs/prds/PRD-007-lldap-admin-e-menu-contexto.md"
trd_ref: "docs/trds/TRD-006-etapa-6-lldap-admin-e-menu-contexto.md"
status: approved
author: "Arquiteto de Software"
created: 2026-12-23
updated: 2026-12-23
tags:
  - frontend
  - ux
  - sidebar
  - profile
  - workspaces
  - wiki
---

# OpenSPEC: [OSK-49] — Menu de Contexto na Sidebar, Perfil do Usuário, Gestão de Workspaces e Wiki de Ajuda

> **Metodologia OpenSPEC**: Especificação técnica executável e hermética.  
> **Fontes de Verdade:** `PRD-007` (US08–US10), `TRD-006` e `ADR-0004`.

---

## 1. Rastreabilidade & Fontes de Verdade

- **Issue do Jira:** `OSK-49`
- **PRD de Origem:** [`docs/prds/PRD-007-lldap-admin-e-menu-contexto.md`](../prds/PRD-007-lldap-admin-e-menu-contexto.md) (US08, US09, US10)
- **TRD da Etapa:** [`docs/trds/TRD-006-etapa-6-lldap-admin-e-menu-contexto.md`](../trds/TRD-006-etapa-6-lldap-admin-e-menu-contexto.md)
- **ADRs Vinculadas:** [`ADR-0001`](../decisions/0001-stack-microsservicos-e-backoffice.md), [`ADR-0004`](../decisions/0004-sso-lldap-rbac-plataforma-e-governanca.md)

---

## 2. Visão Geral & Escopo

- **Problema de Negócio:** O cabeçalho superior (`topbar`) está sobrecarregado com os botões **Integrações / Chaves** e **Observabilidade**; o rodapé da sidebar não oferece menu de ações do usuário, não destaca visualmente o papel de Administrador, não permite editar o próprio perfil nem gerenciar workspaces rapidamente, e falta uma Wiki integrada de ajuda.
- **Solução Técnica:**
  1. Endpoints de perfil pessoal em `services/auth` (proxied pelo `gateway` em `/api/v1/me*`): `GET /api/v1/me`, `PATCH /api/v1/me`, `POST /api/v1/me/password` e `POST /api/v1/me/avatar`.
  2. Endpoints de edição e exclusão de workspace em `services/core`: `PATCH /api/v1/workspaces/{workspaceID}` e `DELETE /api/v1/workspaces/{workspaceID}`.
  3. Reorganização da `topbar` e do rodapé da sidebar em `web/src/presentation/backoffice-view.ts` (removendo **Integrações / Chaves** e **Observabilidade** da `topbar`, preservando **Sair** fora do menu ao lado do acionador de perfil com badge de papel).
  4. Novos componentes no Backoffice (`web/src/presentation/`): `user-context-menu.ts`, `profile-modal.ts`, `workspaces-modal.ts` e `wiki-modal.ts`.
- **Fora de Escopo:** Edição colaborativa da Wiki por usuários finais; alteração de senha de contas SSO (Google/LLDAP) dentro do OSKnow.

---

## 3. Requisitos Funcionais (RF)

- **RF-001 (US08):** Remover os botões **Integrações / Chaves** e **Observabilidade** do cabeçalho superior (`topbar-right`).
- **RF-002 (US08):** Transformar o bloco de usuário no rodapé da sidebar em acionador de um **Menu de Contexto Flutuante** com avatar/iniciais, nome e badge visual de papel (`Administrador` com destaque diferenciado vs `Usuário`), mantendo o botão **Sair** visível e acessível em 1 clique ao lado (fora do menu).
- **RF-003 (US08):** O menu de contexto deve exibir: **Editar o Usuário**, **Editar Workspaces**, **Integrações / Chaves**, *(somente se `platform_role === 'admin'`)* **Observabilidade**, *(somente se `platform_role === 'admin'`)* **Painel Administrativo**, e **Ajuda**. Deve fechar ao selecionar um item, clicar fora ou pressionar `Esc`.
- **RF-004 (US09):** O modal **Editar o Usuário** deve permitir editar nome completo (obrigatório), foto/avatar (upload de imagem PNG/JPEG/WebP até 2 MB ou URL válida), senha (habilitada apenas para `auth_provider === 'local'`; para `google`/`lldap` exibir aviso claro de senha gerenciada pelo provedor SSO), e-mail de contato, cargo/função e biografia curta (máx. 300 caracteres), atualizando imediatamente o rodapé da sidebar ao salvar.
- **RF-005 (US09):** O modal **Editar Workspaces** deve listar os workspaces do usuário e permitir criar (nome + descrição opcional), editar (nome + descrição) e deletar (com confirmação explícita, proteção do workspace atualmente ativo e bloqueio de exclusão do último workspace do usuário).
- **RF-006 (US10):** O modal **Ajuda** deve abrir a **Wiki do OSKnow** navegável com menu lateral de tópicos, busca/filtro rápido, reset de scroll ao trocar de tópico, suporte integral aos temas claro e escuro e fechamento por botão, backdrop ou `Esc`, contendo obrigatoriamente as 5 seções: **Guias de Uso**, **Conceitos do OSKnow**, **Extensões e OSKnow Clipper**, **Integrações API REST e MCP** e **Atalhos de Teclado**.

---

## 4. Arquivos a Criar e Editar

### Criar
- `services/auth/internal/presentation/profile_handlers.go`
- `services/auth/internal/presentation/profile_handlers_test.go`
- `web/src/presentation/user-context-menu.ts`
- `web/src/presentation/profile-modal.ts`
- `web/src/presentation/workspaces-modal.ts`
- `web/src/presentation/wiki-modal.ts`
- `web/tests/unit/context-menu-and-modals.test.ts`

### Editar
- `services/auth/internal/domain/repository.go` e `services/auth/internal/infrastructure/postgres_repo.go` — adicionar `GetUserByID`, `UpdateUserProfile`, `UpdateUserPassword`
- `services/auth/internal/application/auth_service.go` — implementar `GetProfile`, `UpdateProfile`, `ChangePassword` (bloqueando se `auth_provider != 'local'`)
- `services/auth/internal/presentation/router.go` — registrar `GET /api/v1/me`, `PATCH /api/v1/me`, `POST /api/v1/me/password`, `POST /api/v1/me/avatar`
- `services/gateway/internal/presentation/router.go` — adicionar `isMePath(path)` roteando `/api/v1/me` e `/api/v1/me/*` para `authProtectedProxy` (exigindo sessão humana)
- `services/core/internal/domain/repository.go`, `services/core/internal/infrastructure/postgres_repo.go`, `services/core/internal/application/workspace_service.go`, `services/core/internal/presentation/handlers.go` e `services/core/internal/presentation/router.go` — adicionar `PATCH /api/v1/workspaces/{workspaceID}` e `DELETE /api/v1/workspaces/{workspaceID}` (protegendo contra exclusão do último workspace do usuário)
- `web/src/domain/models.ts` — adicionar `UserProfileSchema` e atualizar `WorkspaceSchema` com `description`, `status`, `max_documents`
- `web/src/infrastructure/api-client.ts` — adicionar `getProfile()`, `updateProfile(...)`, `changePassword(...)`, `uploadAvatar(file)`, `updateWorkspace(id, name, description)`, `deleteWorkspace(id)`
- `web/src/presentation/backoffice-view.ts` — remover **Integrações / Chaves** e **Observabilidade** da `topbar`, atualizar rodapé da sidebar com acionador + badge de papel + botão **Sair** preservado, integrar `user-context-menu`, `profile-modal`, `workspaces-modal`, `wiki-modal` e `admin-panel-modal`
- `web/src/presentation/styles.css` — estilos responsivos (claro/escuro) para o menu flutuante, badge de papel, avatar, modal de perfil, modal de workspaces e layout de 2 colunas da Wiki

---

## 5. Contratos Técnicos & Schemas

### 5.1 Endpoints de Perfil (`services/auth` via `gateway` `/api/v1/me*`)

#### `GET /api/v1/me`
- **Autenticação:** Sessão humana (`X-User-ID` injetado pelo gateway).
- **Resposta `200 OK`:**
```json
{
  "user": {
    "id": "uuid",
    "email": "usuario@gotryx.local",
    "name": "Maria Silva",
    "auth_provider": "lldap",
    "platform_role": "admin",
    "avatar_url": "",
    "contact_email": "maria.contato@gotryx.com.br",
    "job_title": "Arquiteta de Software",
    "bio": "Responsável pela base de conhecimento técnica.",
    "can_change_password": false
  }
}
```

#### `PATCH /api/v1/me`
- **Payload de Requisição:**
```json
{
  "name": "Maria Silva",
  "avatar_url": "https://exemplo.com/avatar.png",
  "contact_email": "maria.contato@gotryx.com.br",
  "job_title": "Arquiteta de Software",
  "bio": "Responsável pela base de conhecimento técnica."
}
```
- **Validações:**
  - `name`: obrigatório, `1..120` caracteres após trim.
  - `contact_email`: opcional; quando preenchido, deve ser e-mail válido (`net/mail.ParseAddress`).
  - `job_title`: opcional, máx. `120` caracteres.
  - `bio`: opcional, máx. `300` caracteres.
  - `avatar_url`: opcional; aceita vazio, `https://`, `http://` ou `data:image/(png|jpeg|webp);base64,...` (rejeitar `javascript:` ou outros esquemas).
- **Resposta `200 OK`:** `{ "user": { ... } }`

#### `POST /api/v1/me/avatar`
- **Content-Type:** `multipart/form-data`, campo `avatar`.
- **Validações:** Tamanho máximo **2 MiB** (`2 * 1024 * 1024` bytes); validação real de magic bytes (`http.DetectContentType`) permitindo estritamente `image/png`, `image/jpeg` e `image/webp`.
- **Persistência:** Codifica como data URI validada (`data:<mime>;base64,...`) ou armazena em path de avatar seguro, atualizando `users.avatar_url`.
- **Resposta `200 OK`:** `{ "avatar_url": "..." }`

#### `POST /api/v1/me/password`
- **Payload de Requisição:**
```json
{
  "current_password": "********",
  "new_password": "********"
}
```
- **Regras:**
  - Se `user.auth_provider != "local"` → retorna `403 Forbidden` (`{"error": "senha gerenciada pelo provedor de identidade SSO"}`).
  - Valida `current_password` com Argon2id e força de `new_password` (mín. 8 caracteres).
- **Resposta `200 OK`:** `{ "status": "password_updated" }`

### 5.2 Endpoints de Edição/Exclusão de Workspaces (`services/core`)

#### `PATCH /api/v1/workspaces/{workspaceID}`
- **Autorização:** Usuário deve ser `Administrador` do workspace (ou `platform_role='admin'`).
- **Payload:** `{ "name": "Novo Nome", "description": "Descrição opcional" }`
- **Validação:** `name` obrigatório (`1..120` chars); `description` máx. `500` chars.
- **Resposta `200 OK`:** `{ "workspace": { ... } }`

#### `DELETE /api/v1/workspaces/{workspaceID}`
- **Autorização:** Usuário deve ser `Administrador` do workspace.
- **Regra de Proteção:** Contar quantos workspaces o usuário possui em `workspace_members`; se `count <= 1`, rejeitar com `409 Conflict` (`{"error": "não é possível excluir o único workspace disponível"}`).
- **Resposta `204 No Content`**

### 5.3 Especificação dos Componentes Frontend (`web/src/presentation/`)

#### `user-context-menu.ts` & Rodapé da Sidebar
- `data-testid="sidebar-user-trigger"`: botão exibindo avatar (ou iniciais), `user.name || user.email` e `data-testid="sidebar-user-role-badge"` (`Administrador` com estilo de destaque `badge-admin` quando `platform_role === 'admin'`, ou `Usuário` quando `'user'`).
- `data-testid="sidebar-logout-btn"`: botão **Sair** mantido **fora** do menu de contexto, ao lado do trigger.
- `data-testid="user-context-menu"`: popover flutuante posicionado acima do rodapé (`position: absolute; bottom: calc(100% + 6px); left: 0; right: 0; max-height: 70vh; overflow-y: auto`), com `role="menu"` e itens `role="menuitem"`:
  - `data-testid="ctx-menu-edit-user"` → **Editar o Usuário**
  - `data-testid="ctx-menu-edit-workspaces"` → **Editar Workspaces**
  - `data-testid="ctx-menu-integrations"` → **Integrações / Chaves**
  - `data-testid="ctx-menu-observability"` → **Observabilidade** *(renderizado somente se `user.platform_role === 'admin'`)*
  - `data-testid="ctx-menu-admin-panel"` → **Painel Administrativo** *(renderizado somente se `user.platform_role === 'admin'`)*
  - `data-testid="ctx-menu-help"` → **Ajuda**
- Fechamento automático ao clicar em qualquer item, clicar fora (`document` pointerdown/click) ou pressionar `Escape`.

#### `profile-modal.ts`
- `data-testid="profile-modal"` com campos `name`, `avatar` (input file + URL), bloco de senha (`data-testid="profile-sso-password-notice"` quando `auth_provider !== 'local'`, ou campos `current_password`/`new_password` quando `local`), `contact_email`, `job_title`, `bio` (com contador `0/300`) e botões **Salvar** e **Cancelar**.
- Ao salvar, atualiza `state.user` em memória e re-renderiza a sidebar imediatamente sem `window.location.reload()`.

#### `workspaces-modal.ts`
- `data-testid="workspaces-modal"`: lista workspaces acessíveis, formulário de criação (`name`, `description`), edição inline/formulário e ação **Deletar** com confirmação explícita.
- Proteções no cliente e servidor:
  - Se `workspaces.length <= 1`, botão **Deletar** desabilitado com tooltip explicativo.
  - Se o workspace alvo for o `activeWorkspaceId`, alerta explícito informando que ao confirmar a aplicação alternará automaticamente para outro workspace válido.

#### `wiki-modal.ts`
- `data-testid="wiki-modal"`: modal amplo (`max-width: 960px`, responsivo em mobile com menu adaptável), campo de busca `data-testid="wiki-search-input"`, navegação lateral `data-testid="wiki-nav"` e painel de leitura `data-testid="wiki-content"` (que executa `contentEl.scrollTop = 0` a cada troca de seção).
- 5 seções curadas obrigatórias (`data-testid="wiki-topic-{slug}"`):
  1. `guias-de-uso` — **Guias de Uso** (primeiros passos, criação/edição Markdown, versionamento, diff e restauração)
  2. `conceitos` — **Conceitos do OSKnow** (hierarquia `Workspace → Coleção → Caderno → Documento`, busca híbrida FTS+vetorial, cotas e papéis)
  3. `clipper` — **Extensões e OSKnow Clipper** (instalação Chrome/Firefox, captura web, cache offline e importação de `.enex`/PDF/Word/`.md`)
  4. `integracoes` — **Integrações API REST e MCP** (API Keys, tokens `osk_mcp_*`, escopos `read`/`write`/`ingest` e exemplos `curl`/MCP)
  5. `atalhos` — **Atalhos de Teclado** (`Ctrl+K` busca, `Esc` fechar modais/menus, navegação por teclado)

---

## 6. Casos de Borda e Tratamento de Exceções

| Cenário de Exceção | Código / Comportamento | Comportamento Esperado |
|---|---|---|
| Upload de avatar > 2 MB ou MIME inválido (ex.: `.svg`/`.exe`) | HTTP `400 Bad Request` | Exibe erro claro no modal mantendo os demais campos preenchidos |
| Conta SSO (`google`/`lldap`) chama `POST /api/v1/me/password` | HTTP `403 Forbidden` | Bloqueia alteração; UI exibe aviso informativo em vez de campos de senha |
| Biografia > 300 caracteres ou `name` vazio | HTTP `400 Bad Request` | Validação no formulário e na API |
| Usuário tenta deletar seu único workspace | HTTP `409 Conflict` | Botão desabilitado na UI + bloqueio no backend |
| Usuário clica em Cancelar após editar campos no perfil | Estado descartado | Fecha modal preservando dados originais na sidebar |
| Viewport compacto com menu de contexto aberto | `max-height: 70vh; overflow-y: auto` | Nenhum item fica cortado fora da área visível |

---

## 7. Critérios de Aceitação & Cenários de Teste (Given-When-Then)

### Cenário 1: Limpeza do cabeçalho superior e preservação do botão Sair
- **Dado que** qualquer usuário (Comum ou Administrador) acessa o Backoffice
- **Quando** a tela principal é renderizada
- **Então** os botões **Integrações / Chaves** e **Observabilidade** NÃO existem no `.topbar`
- **E** o botão **Sair** permanece visível no `.sidebar-footer` fora do menu de contexto.

### Cenário 2: Visibilidade condicional no Menu de Contexto por papel global
- **Dado que** um usuário comum (`platform_role="user"`) clica no bloco de usuário na sidebar
- **Quando** o menu de contexto abre
- **Então** exibe **Editar o Usuário**, **Editar Workspaces**, **Integrações / Chaves** e **Ajuda**, e NÃO exibe **Observabilidade** nem **Painel Administrativo**.
- **E quando** um Administrador (`platform_role="admin"`) abre o mesmo menu
- **Então** o badge **Administrador** fica destacado e o menu exibe também **Observabilidade** e **Painel Administrativo**.

### Cenário 3: Edição de perfil para conta SSO vs Local
- **Dado que** um usuário autenticado via `lldap` abre **Editar o Usuário**
- **Quando** visualiza a seção de senha
- **Então** é exibido aviso de que a senha é gerenciada pelo provedor de identidade
- **E quando** altera `name` e `job_title` e clica em **Salvar**
- **Então** `PATCH /api/v1/me` retorna `200 OK` e o nome no rodapé da sidebar atualiza imediatamente.

### Cenário 4: Gestão de workspaces com proteção do último workspace
- **Dado que** o usuário possui apenas 1 workspace e abre **Editar Workspaces**
- **Quando** visualiza o item na lista
- **Então** a ação de deletar está desabilitada
- **E quando** cria um segundo workspace e deleta o workspace ativo após confirmação
- **Então** o sistema alterna automaticamente para o workspace remanescente sem quebrar a sessão.

### Cenário 5: Wiki de Ajuda navegável nos temas claro e escuro
- **Dado que** o usuário clica em **Ajuda** no menu de contexto
- **Quando** o modal da Wiki abre
- **Então** todas as 5 seções obrigatórias estão acessíveis, a busca filtra tópicos corretamente, trocar de tópico reseta a rolagem para o topo e a alternância entre temas claro e escuro mantém contraste adequado.

---

## 8. Matriz de Verificação (Quality Gate OpenSPEC)

- [x] **Rastreabilidade:** 100% dos RFs mapeados às US08–US10 do `PRD-007`.
- [x] **Conformidade Técnica:** Alinhado a `TRD-006`, `ADR-0004` e Design System *Digital Binder* (`web/src/presentation/styles.css`).
- [x] **Segurança & Secrets:** Validação estrita de MIME/tamanho em avatar, bloqueio de esquemas inseguros em `avatar_url`, proteção de senha SSO no backend e RBAC no menu.
- [x] **Hermetismo:** Testes unitários em Go (`services/auth` e `services/core`) e Vitest (`web/tests/unit/context-menu-and-modals.test.ts`).
