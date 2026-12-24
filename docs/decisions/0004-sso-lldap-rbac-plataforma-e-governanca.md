# ADR-0004 — SSO via LLDAP, RBAC Global de Plataforma, Cotas Dinâmicas e Telemetria de Usabilidade

## Metadados
- **Status:** ACEITO
- **Data:** 2026-12-23
- **Autores / Decisores:** Arquiteto de Software, Tech Lead
- **Issues do Jira:** `OSK-50`, `OSK-51`, `OSK-49`
- **Substitui:** —
- **Estende:** [`ADR-0002`](./0002-persistencia-mensageria-busca-e-observabilidade.md), [`ADR-0003`](./0003-modelo-dados-multitenant-sessao-e-licenca.md)

---

## 1. Contexto

Até a Etapa 5 (`TRD-005`), o OSKnow contava com autenticação local e Google SSO (OAuth 2.0 / OIDC), isolamento multi-tenant baseado em papéis de workspace (`workspace_members.role IN ('Administrador', 'Membro')`) e verificação de acesso operacional (`/api/v1/ops/*`) apoiada em `IsWorkspaceAdmin`. Como todo usuário que cria um workspace pessoal torna-se automaticamente `Administrador` daquele workspace, usuários comuns conseguiam acessar a tela e os endpoints de Observabilidade operacional.

Além disso, o `PRD-007` introduz três requisitos estruturais para a evolução v1.1 da plataforma:
1. Autenticação corporativa centralizada via diretório **LLDAP** da GoTryx, coexistindo com Google SSO, com provisionamento Just-In-Time (JIT) e governança exclusiva do papel global de **Administrador** pelo grupo configurado em `LLDAP_ADMIN_GROUP`.
2. Segregação estrita **RBAC global** (`platform_role`: `admin` vs `user`) no Gateway e nos serviços downstream, protegendo Observabilidade e os novos módulos do Painel Administrativo (`403 Forbidden` para não-admins).
3. Substituição do teto fixo de `10000 docs` por cota dinâmica gerenciada por workspace (`workspaces.max_documents` sincronizada com `workspace_quotas.documents_limit`), controle de status de workspace (`active`/`suspended`) e dashboard analítico de usabilidade dos clientes.

---

## 2. Declaração do Problema

Como integrar o diretório LLDAP da GoTryx com segurança (prevenindo LDAP Injection e bind anônimo), estabelecer uma fronteira intransponível entre o papel global de plataforma (`platform_role`) e o papel local de workspace (`workspace_members.role`), e disponibilizar governança centralizada de usuários, cotas, workspaces, credenciais e usabilidade sem quebrar a arquitetura de microsserviços existente?

---

## 3. Decisão

### 3.1 Integração LLDAP no `services/auth` (Protocolo LDAP v3)
- O serviço `auth` (Go) integrará diretamente com o servidor LLDAP via protocolo **LDAP v3** utilizando a biblioteca `github.com/go-ldap/ldap/v3` (Licença MIT, compatível com `ADR-0003`).
- **Topologia de rede:**
  - **Produção (GoTryx):** comunicação direta pela rede Docker externa `composes_gotryx_net` apontando para o container `lldap` na porta `3890` (`LLDAP_URL=ldap://lldap:3890`), com `LLDAP_BASE_DN=dc=gotryx,dc=com,dc=br`, `ou=people` e `ou=groups`.
  - **Desenvolvimento e testes locais:** container `lldap` (`lldap/lldap:stable`) adicionado ao `docker-compose.yml` acompanhado de script de inicialização idempotente (`scripts/lldap-init.sh`) que provisiona o grupo `osknow_admin` e duas contas de teste (um administrador membro do grupo e um usuário comum fora do grupo).
