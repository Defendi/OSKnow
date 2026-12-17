# TRD-005: Etapa 5 — Maturity (`Auditoria`, `Quotas`, `Observabilidade`, `Escalabilidade` e `Governança Open Source`)

> **Documento de Origem:** [`docs/prds/PRD-006-etapa-5-maturity.md`](../prds/PRD-006-etapa-5-maturity.md)  
> **Baseline Global:** [`docs/trd.md`](../trd.md)  
> **Depende de:** `TRD-001`, `TRD-002`, `TRD-003` e `TRD-004`  
> **Escopo:** Trilha de auditoria unificada (atores `humano`, `sistema`, `agente`), quotas multi-tenant (armazenamento, documentos, rate limiting), observabilidade operacional consolidada na API de Gerenciamento (incluindo filas/DLQ), endurecimento de segurança, testes de carga, e governança open source sob **Licença MIT**.

---

## Stack

| Dimensão | Valor |
|---|---|
| Linguagem principal | Go (Gateway, Auditoria, Quotas/Rate Limiting, API de Gerenciamento) + Python (Instrumentação Workers/Search/MCP) + TypeScript (UI de Auditoria/Quotas no Backoffice) |
| Runtime / plataforma | Docker Compose / Containers Docker com `healthcheck` e rede isolada |
| Framework principal | Go stdlib HTTP / OpenTelemetry SDK; Python FastAPI/FastMCP + OpenTelemetry SDK; Prometheus/OpenMetrics (`/metrics`) |
| Banco de dados & Mensageria | PostgreSQL (eventos de auditoria, contadores/configuração de quotas e retenção); RabbitMQ (fila assíncrona de auditoria, métricas de fila e inspeção/reprocessamento de DLQ) |
| Ferramentas de build / pacotes | `go`, `uv`/`pip`, `pnpm`, Docker Buildx (imagens versionadas reproduzíveis) e empacotamento WebExtensions (`Chrome` + `Firefox`) |

---

## Arquitetura

### Padrão arquitetural

Arquitetura de **governança operacional transversal**:
1. **Middleware de Quotas e Rate Limiting (`gateway` em Go):** Intercepta todas as entradas (Backoffice, Clipper, REST API e MCP), aplica rate limiting isolado por Workspace e por credencial (API Key ou Token MCP), e verifica quotas de armazenamento/documentos (aviso preventivo em 80%, bloqueio de escrita em 100% preservando leitura/exclusão).
2. **Pipeline de Auditoria Unificada (Go + RabbitMQ):** Eventos críticos de autenticação, escrita, busca e negação de acesso são emitidos de forma assíncrona (não bloqueante) com identificação de ator (`humano`, `sistema`, `agente`), prefixo mascarado da credencial, Workspace, recurso e resultado, com retenção configurável (ex.: 90 dias).
3. **Observabilidade Consolidada (`management-api` em Go):** Agrega `/health`, métricas `/metrics` (Prometheus/OpenMetrics), traces OpenTelemetry configuráveis e status de filas/DLQ do RabbitMQ (incluindo operação segura de reprocessamento de mensagens em falha).

### Estrutura de pastas dominante

```text
OSKnow/
├── src/
│   ├── gateway/              # Rate limiting por Workspace/credencial e verificação de quotas (80% alerta / 100% bloqueio)
│   ├── audit-service/        # Ingestão assíncrona, consulta filtrada, exportação e retenção de trilha de auditoria
│   ├── management-api/       # Consolidação de /health, /metrics, estado de filas RabbitMQ e reprocessamento de DLQ
│   └── web-backoffice/       # Painel de auditoria, consumo de quotas e status operacional para Admins/Operadores
├── deploy/                   # Docker Compose de produção/self-hosting, configurações OTel/Prometheus de referência
├── LICENSE                   # Licença MIT canônica
├── CONTRIBUTING.md           # Guia de contribuição e fluxo de PRs
├── SECURITY.md               # Política de reporte responsável de vulnerabilidades
└── CHANGELOG.md              # Histórico de versões e release notes
```

### Módulos / camadas principais

| Módulo | Responsabilidade |
|---|---|
| `gateway` — Quotas & Rate Limit (Go) | Controle de taxa isolado por Token/API Key/Tenant (`429 Retry-After`), validação de quota de armazenamento/documentos antes de uploads/lotes |
| `audit-service` (Go + RabbitMQ) | Registro imutável e assíncrono de eventos (`100%` dos eventos críticos), consulta/exportação por Administrador e expurgo por janela de retenção |
| `management-api` (Go) | Painel/endpoints de saúde detalhada, latência, taxa de erros, profundidade de filas RabbitMQ e inspeção/reprocessamento de DLQ |
| Governança Open Source | Manutenção da Licença **MIT** em todos os módulos, auditoria de licenças de dependências de terceiros e empacotamento reproduzível de release (Docker + Clipper) |

