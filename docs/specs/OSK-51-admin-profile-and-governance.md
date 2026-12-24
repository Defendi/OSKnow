---
type: openspec
version: 1.0.0
id: SPEC-OSK-51-001
jira: "OSK-51"
prd_ref: "docs/prds/PRD-007-lldap-admin-e-menu-contexto.md"
trd_ref: "docs/trds/TRD-006-etapa-6-lldap-admin-e-menu-contexto.md"
status: approved
author: "Arquiteto de Software"
created: 2026-12-23
updated: 2026-12-23
tags:
  - rbac
  - admin
  - observability
  - quotas
  - analytics
  - governance
---

# OpenSPEC: [OSK-51] — Perfil de Administrador, Segregação RBAC e Painéis de Governança

> **Metodologia OpenSPEC**: Especificação técnica executável e hermética.  
> **Fontes de Verdade:** `PRD-007` (US02–US07), `TRD-006` e `ADR-0004`.

---

## 1. Rastreabilidade & Fontes de Verdade

- **Issue do Jira:** `OSK-51`
- **PRD de Origem:** [`docs/prds/PRD-007-lldap-admin-e-menu-contexto.md`](../prds/PRD-007-lldap-admin-e-menu-contexto.md) (US02, US03, US04, US05, US06, US07)
- **TRD da Etapa:** [`docs/trds/TRD-006-etapa-6-lldap-admin-e-menu-contexto.md`](../trds/TRD-006-etapa-6-lldap-admin-e-menu-contexto.md)
- **ADRs Vinculadas:** [`ADR-0003`](../decisions/0003-modelo-dados-multitenant-sessao-e-licenca.md), [`ADR-0004`](../decisions/0004-sso-lldap-rbac-plataforma-e-governanca.md)

---

## 2. Visão Geral & Escopo

- **Problema de Negócio:** Atualmente usuários comuns conseguem acessar a Observabilidade operacional (pois são administradores de seus workspaces pessoais) e não existe um Painel Administrativo global para governar usuários, cotas dinâmicas por workspace, workspaces globais, conexões API/MCP e gráficos de usabilidade.
- **Solução Técnica:**
  1. Migração SQL idempotente `migrations/0008_lldap_admin_governance.sql` estendendo `users`, `workspaces`, índices e view analítica `v_workspace_usage_daily`.
  2. Middleware `RequirePlatformAdmin` no `gateway` (e defesa em profundidade no `management-api` via `platform_role = 'admin' AND is_active = true`) protegendo `/api/v1/admin/*`, `/api/v1/ops/*`, `/api/v1/observability/*` e `/api/v1/services/health` com HTTP `403 Forbidden` + registro de auditoria.
  3. Endpoints administrativos em `services/management-api` cobrindo os 5 módulos do Painel Administrativo: Usuários, Cotas, Workspaces Globais, Conexões API/MCP e Usabilidade dos Clientes.
  4. Enforcement de workspace `suspended` no `core` e `gateway`, e sincronização atômica entre `workspaces.max_documents` e `workspace_quotas.documents_limit`.
  5. Componente `web/src/presentation/admin-panel-modal.ts` com 5 abas e gráficos SVG responsivos adaptados aos temas claro e escuro.
- **Fora de Escopo:** Alteração de grupos LLDAP via OSKnow; faturamento/cobrança por cota.

---

## 3. Requisitos Funcionais (RF)

