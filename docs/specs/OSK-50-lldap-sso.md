---
type: openspec
version: 1.0.0
id: SPEC-OSK-50-001
jira: "OSK-50"
prd_ref: "docs/prds/PRD-007-lldap-admin-e-menu-contexto.md"
trd_ref: "docs/trds/TRD-006-etapa-6-lldap-admin-e-menu-contexto.md"
status: approved
author: "Arquiteto de Software"
created: 2026-12-23
updated: 2026-12-23
tags:
  - auth
  - lldap
  - sso
  - security
  - docker
---

# OpenSPEC: [OSK-50] — Integração SSO via LLDAP com Provisionamento JIT e Governança de `LLDAP_ADMIN_GROUP`

> **Metodologia OpenSPEC**: Especificação técnica executável e hermética.  
> **Fontes de Verdade:** `PRD-007` (US01), `TRD-006` e `ADR-0004`.

---

## 1. Rastreabilidade & Fontes de Verdade

- **Issue do Jira:** `OSK-50`
- **PRD de Origem:** [`docs/prds/PRD-007-lldap-admin-e-menu-contexto.md`](../prds/PRD-007-lldap-admin-e-menu-contexto.md) (US01)
- **TRD da Etapa:** [`docs/trds/TRD-006-etapa-6-lldap-admin-e-menu-contexto.md`](../trds/TRD-006-etapa-6-lldap-admin-e-menu-contexto.md)
- **ADRs Vinculadas:** [`ADR-0003`](../decisions/0003-modelo-dados-multitenant-sessao-e-licenca.md), [`ADR-0004`](../decisions/0004-sso-lldap-rbac-plataforma-e-governanca.md)

---

## 2. Visão Geral & Escopo

- **Problema de Negócio:** Clientes e administradores da GoTryx precisam autenticar-se no OSKnow via diretório corporativo LLDAP coexistindo com Google SSO, com provisionamento Just-In-Time (JIT) e governo exclusivo do papel global `Administrador` via grupo `LLDAP_ADMIN_GROUP`.
- **Solução Técnica:**
  1. Implementar `LLDAPProvider` em `services/auth` via LDAP v3 (`github.com/go-ldap/ldap/v3`, Licença MIT) compatível com o container `lldap` da GoTryx (`ldap://lldap:3890`, rede `composes_gotryx_net`, `dc=gotryx,dc=com,dc=br`, `ou=people` e `ou=groups`).
  2. Aplicar escape obrigatório RFC 4514 (`ldap.EscapeDN`) e RFC 4515 (`ldap.EscapeFilter`), bloqueando estritamente bind anônimo.
  3. Expor `POST /auth/lldap/login` e `GET /auth/providers` em `services/auth` (proxied automaticamente pelo `gateway` em `/auth/*`).
  4. Propagar `platform_role` (`admin`/`user`) e `auth_provider` (`lldap`/`google`/`local`) em `GET /auth/me` e na sessão do `gateway`.
  5. Adicionar container `lldap` (`lldap/lldap:stable`) + script idempotente `scripts/lldap-init.sh` no `docker-compose.yml` para validação ponta a ponta em ambiente local, e configurar variáveis de ambiente no `docker-compose.prod.yml`.
  6. Atualizar `web/src/presentation/login-view.ts` para oferecer login LLDAP coexistindo com Google SSO.
- **Fora de Escopo:** Gestão de usuários/grupos/senhas dentro do servidor LLDAP a partir do OSKnow; SAML/Okta/Azure AD.

---

## 3. Requisitos Funcionais (RF)

