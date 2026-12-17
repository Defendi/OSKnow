# Proposal

## Why

O OSKnow ainda não possui o núcleo fundacional executável para gerenciar usuários, sessões, workspaces multi-tenant, hierarquia de cadernos, versionamento base de documentos ou visibilidade operacional dos microsserviços. Sem essa fundação segura e isolada, as etapas seguintes de captura (`etapa-2-capture`), busca (`etapa-3-knowledge`) e acesso programático (`etapa-4-agents-integracoes`) não podem operar com isolamento multi-tenant nem rastreabilidade.

## What Changes

- Introduzir autenticação local (com throttling após falhas consecutivas) e **SSO Google (OAuth 2.0 / OIDC)** com sessão em cookies `HttpOnly + Secure + SameSite=Lax` gerenciada pelo Gateway/Auth em Go.
- Introduzir suporte **Multi-Tenant** baseado em Workspaces compartilhados, com criação automática de Workspace pessoal no primeiro login, convites de membros e papéis (`Administrador`, `Membro`).
- Introduzir a hierarquia organizacional `Workspace → Coleção → Caderno → Documento` com permissões granulares (`Leitura` e `Leitura e Edição`) por Coleção e Caderno.
- Introduzir versionamento imutável sequencial (`v1`, `v2`, ...) na criação e edição de documentos com detecção de conflito concorrente.
- Introduzir o **Backoffice HTML5 + TypeScript** inicial para login e navegação/edição básica em Workspaces, Coleções, Cadernos e Documentos.
- Introduzir a **API de Gerenciamento de Microsserviços** em Go e verificação `/health` fail-closed para monitoramento consolidado dos serviços do Core.

## Capabilities

### New Capabilities

- `auth-sso`: Autenticação local, SSO Google (OAuth 2.0 / OIDC), proteção contra força bruta e gerenciamento de sessão via cookies `HttpOnly`.
- `tenant-workspaces`: Criação e gestão de Workspaces multi-tenant, Workspace pessoal padrão no primeiro acesso, convites e isolamento estrito por `tenant_id`.
- `notebooks-permissions`: Organização em Coleções e Cadernos dentro de um Workspace com herança e sobrescrita de permissões (`Leitura` e `Leitura e Edição`).
- `document-versioning`: Criação e atualização de documentos em Cadernos gerando versões sequenciais imutáveis (`v1`, `v2`, ...) com detecção de conflito.
- `backoffice-foundation`: Páginas HTML5 + TypeScript protegidas por sessão para login, seleção de Workspace e navegação/edição básica em Cadernos.
- `service-management`: API de Gerenciamento de Microsserviços agregando endpoints `/health` individuais e status consolidado (`saudável`, `degradado`, `indisponível`).

### Modified Capabilities

<!-- Nenhuma capability existente modificada nesta etapa inicial. -->

## Impact

- **Documentação de Origem:** `docs/prds/PRD-002-etapa-1-foundation.md`, `docs/trds/TRD-001-etapa-1-foundation.md`, `docs/decisions/0001-stack-microsservicos-e-backoffice.md`, `docs/decisions/0002-persistencia-mensageria-busca-e-observabilidade.md`, `docs/decisions/0003-modelo-dados-multitenant-sessao-e-licenca.md`.
- **Serviços e Componentes Alvo:** Novos módulos em Go (`gateway`, `auth`, `core`, `management-api`), frontend `web-backoffice` (HTML5 + TypeScript) e schema relacional inicial no PostgreSQL em containers Docker.
