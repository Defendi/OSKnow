# Plano de Implementação: [OSK-59] — Contabilizar Apenas Erros 5xx na Métrica de Saúde dos Microsserviços

## 1. Metadados e Rastreabilidade
- **Jira Issue:** `OSK-59`
- **OpenSPEC Relacionado:** [`docs/specs/OSK-59-observability-5xx-errors.md`](../specs/OSK-59-observability-5xx-errors.md)
- **TRD:** [`docs/trd.md`](../trd.md)
- **Autor / Planner:** Arquiteto de Software

---

## 2. Escopo da Implementação
- **Requisitos Funcionais Cobertos:** RF-001, RF-002, RF-003, RF-004.
- **Arquivos e Módulos Afetados:**
  - `services/shared/metrics/metrics.go`
  - `services/shared/metrics/metrics_test.go`
  - `services/management-api/internal/application/ops_service.go`
  - `services/management-api/internal/application/ops_service_test.go`
  - `services/management-api/internal/presentation/router_test.go`

---

## 3. Definição de Contratos e Assinaturas Prévias (Obrigatório para TDD)

### 3.1 `services/shared/metrics/metrics.go`

```go
// Em Registry.record:
r.requests[reqKey]++
if statusCode >= 500 {
	r.errors[reqKey]++
}
```

E em `Registry.writePrometheus`:
```go
buf.WriteString("# HELP http_errors_total Total number of HTTP server error responses (5xx).\n")
```

### 3.2 `services/management-api/internal/application/ops_service.go`

```go
// is5xxErrorMetric verifica se uma série Prometheus de http_errors_total representa erro 5xx.
// Suporta séries Go (status_class="5xx") e séries Python (status="500"/"503"/"5xx" sem status_class).
func is5xxErrorMetric(metricExpr string) bool

// extractPrometheusLabel retorna o valor de uma label específica (ex.: "status_class" ou "status")
// a partir de uma expressão Prometheus no formato metric{k1="v1",k2="v2"}.
func extractPrometheusLabel(metricExpr, labelName string) (string, bool)
```

Regras de `is5xxErrorMetric(metricExpr string) bool`:
1. Se `statusClass, ok := extractPrometheusLabel(metricExpr, "status_class"); ok`:
   - Retorna `statusClass == "5xx"`.
2. Se `status, ok := extractPrometheusLabel(metricExpr, "status"); ok`:
   - Retorna `status == "5xx" || (len(status) == 3 && status[0] == '5')`.
3. Sem `status_class` nem `status`:
   - Retorna `true`.

Em `parsePrometheusSummary`:
```go
case "http_errors_total":
	if is5xxErrorMetric(metricExpr) {
		errorsTotal += uint64(val)
	}
```

---

## 4. Estratégia de Testes (TDD & Pirâmide de Testes)

### 4.1 Testes Unitários em `services/shared/metrics/metrics_test.go`
- **Cenários a Cobrir:**
  - [ ] `TestRegistry_MetricsFormatAndErrorTracking` (atualizar ou complementar com `TestRegistry_ErrorsCountOnly5xx`):
    - Requisições `200`, `400`, `401`, `404`, `500`, `503`.
    - Confirmar presença de todas em `http_requests_total` com suas respectivas `status_class` (`2xx`, `4xx`, `5xx`).
    - Confirmar que `http_errors_total` contém **apenas** `status="500"` e `status="503"`, e **não** contém `400`, `401` ou `404`.
    - Confirmar `# HELP http_errors_total Total number of HTTP server error responses (5xx).`.

### 4.2 Testes Unitários em `services/management-api/internal/application/ops_service_test.go`
- **Cenários a Cobrir:**
  - [ ] `TestParsePrometheusSummary_OnlyCounts5xxErrors`:
    - Payload misto com séries Go (`status_class="4xx"`, `status_class="5xx"`), séries Python sem `status_class` (`status="404"`, `status="500"`, `status="503"`, `status="5xx"`), e série sem labels de status.
    - Verificar `requestsTotal`, `errorsTotal` e `avgLatencyMs`.

### 4.3 Teste de Router em `services/management-api/internal/presentation/router_test.go`
- **Cenários a Cobrir:**
  - [ ] Atualizar `TestOpsOverview_AggregatesMetricsAndQueues` incluindo `http_requests_total` `404`/`4xx` e `http_errors_total` `404`/`4xx` no mock de `/metrics`, garantindo que `ErrorsTotal` contabiliza apenas a série `5xx`.

---

## 5. Passos de Implementação (Step-by-Step TDD)

| Passo | Tipo | Arquivo Alvo | Descrição da Ação |
| :--- | :--- | :--- | :--- |
| **Passo 1** | Teste (RED) | `services/shared/metrics/metrics_test.go` | Adicionar teste garantindo que `4xx` não entra em `http_errors_total` e permanece em `http_requests_total`. |
| **Passo 2** | Teste (RED) | `services/management-api/internal/application/ops_service_test.go` | Adicionar teste de `parsePrometheusSummary` com séries `4xx` e `5xx` (Go + Python). |
| **Passo 3** | Validação RED | Terminal | Executar `go test ./...` em `services/shared` e `services/management-api` confirmando falhas esperadas. |
| **Passo 4** | Código (GREEN) | `services/shared/metrics/metrics.go` | Alterar `statusCode >= 400` para `statusCode >= 500` e atualizar `# HELP http_errors_total`. |
| **Passo 5** | Código (GREEN) | `services/management-api/internal/application/ops_service.go` | Implementar `extractPrometheusLabel`, `is5xxErrorMetric` e filtrar `http_errors_total` em `parsePrometheusSummary`. |
| **Passo 6** | Teste (GREEN) | `services/management-api/internal/presentation/router_test.go` | Atualizar `TestOpsOverview_AggregatesMetricsAndQueues` para validar exclusão de `4xx` em `errors_total`. |
| **Passo 7** | Validação Final | Terminal | Executar `go test ./...` em todos os módulos Go que dependem de `services/shared/metrics` (`shared`, `gateway`, `auth`, `core`, `management-api`, `audit-service`). |

---

## 6. Estratégia de Rollback e Migração
- **Migração:** Nenhuma migração de banco de dados. Como `services/shared/metrics` é importado por todos os microsserviços Go, o rebuild dos binários/imagens Go aplica automaticamente a correção em toda a malha.
- **Rollback:** Reversão via `git revert` e rebuild dos serviços Go.

---

## 7. Critérios de Validação (Quality Gate)
- [ ] `go test ./...` passando 100% em `services/shared`, `services/management-api` e demais serviços Go.
- [ ] Validação em runtime: provocar um `404` / `401` em um serviço Go e confirmar que o contador **Erros** no modal de Observabilidade não é incrementado, enquanto `Requisições` é incrementado.
