# Changelog

Todas as mudanças notáveis neste projeto serão documentadas neste arquivo.

O formato é baseado em [Keep a Changelog](https://keepachangelog.com/pt-BR/1.1.0/),
e este projeto adere ao [Versionamento Semântico](https://semver.org/lang/pt-BR/).

## [1.0.3] - 2026-12-23

### Added

#### Exibição da Versão na Tela de Login (`OSK-57`)
- **Versão dinâmica no rodapé do login (`web`):** injeção da versão da aplicação em tempo de build via Vite (`web/vite.config.ts`, `web/vitest.config.ts`, `web/src/vite-env.d.ts` e `web/package.json`) e exibição discreta no rodapé da tela de autenticação (`web/src/presentation/login-view.ts` e `web/src/presentation/styles.css`), acompanhada de cobertura em testes unitários (`web/tests/unit/login-view.test.ts`).

## [1.0.2] - 2026-12-23

### Added

#### Gestão de Vínculos de Usuários por Workspace (`OSK-52`)
- **API Core (`services/core`):** novo endpoint `POST /api/v1/workspaces/{workspaceID}/members` para vinculação direta de usuários a um Workspace com definição de papel (`Administrador` ou `Membro`), somando-se às operações existentes de listagem, alteração de papel e remoção de membros.
- **API Administrativa (`services/management-api`):** novo endpoint `GET /api/v1/admin/workspaces/{workspaceID}/members` protegido por RBAC global de Administrador da plataforma para consulta consolidada dos membros vinculados a qualquer Workspace.
- **Modal Editar Workspaces (`web`):** nova seção de gestão de **Vínculos de Usuários** no modal **Editar Workspaces**, permitindo listar membros, vincular novos usuários, ajustar papéis e remover vínculos diretamente pelo menu de contexto do usuário.
- **Painel Administrativo → Workspaces (`web`):** gestão integrada de **Vínculos de Usuários** por Workspace diretamente na aba **Workspaces** do painel administrativo, facilitando o controle de acesso a partir da visão de Workspaces globais.

## [1.0.1] - 2026-12-23

### Added

#### Etapa 6 — SSO Corporativo, Governança Administrativa e Menu de Contexto (`OSK-50`, `OSK-51`, `OSK-49`)
- **SSO Conta Corporativa via LLDAP (`OSK-50`):**
  - Integração nativa de autenticação corporativa via LLDAP (`POST /auth/lldap/login`) no serviço `auth`, com busca de DN, validação de credenciais por bind LDAP e criação automática de Workspace pessoal no primeiro acesso.
  - Sincronização de governança de grupo (`LLDAP_ADMIN_GROUP`, padrão `osknow_admin`) para atribuição automática e revogação do perfil Administrador global (`platform_role`) no login corporativo.
  - Provisionamento local opcional via Docker Compose (`lldap`) e script de bootstrap `scripts/lldap-init.sh` para testes e desenvolvimento.
  - Nova aba/opção **Conta Corporativa** na tela de login do Backoffice.
- **Perfil Administrador e Governança de Plataforma (`OSK-51`):**
  - Separação estrita entre papel de Workspace e papel global de plataforma (`platform_role = admin | user`), restringindo o acesso ao painel de **Observabilidade** e às rotas administrativas (`/api/v1/admin/*`) exclusivamente a Administradores da plataforma.
  - Gestão global de **Usuários** com ativação/suspensão de contas, alteração de papel global e gestão de vínculos de Workspaces.
  - Gestão global de **Workspaces** e **Cotas Dinâmicas**, ajustando o limite padrão de documentos por Workspace para **100 documentos** (`workspaces.max_documents` sincronizado com `workspace_quotas.documents_limit`), com edição em tempo real pelo Administrador.
  - Painel de **Conexões API/MCP** para auditoria e revogação centralizada de chaves e integrações ativas.
  - **Gráficos de Usabilidade** consolidados por período e Workspace via view analítica `v_workspace_usage_daily` (documentos criados, ingeridos, buscas, chamadas REST/MCP e usuários ativos).
- **Menu de Contexto do Usuário, Perfil, Workspaces e Wiki Integrada (`OSK-49`):**
  - Novo menu de contexto no rodapé da barra lateral esquerda com ações rápidas de **Editar Usuário**, **Editar Workspaces** e **Ajuda / Wiki**, preservando o botão **Sair** sempre visível e acessível.
  - Limpeza e simplificação do cabeçalho principal do Backoffice para reduzir ruído visual.
  - Modal **Editar Usuário** conectado aos novos endpoints `GET/PATCH /auth/me` (nome, e-mail de contato, cargo, avatar e biografia até 300 caracteres).
  - Modal **Editar Workspaces** para criar, renomear, descrever e gerenciar Workspaces diretamente pelo menu do usuário.
  - Modal **Ajuda / Wiki** embutido no Backoffice com guias práticos navegáveis de uso da plataforma.

### Fixed
- **Proxy local e limite de upload no Backoffice (`web/nginx.conf`):** configurado encaminhamento reverso de `/auth/`, `/api/` e `/health` para `gateway:8080` com resolução DNS dinâmica (`127.0.0.11`) e limite `client_max_body_size 25m` para importações de arquivos maiores sem erro `413 Request Entity Too Large`.
- **Usabilidade na aba Usuários do painel Admin:** reposicionado o painel de **Vínculos de Workspaces** para o topo da aba Usuários, eliminando rolagem excessiva ao gerenciar permissões de membros.

## [1.0.0] - 2026-12-23

### Added

#### Etapa 1 — Foundation (`Core Multi-Tenant`, `Auth/SSO`, `Backoffice Inicial` e `Management API`)
- Infraestrutura base em Docker Compose com PostgreSQL (`pgvector/pgvector:pg16`), rede isolada e microsserviços Go (`gateway`, `auth`, `core`, `management-api`).
- Migrações SQL iniciais para `users`, `oauth_identities`, `sessions`, `workspaces`, `workspace_members`, `invitations`, `collections`, `notebooks`, `permissions`, `documents`, `document_versions` e `tags`.
- Autenticação local com hash seguro de senha, mensagens genéricas de erro e throttling progressivo após 5 falhas em 15 minutos.
- Fluxo SSO Google (OAuth 2.0 / OIDC) com verificação obrigatória de `email_verified = true`, criação automática de Workspace pessoal no primeiro acesso e cookies `HttpOnly + Secure + SameSite=Lax`.
- Gestão multi-tenant de Workspaces, papéis (`Administrador`, `Membro`), convites com expiração de 7 dias, permissões granulares em Coleções/Cadernos (`Leitura`, `Leitura e Edição`) e versionamento imutável (`v1`, `v2`, ...) com controle otimista (`base_version`).
- Backoffice inicial em HTML5 + TypeScript e endpoint `/health` fail-closed consolidado na `management-api`.

#### Etapa 2 — Capture (`OSKnow Clipper`, `Library`, `Importação Assíncrona`)
- Extensão **OSKnow Clipper** (Manifest V3) para Chrome e Firefox com extração limpa via Readability + Turndown, sanitização XSS e fila offline resiliente em IndexedDB.
- Armazenamento imutável de arquivos originais (`OSKnow Library`) com abstração `StorageAdapter` (Filesystem e S3-compatible).
- Mensageria assíncrona via RabbitMQ (`osknow.ingestion.jobs`) com DLX/DLQ (`osknow.ingestion.dlq`), retries configuráveis e workers Python (`ingestion-workers`) para importação de `.enex`, `.pdf`, `.docx` e `.md`.

#### Etapa 3 — Knowledge (`OSKnow Search`, `Histórico de Versões` e `Tags`)
- Serviço `search-service` (Python/FastAPI) com busca híbrida unificando PostgreSQL Full-Text Search (`tsvector`/GIN) e busca vetorial `pgvector` (HNSW) com *Reciprocal Rank Fusion* (RRF).
- Adaptador plugável `EmbeddingProvider` (provedor determinístico local ou API externa configurável).
- Gestão de tags, comparação visual de versões e restauração não destrutiva de documentos no Backoffice.

#### Etapa 4 — Agents & Integrações (`API Keys`, `MCP Server` e `OpenAPI`)
- Geração, escopo granular (`read`, `write`, `search`), expiração e revogação imediata de **API Keys** com armazenamento em hash seguro.
- Endpoints REST v1 documentados via OpenAPI/Swagger e protegidos por `gateway`.
- Servidor **MCP (`mcp-server` / FastMCP)** expondo ferramentas de busca e gestão de conhecimento para agentes externos com isolamento estrito por `tenant_id`.

#### Etapa 5 — Maturity (`Auditoria`, `Quotas`, `Rate Limit`, `Observabilidade` e `Governança MIT`)
- Serviço `audit-service` (Go + RabbitMQ + PostgreSQL) para registro assíncrono imutável de eventos e negações de `humano`, `sistema` e `agente`, com consulta filtrada e retenção configurável.
- Controle de quotas multi-tenant por Workspace (alerta em 80%, bloqueio de escrita em 100%) e rate limiting isolado na borda (`gateway`) com resposta `429 Retry-After`.
- Observabilidade consolidada na `management-api`: `/health` agregado, `/metrics` (Prometheus/OpenMetrics), tracing OpenTelemetry e inspeção/reprocessamento de filas e DLQ RabbitMQ.
- Governança Open Source sob **Licença MIT** (`LICENSE`, `README.md`, `CONTRIBUTING.md`, `SECURITY.md`, `CHANGELOG.md`) e atualização da toolchain Go para `1.26` com zero vulnerabilidades conhecidas no `govulncheck`.