- **RF-001 (US01):** A tela de login deve exibir a opção de login corporativo via **LLDAP** (usuário ou e-mail + senha) coexistindo com o botão **Entrar com Google** e o login local existente.
- **RF-002 (US01):** Ao receber credenciais válidas no `POST /auth/lldap/login`, o `services/auth` deve executar autenticação em 2 passos (service bind → busca usuário → user bind → consulta de grupos).
- **RF-003 (US01):** No primeiro login bem-sucedido via LLDAP, o sistema deve criar atomicamente o registro em `users` (`auth_provider='lldap'`, `external_id=<uid>`, `email_verified=true`, `platform_role='admin'|'user'`) e o workspace pessoal inicial (JIT).
- **RF-004 (US01):** O campo `users.platform_role` deve ser recalculado em **todo** login LLDAP com base na presença do grupo `LLDAP_ADMIN_GROUP` (comparação case-insensitive no atributo `cn` dos grupos retornados).
- **RF-005 (US01):** Se o usuário já existir em `users` pelo mesmo e-mail (`LOWER(email)`), a autenticação LLDAP deve vincular `external_id` e atualizar `auth_provider='lldap'` e `platform_role`, preservando workspaces existentes. Se `is_active = false`, o login deve ser bloqueado com HTTP `403 Forbidden` sem criar sessão.
- **RF-006 (US01):** Contas criadas ou autenticadas via Google SSO ou Local devem sempre manter `platform_role = 'user'`; nenhuma rota ou bootstrap pode promover contas locais/Google a `admin`.
- **RF-007 (US01):** Credenciais inválidas no LLDAP devem retornar HTTP `401 Unauthorized` com mensagem genérica `"Usuário ou senha inválidos"`; indisponibilidade ou timeout do LLDAP deve retornar HTTP `503 Service Unavailable` sem afetar Google SSO.
- **RF-008 (US01):** O ambiente local (`docker-compose.yml`) deve subir o container `lldap` e executar `scripts/lldap-init.sh` criando de forma idempotente o grupo `osknow_admin` e dois usuários de teste (`admin.gotryx` membro do grupo e `cliente.gotryx` fora do grupo).

---

## 4. Arquivos a Criar e Editar

### Criar
- `migrations/0008_lldap_admin_governance.sql` *(compartilhada com `OSK-51` e `OSK-49` — ver seção 4.2)*
- `scripts/lldap-init.sh`
- `services/auth/internal/infrastructure/lldap_provider.go`
- `services/auth/internal/infrastructure/lldap_provider_test.go`

### Editar
- `services/go.mod` e `services/go.sum` — adicionar `github.com/go-ldap/ldap/v3`
- `services/auth/cmd/main.go` — inicializar `LLDAPProvider` quando `LLDAP_ENABLED=true` (ou `LLDAP_URL != ""`) e injetar no `AuthService`
- `services/auth/internal/domain/models.go` — adicionar `AuthProvider`, `ExternalID`, `PlatformRole`, `AvatarURL`, `ContactEmail`, `JobTitle`, `Bio`, `LastLoginAt` em `User`; adicionar `LLDAPUserInfo` e `LLDAPIdentityParams`
- `services/auth/internal/domain/errors.go` — adicionar `ErrAccountInactive`, `ErrLLDAPUnavailable`, `ErrLLDAPDisabled`
- `services/auth/internal/domain/repository.go` — adicionar `LLDAPProvider` interface e métodos `UpsertLLDAPUser`, `UpdateLastLoginAt` em `AuthRepository`
- `services/auth/internal/infrastructure/postgres_repo.go` — atualizar `SELECT`/`INSERT` de `users` com novas colunas e implementar `UpsertLLDAPUser` e `UpdateLastLoginAt`
- `services/auth/internal/application/auth_service.go` — implementar `LoginLLDAP(ctx, LLDAPLoginInput)` e `ProvidersStatus()`; garantir bloqueio de `is_active = false` também em `Login` e `CompleteGoogleLogin`
- `services/auth/internal/presentation/handlers.go` — implementar `LLDAPLogin` (`POST /auth/lldap/login`) e `Providers` (`GET /auth/providers`)
- `services/auth/internal/presentation/router.go` — registrar `/auth/lldap/login` e `/auth/providers`
- `services/gateway/internal/domain/session.go` — adicionar `PlatformRole` e `AuthProvider` em `SessionUser`
- `services/gateway/internal/presentation/middleware.go` — adicionar `HeaderPlatformRole = "X-Platform-Role"` e `HeaderUserIsAdmin = "X-User-Is-Admin"` a `spoofedIdentityHeaders`
- `services/gateway/internal/presentation/router.go` — injetar `X-Platform-Role` e `X-User-Is-Admin` no `newReverseProxy`
- `docker-compose.yml` — adicionar serviços `lldap` e `lldap-init`, volume `lldap_data` e variáveis `LLDAP_*` no serviço `auth`
- `docker-compose.prod.yml` — adicionar variáveis `LLDAP_*` no serviço `auth` e ajustar default de `GOTRYX_NETWORK` para `${GOTRYX_NETWORK:-composes_gotryx_net}`
- `web/src/domain/models.ts` — adicionar `auth_provider`, `platform_role`, `avatar_url`, `contact_email`, `job_title`, `bio` em `UserSchema`; adicionar `AuthProvidersSchema`
- `web/src/infrastructure/api-client.ts` — adicionar `getAuthProviders()` e `loginLLDAP(username, password)`
- `web/src/presentation/login-view.ts` — adicionar seletor/aba ou seção dedicada de login **LLDAP (Corporativo)** coexistindo com **Entrar com Google** e login por e-mail

