---
type: openspec
version: 1.0.0
id: SPEC-OSK-59-001
jira: "OSK-59"
prd_ref: "N/A (Correção de Bug de Observabilidade)"
trd_ref: "docs/trd.md"
status: approved
author: "Arquiteto de Software"
created: 2026-12-24
updated: 2026-12-24
tags:
  - bugfix
  - observability
  - prometheus
  - metrics
  - shared
  - management-api
---

# OpenSPEC: [OSK-59] — Contabilizar Apenas Erros 5xx na Métrica de Saúde dos Microsserviços

> **Metodologia OpenSPEC**: Especificação técnica executável e hermética.  
> **Natureza da Demanda:** Correção de bug de observabilidade em `services/shared/metrics` e `services/management-api`.

---

## 1. Rastreabilidade & Fontes de Verdade

- **Issue do Jira:** `OSK-59`
- **TRD Global (Diretrizes e Stack):** [`docs/trd.md`](../trd.md)
- **Módulos Impactados:**
  - `services/shared/metrics/metrics.go`
  - `services/shared/metrics/metrics_test.go`
  - `services/management-api/internal/application/ops_service.go`
  - `services/management-api/internal/presentation/router_test.go`

---

## 2. Visão Geral & Escopo

- **Problema Identificado:**
  1. Os serviços Python (`search-service`, `ingestion-workers`, `mcp-server`) já incrementam `http_errors_total` apenas quando `status_code >= 500`, expondo séries com a label `status="<código>"` (sem `status_class`).
  2. Os serviços Go (`gateway`, `auth`, `core`, `management-api`, `audit-service`), que compartilham `services/shared/metrics/metrics.go`, incrementavam `http_errors_total` para `statusCode >= 400`. Com isso, respostas normais de controle de fluxo/cliente (`400`, `401`, `403`, `404`, `409`, `422`) inflavam falsamente o contador **Erros** e a taxa `error_rate` no painel de **Saúde dos Microsserviços**.
  3. Em `services/management-api/internal/application/ops_service.go`, a função `parsePrometheusSummary` somava indiscriminadamente todas as séries de `http_errors_total`, sem filtrar apenas a classe `5xx`.

- **Solução Técnica:**
  1. Padronizar `services/shared/metrics/metrics.go` para incrementar `r.errors[reqKey]` somente quando `statusCode >= 500` e atualizar o comentário `# HELP http_errors_total` para refletir erros de servidor (`5xx`).
  2. Preservar `http_requests_total` contabilizando todas as classes de resposta (`2xx`, `3xx`, `4xx`, `5xx`), mantendo a visibilidade de respostas `4xx` para auditoria/diagnóstico.
  3. Tornar `parsePrometheusSummary` em `services/management-api/internal/application/ops_service.go` defensivo, somando em `errorsTotal` apenas séries `http_errors_total` correspondentes a erros `5xx`, preservando total compatibilidade tanto com o formato Go (`status="500",status_class="5xx"`) quanto com o formato Python (`status="500"` ou `status="5xx"` sem `status_class`).

- **Limites de Escopo:**
  - **Dentro:** ajuste de `record()` e `# HELP` em `services/shared/metrics/metrics.go`, filtro 5xx em `parsePrometheusSummary` em `ops_service.go`, e testes unitários em `metrics_test.go`, `ops_service_test.go` e `router_test.go`.
  - **Fora:** alterações nos serviços Python (que já seguem `status_code >= 500`), mudanças no layout visual do modal de Observabilidade ou criação de novas métricas Prometheus.

---

## 3. Requisitos Funcionais (RF)

- **RF-001 (Padronização Go — `http_errors_total` apenas para 5xx):** Em `services/shared/metrics/metrics.go`, `Registry.record` deve incrementar `r.errors[reqKey]` exclusivamente quando `statusCode >= 500`. Respostas `4xx` (`400`, `401`, `403`, `404`, `409`, `422`, etc.) não devem incrementar `http_errors_total`.
- **RF-002 (Preservação de `http_requests_total`):** `Registry.record` deve continuar contabilizando todas as requisições (`2xx`, `3xx`, `4xx`, `5xx`) em `http_requests_total` com labels `service`, `method`, `route`, `status` e `status_class`.
- **RF-003 (Filtro 5xx em `parsePrometheusSummary`):** Ao agregar métricas de `/metrics` de qualquer microsserviço, `parsePrometheusSummary` deve somar apenas séries `http_errors_total` pertencentes à classe `5xx`, descartando séries `4xx` (como `status_class="4xx"` ou `status="404"`).
- **RF-004 (Compatibilidade Go + Python):** O filtro de `parsePrometheusSummary` deve aceitar:
  - séries Go com `status_class="5xx"` (ex.: `http_errors_total{service="core",method="POST",route="/api/v1/workspaces",status="500",status_class="5xx"} 2`);
  - séries Python sem `status_class` que possuam `status="5xx"` ou código numérico `5xx` (ex.: `http_errors_total{method="GET",path="/search",status="503"} 1`, `http_errors_total{status="5xx"} 3`).

---

## 4. Arquivos a Criar e Editar

