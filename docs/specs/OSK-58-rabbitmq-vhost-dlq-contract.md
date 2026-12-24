---
type: openspec
version: 1.0.0
id: SPEC-OSK-58-001
jira: "OSK-58"
prd_ref: "N/A (Correção de Bug de Observabilidade)"
trd_ref: "docs/trd.md"
status: approved
author: "Arquiteto de Software"
created: 2026-12-24
updated: 2026-12-24
tags:
  - bugfix
  - observability
  - rabbitmq
  - dlq
  - management-api
  - frontend
---

# OpenSPEC: [OSK-58] — Corrigir Listagem de Filas RabbitMQ com Vhost Dinâmico e Contrato DLQ

> **Metodologia OpenSPEC**: Especificação técnica executável e hermética.  
> **Natureza da Demanda:** Correção de bug em observabilidade operacional (`management-api` + `web`).

---

## 1. Rastreabilidade & Fontes de Verdade

- **Issue do Jira:** `OSK-58`
- **TRD Global (Diretrizes e Stack):** [`docs/trd.md`](../trd.md)
- **Módulos Impactados:**
  - `services/management-api/internal/infrastructure/rabbitmq_client.go`
  - `services/management-api/internal/application/ops_service.go`
  - `services/management-api/internal/domain/ops.go`
  - `web/src/domain/models.ts`
  - `web/src/presentation/ops-modal.ts`

---

## 2. Visão Geral & Escopo

- **Problema Identificado:**
  1. Em `services/management-api/internal/infrastructure/rabbitmq_client.go`, todas as chamadas HTTP à RabbitMQ Management API (`ListQueues`, `PeekDLQ` e `reprocessViaHTTP`) fixavam o virtual host em `%2F` (vhost raiz `/`). Em ambientes nos quais `RABBITMQ_URL` utiliza um vhost dedicado (por exemplo, `amqp://user:pass@rabbitmq:5672/osknow`), a Management API consulta o vhost errado, retornando lista vazia ou `404 Not Found`.
  2. Em `services/management-api/internal/application/ops_service.go`, falhas ao invocar `s.rabbit.ListQueues(globalCtx)` eram descartadas silenciosamente sem registro de log, dificultando o diagnóstico operacional.
  3. Existia divergência de contrato JSON no indicador de fila DLQ: o backend (`domain.QueueStatus`) serializava o campo como `is_dlq`, enquanto o frontend (`OpsQueueStatusSchema` em `web/src/domain/models.ts` e `web/src/presentation/ops-modal.ts`) lia `dlq` com default `false`. Como consequência, todas as filas DLQ eram exibidas como `"Principal"` e sem os botões **Inspecionar DLQ** e **Reprocessar DLQ**.

- **Solução Técnica:**
  1. Extrair dinamicamente o vhost a partir de `amqpURL` (`RABBITMQ_URL`) no construtor `NewRabbitMQClient`, com fallback seguro para `"/"` quando `amqpURL` for vazio, inválido ou não especificar vhost.
  2. Substituir todas as ocorrências fixas de `%2F` em `ListQueues`, `PeekDLQ` e `reprocessViaHTTP` (tanto no endpoint `/api/queues/{vhost}/{queue}/get` quanto em `/api/exchanges/{vhost}/amq.default/publish`) por `url.PathEscape(c.vhost)`.
  3. Registrar log estruturado de advertência com `slog.Warn` em `OpsService.GetOverview` quando `ListQueues` retornar erro, sem expor credenciais e mantendo a degradação graciosa (`queues: []`).
  4. Alinhar o contrato JSON do indicador DLQ no frontend para o campo canônico `is_dlq` emitido pelo backend (`OpsQueueStatusSchema` e `ops-modal.ts`), mantendo compatibilidade defensiva caso algum payload legado envie `dlq`.

- **Limites de Escopo:**
  - **Dentro:** extração de vhost em `RabbitMQClient`, escape de vhost nas chamadas HTTP da Management API, log de erro em `OpsService.GetOverview`, alinhamento do contrato `is_dlq` entre `management-api` e `web`, e cobertura de testes unitários no backend e no frontend.
  - **Fora:** alteração da allowlist de DLQs (`allowedDLQTargets`), criação de novos endpoints HTTP, alteração do fluxo AMQP (`amqp.Dial(c.amqpURL)` já utiliza o vhost contido na URI).

---

## 3. Requisitos Funcionais (RF)