---

## 5. Contratos Técnicos & Schemas

### 5.1 Variáveis de Ambiente (`services/auth`)

| Variável | Padrão (Local) | Produção (GoTryx) | Obrigatória |
|---|---|---|---|
| `LLDAP_ENABLED` | `true` | `true` | Não (default `true` se `LLDAP_URL` definido) |
| `LLDAP_URL` | `ldap://lldap:3890` | `ldap://lldap:3890` | Sim (se habilitado) |
| `LLDAP_BASE_DN` | `dc=gotryx,dc=com,dc=br` | `dc=gotryx,dc=com,dc=br` | Sim (se habilitado) |
| `LLDAP_BIND_DN` | `uid=admin,ou=people,dc=gotryx,dc=com,dc=br` | `uid=admin,ou=people,dc=gotryx,dc=com,dc=br` | Sim (se habilitado) |
| `LLDAP_BIND_PASSWORD` | `${LLDAP_BIND_PASSWORD:-osknow_lldap_dev_pass}` | `${LLDAP_BIND_PASSWORD:?obrigatória}` | Sim (proibido vazio) |
| `LLDAP_USER_SEARCH_BASE` | `ou=people,dc=gotryx,dc=com,dc=br` | `ou=people,<LLDAP_BASE_DN>` | Não (derivado de `LLDAP_BASE_DN`) |
| `LLDAP_GROUP_SEARCH_BASE` | `ou=groups,dc=gotryx,dc=com,dc=br` | `ou=groups,<LLDAP_BASE_DN>` | Não (derivado de `LLDAP_BASE_DN`) |
| `LLDAP_ADMIN_GROUP` | `osknow_admin` | `${LLDAP_ADMIN_GROUP:-osknow_admin}` | Não (default `osknow_admin`) |
| `LLDAP_TIMEOUT_SECONDS` | `5` | `5` | Não (default `5`) |

### 5.2 Endpoints HTTP

#### `GET /auth/providers`
- **Autenticação:** Pública.
- **Resposta `200 OK`:**
```json
{
  "google": true,
  "lldap": true,
  "local": true
}
```

#### `POST /auth/lldap/login`
- **Autenticação:** Pública (emite cookie `osknow_session` `HttpOnly; Secure; SameSite=Lax`).
- **Payload de Requisição:**
```json
{
  "username": "admin.gotryx",
  "password": "********"
}
```
- **Regras de Validação:** `username` (aceita `uid` ou `email`, obrigatório, máx. 255 chars) e `password` (obrigatória, não vazia — bloqueio estrito de bind anônimo).
- **Resposta `200 OK`:**
```json
{
  "user": {
    "id": "uuid",
    "email": "admin@gotryx.local",
    "name": "Administrador GoTryx",
    "auth_provider": "lldap",
    "platform_role": "admin",
    "email_verified": true,
    "is_active": true,
    "avatar_url": "",
    "contact_email": "",
    "job_title": "",
    "bio": "",
    "created_at": "2026-12-23T22:00:00Z",
    "updated_at": "2026-12-23T22:00:00Z"
  },
  "workspace": {
    "id": "uuid",
    "name": "Workspace de Administrador GoTryx",
    "slug": "workspace-administrador-gotryx-a1b2c3",
    "is_personal": true,
    "owner_user_id": "uuid",
    "role": "Administrador",
    "created_at": "2026-12-23T22:00:00Z"
  }
}
```
- **Auditoria:** Publica evento `action: "auth.login_lldap"`, `resource_type: "session"`, `outcome: "sucesso"` (ou `"negado"` em caso de falha/conta inativa) com `metadata: {"provider": "lldap", "platform_role": "admin"|"user"}`.

#### `GET /auth/me` (atualização de contrato)
- Mantém compatibilidade total e acrescenta `auth_provider`, `platform_role`, `avatar_url`, `contact_email`, `job_title`, `bio` e `last_login_at` no objeto `user`.
- Se `user.is_active == false` no banco, retorna `401 Unauthorized` (garantindo bloqueio imediato de sessões).

### 5.3 Regras Técnicas do `LLDAPProvider` (Go)