- **RF-001 (US02):** Todas as rotas `/api/v1/admin/*`, `/api/v1/ops/*`, `/api/v1/observability/*` e `/api/v1/services/health` devem exigir sessão humana com `platform_role = 'admin'`, retornando `401 Unauthorized` sem sessão e `403 Forbidden` para `platform_role != 'admin'` ou API Keys, com registro na trilha de auditoria (`outcome='negado'`).
- **RF-002 (US03):** O módulo **Administração de Usuários** deve listar usuários com busca por nome/e-mail e filtros por `provider`, `role` e `status`, exibir `platform_role` somente-leitura, permitir ativar/desativar contas (bloqueando auto-desativação e invalidando sessões ativas imediatamente ao desativar) e gerenciar vínculos do usuário a workspaces.
- **RF-003 (US04):** O módulo **Gerenciamento de Cotas** deve listar todos os workspaces com uso atual, limite configurável (`max_documents`, padrão `100`), percentual e indicador de saúde (`<80%` normal, `80%–99%` atenção, `>=100%` esgotado), permitir atualizar o limite (validando `> 0`) e refletir imediatamente na barra "Uso do Workspace" e no bloqueio de criação/ingestão em `100%`.
- **RF-004 (US05):** O módulo **Controles dos Workspaces** deve listar todos os workspaces, criar novos, editar metadados (`name`, `description`, `max_documents`), suspender/reativar (`status: 'active'|'suspended'`) e excluir com resumo de impacto e confirmação pelo nome exato do workspace. Workspaces suspensos bloqueiam escrita/ingestão e chamadas API/MCP com `403 Forbidden`.
- **RF-005 (US06):** O módulo **Conexões com Outros Sistemas** deve consolidar API Keys REST e Tokens MCP (`osk_mcp_*`), filtrar por `type`, `workspace_id`, `status` e `scope`, exibir prefixo mascarado e `last_used_at`, criar novas credenciais (exibindo o segredo uma única vez) e revogar imediatamente.
- **RF-006 (US07):** O módulo **Usabilidade dos Clientes** deve suportar filtros por período (`7d`, `30d`, `90d` e intervalo personalizado `from`/`to`) e por `workspace_id`, renderizando os 5 conjuntos analíticos (documentos criados/ingeridos, buscas, chamadas REST vs MCP, usuários ativos e ranking por workspace) em gráficos SVG compatíveis com temas claro e escuro.

---

## 4. Arquivos a Criar e Editar

### Criar
- `migrations/0008_lldap_admin_governance.sql`
- `services/management-api/internal/domain/admin.go`
- `services/management-api/internal/infrastructure/postgres_admin_repo.go`
- `services/management-api/internal/application/admin_service.go`
- `services/management-api/internal/application/admin_service_test.go`
- `services/management-api/internal/presentation/admin_handlers.go`
- `services/management-api/internal/presentation/admin_handlers_test.go`
- `web/src/presentation/admin-panel-modal.ts`
- `web/tests/unit/admin-panel.test.ts`

### Editar
- `services/gateway/internal/presentation/router.go` — adicionar `isAdminPath`, `isObservabilityPath`, middleware `requirePlatformAdmin` (com auditoria de `403`) e roteamento de `/api/v1/admin/*`, `/api/v1/ops/*`, `/api/v1/observability/*`, `/api/v1/services/health` para `managementProxy`; publicar auditoria de buscas (`search.execute`) quando `isWorkspaceSearchPath` for acionado
- `services/management-api/cmd/main.go` — conectar `PostgresAdminRepository`, `AdminService`, `AuditPublisher` e passar ao router
- `services/management-api/internal/infrastructure/postgres_admin_checker.go` — alterar `IsPlatformAdmin` para consultar `users.platform_role = 'admin' AND users.is_active = true`
- `services/management-api/internal/presentation/router.go` — aplicar `requirePlatformAdmin` em `/api/v1/ops/*`, `/api/v1/observability/*`, `/api/v1/services/health` e registrar todas as rotas `/api/v1/admin/*`
- `services/core/internal/infrastructure/postgres_quota_repo.go` — sincronizar `workspaces.max_documents` e `workspace_quotas.documents_limit` na mesma transação em `UpdateQuotaLimits` e ler `COALESCE(wq.documents_limit, w.max_documents, $default)` em `GetQuotaUsage`
- `services/core/internal/infrastructure/postgres_repo.go` e `services/core/internal/application/workspace_service.go` — incluir `status`, `description`, `max_documents` em `Workspace` e bloquear operações de escrita/ingestão quando `workspace.status == 'suspended'` (`domain.ErrWorkspaceSuspended` → HTTP `403`)
- `web/src/domain/models.ts` — adicionar schemas Zod para `AdminUser`, `AdminQuotaItem`, `AdminWorkspace`, `AdminConnection`, `UsabilityAnalytics` e helper `isPlatformAdmin(user)`
- `web/src/infrastructure/api-client.ts` — adicionar métodos para todas as rotas `/api/v1/admin/*`
- `web/src/presentation/backoffice-view.ts` — substituir `isWorkspaceAdmin` por `isPlatformAdmin(user)` para exibição/abertura de Observabilidade e Painel Administrativo; integrar `adminPanelModalOpen` e recarregar `state.quota` ao fechar o painel caso cotas sejam alteradas
- `web/src/presentation/styles.css` — estilos das abas do Painel Administrativo, badges de status/saúde e gráficos SVG com tokens semânticos claro/escuro

---

## 5. Contratos Técnicos & Schemas