- **RF-001 (Extração de Vhost Dinâmico):** `NewRabbitMQClient` deve extrair o vhost de `amqpURL` segundo a especificação AMQP URI, utilizando `"/"` como fallback quando `amqpURL` estiver vazio, sem path, com path `"/"`, ou malformado.
- **RF-002 (Escape de Vhost na Management API):** `ListQueues`, `PeekDLQ` e `reprocessViaHTTP` (leitura e republicação) devem montar o segmento de vhost utilizando `url.PathEscape(c.vhost)`.
- **RF-003 (Observabilidade de Erro na Listagem de Filas):** Em `OpsService.GetOverview`, caso `s.rabbit.ListQueues(globalCtx)` retorne erro, o serviço deve registrar um log `slog.Warn` estruturado contendo o erro e retornar `queues: []` sem interromper a agregação de saúde dos microsserviços.
- **RF-004 (Alinhamento do Contrato `is_dlq`):** O frontend (`OpsQueueStatusSchema` e `buildOpsModal`) deve reconhecer o campo canônico `is_dlq` retornado por `GET /api/v1/ops/overview`, exibindo o badge `DLQ` e os botões **Inspecionar DLQ** e **Reprocessar DLQ** quando `is_dlq === true`.

---

## 4. Arquivos a Criar e Editar

### Criar
- `services/management-api/internal/infrastructure/rabbitmq_client_test.go` — testes unitários para extração de vhost e chamadas HTTP (`ListQueues`, `PeekDLQ`, `reprocessViaHTTP`) com vhost padrão e customizado.
- `services/management-api/internal/application/ops_service_test.go` — testes unitários para `OpsService.GetOverview` verificando log de erro via `slog.Warn` quando `ListQueues` falha (também utilizado pelo OSK-59 para `parsePrometheusSummary`).

### Editar
- `services/management-api/internal/infrastructure/rabbitmq_client.go` — adicionar campo `vhost string` em `RabbitMQClient`, helper `extractVhost(amqpURL string) string` e uso de `url.PathEscape(c.vhost)` em `ListQueues`, `PeekDLQ` e `reprocessViaHTTP`.
- `services/management-api/internal/application/ops_service.go` — importar `"log/slog"` e registrar `slog.Warn` quando `s.rabbit.ListQueues(globalCtx)` retornar erro.
- `web/src/domain/models.ts` — atualizar `OpsQueueStatusSchema` para suportar `is_dlq` como campo canônico (com normalização defensiva de legado `dlq` se presente).
- `web/src/presentation/ops-modal.ts` — substituir referências `q.dlq` por `q.is_dlq`.
- `web/tests/unit/ops.test.ts` — atualizar mock de fila DLQ para usar `is_dlq: true` (contrato real do backend) e validar renderização do badge `DLQ` e botões de ação.

---

## 5. Contratos Técnicos & Schemas

### 5.1 Regras de Extração de Vhost (`extractVhost`)

| Entrada (`amqpURL`) | Vhost Extraído (`c.vhost`) | Segmento Escapado (`url.PathEscape(c.vhost)`) |
|:---|:---|:---|
| `""` (vazio) | `"/"` | `%2F` |
| `"amqp://user:pass@rabbitmq:5672"` | `"/"` | `%2F` |
| `"amqp://user:pass@rabbitmq:5672/"` | `"/"` | `%2F` |
| `"amqp://user:pass@rabbitmq:5672/%2F"` | `"/"` | `%2F` |
| `"amqp://user:pass@rabbitmq:5672/osknow"` | `"osknow"` | `osknow` |
| `"amqps://user:pass@mq.local:5671/prod/osknow"` | `"prod/osknow"` | `prod%2Fosknow` |
| `"://url-invalida"` | `"/"` | `%2F` |

### 5.2 Endpoints da RabbitMQ Management API

- `ListQueues`: `GET {managementURL}/api/queues/{url.PathEscape(c.vhost)}`
- `PeekDLQ`: `POST {managementURL}/api/queues/{url.PathEscape(c.vhost)}/{url.PathEscape(queue)}/get`
- `reprocessViaHTTP` (leitura): `POST {managementURL}/api/queues/{url.PathEscape(c.vhost)}/{url.PathEscape(queue)}/get`
- `reprocessViaHTTP` (publicação): `POST {managementURL}/api/exchanges/{url.PathEscape(c.vhost)}/amq.default/publish`

### 5.3 Contrato JSON — `GET /api/v1/ops/overview` (`queues[]`)

O backend (`services/management-api/internal/domain/ops.go`) permanece como fonte de verdade sem quebra de contrato:

```json
{
  "name": "osknow.ingestion.dlq",
  "messages": 3,
  "messages_ready": 3,
  "messages_unacknowledged": 0,
  "consumers": 0,
  "is_dlq": true
}
```

No frontend (`web/src/domain/models.ts`), `OpsQueueStatusSchema` normaliza para o tipo de domínio:

