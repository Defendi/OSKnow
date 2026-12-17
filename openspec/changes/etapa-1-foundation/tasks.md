# Tasks

## 1. Infraestrutura Base, Banco de Dados e Docker

- [x] 1.1 Configurar `docker-compose.yml`, variáveis `.env.example` (cobertas por `.gitignore`) e containers base para PostgreSQL e serviços Go, verificando subida saudável com `docker compose up -d` e `/health` do banco.
- [x] 1.2 Criar migrações SQL iniciais no PostgreSQL para `users`, `oauth_identities`, `sessions`, `workspaces`, `workspace_members`, `invitations`, `collections`, `notebooks`, `permissions`, `documents`, `document_versions` e `tags`, verificando aplicação limpa das migrações.

## 2. Microsserviço `auth` e `gateway` (Cookies `HttpOnly` e SSO Google)

- [x] 2.1 Implementar cadastro/login local com hash seguro de senha, mensagem genérica de erro e throttling progressivo (5 falhas/15min), verificando com testes unitários em `go test`.
- [x] 2.2 Implementar fluxo OAuth 2.0 / OIDC Google exigindo `email_verified = true`, criação automática de conta/Workspace pessoal no 1º acesso e emissão/revogação de cookie `HttpOnly + Secure + SameSite=Lax`, verificando com testes unitários e mock OIDC.
- [x] 2.3 Implementar `gateway` com validação de sessão, preservação de URL de retorno no redirecionamento, propagação de `correlation_id` e isolamento de contexto `tenant_id`, verificando com testes de integração HTTP.

## 3. Microsserviço `core` (Multi-Tenant, Cadernos, Permissões e Versões)

- [x] 3.1 Implementar gestão de Workspaces, membros (`Administrador`/`Membro`), regra de último Administrador e convites de 7 dias com revogação imediata na remoção, verificando isolamento cross-tenant em testes de integração.
- [x] 3.2 Implementar CRUD de Coleções e Cadernos, bloqueio de vínculo cross-tenant, confirmação de exclusão de Coleção não vazia e resolução de permissões (`Leitura` vs. `Leitura e Edição`) com herança e sobrescrita, verificando com testes unitários e de integração.
- [x] 3.3 Implementar CRUD base de Documentos e versionamento imutável (`v1`, `v2`, ...) com validação de `base_version` (`409` em conflito), verificando preservação simultânea de `v1` e `v2` em testes de integração.

## 4. API de Gerenciamento de Microsserviços (`management-api`)

- [x] 4.1 Implementar endpoint `/health` fail-closed nos serviços `gateway`, `auth` e `core` verificando conectividade com PostgreSQL e bloqueio de escritas em falha, validando com testes unitários.
- [x] 4.2 Implementar `management-api` agregando `/health` dos serviços em paralelo com timeout individual e resposta consolidada em `< 2s`, verificando simulação de serviço indisponível em teste de integração.

## 5. Backoffice HTML5 + TypeScript (`web-backoffice`) e Validação Ponta a Ponta

- [x] 5.1 Implementar páginas HTML5 + TypeScript de Login (local + botão SSO Google), seletor de Workspace, listagem de Coleções/Cadernos e leitura/criação/edição de documentos com tratamento de estado vazio e `403`/`404`, verificando com `pnpm tsc --noEmit`, `pnpm biome check` e `pnpm test`.
- [x] 5.2 Executar validação ponta a ponta em runtime Docker cobrindo login, Workspace pessoal, permissões `Leitura` vs. `Edição`, versionamento `v1 -> v2` e resposta consolidada da `management-api`.