### 5.1 Migração SQL Idempotente (`migrations/0008_lldap_admin_governance.sql`)

```sql
-- OSKnow: Etapa 6 / v1.1 - SSO LLDAP, RBAC Global, Perfil de Usuário, Cotas Dinâmicas e Usabilidade
-- Todas as instruções são idempotentes para suportar execução repetida com segurança.

-- 1. Evolução da tabela users
ALTER TABLE users
    ADD COLUMN IF NOT EXISTS auth_provider TEXT NOT NULL DEFAULT 'local'
        CHECK (auth_provider IN ('local', 'google', 'lldap')),
    ADD COLUMN IF NOT EXISTS external_id TEXT,
    ADD COLUMN IF NOT EXISTS platform_role TEXT NOT NULL DEFAULT 'user'
        CHECK (platform_role IN ('admin', 'user')),
    ADD COLUMN IF NOT EXISTS avatar_url TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS contact_email TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS job_title TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS bio TEXT NOT NULL DEFAULT ''
        CHECK (char_length(bio) <= 300),
    ADD COLUMN IF NOT EXISTS last_login_at TIMESTAMPTZ;

CREATE UNIQUE INDEX IF NOT EXISTS idx_users_provider_external_id
    ON users (auth_provider, external_id)
    WHERE external_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_users_platform_role
    ON users (platform_role);

-- Backfill idempotente de contas Google existentes
UPDATE users u
SET auth_provider = 'google',
    external_id = oi.provider_user_id
FROM oauth_identities oi
WHERE oi.user_id = u.id
  AND oi.provider = 'google'
  AND u.auth_provider = 'local'
  AND u.external_id IS NULL;

-- 2. Evolução da tabela workspaces
ALTER TABLE workspaces
    ADD COLUMN IF NOT EXISTS max_documents INTEGER NOT NULL DEFAULT 100
        CHECK (max_documents > 0),
    ADD COLUMN IF NOT EXISTS status TEXT NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'suspended')),
    ADD COLUMN IF NOT EXISTS description TEXT NOT NULL DEFAULT '';

-- Sincronização inicial workspaces.max_documents <-> workspace_quotas.documents_limit
UPDATE workspaces w
SET max_documents = wq.documents_limit
FROM workspace_quotas wq
WHERE wq.workspace_id = w.id
  AND w.max_documents <> wq.documents_limit;

INSERT INTO workspace_quotas (workspace_id, documents_limit)
SELECT id, max_documents FROM workspaces
ON CONFLICT (workspace_id) DO NOTHING;

-- 3. Índices de suporte para o Dashboard de Usabilidade dos Clientes
CREATE INDEX IF NOT EXISTS idx_documents_workspace_created_active
    ON documents (workspace_id, created_at)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_audit_events_occurred_resource_action
    ON audit_events (occurred_at DESC, resource_type, action);

-- 4. View auxiliar de agregação diária por workspace
CREATE OR REPLACE VIEW v_workspace_usage_daily AS
SELECT
    w.id AS workspace_id,
    w.name AS workspace_name,
    d_day.day::date AS metric_date,
    COALESCE(doc_stats.created_count, 0) AS documents_created,
    COALESCE(doc_stats.ingested_count, 0) AS documents_ingested,
    COALESCE(aud_stats.searches_count, 0) AS searches_count,
    COALESCE(aud_stats.rest_calls_count, 0) AS rest_calls_count,
    COALESCE(aud_stats.mcp_calls_count, 0) AS mcp_calls_count,
    COALESCE(aud_stats.active_users_count, 0) AS active_users_count
FROM workspaces w
CROSS JOIN LATERAL (
    SELECT DISTINCT date_trunc('day', created_at)::date AS day
    FROM documents WHERE workspace_id = w.id AND deleted_at IS NULL
    UNION
    SELECT DISTINCT date_trunc('day', occurred_at)::date AS day
    FROM audit_events WHERE workspace_id = w.id
) d_day
LEFT JOIN LATERAL (
    SELECT
        COUNT(*) FILTER (WHERE origin = 'manual') AS created_count,
        COUNT(*) FILTER (WHERE origin <> 'manual') AS ingested_count
    FROM documents
    WHERE workspace_id = w.id
      AND deleted_at IS NULL
      AND date_trunc('day', created_at)::date = d_day.day
) doc_stats ON true
LEFT JOIN LATERAL (
    SELECT
        COUNT(*) FILTER (WHERE resource_type = 'search' OR action ILIKE '%search%') AS searches_count,
        COUNT(*) FILTER (WHERE resource_type = 'rest_api') AS rest_calls_count,
        COUNT(*) FILTER (WHERE resource_type = 'mcp' OR actor_type = 'agente') AS mcp_calls_count,
        COUNT(DISTINCT actor_id) FILTER (WHERE actor_type = 'humano') AS active_users_count
    FROM audit_events
    WHERE workspace_id = w.id
      AND date_trunc('day', occurred_at)::date = d_day.day
) aud_stats ON true;
```