```ts
export const OpsQueueStatusSchema = z
  .object({
    name: z.string(),
    messages: z.number().int().optional().default(0),
    consumers: z.number().int().optional().default(0),
    is_dlq: z.boolean().optional(),
    dlq: z.boolean().optional(),
  })
  .transform(({ is_dlq, dlq, ...rest }) => ({
    ...rest,
    is_dlq: is_dlq ?? dlq ?? false,
  }));
```

---

## 6. Casos de Borda e Tratamento de Exceções

| Cenário de Exceção | Comportamento Esperado |
|:---|:---|
| `RABBITMQ_URL` ausente ou inválida | `extractVhost` retorna `"/"`; `url.PathEscape("/")` gera `%2F` sem panic. |
| `RABBITMQ_MANAGEMENT_URL` ausente | `ListQueues`, `PeekDLQ` e `reprocessViaHTTP` retornam erro descritivo sem realizar I/O. |
| RabbitMQ Management API retorna HTTP 401/404/500 ou timeout em `GetOverview` | `OpsService.GetOverview` registra `slog.Warn("ops_list_queues_failed", "error", err)` e devolve `queues: []` mantendo o status dos 8 microsserviços. |
| Payload sem `is_dlq` (ou com campo legado `dlq`) | `OpsQueueStatusSchema` normaliza `is_dlq` para `is_dlq ?? dlq ?? false`. |
| Credenciais na `RABBITMQ_URL` | Nunca registradas em logs de erro; o log de `OpsService` registra apenas o erro sanitizado retornado pelo cliente. |

---

## 7. Critérios de Aceitação & Cenários de Teste (Given-When-Then)

### Cenário 1: Listagem de filas com vhost customizado
- **Dado que** `NewRabbitMQClient` é inicializado com `amqpURL = "amqp://osknow:secret@rabbitmq:5672/osknow"`
- **Quando** `ListQueues` é invocado
- **Então** a requisição HTTP é enviada para `GET {managementURL}/api/queues/osknow` e retorna as filas com `IsDLQ: true` para nomes terminados em `.dlq`.

### Cenário 2: Fallback para vhost raiz (`/`)
- **Dado que** `NewRabbitMQClient` é inicializado com `amqpURL = ""` ou `"amqp://osknow:secret@rabbitmq:5672/"` ou `"amqp://osknow:secret@rabbitmq:5672/%2F"`
- **Quando** `ListQueues`, `PeekDLQ` ou `reprocessViaHTTP` são invocados
- **Então** o segmento de vhost na URL HTTP é `%2F`.

### Cenário 3: PeekDLQ e reprocessViaHTTP com vhost customizado
- **Dado que** o cliente está configurado com `vhost = "osknow"` e `amqpURL = ""` (forçando fallback HTTP no reprocessamento) ou vhost extraído antes
- **Quando** `PeekDLQ` e `reprocessViaHTTP` são executados para `"osknow.ingestion.dlq"`
- **Então** as requisições atingem `/api/queues/osknow/osknow.ingestion.dlq/get` e `/api/exchanges/osknow/amq.default/publish`.

### Cenário 4: Log estruturado de falha na listagem de filas
- **Dado que** `s.rabbit.ListQueues` retorna erro de conexão ou status 500
- **Quando** `OpsService.GetOverview` é executado
- **Então** é emitido um log de nível `WARN` via `slog.Warn` e a resposta contém `Queues: []` sem falhar a coleta dos microsserviços.

### Cenário 5: Renderização de filas DLQ no modal de Observabilidade
- **Dado que** `GET /api/v1/ops/overview` retorna `{ name: "osknow.ingestion.dlq", messages: 3, consumers: 0, is_dlq: true }`
- **Quando** `buildOpsModal` renderiza a tabela de filas
- **Então** a coluna Tipo exibe o badge `DLQ` e a coluna Ações exibe os botões `Inspecionar DLQ` e `Reprocessar DLQ`.

---

## 8. Matriz de Verificação (Quality Gate OpenSPEC)

- [x] **Rastreabilidade:** 100% dos RFs mapeados ao card `OSK-58`.
- [x] **Conformidade Técnica:** Alinhado à arquitetura Go/TypeScript do projeto e ao TRD vigente.
- [x] **Segurança & Secrets:** Nenhuma credencial da `RABBITMQ_URL` é exposta em logs ou respostas HTTP.
- [x] **Hermetismo:** Testes unitários planejados com `httptest.NewServer` (Go) e `vitest` (TypeScript), zero I/O externo.
- [x] **Aprovação:** Pronto para implementação conforme plano `docs/execution/OSK-58-plan.md`.