---

## Requisitos Não-Funcionais

| Dimensão | Requisito |
|---|---|
| Performance | Auditoria assíncrona sem degradar latência de consultas REST/MCP; validação por testes de carga reproduzíveis antes do release v1.0 |
| Disponibilidade / SLA | Isolamento contra "noisy neighbor": excesso de chamadas em um Token MCP ou Workspace bloqueia apenas a origem infratora sem afetar demais tenants |
| Escalabilidade | Serviços stateless (`gateway`, `core`, `ingestion-workers`, `search-service`, `mcp-server`) validados em escala horizontal com processamento idempotente de filas |
| Segurança | **0 vulnerabilidades críticas/altas** abertas no release v1.0; endurecimento de sessões, uploads, multi-tenancy e menor privilégio MCP; auditoria nunca registra segredos completos; auditoria de licenças compatíveis com **MIT** |
| Observabilidade | Cobertura **100%** dos eventos críticos de auth, escrita e negação na auditoria; `/health`, `/metrics`, logs JSON com `correlation_id` e OpenTelemetry ponta a ponta |

---

## Dependências Externas

| Serviço / Sistema | Tipo | Constraint relevante | Dono |
|---|---|---|---|
| RabbitMQ (Management / AMQP) | Mensageria e Monitoramento | Exposição segura de métricas de filas e DLQ para a API de Gerenciamento; reprocessamento controlado | Infraestrutura |
| Coletor OpenTelemetry / Prometheus | Observabilidade (Opcional) | Endpoints `/metrics` (pull) e exportador OTel configuráveis por variáveis de ambiente para integração em stacks padrão | Operações / Self-Hosted |
| Verificadores de Licença e Segurança | Tooling CI/CD | Auditoria automatizada (`pnpm audit`, `govulncheck`, `pip-audit` e checagem de licenças compatíveis com MIT) | Engenharia |

---

## Padrões

### Testes

| Item | Valor |
|---|---|
| Framework | Go: `go test`; Python: `pytest`; TS: `Vitest`; Carga: ferramenta de load test reproduzível (ex.: `k6` / `vegeta`) |
| Comando completo | Suítes unitárias, integração, segurança e carga executadas em pipeline de release |
| Cobertura mínima | 100% dos eventos críticos auditados; 0 falhas em testes de isolamento de rate limit e idempotência horizontal |
| Estratégia | Testes de carga com múltiplas réplicas de workers consumindo RabbitMQ; simulação de queda de serviço e validação de DLQ; teste de onboarding self-hosted em ambiente limpo (`<= 15 min`) |

### Estilo de código

- **Linter:** Go: `golangci-lint`; Python: `Ruff`; TS: `Biome`
- **Formatter:** Go: `gofmt`; Python: `Ruff`; TS: `Biome`
- **Conformidade:** Verificação automática de cabeçalhos/compatibilidade de licença **MIT** em todas as dependências

### Error handling

Excesso de taxa retorna erro estruturado com cabeçalho de espera (`429` + `Retry-After`); quota em `100%` bloqueia novas gravações/uploads com mensagem explícita preservando leitura e exclusão; falhas na gravação de auditoria utilizam buffer/fila durável sem derrubar o fluxo principal, mas sinalizam alerta operacional.

### Logging

- **Formato:** JSON estruturado com `correlation_id`, `tenant_id` e `actor_type`
- **Nível padrão:** `INFO` em produção, `DEBUG` em desenvolvimento
- **Restrição de segurança:** Sanitização estrita de credenciais e payloads sensíveis tanto em logs operacionais quanto na trilha de auditoria

### Autenticação / autorização

Endpoints da API de Gerenciamento de Microsserviços (inspeção de DLQ, reprocessamento, métricas administrativas) e consulta/exportação de Auditoria são restritos exclusivamente a Operadores da plataforma / Administradores do Workspace, respectivamente.

---

## Decisões Globais (ADRs)

| # | Título | Data | Status | Link |
|---|---|---|---|---|
| 0001 | Definição da Stack em 3 Ambientes, Microsserviços em Docker e Backoffice HTML5 | 2026-12-17 | ACEITO | [0001-stack-microsservicos-e-backoffice.md](../decisions/0001-stack-microsservicos-e-backoffice.md) |
| 0002 | Persistência, Mensageria, Motor de Busca/Embeddings, Orquestração e Observabilidade | 2026-12-17 | ACEITO | [0002-persistencia-mensageria-busca-e-observabilidade.md](../decisions/0002-persistencia-mensageria-busca-e-observabilidade.md) |
| 0003 | Modelo de Dados, Multi-Tenant, Sessão, Perfis de Acesso, Versionamento e Licença | 2026-12-17 | ACEITO | [0003-modelo-dados-multitenant-sessao-e-licenca.md](../decisions/0003-modelo-dados-multitenant-sessao-e-licenca.md) |