### Editar
- `services/shared/metrics/metrics.go` — alterar condição de `if statusCode >= 400` para `if statusCode >= 500` e atualizar `# HELP http_errors_total`.
- `services/shared/metrics/metrics_test.go` — ampliar testes para garantir que respostas `4xx` (ex.: `400`, `401`, `404`) aparecem em `http_requests_total` com `status_class="4xx"` mas **não** aparecem em `http_errors_total`, enquanto `500`/`503` incrementam ambos.
- `services/management-api/internal/application/ops_service.go` — adicionar helper `is5xxErrorMetric(metricExpr string) bool` e aplicá-lo no `case "http_errors_total":` dentro de `parsePrometheusSummary`.
- `services/management-api/internal/application/ops_service_test.go` — adicionar testes unitários dedicados para `parsePrometheusSummary` cobrindo séries Go (`4xx` + `5xx`), séries Python (`status="500"`, `status="503"`, `status="5xx"`, `status="404"` sem `status_class`) e cálculo de `avgLatencyMs`.
- `services/management-api/internal/presentation/router_test.go` — incluir série `http_errors_total` com `status_class="4xx"` no fixture de `TestOpsOverview_AggregatesMetricsAndQueues` para assegurar que apenas erros `5xx` são contabilizados em `overview.Services[0].ErrorsTotal`.

---

## 5. Contratos Técnicos & Schemas

### 5.1 Formato Prometheus Emitido pelos Serviços Go (`services/shared/metrics`)

- `http_requests_total`:
  ```text
  # HELP http_requests_total Total number of HTTP requests.
  # TYPE http_requests_total counter
  http_requests_total{service="core",method="GET",route="/api/v1/workspaces/:id",status="404",status_class="4xx"} 3
  http_requests_total{service="core",method="POST",route="/api/v1/workspaces",status="500",status_class="5xx"} 1
  ```
- `http_errors_total`:
  ```text
  # HELP http_errors_total Total number of HTTP server error responses (5xx).
  # TYPE http_errors_total counter
  http_errors_total{service="core",method="POST",route="/api/v1/workspaces",status="500",status_class="5xx"} 1
  ```

### 5.2 Regra de Filtragem em `parsePrometheusSummary`

Para uma expressão de métrica `http_errors_total{...}`:
1. Extrair os labels dentro de `{...}` (ou `""` se não houver chaves).
2. Se existir a label `status_class`:
   - Contabilizar **somente** se `status_class == "5xx"`.
3. Caso contrário, se existir a label `status`:
   - Contabilizar **somente** se `status == "5xx"` ou (`len(status) == 3 && status[0] == '5'`, ex.: `"500"`, `"502"`, `"503"`, `"504"`).
4. Caso não existam nem `status_class` nem `status`:
   - Contabilizar como fallback compatível para séries sem labels de status.

---

## 6. Casos de Borda e Tratamento de Exceções

| Cenário | Comportamento Esperado |
|:---|:---|
| Serviço Go retorna `400`, `401`, `403`, `404`, `409`, `422` | Incrementa `http_requests_total` (`status_class="4xx"`), **não** incrementa `http_errors_total`. |
| Serviço Go retorna `500`, `502`, `503`, `504` | Incrementa `http_requests_total` (`status_class="5xx"`) **e** `http_errors_total` (`status_class="5xx"`). |
| Serviço Python emite `http_errors_total{method="GET",path="/search",status="503"} 2` | Contabilizado em `errorsTotal` (+2). |
| Serviço Python emite `http_errors_total{status="5xx"} 4` | Contabilizado em `errorsTotal` (+4). |
| Serviço legado emite `http_errors_total{service="core",status="404",status_class="4xx"} 10` | Ignorado por `parsePrometheusSummary` (+0 em `errorsTotal`). |
| Serviço com `requestsTotal == 0` | `ErrorRate` permanece `0.0` (sem divisão por zero). |
| Label com valor contendo vírgula ou espaços | Parser de labels respeita delimitadores de aspas (`key="value"`). |

---

## 7. Critérios de Aceitação & Cenários de Teste (Given-When-Then)

### Cenário 1: Middleware Go não contabiliza 4xx em `http_errors_total`
- **Dado que** um handler instrumentado por `metrics.NewRegistry("core")` responde `200`, `401`, `404` e `500`
- **Quando** `/metrics` é consultado
- **Então** `http_requests_total` contém as 4 séries (`200`/`2xx`, `401`/`4xx`, `404`/`4xx`, `500`/`5xx`) e `http_errors_total` contém **apenas** a série `status="500",status_class="5xx"`.

### Cenário 2: `parsePrometheusSummary` ignora 4xx e soma 5xx de serviços Go e Python
- **Dado que** o payload Prometheus contém séries `http_errors_total` com `status_class="4xx"`, `status="404"`, `status_class="5xx"`, `status="503"` (sem `status_class`) e `status="5xx"` (sem `status_class`)
- **Quando** `parsePrometheusSummary` processa o payload
- **Então** `errorsTotal` equivale exatamente à soma das séries `5xx` e nenhuma série `4xx` é somada.

### Cenário 3: Endpoint `GET /api/v1/ops/overview` reflete apenas erros 5xx
- **Dado que** um serviço monitorado expõe `10` requisições `200`, `5` requisições `404` (com eventual série `http_errors_total` `4xx`) e `2` erros `500`
- **Quando** um administrador chama `GET /api/v1/ops/overview`
- **Então** `services[0].requests_total == 15`, `services[0].errors_total == 2` e `services[0].error_rate == 2/15`.

---

## 8. Matriz de Verificação (Quality Gate OpenSPEC)

- [x] **Rastreabilidade:** 100% dos RFs mapeados ao card `OSK-59`.
- [x] **Conformidade Técnica:** Alinhamento total entre serviços Go (`services/shared/metrics`) e Python.
- [x] **Segurança & Secrets:** Nenhuma label de alta cardinalidade ou dado sensível introduzido.
- [x] **Hermetismo:** Testes unitários 100% em memória com `httptest`, zero dependência externa.
- [x] **Aprovação:** Pronto para implementação conforme plano `docs/execution/OSK-59-plan.md`.
