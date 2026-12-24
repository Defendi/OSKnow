# Índice de TRDs por Etapa — OSKnow

Este diretório contém os **Technical Requirements Documents (TRDs)** detalhados por etapa do roadmap do OSKnow, todos subordinados ao baseline técnico global definido em [`docs/trd.md`](../trd.md) e às decisões arquiteturais registradas em [`docs/decisions/`](../decisions/).

## Relação entre TRD Global e TRDs por Etapa

- **[`docs/trd.md`](../trd.md) (TRD Global):** Define a visão técnica transversal e estável de todo o projeto (stack dos 3 ambientes, arquitetura macro, requisitos não-funcionais globais, dependências compartilhadas, padrões de engenharia e índice de ADRs).
- **`docs/trds/TRD-001` a `TRD-007` (TRDs por Etapa):** Traduzem cada PRD específico (`PRD-002` a `PRD-008`) em módulos, fluxos técnicos, requisitos não-funcionais, dependências e estratégias de verificação específicos da respectiva entrega, mantendo coesão ponta a ponta.

## Catálogo de TRDs

| TRD | Etapa | PRD de Origem | Escopo Técnico Principal |
|---|---|---|---|
| [`TRD-001-etapa-1-foundation.md`](./TRD-001-etapa-1-foundation.md) | **Etapa 1 — Foundation** | [`PRD-002`](../prds/PRD-002-etapa-1-foundation.md) | Gateway, Auth/SSO Google (`HttpOnly`), Multi-Tenant (`Workspace → Coleção → Caderno → Documento`), Versionamento base, Backoffice inicial e API de Gerenciamento (`/health`) |
| [`TRD-002-etapa-2-capture.md`](./TRD-002-etapa-2-capture.md) | **Etapa 2 — Capture** | [`PRD-003`](../prds/PRD-003-etapa-2-capture.md) | Extensão `OSKnow Clipper` (Chrome/Firefox, MV3, IndexedDB, `.md`) e pipeline assíncrono de importação (`.enex`, PDF, Word, `.md`) com `StorageAdapter` (Filesystem/S3), RabbitMQ e workers Python |
| [`TRD-003-etapa-3-knowledge.md`](./TRD-003-etapa-3-knowledge.md) | **Etapa 3 — Knowledge** | [`PRD-004`](../prds/PRD-004-etapa-3-knowledge.md) | `OSKnow Library` (original/processado/anexos, relacionamentos, diff e restauração `vN+1`), `OSKnow Search` híbrido (`PostgreSQL FTS + pgvector`, RRF, `EmbeddingProvider` plugável) e Backoffice completo |
| [`TRD-004-etapa-4-agents-e-integracoes.md`](./TRD-004-etapa-4-agents-e-integracoes.md) | **Etapa 4 — Agents & Integrations** | [`PRD-005`](../prds/PRD-005-etapa-4-agents-e-integracoes.md) | Perfis separados de acesso programático (API Keys REST vs. Tokens MCP granulares por Coleção/Caderno e leitura/escrita), REST Pública e `MCP Server` (`FastMCP` com 6 ferramentas) |
| [`TRD-005-etapa-5-maturity.md`](./TRD-005-etapa-5-maturity.md) | **Etapa 5 — Maturity** | [`PRD-006`](../prds/PRD-006-etapa-5-maturity.md) | Auditoria unificada, quotas e rate limiting multi-tenant, observabilidade completa (DLQ, `/metrics`, OTel), testes de carga/segurança e governança open source sob Licença MIT |
| [`TRD-006-etapa-6-lldap-admin-e-menu-contexto.md`](./TRD-006-etapa-6-lldap-admin-e-menu-contexto.md) | **Etapa 6 — v1.1 (LLDAP, Admin & Menu de Contexto)** | [`PRD-007`](../prds/PRD-007-lldap-admin-e-menu-contexto.md) | Integração SSO LLDAP (JIT + `LLDAP_ADMIN_GROUP`), RBAC global (`platform_role`), Painel Administrativo (Usuários, Cotas, Workspaces, API/MCP, Usabilidade), Menu de Contexto, Perfil e Wiki |
| [`TRD-007-etapa-7-editor-produtividade-portabilidade-ecossistema.md`](./TRD-007-etapa-7-editor-produtividade-portabilidade-ecossistema.md) | **Etapa 7 — v1.2 (Editor, Produtividade, Portabilidade & Ecossistema)** | [`PRD-008`](../prds/PRD-008-editor-produtividade-portabilidade-ecossistema.md) | Diff visual (LCS), Templates, Toolbar/Split View sanitizado, Drag & Drop de anexos, Command Palette (`Ctrl+K`), Favoritos, Recentes, Lixeira (30d), Backlinks `[[Título]]`, Exportação (Markdown/PDF/OneNote), Share Links `/share/:token`, Webhooks (HMAC/RabbitMQ/anti-SSRF), Recaptura periódica e White-Label (`/api/v1/config/public`) |
