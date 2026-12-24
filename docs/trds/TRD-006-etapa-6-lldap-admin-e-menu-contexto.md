# TRD-006: Etapa 6 — v1.1 (`SSO LLDAP`, `RBAC e Painel Administrativo` e `Menu de Contexto / Wiki`)

> **Documento de Origem:** [`docs/prds/PRD-007-lldap-admin-e-menu-contexto.md`](../prds/PRD-007-lldap-admin-e-menu-contexto.md)  
> **Baseline Global:** [`docs/trd.md`](../trd.md)  
> **Depende de:** `TRD-001`, `TRD-004` e `TRD-005`  
> **ADRs Vinculadas:** [`ADR-0003`](../decisions/0003-modelo-dados-multitenant-sessao-e-licenca.md), [`ADR-0004`](../decisions/0004-sso-lldap-rbac-plataforma-e-governanca.md)  
> **Escopo:** Autenticação corporativa via LLDAP com provisionamento JIT e governança exclusiva de papel global `admin`, segregação RBAC estrita em frontend e backend (`403 Forbidden`), Painel Administrativo completo (Usuários, Cotas Dinâmicas, Workspaces Globais, Conexões API/MCP e Usabilidade), Menu de Contexto no rodapé da sidebar, edição de perfil, gestão rápida de workspaces e Wiki de Ajuda integrada.

---

## Stack

| Dimensão | Valor |
|---|---|
| Autenticação LLDAP (`services/auth`) | Go + `github.com/go-ldap/ldap/v3` (Licença MIT), protocolo LDAP v3 sobre TCP interno (`ldap://lldap:3890`), escape RFC 4514/4515 |
| Gateway & RBAC (`services/gateway`) | Go stdlib HTTP, middleware `RequirePlatformAdmin`, sanitização de headers de identidade (`X-Platform-Role`, `X-User-Is-Admin`), auditoria assíncrona de `403` |
| Painel Administrativo & Analytics (`services/management-api`) | Go + `pgx/v5` (PostgreSQL), endpoints `/api/v1/admin/*` e `/api/v1/ops/*` protegidos por `platform_role = 'admin'` |
| Core & Workspaces (`services/core`) | Go + `pgx/v5`, atualização/exclusão de workspaces, enforcement de status `suspended` e sincronização `workspaces.max_documents` ↔ `workspace_quotas.documents_limit` |
| Backoffice HTML5 (`web/`) | TypeScript + HTML5 + CSS (Design System *Digital Binder* Claro/Escuro), `zod` para validação de contratos, gráficos SVG nativos responsivos |
| Diretório Local de Testes | Container `lldap/lldap:stable` no `docker-compose.yml` + script idempotente `scripts/lldap-init.sh` |

---

## Arquitetura

### Padrão arquitetural

Evolução incremental da arquitetura de microsserviços existente em quatro eixos integrados:

1. **Identidade Federada LLDAP (`services/auth`):**
   - Coexiste com Google SSO (`/auth/google/*`) e login local (`/auth/login`) sob o mesmo mecanismo de sessão (`osknow_session` em cookie `HttpOnly` + `Secure` + `SameSite=Lax`).
   - Implementa fluxo **2-step bind** contra o LLDAP (`LLDAP_URL=ldap://lldap:3890`, `LLDAP_BASE_DN=dc=gotryx,dc=com,dc=br`, `ou=people` e `ou=groups`), bloqueando bind anônimo e aplicando escape RFC 4514/4515.
   - Calcula `platform_role` (`admin` vs `user`) exclusivamente pela presença do grupo `LLDAP_ADMIN_GROUP` a cada login e bloqueia contas com `is_active = false`.
2. **Fronteira RBAC Global (`services/gateway` + `services/management-api`):**
   - `gateway` valida a sessão em `GET /auth/me`, remove headers forjados (`StripSpoofedHeaders`) e propaga `X-User-ID`, `X-Tenant-ID`, `X-Platform-Role` e `X-User-Is-Admin`.
   - Middleware `RequirePlatformAdmin` no `gateway` intercepta `/api/v1/admin/*`, `/api/v1/ops/*`, `/api/v1/observability/*` e `/api/v1/services/health`, bloqueando não-admins e API Keys com `403 Forbidden` e registrando evento `negado` no RabbitMQ/auditoria.
   - `management-api` revalida `platform_role = 'admin' AND is_active = true` no PostgreSQL (defesa em profundidade).
