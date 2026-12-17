# TRD-001: Etapa 1 — Foundation (`Core Multi-Tenant`, `Auth/SSO`, `Backoffice Inicial` e `API de Gerenciamento`)

> **Documento de Origem:** [`docs/prds/PRD-002-etapa-1-foundation.md`](../prds/PRD-002-etapa-1-foundation.md)  
> **Baseline Global:** [`docs/trd.md`](../trd.md)  
> **Escopo:** Núcleo multi-tenant (`Workspace → Coleção → Caderno → Documento`), autenticação local e SSO Google com cookies `HttpOnly`, versionamento base (`v1`, `v2`, ...), navegação inicial em Cadernos no Backoffice HTML5 e fundação da API de Gerenciamento de Microsserviços.

---

## Stack

| Dimensão | Valor |
|---|---|
| Linguagem principal (Backend Core) | Go (Golang) |
| Linguagem principal (Frontend Backoffice) | HTML5 + TypeScript |
| Runtime / plataforma | Containers Docker (Go binaries + servidor web/estático HTML5) |
| Framework principal | Go stdlib HTTP / router leve (API Gateway, Auth/SSO, Core e API de Gerenciamento) |
| Banco de dados | PostgreSQL (persistência relacional multi-tenant, usuários, sessões, permissões, hierarquia e versões) |
| Ferramentas de build | Go: `go build` / `Dockerfile` multi-stage; TypeScript: `pnpm` + `Vite` (`Node.js >= 20`) |
| Gerenciador de pacotes | Go Modules (`go.mod`); `pnpm` (Frontend) |

---

## Arquitetura

### Padrão arquitetural

Arquitetura de **microsserviços em Go empacotados em containers Docker**, com **API Gateway** único para exposição ao **Backoffice HTML5**, isolamento estrito por `tenant_id` (Workspace) e camada dedicada de **API de Gerenciamento de Microsserviços** para agregação de saúde (`/health`).

### Estrutura de pastas dominante

```text
OSKnow/
├── src/
│   ├── gateway/              # API Gateway, roteamento, validação de cookies HttpOnly e contexto de Workspace
│   ├── auth/                 # Login local, fluxo OAuth 2.0 / OIDC Google, gestão de sessões e convites
│   ├── core/                 # Domínio multi-tenant: Workspaces, Coleções, Cadernos, Documentos e versões
│   ├── management-api/       # API de Gerenciamento: registro, health checks agregados e status operacional
│   └── web-backoffice/       # Páginas HTML5 + TypeScript (Login, Workspaces, Coleções, Cadernos e Documentos)
└── tests/
    ├── unit/                 # Testes unitários herméticos por serviço/módulo
    └── integration/          # Testes de isolamento multi-tenant, auth, versionamento e health checks
```

### Módulos / camadas principais

| Módulo | Responsabilidade |
|---|---|
| `gateway` (Go) | Terminação de rotas HTTP, validação de cookies `HttpOnly`, propagação de `correlation_id` e roteamento interno |
| `auth` (Go) | Cadastro, login local com throttling (5 falhas/15min), SSO Google (OAuth 2.0 / OIDC), emissão/revogação de sessão e convites (7 dias) |
| `core` (Go) | CRUD de Workspaces, membros/papéis (`Administrador`, `Membro`), Coleções, Cadernos, permissões (`Leitura`, `Leitura e Edição`) e versionamento sequencial (`v1`, `v2`, ...) com detecção de conflito |
| `management-api` (Go) | Sondagem periódica de `/health` dos microsserviços do Core e exposição do status consolidado (`saudável`, `degradado`, `indisponível`) |
| `web-backoffice` (HTML5 + TS) | Interface web semântica para autenticação, seletor de Workspace e navegação `Workspace → Coleção → Caderno → Documento` |

---

## Requisitos Não-Funcionais

