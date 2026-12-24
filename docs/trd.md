# TRD — Technical Requirements Document

> Documento técnico global do projeto **OSKnow (Open Source Knowledge)**.
> Baseline alinhado a `docs/prds/PRD-001-visao-e-requisitos-osknow.md` e `docs/architecture/ARCH-001-arquitetura-conceitual-osknow.md`.

---

## Stack

| Dimensão | Valor |
|---|---|
| Frontend (Web / Backoffice) | HTML5 + TypeScript (Login + SSO Google OAuth 2.0 / OIDC + SSO LLDAP; visualização em Cadernos; Painel Administrativo e Wiki; Design System *Digital Binder* Claro/Escuro em `docs/design/DESIGN-SYSTEM.md` e ícones em `docs/images/`) |
| Frontend (Clipper) | TypeScript, React, Tailwind CSS, Vite, WebExtensions (Manifest V3), IndexedDB (ícones em `docs/images/icons/`) |
| Backend Core & Gerenciamento | Go (Golang) — 100% em microsserviços isolados em containers Docker |
| Backend Ingestão, Search & MCP | Python — FastAPI + FastMCP em containers Docker separados |
| Banco de dados relacional e vetorial | **PostgreSQL** com extensão **`pgvector`** (`ADR-0002`) |
| Armazenamento de arquivos (`Library`) | **Filesystem (volume Docker)** padrão com adaptador plugável para **S3 / buckets compatíveis** (`ADR-0002`) |
| Motor de busca textual / vetorial | **PostgreSQL FTS (`tsvector`/`GIN`) + `pgvector`** com ranking híbrido (RRF) e adaptador de embeddings plugável (`ADR-0002`) |
| Fila de processamento assíncrono | **RabbitMQ** (instância existente no servidor) com filas dedicadas e DLQ (`ADR-0002`) |
| Containerização e orquestração | **Docker** (`Dockerfile` por serviço) + **Docker Compose** integrado à API de Gerenciamento de Microsserviços (`ADR-0001`, `ADR-0002`) |
| Licença Open Source | **MIT** para todo o projeto (Go, Python e TypeScript) (`ADR-0003`) |
| Ferramentas de build / pacotes | TypeScript: `pnpm` + `Vite` (`Node.js >= 20`); Go: `go` toolchain; Python: `uv` / `pip` |

---

## Arquitetura

### Padrão arquitetural

Arquitetura distribuída em **3 ambientes especializados**, modelo **multi-tenant** (`Tenant/Workspace → Coleção → Cadernos → Documentos` com versionamento imutável em reimportações/recapturas), backend **100% em microsserviços empacotados em containers Docker**, camada dedicada de **API de Gerenciamento de Microsserviços** em Go e separação explícita entre captura (`Clipper`), interface humana (`Backoffice HTML5`), núcleo de plataforma (`Core` em Go) e processamento/recuperação/MCP (`Ingestion`, `Search` e `MCP Server` em Python).

### Estrutura de pastas dominante

```text
OSKnow/
├── .agents/          # Governança, regras, skills, workflows e perfis de linguagem
├── docs/             # PRDs, TRD, ADRs (docs/decisions/), arquitetura e especificações OpenSPEC
├── src/              # Código-fonte dos módulos (a ser estruturado por serviço/ambiente)
└── tests/            # Suítes de testes unitários e de integração herméticos
```

### Módulos / camadas principais

| Módulo | Responsabilidade |
|---|---|
| `OSKnow Clipper` | Captura web (DOM/Readability), anotações, cache local (IndexedDB) e envio à REST API |
| `OSKnow Web (Backoffice)` | Páginas HTML5 para login, SSO Google e navegação/leitura de documentos em Cadernos |
| `OSKnow Core (Go)` | Gateway, Auth/SSO, recepção/upload e orquestração de importações, usuários, permissões, documentos, Cadernos e versionamento |
| `API de Gerenciamento (Go)` | Orquestração, ciclo de vida, health checks, descoberta e roteamento de microsserviços |
| `OSKnow Ingestion & Search (Python)` | Parsing e ingestão de formatos externos (`.enex`, PDF, `.docx`/`.doc`, `.md`), extração de conteúdo/anexos/tags/metadados e busca textual/semântica/vetorial via FastAPI |
| `OSKnow MCP Server (Python)` | Exposição de ferramentas e recursos padronizados via FastMCP para consumidores externos |
| `OSKnow Library` | Persistência separada: metadados/conteúdo processado e índices no **PostgreSQL (`pgvector`)**; arquivos originais e anexos em **Filesystem (volume Docker)** com adaptador plugável para **S3** |

