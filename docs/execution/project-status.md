# Estado do Projeto — OSKnow

- **Fase Atual:** Planejamento & Especificação Concluídos (`PRD-001..006` prontos, `TRD-001..005`, `ADR-0001..0003`, OpenSPEC `etapa-1`..`etapa-5` e Jira `OSK-1`..`OSK-48`)
- **Próxima Fase:** Etapa 1 — Execução Autônoma (`OSK-7` / `[E1-T01]` em diante)
- **Jira:** Projeto `OSK` (`https://mygotryx.atlassian.net/jira/software/projects/OSK/boards/74`)
- **Licença:** MIT (`ADR-0003`)
- **Stack e Infraestrutura Definidas (`ADR-0001`, `ADR-0002`, `ADR-0003`):**
  - **Frontend (`Backoffice` e `Clipper`):** HTML5 + TypeScript (React, Tailwind CSS, Vite, Manifest V3, IndexedDB)
  - **Backend Core, Gateway, Auth/SSO e API de Gerenciamento de Microsserviços:** Go (Golang) em containers Docker; sessão web via cookies `HttpOnly` + `Secure` + `SameSite=Lax`
  - **Backend de Ingestão/Processamento, Search e MCP Server:** Python (`FastAPI` + `FastMCP`) em containers Docker
  - **Persistência e Busca:** PostgreSQL + `pgvector` (relacional, FTS e vetorial); Filesystem (volume Docker) com adaptador plugável para S3 (`OSKnow Library`)
  - **Mensageria Assíncrona:** RabbitMQ (instância existente no servidor)
  - **Modelo de Dados & Acesso:** Multi-tenant (`Tenant/Workspace → Coleção → Cadernos → Documentos`), versionamento imutável em reimportações/recapturas, API Keys de Tenant (REST) e tokens granulares Usuário/Tenant por Coleção/Caderno (MCP)
  - **Orquestração e Observabilidade:** Docker Compose, `/health`, `/metrics`, logs JSON estruturados com `correlation_id` e suporte a OpenTelemetry
- **GitHub:** `Defendi/OSKnow` (`git@github.com:Defendi/OSKnow.git`)

## Marcos Concluídos
1. Etapa 0 — Harness concluída (`PRD-001`, `ARCH-001` inicial, governança e quality gates).
2. `ADR-0001`: Stack em 3 ambientes, microsserviços 100% em Docker, API de gerenciamento de microsserviços, Backoffice HTML5 com SSO Google e Cadernos, e fluxo de importação de documentos (`.enex`, PDF, `.docx`/`.doc`, `.md`).
3. `ADR-0002`: Persistência (`PostgreSQL` + `pgvector` + Filesystem/S3 plugável), Mensageria (`RabbitMQ`), Busca Híbrida e Embeddings plugáveis, Orquestração (`Docker Compose`) e Observabilidade (`/health`, `/metrics`, JSON logs, OpenTelemetry).
4. `ADR-0003`: Modelo de dados (`Tenant/Workspace → Coleção → Cadernos → Documentos`), versionamento em reimportações/recapturas, acesso Multi-tenant, perfis distintos REST vs. MCP, sessão em cookies `HttpOnly` e licença **MIT**.

5. PRDs por etapa (`PRD-002` a `PRD-006`) e TRDs por etapa (`TRD-001` a `TRD-005`) formalizados.
6. Changes OpenSPEC (`etapa-1-foundation` a `etapa-5-maturity`) geradas e validadas (`openspec validate --strict`).
7. Árvore Jira `OSK` criada e encadeada (`OSK-1` História, `OSK-2`..`OSK-6` Épicos, `OSK-7`..`OSK-48` Tarefas).
8. Harness atualizado para stack poliglota (`TypeScript` + `Go` + `Python`), mapeamento de status `OSK` e repositório `Defendi/OSKnow`.
9. Design System *Digital Binder* (Claro/Escuro) formalizado em `docs/design/DESIGN-SYSTEM.md`, pacote oficial de ícones em `docs/images/` e 11 boards desenhados no Penpot.

## Próximos Passos Recomendados
1. Iniciar a esteira autônoma de desenvolvimento pela tarefa **`OSK-7`** (`[E1-T01]` — Docker Compose + PostgreSQL + containers Go).