| Dimensão | Requisito |
|---|---|
| Performance | Resposta consolidada da API de Gerenciamento (`/health`) em `< 2s`; detecção de serviço indisponível sem bloquear os demais serviços saudáveis |
| Disponibilidade / SLA | Fail-closed em dependências críticas (PostgreSQL indisponível → serviço reporta `indisponível` e bloqueia escritas) |
| Escalabilidade | Serviços `gateway`, `auth` e `core` stateless em containers Docker, com estado de sessão persistido no PostgreSQL |
| Segurança | Cookies `HttpOnly` + `Secure` + `SameSite=Lax`; isolamento estrito por `tenant_id` (0 vazamentos entre Workspaces); mensagens genéricas em falha de login; bloqueio progressivo após 5 falhas em 15min; proteção contra acesso direto a URLs sem permissão (403/404 sem vazar título) |
| Observabilidade | Logs JSON estruturados com `correlation_id` e sanitização de senhas/tokens/cookies; endpoint `/health` individual por serviço e agregado na API de Gerenciamento |

---

## Dependências Externas

| Serviço / Sistema | Tipo | Constraint relevante | Dono |
|---|---|---|---|
| Google Identity (OAuth 2.0 / OIDC) | Autenticação / SSO | Requer `client_id`, `client_secret` e callback URI configurados por ambiente; validar obrigatoriamente `email_verified = true` antes de criar/vincular conta | Externo (Google) |
| PostgreSQL | Banco de Dados Relacional | Fonte única de verdade transacional para multi-tenancy, permissões e versionamento; conexões via pool com timeout e health check | Infraestrutura |
| Docker Engine / Compose | Runtime e Orquestração | Todos os serviços Go, banco e proxy executam em containers isolados com `healthcheck` | Infraestrutura |

---

## Padrões

### Testes

| Item | Valor |
|---|---|
| Framework | Go: `go test`; TypeScript: `Vitest` |
| Comando completo | Go: `go test ./...`; TypeScript: `pnpm test` |
| Cobertura mínima | Cobertura integral dos fluxos de isolamento multi-tenant, permissões, versionamento e auth |
| Estratégia | Testes unitários herméticos com repositórios mockados/em memória + testes de integração contra PostgreSQL em container de teste e E2E dos fluxos de login/navegação |

### Estilo de código

- **Linter:** Go: `golangci-lint` / `go vet`; TypeScript: `Biome` (`pnpm biome check src/ tests/`)
- **Formatter:** Go: `gofmt`; TypeScript: `Biome`
- **Convenções de nomenclatura:** Go idiomático (`MixedCaps`, pacotes curtos em minúsculas); TypeScript (`camelCase` / `PascalCase`)

### Error handling

Design defensivo **fail-closed**: falhas de sessão, permissão cruzada entre Workspaces ou conflito de versão concorrente retornam erros estruturados (`401`, `403`, `404`, `409`) sem vazar existência de recursos de outros tenants ou stack traces internos.

### Logging

- **Formato:** JSON estruturado para `stdout`/`stderr`
- **Nível padrão:** `INFO` em produção, `DEBUG` em desenvolvimento
- **Restrição de segurança:** Nunca registrar senhas, cookies de sessão, códigos OAuth ou tokens em logs

### Autenticação / autorização

- Sessão do Backoffice gerenciada exclusivamente pelo Gateway/Auth em Go via cookies **`HttpOnly` + `Secure` + `SameSite=Lax`**.
- Autorização verificada em toda requisição: vínculo ativo no Workspace + papel (`Administrador`/`Membro`) + permissão efetiva na Coleção/Caderno (`Leitura` vs. `Leitura e Edição`). Remoção de membro revoga acesso na próxima requisição.

---

## Decisões Globais (ADRs)

| # | Título | Data | Status | Link |
|---|---|---|---|---|
| 0001 | Definição da Stack em 3 Ambientes, Microsserviços em Docker e Backoffice HTML5 | 2026-12-17 | ACEITO | [0001-stack-microsservicos-e-backoffice.md](../decisions/0001-stack-microsservicos-e-backoffice.md) |
| 0002 | Persistência, Mensageria, Motor de Busca/Embeddings, Orquestração e Observabilidade | 2026-12-17 | ACEITO | [0002-persistencia-mensageria-busca-e-observabilidade.md](../decisions/0002-persistencia-mensageria-busca-e-observabilidade.md) |
| 0003 | Modelo de Dados, Multi-Tenant, Sessão, Perfis de Acesso, Versionamento e Licença | 2026-12-17 | ACEITO | [0003-modelo-dados-multitenant-sessao-e-licenca.md](../decisions/0003-modelo-dados-multitenant-sessao-e-licenca.md) |