---

## Requisitos Não-Funcionais

| Dimensão | Requisito |
|---|---|
| Performance | Metas numéricas (latência p95 de leitura/busca e throughput de ingestão) a definir na especificação de cada serviço; comunicação interna Go ↔ Python otimizada via REST/HTTP e filas assíncronas |
| Disponibilidade / SLA | Health checks contínuos obrigatórios (`/health`) em todos os microsserviços via API de Gerenciamento; filas RabbitMQ com `ack`/retry/DLQ e isolamento por container |
| Escalabilidade | Microsserviços stateless escaláveis horizontalmente de forma independente em containers Docker |
| Segurança | Zero Trust para segredos (proibido commit de credenciais/tokens); design fail-closed por padrão; HTTPS obrigatório; autenticação OAuth 2.0 / OIDC (Google SSO); sanitização de entradas e menor privilégio em ferramentas MCP |
| Observabilidade | Logs estruturados em JSON (`stdout`/`stderr`) com `correlation_id` e sanitização de segredos; endpoints `/health` e `/metrics` (Prometheus/OpenMetrics) agregados pela API de Gerenciamento; suporte a OpenTelemetry |

---

## Dependências Externas

| Serviço / Sistema | Tipo | Constraint relevante | Dono |
|---|---|---|---|
| PostgreSQL + `pgvector` | Banco de Dados / Vetorial | Persistência relacional, FTS e vetores em extensão `pgvector`; manter vetores e conteúdo processado separados do arquivo original | Infraestrutura |
| RabbitMQ | Mensageria / Fila | Broker já existente no ambiente do servidor; mensagens idempotentes com `ack` explícito e Dead Letter Queue (DLQ) | Infraestrutura |
| Filesystem / S3 Adapter | Armazenamento de Objetos | Volume Docker local como padrão; interface plugável para migração/uso com S3 ou buckets compatíveis | Infraestrutura |
| Google Identity (OAuth 2.0 / OIDC) | Autenticação / SSO | Fluxo padrão OAuth 2.0 / OpenID Connect; validação estrita de tokens e isolamento de segredos de cliente | Externo (Google) |
| LLDAP (LDAP v3) | Autenticação Corporativa / RBAC | Conexão interna via porta `3890` (`composes_gotryx_net` em produção / `osknow-net` em dev); escape RFC 4514/4515, bloqueio de bind anônimo e sincronização de `LLDAP_ADMIN_GROUP` | Infraestrutura GoTryx |
| Docker Engine / Compose | Runtime e Orquestração | Todos os microsserviços Go e Python executam em containers isolados com `healthcheck` e build reproduzível | Infraestrutura |
| Clientes MCP / Aplicações REST | Consumidores externos | Acesso restrito exclusivamente via REST API ou FastMCP; acesso direto ao banco de dados é proibido | Externo |

---

## Padrões

### Testes

| Item | Valor |
|---|---|
| Framework | TypeScript: `Vitest`; Go: `go test`; Python: `pytest` |
| Comando completo | TypeScript: `pnpm test` / `pnpm test:coverage`; Go e Python: a formalizar nos respectivos perfis |
| Cobertura mínima | A definir por módulo nos Quality Gates de especificação |
| Estratégia | Testes unitários e de integração herméticos (sem dependências externas reais de rede); validação operacional em runtime Docker antes do encerramento de entregas |

### Estilo de código

- **Linter:** TypeScript: `Biome` (`pnpm biome check src/ tests/`); Go: `golangci-lint` / `go vet`; Python: `Ruff`
- **Formatter:** TypeScript: `Biome`; Go: `gofmt`; Python: `Ruff`
- **Type checking:** TypeScript: `tsc --noEmit`; Go: compilador estático; Python: type hints estritos
- **Convenções de nomenclatura:** Seguir os padrões idiomáticos de cada linguagem (`camelCase`/`PascalCase` em TS, `MixedCaps` em Go, `snake_case`/`PascalCase` em Python)

### Error handling

Design defensivo **fail-closed**: falhas de validação de entrada, autenticação ou autorização devem rejeitar a requisição imediatamente com erros estruturados e códigos HTTP/MCP adequados, sem expor stack traces internos, caminhos de sistema ou segredos.

### Logging

- **Formato:** JSON estruturado
- **Nível padrão:** `INFO` em produção, `DEBUG` em desenvolvimento
- **Restrição de segurança:** Sanitização obrigatória de tokens, chaves, senhas e headers sensíveis antes de gravar logs ou retornar respostas MCP

### Autenticação / autorização