3. **Governança Administrativa e Usabilidade (`services/management-api` + `migrations/0008`):**
   - Centraliza administração global de usuários (ativar/desativar com revogação imediata de sessões, vínculos em workspaces), gestão de cotas dinâmicas, ciclo de vida global de workspaces (criar, editar, suspender/reativar, excluir com confirmação), gestão global de conexões API/MCP (criar, listar, revogar, último uso) e dashboard analítico de usabilidade.
4. **Experiência de Navegação e Autoatendimento (`web/` + `services/auth` + `services/core`):**
   - Remove **Integrações / Chaves** e **Observabilidade** do cabeçalho superior (`topbar`).
   - Preserva o botão **Sair** no rodapé da sidebar ao lado do acionador de perfil com badge de papel.
   - Introduz menu de contexto flutuante, modal de perfil (`/api/v1/me`), modal de edição rápida de workspaces (`/api/v1/workspaces/{id}`), Painel Administrativo (restrito a `admin`) e modal de Wiki navegável com suporte integral aos temas claro e escuro.

### Estrutura de arquivos impactados

```text
OSKnow/
├── docker-compose.yml                                 # Container lldap + lldap-init + envs LLDAP no auth
├── docker-compose.prod.yml                            # Envs LLDAP no auth (rede gotryx_net)
├── scripts/
│   └── lldap-init.sh                                  # Seed idempotente (grupo osknow_admin + 2 usuários)
├── migrations/
│   └── 0008_lldap_admin_governance.sql                # Schema users, workspaces, índices e view analítica
├── services/
│   ├── go.mod                                         # Dependência github.com/go-ldap/ldap/v3 (MIT)
│   ├── auth/
│   │   ├── cmd/main.go                                # Wiring LLDAPProvider e ProfileHandler
│   │   └── internal/
│   │       ├── domain/models.go                       # Campos platform_role, auth_provider, perfil
│   │       ├── infrastructure/lldap_provider.go       # Cliente LDAP v3 com escape RFC 4514/4515
│   │       ├── application/auth_service.go            # LoginLLDAP (JIT + sync role), UpdateProfile, ChangePassword
│   │       └── presentation/{router.go,handlers.go,profile_handlers.go}
│   ├── gateway/
│   │   └── internal/
│   │       ├── domain/session.go                      # PlatformRole e AuthProvider em SessionUser
│   │       └── presentation/{middleware.go,router.go} # StripSpoofedHeaders, RequirePlatformAdmin, rotas /api/v1/admin/* e /api/v1/me*
│   ├── core/
│   │   └── internal/
│   │       ├── domain/models.go                       # Workspace.Status, Description, MaxDocuments
│   │       ├── application/{workspace_service.go,quota_service.go}
│   │       └── presentation/{router.go,handlers.go}   # PATCH/DELETE workspace e bloqueio de workspace suspenso
│   └── management-api/
│       ├── cmd/main.go                                # Wiring AdminService, AnalyticsService, AuditPublisher
│       └── internal/
│           ├── domain/admin.go                        # Contratos de usuários, cotas, workspaces, conexões, usabilidade
│           ├── infrastructure/{postgres_admin_checker.go,postgres_admin_repo.go}
│           ├── application/admin_service.go           # Regras de governança + auditoria
│           └── presentation/{router.go,admin_handlers.go}
└── web/
    └── src/
        ├── domain/models.ts                           # Schemas Zod atualizados (User, Workspace, Admin, Analytics)
        ├── infrastructure/api-client.ts               # Métodos LLDAP, /api/v1/me, workspaces CRUD, /api/v1/admin/*
        └── presentation/
            ├── login-view.ts                          # Login LLDAP coexistindo com Google SSO
            ├── backoffice-view.ts                     # Topbar limpa, rodapé com badge + menu de contexto
            ├── user-context-menu.ts                   # Menu flutuante acessível
            ├── profile-modal.ts                       # Modal Editar o Usuário
            ├── workspaces-modal.ts                    # Modal Editar Workspaces
            ├── admin-panel-modal.ts                   # Painel Administrativo (5 abas + gráficos SVG)
            ├── wiki-modal.ts                          # Modal Ajuda — Wiki do OSKnow (5 seções)
            └── styles.css                             # Tokens claro/escuro para menu, admin, gráficos e wiki
```

---

## Requisitos Não-Funcionais