```go
// Escape obrigatório RFC 4515 para filtro de busca de usuário:
escapedUser := ldap.EscapeFilter(strings.TrimSpace(username))
userFilter := fmt.Sprintf("(|(uid=%s)(mail=%s))", escapedUser, escapedUser)

// Escape obrigatório RFC 4515 para busca de grupos do DN retornado:
escapedDN := ldap.EscapeFilter(entry.DN)
groupFilter := fmt.Sprintf("(&(objectClass=groupOfUniqueNames)(|(member=%s)(uniqueMember=%s)))", escapedDN, escapedDN)
```
- Proibir `password == ""` ou `bindPassword == ""` antes de chamar `conn.Bind(...)` (RFC 4513 §5.1.1 — bind anônimo/unauthenticated proibido).
- Usar `ldap.DialURL(cfg.URL, ldap.DialWithDialer(&net.Dialer{Timeout: cfg.Timeout}))` e `conn.SetTimeout(cfg.Timeout)`.
- Normalizar `email`: se atributo `mail` estiver presente, usar `strings.ToLower(strings.TrimSpace(mail))`; se ausente, rejeitar com erro de entrada/provedor (e-mail é obrigatório no OSKnow).
- Nome de exibição: `displayName` → fallback `cn` → fallback `uid`.
- Verificação de admin: `strings.EqualFold(groupCN, cfg.AdminGroup)` em qualquer grupo retornado na busca de grupos ou no atributo `memberOf`.

### 5.4 Ambiente Local (`docker-compose.yml` + `scripts/lldap-init.sh`)

- Serviço `lldap`:
  - Imagem: `lldap/lldap:stable`
  - Container: `osknow-lldap`
  - Portas: `${LLDAP_LDAP_PORT:-3890}:3890` e `${LLDAP_WEB_PORT:-17170}:17170`
  - Variáveis:
    - `LLDAP_LDAP_BASE_DN=${LLDAP_BASE_DN:-dc=gotryx,dc=com,dc=br}`
    - `LLDAP_LDAP_USER_DN=admin`
    - `LLDAP_LDAP_USER_PASS=${LLDAP_BIND_PASSWORD:-osknow_lldap_dev_pass}`
    - `LLDAP_JWT_SECRET=${LLDAP_JWT_SECRET:-osknow_lldap_jwt_dev_secret_32chars}`
    - `LLDAP_KEY_SEED=${LLDAP_KEY_SEED:-osknow_lldap_key_dev_seed_32chars}`
  - Rede: `osknow-net` com alias `lldap`
  - Healthcheck: `wget -qO- http://127.0.0.1:17170/health >/dev/null || exit 1` (ou `/api/graphql` / TCP check na porta `3890`)
- Serviço `lldap-init`:
  - Imagem leve `curlimages/curl:8.11.1` (ou `alpine:3.21` com `curl` e `jq`), `restart: "no"`, monta `./scripts/lldap-init.sh:/init.sh:ro`, executa após `lldap` ficar `service_healthy`.
  - Cria de forma 100% idempotente (ignora se já existe):
    1. Grupo `osknow_admin`
    2. Usuário `admin.gotryx` (`admin@gotryx.local`, nome `Admin GoTryx`, senha `${LLDAP_DEV_ADMIN_PASS:-Admin@123456}`) vinculado ao grupo `osknow_admin`
    3. Usuário `cliente.gotryx` (`cliente@gotryx.local`, nome `Cliente GoTryx`, senha `${LLDAP_DEV_USER_PASS:-Cliente@123456}`) sem grupo administrativo

### 5.5 Frontend (`web/src/presentation/login-view.ts`)

- Adicionar seletores `data-testid`:
  - `login-tab-lldap` / `login-tab-local` (ou formulário unificado claro com opção "Login Corporativo (LLDAP)" e "E-mail / Senha Local")
  - `lldap-username-input`, `lldap-password-input`, `lldap-submit-btn`
  - `google-login-btn` (preservado integralmente)
- Consultar `api.getAuthProviders()` ao montar a tela (fallback gracioso para `{ google: true, lldap: true, local: true }` se falhar).
- Exibir mensagens claras de erro retornadas pela API (`401`, `403` conta inativa, `503` diretório indisponível) mantendo o botão Google SSO sempre clicável.

---

## 6. Casos de Borda e Tratamento de Exceções