- **Backoffice HTML5 + SSO Google:** Autenticação por credenciais ou **SSO Google (OAuth 2.0 / OIDC)** gerenciada pelo Gateway/Auth em Go utilizando **cookies `HttpOnly` + `Secure` + `SameSite=Lax`** (sem armazenamento de sessão em `localStorage`).
- **Modelo Multi-Tenant:** Workspaces compartilhados com isolamento por `tenant_id` e permissões granulares de leitura/edição por **Coleção** e **Caderno**.
- **Perfis de Acesso Programático:**
  - **Sistemas externos (REST API):** API Keys / credenciais de integração vinculadas ao `Tenant/Workspace` com escopos de API.
  - **Consumidores externos via MCP (`FastMCP`):** Tokens específicos vinculados ao Usuário/Tenant com escopos granulares por **Coleção/Caderno** e separação estrita entre leitura e escrita (menor privilégio).
- **Versionamento:** Reimportações (`.enex`, PDF, `.docx`/`.doc`, `.md`) ou recapturas pelo `Clipper` de documentos existentes no mesmo contexto criam obrigatoriamente uma nova versão, preservando o histórico completo na `OSKnow Library`.

---

## Decisões Globais (ADRs)

| # | Título | Data | Status | Link |
|---|---|---|---|---|
| 0001 | Definição da Stack em 3 Ambientes, Microsserviços em Docker e Backoffice HTML5 | 2026-12-17 | ACEITO | [0001-stack-microsservicos-e-backoffice.md](./decisions/0001-stack-microsservicos-e-backoffice.md) |
| 0002 | Persistência, Mensageria, Motor de Busca/Embeddings, Orquestração e Observabilidade | 2026-12-17 | ACEITO | [0002-persistencia-mensageria-busca-e-observabilidade.md](./decisions/0002-persistencia-mensageria-busca-e-observabilidade.md) |
| 0003 | Modelo de Dados, Multi-Tenant, Sessão, Perfis de Acesso, Versionamento e Licença | 2026-12-17 | ACEITO | [0003-modelo-dados-multitenant-sessao-e-licenca.md](./decisions/0003-modelo-dados-multitenant-sessao-e-licenca.md) |
| 0004 | SSO via LLDAP, RBAC Global de Plataforma, Cotas Dinâmicas e Telemetria de Usabilidade | 2026-12-23 | ACEITO | [0004-sso-lldap-rbac-plataforma-e-governanca.md](./decisions/0004-sso-lldap-rbac-plataforma-e-governanca.md) |
| 0005 | Editor Rico/Diff, Produtividade na Navegação, Portabilidade (OneNote/PDF/Share) e Ecossistema Open Source White-Label | 2026-12-24 | ACEITO | [0005-editor-produtividade-portabilidade-e-ecossistema-open-source.md](./decisions/0005-editor-produtividade-portabilidade-e-ecossistema-open-source.md) |

---

## TRDs por Etapa

Os requisitos técnicos específicos de cada etapa do roadmap estão detalhados em [`docs/trds/`](./trds/README.md):

| TRD | Etapa | PRD de Origem | Link |
|---|---|---|---|
| `TRD-001` | Etapa 1 — Foundation | `PRD-002` | [TRD-001-etapa-1-foundation.md](./trds/TRD-001-etapa-1-foundation.md) |
| `TRD-002` | Etapa 2 — Capture | `PRD-003` | [TRD-002-etapa-2-capture.md](./trds/TRD-002-etapa-2-capture.md) |
| `TRD-003` | Etapa 3 — Knowledge | `PRD-004` | [TRD-003-etapa-3-knowledge.md](./trds/TRD-003-etapa-3-knowledge.md) |
| `TRD-004` | Etapa 4 — Agents & Integrations | `PRD-005` | [TRD-004-etapa-4-agents-e-integracoes.md](./trds/TRD-004-etapa-4-agents-e-integracoes.md) |
| `TRD-005` | Etapa 5 — Maturity | `PRD-006` | [TRD-005-etapa-5-maturity.md](./trds/TRD-005-etapa-5-maturity.md) |
| `TRD-006` | Etapa 6 — v1.1 (LLDAP, Admin & Menu de Contexto) | `PRD-007` | [TRD-006-etapa-6-lldap-admin-e-menu-contexto.md](./trds/TRD-006-etapa-6-lldap-admin-e-menu-contexto.md) |
| `TRD-007` | Etapa 7 — v1.2 (Editor, Produtividade, Portabilidade & Ecossistema) | `PRD-008` | [TRD-007-etapa-7-editor-produtividade-portabilidade-ecossistema.md](./trds/TRD-007-etapa-7-editor-produtividade-portabilidade-ecossistema.md) |