| Dimensão | Requisito |
|---|---|
| Segurança LDAP | Escape obrigatório RFC 4514/4515 em todos os filtros e DNs; proibição absoluta de bind anônimo; timeout de conexão <= 5s; mensagens genéricas para credenciais inválidas |
| Segurança RBAC | 100% dos endpoints `/api/v1/admin/*`, `/api/v1/ops/*`, `/api/v1/observability/*` e `/api/v1/services/health` protegidos por `RequirePlatformAdmin` no gateway e revalidados no downstream; headers `X-Platform-Role` e `X-User-Is-Admin` removidos de requisições externas |
| Resiliência | Indisponibilidade do LLDAP retorna HTTP `503` apenas no fluxo LLDAP, preservando integralmente Google SSO e sessões ativas |
| Consistência de Dados | Migração `0008_lldap_admin_governance.sql` 100% idempotente; atualização de cota mantém `workspaces.max_documents` e `workspace_quotas.documents_limit` sincronizados na mesma transação |
| Performance Analítica | Queries de usabilidade (`/api/v1/admin/analytics/usability`) devem responder em p95 < 500 ms para janelas de até 90 dias usando índices dedicados em `documents` e `audit_events` |
| Acessibilidade & Temas | Menu de contexto, modais, gráficos SVG e Wiki operáveis por teclado (`Tab`, `Enter`, `Esc`) e com contraste WCAG AA nos temas claro e escuro |

---

## Dependências Externas

| Serviço / Sistema | Tipo | Constraint relevante | Dono |
|---|---|---|---|
| LLDAP (GoTryx / Local) | Diretório LDAP v3 | Porta `3890` na rede `composes_gotryx_net` (prod) ou `osknow-net` (local); `BASE_DN=dc=gotryx,dc=com,dc=br`, `ou=people`, `ou=groups`; conta de serviço obrigatória para bind | Infraestrutura GoTryx |
| `github.com/go-ldap/ldap/v3` | Biblioteca Go (MIT) | Cliente LDAP v3 padrão com helpers `EscapeFilter` (RFC 4515) e `EscapeDN` (RFC 4514) | Comunidade Go / MIT |

---

## Padrões e Estratégia de Verificação

- **Testes unitários herméticos:**
  - Go (`go test ./...`): mocks de `LLDAPProvider` (sucesso admin, sucesso comum, credenciais inválidas, bind anônimo bloqueado, timeout/indisponibilidade, escape de caracteres especiais `*`, `(`, `)`, `\`, NUL), testes de `RequirePlatformAdmin` (`401`/`403`/`200` + auditoria), testes de CRUD administrativo, revogação imediata de sessões ao desativar usuário, validação de cotas e workspace suspenso.
  - TypeScript (`pnpm test` / Vitest): testes de `login-view` (LLDAP + Google), `user-context-menu` (itens condicionais por `platform_role`, preservação do botão Sair, limpeza da topbar), `profile-modal` (aviso SSO para senha), `workspaces-modal` (proteção de workspace ativo e último workspace), `admin-panel-modal` (5 abas e filtros) e `wiki-modal` (5 seções + busca + temas).
- **Testes de integração em runtime real (Docker Compose):**
  - Subir stack completa incluindo `lldap` e `lldap-init`, autenticar `admin.gotryx` (validando `platform_role=admin` e acesso a `/api/v1/admin/*` e `/api/v1/ops/overview`), autenticar `cliente.gotryx` (validando `platform_role=user` e `403 Forbidden` em `/api/v1/admin/*` e `/api/v1/ops/overview`), alterar grupo no LLDAP e validar sincronização no próximo login.

---

## Especificações OpenSPEC Vinculadas

| Spec | Card Jira | Escopo |
|---|---|---|
| [`OSK-50-lldap-sso.md`](../specs/OSK-50-lldap-sso.md) | `OSK-50` | Integração SSO LLDAP, JIT, `LLDAP_ADMIN_GROUP`, container local e login dual |
| [`OSK-51-admin-profile-and-governance.md`](../specs/OSK-51-admin-profile-and-governance.md) | `OSK-51` | Migração 0008, RBAC global (`RequirePlatformAdmin`), Observabilidade restrita e Painel Administrativo (5 módulos) |
| [`OSK-49-user-context-menu-and-wiki.md`](../specs/OSK-49-user-context-menu-and-wiki.md) | `OSK-49` | Menu de contexto na sidebar, limpeza da topbar, modal de perfil (`/api/v1/me`), modal de workspaces e Wiki de Ajuda |