### 5.2 Contratos HTTP (`/api/v1/admin/*` — todos exigem `platform_role = 'admin'`)

#### Módulo 1 — Administração de Usuários
- `GET /api/v1/admin/users?q=&provider=&role=&status=&limit=50&offset=0`
  - **200 OK:** `{ "users": [{ "id", "name", "email", "auth_provider", "platform_role", "is_active", "workspaces_count", "last_login_at", "created_at" }], "total": 42 }`
- `PATCH /api/v1/admin/users/{userID}/status`
  - **Request:** `{ "is_active": false }`
  - **Regras:** Se `userID == actorUserID` e `is_active == false` → `400 Bad Request` (`"não é permitido desativar a própria conta administrativa"`). Se `is_active == false`, executa `UPDATE sessions SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`.
  - **200 OK:** `{ "user": { ... } }`
- `GET /api/v1/admin/users/{userID}/workspaces`
  - **200 OK:** `{ "memberships": [{ "workspace_id", "workspace_name", "workspace_slug", "role", "created_at" }] }`
- `POST /api/v1/admin/users/{userID}/workspaces`
  - **Request:** `{ "workspace_id": "uuid", "role": "Administrador" | "Membro" }`
  - **201 Created:** `{ "membership": { ... } }`
- `PATCH /api/v1/admin/users/{userID}/workspaces/{workspaceID}`
  - **Request:** `{ "role": "Administrador" | "Membro" }`
  - **200 OK:** `{ "membership": { ... } }`
- `DELETE /api/v1/admin/users/{userID}/workspaces/{workspaceID}?force=false`
  - **Regras:** Se o usuário for o único `Administrador` do workspace e `force != true` → `409 Conflict` (`{"error": "usuário é o único administrador do workspace; confirme com force=true ou promova outro responsável"}`).
  - **204 No Content**

#### Módulo 2 — Gerenciamento de Cotas
- `GET /api/v1/admin/quotas`
  - **200 OK:** `{ "quotas": [{ "workspace_id", "workspace_name", "workspace_slug", "status", "documents_count", "max_documents", "documents_percent", "storage_used_bytes", "storage_limit_bytes", "health_status": "normal"|"warning"|"blocked" }] }`
- `PUT /api/v1/admin/quotas/{workspaceID}`
  - **Request:** `{ "max_documents": 25000, "storage_limit_bytes": 1073741824 }` (`storage_limit_bytes` opcional; preserva atual se omitido)
  - **Validação:** `max_documents` inteiro `> 0`; se `<= 0` → `400 Bad Request`.
  - **200 OK:** `{ "quota": { ... }, "warning": "workspace ficou acima de 100% da cota (somente leitura/exclusão)" | null }`

#### Módulo 3 — Controles Globais dos Workspaces
- `GET /api/v1/admin/workspaces?q=&status=`
  - **200 OK:** `{ "workspaces": [{ "id", "name", "slug", "description", "status", "owner_user_id", "members_count", "documents_count", "max_documents", "created_at" }] }`
- `POST /api/v1/admin/workspaces`
  - **Request:** `{ "name": "Cliente ACME", "description": "Base técnica", "max_documents": 20000, "owner_user_id": "uuid-opcional" }`
  - **201 Created:** `{ "workspace": { ... } }`
- `PATCH /api/v1/admin/workspaces/{workspaceID}`
  - **Request:** `{ "name": "Novo Nome", "description": "Nova descrição", "max_documents": 15000 }`
  - **200 OK:** `{ "workspace": { ... } }`
- `PATCH /api/v1/admin/workspaces/{workspaceID}/status`
  - **Request:** `{ "status": "suspended" | "active" }`
  - **200 OK:** `{ "workspace": { ... } }`
- `GET /api/v1/admin/workspaces/{workspaceID}/impact`
  - **200 OK:** `{ "workspace_id", "workspace_name", "documents_count", "members_count", "active_api_keys_count", "active_mcp_tokens_count" }`