| Cenário de Exceção | Código HTTP | Comportamento Esperado |
|---|---|---|
| `username` ou `password` vazio (tentativa de bind anônimo) | `400 Bad Request` | Rejeita antes de abrir conexão LDAP; retorna `{"error": "usuário e senha são obrigatórios"}` |
| Caracteres especiais LDAP no `username` (ex.: `*)(uid=*`) | `401 Unauthorized` | Escapado via RFC 4515 (`ldap.EscapeFilter`), busca literal sem injeção, retorna `"Usuário ou senha inválidos"` |
| Usuário inexistente ou senha incorreta no LLDAP | `401 Unauthorized` | Mensagem genérica `"Usuário ou senha inválidos"` (sem enumeração de contas) |
| Conta desativada no OSKnow (`users.is_active = false`) | `403 Forbidden` | Bloqueia login mesmo com senha válida no LLDAP e retorna `"Conta desativada pelo administrador"` |
| LLDAP fora do ar ou timeout (> 5s) | `503 Service Unavailable` | Retorna `"Diretório LLDAP temporariamente indisponível"`; Google SSO permanece operacional |
| `LLDAP_ENABLED=false` | `503 Service Unavailable` | Retorna `"Autenticação LLDAP não habilitada"` |

---

## 7. Critérios de Aceitação & Cenários de Teste (Given-When-Then)

### Cenário 1: Primeiro login LLDAP de Administrador (JIT + `LLDAP_ADMIN_GROUP`)
- **Dado que** o container `lldap` local está ativo com o usuário `admin.gotryx` membro do grupo `osknow_admin`
- **E** `admin@gotryx.local` ainda não existe na tabela `users` do PostgreSQL
- **Quando** o cliente envia `POST /auth/lldap/login` com `username="admin.gotryx"` e senha válida
- **Então** o sistema retorna HTTP `200 OK` com `Set-Cookie: osknow_session=...; HttpOnly; SameSite=Lax`, cria o usuário com `auth_provider="lldap"`, `platform_role="admin"`, cria seu workspace pessoal e retorna `user.platform_role == "admin"` em `GET /auth/me`.

### Cenário 2: Sincronização de rebaixamento ao remover do grupo `osknow_admin`
- **Dado que** `admin.gotryx` possuía `platform_role="admin"` após login anterior
- **E** o usuário é removido do grupo `osknow_admin` no LLDAP
- **Quando** `admin.gotryx` realiza novo login via `POST /auth/lldap/login`
- **Então** o sistema atualiza `users.platform_role` para `"user"` imediatamente e `GET /auth/me` retorna `platform_role="user"`.

### Cenário 3: Login LLDAP de Usuário Comum e bloqueio de conta inativa
- **Dado que** `cliente.gotryx` existe no LLDAP fora de `osknow_admin`
- **Quando** autentica via `POST /auth/lldap/login`
- **Então** recebe `platform_role="user"`.
- **E quando** um Administrador desativa `cliente.gotryx` (`is_active = false`) e o usuário tenta novo login LLDAP
- **Então** recebe HTTP `403 Forbidden` com `"Conta desativada pelo administrador"` sem emissão de cookie.

### Cenário 4: Prevenção contra LDAP Injection e Bind Anônimo
- **Dado que** um atacante envia `POST /auth/lldap/login` com `username="admin)(|(uid=*"` ou `password=""`
- **Quando** a requisição chega ao `services/auth`
- **Então** `password=""` é rejeitada com `400 Bad Request` sem conexão LDAP, e a tentativa de injeção é escapada (RFC 4515) retornando `401 Unauthorized`.

### Cenário 5: Coexistência com Google SSO e resiliência
- **Dado que** o servidor LLDAP está inacessível (simulação de timeout/porta fechada)
- **Quando** um usuário tenta `POST /auth/lldap/login`
- **Então** recebe HTTP `503 Service Unavailable`
- **E** `GET /auth/google/login` continua redirecionando normalmente para o Google OAuth 2.0.

---

## 8. Matriz de Verificação (Quality Gate OpenSPEC)

- [x] **Rastreabilidade:** 100% dos RFs mapeados à US01 do `PRD-007`.
- [x] **Conformidade Técnica:** Compatível com `TRD-006`, `ADR-0004` e LLDAP real da GoTryx (`lldap:3890`, `composes_gotryx_net`, `dc=gotryx,dc=com,dc=br`).
- [x] **Segurança & Secrets:** Escape RFC 4514/4515, bloqueio de bind anônimo, Zero Trust em `LLDAP_BIND_PASSWORD`, remoção de headers forjados no gateway.
- [x] **Hermetismo:** Testes unitários com mock de conexão LDAP + validação real contra container `lldap` local.