- **Fluxo de autenticação seguro (2-step bind):**
  1. Validação fail-closed de entrada: rejeitar credenciais vazias antes de abrir conexão (bloqueio estrito de bind anônimo).
  2. Bind de conta de serviço (`LLDAP_BIND_DN` + `LLDAP_BIND_PASSWORD`, obrigatória quando `LLDAP_ENABLED=true`).
  3. Busca do usuário em `ou=people,<LLDAP_BASE_DN>` com filtro `(|(uid=<escaped>)(mail=<escaped>))` aplicando obrigatoriamente **escape RFC 4515** (`ldap.EscapeFilter`).
  4. User Bind com o `DN` exato retornado e a senha informada pelo usuário.
  5. Consulta aos grupos em `ou=groups,<LLDAP_BASE_DN>` com **escape RFC 4514/4515** no DN do usuário, verificando pertencimento ao grupo configurado em `LLDAP_ADMIN_GROUP` (padrão `osknow_admin`).
- **Provisionamento JIT e sincronização contínua:**
  - No primeiro login LLDAP, cria-se a conta (`auth_provider='lldap'`, `external_id=<uid>`, `email_verified=true`) e o workspace pessoal padrão em transação atômica.
  - Em todos os logins LLDAP subsequentes, `users.platform_role` é recalculado (`admin` se membro de `LLDAP_ADMIN_GROUP`, `user` caso contrário).
  - Contas com `users.is_active = false` têm o login rejeitado com `403 Forbidden` independentemente do provedor (LLDAP, Google ou Local).
  - Contas autenticadas via Google SSO ou Local nunca recebem `platform_role = 'admin'` por auto-promoção ou endpoint administrativo.

### 3.2 Segregação Estrita RBAC Global (`platform_role`)
- Introduz-se a coluna `users.platform_role TEXT NOT NULL DEFAULT 'user' CHECK (platform_role IN ('admin', 'user'))`.
- **Propagação confiável de identidade:**
  - `GET /auth/me` passa a retornar `user.platform_role` e `user.auth_provider`.
  - O `gateway` inclui `X-Platform-Role` e `X-User-Is-Admin` na lista `spoofedIdentityHeaders` (removidos de qualquer requisição externa antes do proxy) e os injeta a partir da sessão validada.
  - **Middleware `RequirePlatformAdmin` no `gateway`:** protege obrigatoriamente todas as rotas `/api/v1/admin/*`, `/api/v1/ops/*`, `/api/v1/observability/*` e `/api/v1/services/health`. Exige sessão humana (bloqueia API Keys), retorna `403 Forbidden` para `platform_role != 'admin'` e publica evento `outcome='negado'` na trilha de auditoria.
  - **Defesa em profundidade no `management-api`:** `PostgresAdminChecker` passa a validar `SELECT (platform_role = 'admin' AND is_active = true) FROM users WHERE id = $1`, substituindo a consulta anterior em `workspace_members`.

### 3.3 Modelo de Dados e Sincronização de Cotas (`migrations/0008_lldap_admin_governance.sql`)
- `users`: adição idempotente das colunas `auth_provider`, `external_id`, `platform_role`, `avatar_url`, `contact_email`, `job_title`, `bio` (máx. 300 caracteres) e `last_login_at`, além de índice único parcial em `(auth_provider, external_id)`.
- `workspaces`: adição idempotente das colunas `max_documents` (`INTEGER NOT NULL DEFAULT 100 CHECK (max_documents > 0)`), `status` (`TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended'))`) e `description` (`TEXT NOT NULL DEFAULT ''`).
- `workspaces.max_documents` e `workspace_quotas.documents_limit` são mantidos sincronizados atomicamente pela camada de repositório, garantindo retrocompatibilidade com os serviços existentes enquanto expõem a cota diretamente na entidade de workspace.
- Workspaces com `status = 'suspended'` bloqueiam operações de escrita, criação, ingestão e consumo via API Key / MCP Token com `403 Forbidden`.