- `DELETE /api/v1/admin/workspaces/{workspaceID}`
  - **Request:** `{ "confirm_name": "Cliente ACME" }` — deve coincidir exatamente com `workspace.name`, caso contrário retorna `400 Bad Request`.
  - **204 No Content**

#### Módulo 4 — Conexões com Outros Sistemas (API Keys REST e Tokens MCP)
- `GET /api/v1/admin/connections?type=&workspace_id=&status=&scope=`
  - **200 OK:** `{ "connections": [{ "id", "type": "api_key"|"mcp_token", "name", "prefix_masked", "workspace_id", "workspace_name", "scopes": ["read","write","ingest"], "read_only", "creator_email", "created_at", "last_used_at", "expires_at", "revoked_at", "status": "active"|"revoked"|"expired" }] }`
- `POST /api/v1/admin/connections`
  - **Request:** `{ "type": "api_key"|"mcp_token", "workspace_id": "uuid", "user_id": "uuid-opcional", "name": "Integração ERP", "scopes": ["read", "ingest"], "read_only": false, "expires_at": "2027-01-01T00:00:00Z" }`
  - **Validação:** `workspace_id` obrigatório, `scopes` não vazio (valores válidos: `read`, `write`, `ingest`).
  - **201 Created:** `{ "connection": { ... }, "secret": "osk_mcp_..." }` *(exibido uma única vez)*
- `POST /api/v1/admin/connections/{type}/{id}/revoke` (e alias `DELETE /api/v1/admin/connections/{type}/{id}`)
  - **200 OK:** `{ "id", "type", "status": "revoked", "revoked_at": "..." }`

#### Módulo 5 — Gráficos de Usabilidade dos Clientes
- `GET /api/v1/admin/analytics/usability?from=2026-12-01&to=2026-12-23&workspace_id=`
  - **Validação:** se `from > to` → `400 Bad Request` (`"data inicial não pode ser posterior à data final"`). Default: últimos 30 dias.
  - **200 OK:**
```json
{
  "from": "2026-12-01",
  "to": "2026-12-23",
  "workspace_id": null,
  "summary": {
    "documents_created": 120,
    "documents_ingested": 45,
    "searches": 890,
    "rest_calls": 340,
    "mcp_calls": 210,
    "active_users": 18
  },
  "series": {
    "documents_daily": [{ "date": "2026-12-01", "created": 5, "ingested": 2 }],
    "searches_daily": [{ "date": "2026-12-01", "count": 40 }],
    "integrations_daily": [{ "date": "2026-12-01", "rest_calls": 15, "mcp_calls": 9 }],
    "active_users_daily": [{ "date": "2026-12-01", "active_users": 7 }]
  },
  "workspace_ranking": [
    {
      "workspace_id": "uuid",
      "workspace_name": "Engenharia",
      "documents_count": 420,
      "max_documents": 100,
      "searches_count": 310,
      "rest_calls": 120,
      "mcp_calls": 85
    }
  ]
}
```

#### Observabilidade (Alias e Proteção)
- `GET /api/v1/ops/overview`, `GET /api/v1/ops/dlq`, `POST /api/v1/ops/dlq/reprocess`, `GET /api/v1/services/health` e aliases `/api/v1/observability/*` — todos exigem `RequirePlatformAdmin` (`403 Forbidden` para `platform_role != 'admin'`).

### 5.3 Frontend (`web/src/presentation/admin-panel-modal.ts`)

- Seletores `data-testid` obrigatórios:
  - `admin-panel-modal`
  - `admin-tab-users`, `admin-tab-quotas`, `admin-tab-workspaces`, `admin-tab-connections`, `admin-tab-usability`
  - `admin-users-search`, `admin-users-filter-provider`, `admin-users-filter-role`, `admin-users-filter-status`
  - `admin-quota-input-{workspaceId}`, `admin-quota-save-{workspaceId}`
  - `admin-workspace-create-btn`, `admin-workspace-delete-confirm-input`
  - `admin-connection-create-btn`, `admin-connection-secret-banner`
  - `admin-usability-period-select`, `admin-usability-workspace-select`, `admin-usability-charts`
- Gráficos SVG responsivos em `admin-usability-charts` utilizando exclusivamente variáveis CSS do tema (`var(--accent)`, `var(--success)`, `var(--warning)`, `var(--danger)`, `var(--text-primary)`, `var(--text-secondary)`, `var(--border)`).

---

## 6. Casos de Borda e Tratamento de Exceções