### 3.4 Telemetria e Usabilidade dos Clientes
- O dashboard analítico de usabilidade (`GET /api/v1/admin/analytics/usability`) agrega séries temporais diárias e ranking por workspace diretamente no PostgreSQL por meio de queries indexadas e view auxiliar (`v_workspace_usage_daily`) sobre `documents`, `audit_events` e `sessions`, sem introduzir banco OLAP adicional nesta fase.
- No Backoffice (`web/`), os gráficos são renderizados em **SVG nativo responsivo** usando exclusivamente variáveis CSS semânticas do Design System (*Digital Binder*), garantindo contraste perfeito nos temas claro e escuro sem dependências pesadas adicionais.

---

## 4. Alternativas Consideradas

### Alternativa A: Usar GraphQL do LLDAP em vez de LDAP v3 para autenticação
- **Prós:** API HTTP/JSON familiar.
- **Contras:** A API GraphQL do LLDAP é voltada à console administrativa (porta `17170`), não é um protocolo padrão de diretório e não suporta bind LDAP nativo com a mesma estabilidade de contrato que a porta `3890` exposta na rede `composes_gotryx_net`.
- **Razão da rejeição:** LDAP v3 na porta `3890` é o contrato estável e oficial do LLDAP da GoTryx; a API GraphQL fica restrita ao script de bootstrap local (`scripts/lldap-init.sh`).

### Alternativa B: Reaproveitar `workspace_members.role = 'Administrador'` para liberar Observabilidade
- **Prós:** Sem alteração de schema.
- **Contras:** Qualquer cliente comum é administrador do seu próprio workspace pessoal, quebrando o requisito de segregação RBAC e expondo métricas de infraestrutura a usuários não administrativos.
- **Razão da rejeição:** Incompatível com os requisitos de segurança do `PRD-007`.

### Alternativa C: Adicionar biblioteca externa de gráficos (Chart.js / ECharts) no Backoffice
- **Prós:** Recursos prontos de gráficos complexos.
- **Contras:** Aumenta o bundle do Backoffice HTML5/TypeScript (atualmente minimalista, com apenas `zod` em runtime) e exige mapeamento manual de cores de canvas em alternâncias dinâmicas de tema claro/escuro.
- **Razão da rejeição:** Gráficos SVG nativos consomem `var(--accent)`, `var(--text-primary)` e `var(--border)` diretamente do CSS, adaptando-se instantaneamente ao tema claro/escuro com zero overhead de bundle.

---

## 5. Consequências

### Impactos Positivos
- **Governança centralizada de identidade:** O papel `admin` é 100% derivado do diretório LLDAP, eliminando riscos de escalação local de privilégios.
- **Segregação RBAC em duas camadas:** Proteção no `gateway` (fail-closed + auditoria de `403`) e verificação direta no `management-api` contra PostgreSQL.
- **Paridade local ↔ produção:** O container `lldap` no `docker-compose.yml` permite testar promoção/rebaixamento de grupos, JIT e bloqueios de conta em runtime real antes do deploy.

### Impactos Negativos e Custos
- **Dependência de rede interna para login LLDAP:** Se o container `lldap` ficar indisponível, novos logins LLDAP retornam `503 Service Unavailable`; logins via Google SSO e sessões válidas existentes continuam operando normalmente.
- **Alteração de senha em contas SSO:** Usuários autenticados via LLDAP ou Google não podem alterar senha no OSKnow, exigindo comunicação clara na interface de perfil.

---

## 6. Referências e Links
- PRD de Origem: `docs/prds/PRD-007-lldap-admin-e-menu-contexto.md`
- TRD Global: `docs/trd.md`
- TRD da Etapa 6: `docs/trds/TRD-006-etapa-6-lldap-admin-e-menu-contexto.md`
- Especificações OpenSPEC: `docs/specs/OSK-50-lldap-sso.md`, `docs/specs/OSK-51-admin-profile-and-governance.md`, `docs/specs/OSK-49-user-context-menu-and-wiki.md`