| Cenário de Exceção | Código HTTP | Comportamento Esperado |
|---|---|---|
| Usuário comum (`platform_role='user'`) chama `/api/v1/admin/*` ou `/api/v1/ops/*` | `403 Forbidden` | Bloqueado no gateway + auditoria `outcome='negado'`, sem vazar dados |
| API Key tenta acessar `/api/v1/admin/*` ou `/api/v1/ops/*` | `403 Forbidden` | Rotas administrativas aceitam apenas sessão humana de `platform_role='admin'` |
| Tentativa de spoofing de header `X-Platform-Role: admin` | `403 Forbidden` | `StripSpoofedHeaders` remove o header antes da validação e proxy |
| Admin tenta desativar a própria conta | `400 Bad Request` | Bloqueia auto-desativação |
| Cota `<= 0` ou não numérica | `400 Bad Request` | Rejeita sem alterar banco |
| Criação/ingestão em workspace `suspended` | `403 Forbidden` | Retorna `"workspace suspenso pelo administrador"` |
| `from > to` no filtro de usabilidade | `400 Bad Request` | Rejeita consulta com mensagem clara |

---

## 7. Critérios de Aceitação & Cenários de Teste (Given-When-Then)

### Cenário 1: Segregação RBAC estrita em Observabilidade e Painel Admin
- **Dado que** um usuário comum (`platform_role="user"`, mesmo sendo `Administrador` de seu workspace pessoal) está autenticado
- **Quando** envia `GET /api/v1/ops/overview` e `GET /api/v1/admin/users` (mesmo tentando forjar `X-Platform-Role: admin`)
- **Então** ambas as requisições retornam HTTP `403 Forbidden` e um evento `outcome="negado"` é publicado na auditoria.

### Cenário 2: Desativação de usuário com invalidação imediata de sessão
- **Dado que** `cliente.gotryx` possui sessão ativa válida
- **Quando** o Administrador envia `PATCH /api/v1/admin/users/{id}/status` com `{"is_active": false}`
- **Então** todas as sessões de `cliente.gotryx` são revogadas e a próxima chamada com o cookie antigo retorna `401 Unauthorized`.

### Cenário 3: Alteração de cota dinâmica refletida na barra "Uso do Workspace" e no bloqueio 100%
- **Dado que** um workspace possui 2 documentos e cota padrão `100`
- **Quando** o Administrador altera `max_documents` para `2` via `PUT /api/v1/admin/quotas/{workspaceID}`
- **Então** `GET /api/v1/workspaces/{workspaceID}/quota` retorna `documents_limit=2`, `documents_percent=100`, `blocked_100=true`
- **E** a tentativa de criar o 3º documento é bloqueada por cota excedida preservando leitura e exclusão.

### Cenário 4: Suspensão de workspace e exclusão com confirmação segura
- **Dado que** o Administrador suspende um workspace via `PATCH /api/v1/admin/workspaces/{id}/status` (`{"status":"suspended"}`)
- **Quando** um membro tenta criar documento ou chamar REST API com API Key daquele workspace
- **Então** recebe HTTP `403 Forbidden`
- **E** ao tentar excluir via `DELETE /api/v1/admin/workspaces/{id}` com `confirm_name` divergente, recebe `400 Bad Request`.

### Cenário 5: Conexões API/MCP e Dashboard de Usabilidade em temas claro e escuro
- **Dado que** o Administrador cria um token MCP via `POST /api/v1/admin/connections`
- **Quando** revoga o token via `POST /api/v1/admin/connections/mcp_token/{id}/revoke`
- **Então** a credencial passa a status `revoked` e é rejeitada imediatamente em novas autenticações
- **E** ao abrir a aba **Usabilidade dos Clientes** e alternar entre temas claro e escuro, os 5 conjuntos analíticos são renderizados com filtros de período/workspace e contraste legível.

---

## 8. Matriz de Verificação (Quality Gate OpenSPEC)

- [x] **Rastreabilidade:** 100% dos RFs mapeados às US02–US07 do `PRD-007`.
- [x] **Conformidade Técnica:** Alinhado a `TRD-006`, `ADR-0004` e arquitetura Go/TypeScript existente.
- [x] **Segurança & Secrets:** RBAC em duas camadas (`gateway` + `management-api`), remoção de headers forjados, exibição única de segredos API/MCP, auditoria de ações administrativas e acessos `403`.
- [x] **Hermetismo:** Cobertura de testes unitários em Go (`go test ./...`) e Vitest (`pnpm test`) + verificação E2E em Docker Compose.
