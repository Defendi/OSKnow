# Plano de Implementação: [OSK-58] — Corrigir Listagem de Filas RabbitMQ com Vhost Dinâmico e Contrato DLQ

## 1. Metadados e Rastreabilidade
- **Jira Issue:** `OSK-58`
- **OpenSPEC Relacionado:** [`docs/specs/OSK-58-rabbitmq-vhost-dlq-contract.md`](../specs/OSK-58-rabbitmq-vhost-dlq-contract.md)
- **TRD:** [`docs/trd.md`](../trd.md)
- **Autor / Planner:** Arquiteto de Software

---

## 2. Escopo da Implementação
- **Requisitos Funcionais Cobertos:** RF-001, RF-002, RF-003, RF-004.
- **Arquivos e Módulos Afetados:**
  - `services/management-api/internal/infrastructure/rabbitmq_client.go`
  - `services/management-api/internal/infrastructure/rabbitmq_client_test.go` (novo)
  - `services/management-api/internal/application/ops_service.go`
  - `services/management-api/internal/application/ops_service_test.go` (novo)
  - `web/src/domain/models.ts`
  - `web/src/presentation/ops-modal.ts`
  - `web/tests/unit/ops.test.ts`

---

## 3. Definição de Contratos e Assinaturas Prévias (Obrigatório para TDD)

### 3.1 Go — `services/management-api/internal/infrastructure/rabbitmq_client.go`

```go
type RabbitMQClient struct {
	managementURL string
	user          string
	pass          string
	amqpURL       string
	vhost         string
	httpClient    *http.Client
}

// NewRabbitMQClient mantém assinatura pública inalterada e popula c.vhost = extractVhost(amqpURL).
func NewRabbitMQClient(managementURL, user, pass, amqpURL string) *RabbitMQClient

// extractVhost extrai o vhost da URI AMQP, retornando "/" como fallback seguro.
func extractVhost(amqpURL string) string
```

Regras de `extractVhost(amqpURL string) string`:
1. Se `strings.TrimSpace(amqpURL) == ""` -> retorna `"/"`.
2. Usar `amqp.ParseURI(strings.TrimSpace(amqpURL))` (ou `url.Parse` equivalente):
   - Se retornar erro -> retorna `"/"`.
   - Se `uri.Vhost == ""` -> retorna `"/"`.
   - Caso contrário -> retorna `uri.Vhost`.
3. Nos métodos HTTP (`ListQueues`, `PeekDLQ`, `reprocessViaHTTP`), usar `encodedVhost := url.PathEscape(c.vhost)` (com fallback `"/"` se `c.vhost == ""` em instâncias construídas via literal em testes).

### 3.2 Go — `services/management-api/internal/application/ops_service.go`

```go
if s.rabbit != nil {
	wg.Add(1)
	go func() {
		defer wg.Done()
		qList, err := s.rabbit.ListQueues(globalCtx)
		if err != nil {
			slog.Warn("ops_list_queues_failed", "error", err)
			return
		}
		if qList != nil {
			queues = qList
		}
	}()
}
```

### 3.3 TypeScript — `web/src/domain/models.ts` e `web/src/presentation/ops-modal.ts`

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
export type OpsQueueStatus = z.infer<typeof OpsQueueStatusSchema>;
```

Em `web/src/presentation/ops-modal.ts`:
- Substituir `q.dlq` por `q.is_dlq` nas linhas de renderização do badge de tipo e dos botões `Inspecionar DLQ` e `Reprocessar DLQ`.

---

## 4. Estratégia de Testes (TDD & Pirâmide de Testes)

### 4.1 Testes Unitários Go (`services/management-api`)
- **Isolamento:** `httptest.NewServer` simulando a RabbitMQ Management API e `stubRabbitOps` para `OpsService`. Zero dependência de broker externo.
- **Cenários em `rabbitmq_client_test.go`:**
  - [ ] `TestExtractVhost`: tabela cobrindo vazio, sem path, `"/"`, `"/%2F"`, `"/osknow"`, `"/prod/osknow"`, URL inválida.
  - [ ] `TestRabbitMQClient_ListQueues_CustomVhost`: verifica `r.URL.EscapedPath() == "/api/queues/osknow"` e marcação `IsDLQ`.
  - [ ] `TestRabbitMQClient_ListQueues_DefaultVhost`: verifica `r.URL.EscapedPath() == "/api/queues/%2F"`.
  - [ ] `TestRabbitMQClient_PeekDLQ_CustomVhost`: verifica `r.URL.EscapedPath() == "/api/queues/osknow/osknow.ingestion.dlq/get"`.
  - [ ] `TestRabbitMQClient_ReprocessViaHTTP_CustomVhost`: verifica chamadas em `/api/queues/osknow/osknow.ingestion.dlq/get` e `/api/exchanges/osknow/amq.default/publish`.
- **Cenários em `ops_service_test.go`:**
  - [ ] `TestOpsService_GetOverview_LogsWarnOnListQueuesError`: captura saída de `slog.Default()` via buffer handler, força erro em `ListQueues` e confirma emissão de `WARN` (`ops_list_queues_failed`) e retorno gracioso `Queues: []`.

### 4.2 Testes Unitários Frontend (`web/`)
- **Cenários em `web/tests/unit/ops.test.ts`:**
  - [ ] Atualizar payload mockado de `/api/v1/ops/overview` para usar `is_dlq: true` e validar que o badge `DLQ` e os botões `Inspecionar DLQ` / `Reprocessar DLQ` são renderizados e acionados corretamente.
  - [ ] Validar em teste de schema que `OpsQueueStatusSchema.parse` aceita `{ name: 'x.dlq', is_dlq: true }` e também fallback legado `{ name: 'x.dlq', dlq: true }`, produzindo `is_dlq: true` em ambos os casos.

---

## 5. Passos de Implementação (Step-by-Step TDD)

| Passo | Tipo | Arquivo Alvo | Descrição da Ação |
| :--- | :--- | :--- | :--- |
| **Passo 1** | Teste (RED) | `services/management-api/internal/infrastructure/rabbitmq_client_test.go` | Criar testes unitários de `extractVhost`, `ListQueues`, `PeekDLQ` e `reprocessViaHTTP` com vhost padrão e customizado. |
| **Passo 2** | Teste (RED) | `services/management-api/internal/application/ops_service_test.go` | Criar teste unitário verificando `slog.Warn` quando `ListQueues` falha em `GetOverview`. |
| **Passo 3** | Validação RED | Terminal | Executar `go test ./...` em `services/management-api` e confirmar falhas determinísticas. |
| **Passo 4** | Código (GREEN) | `services/management-api/internal/infrastructure/rabbitmq_client.go` | Adicionar `vhost`, `extractVhost` e substituir `%2F` por `url.PathEscape(c.vhost)` nos 4 endpoints HTTP. |
| **Passo 5** | Código (GREEN) | `services/management-api/internal/application/ops_service.go` | Adicionar `slog.Warn("ops_list_queues_failed", "error", err)` no tratamento de erro de `ListQueues`. |
| **Passo 6** | Teste (RED) | `web/tests/unit/ops.test.ts` | Atualizar mock para `is_dlq: true` e adicionar teste de parsing do `OpsQueueStatusSchema`. |
| **Passo 7** | Código (GREEN) | `web/src/domain/models.ts`, `web/src/presentation/ops-modal.ts` | Atualizar `OpsQueueStatusSchema` para `is_dlq` (com fallback `dlq`) e usar `q.is_dlq` em `ops-modal.ts`. |
| **Passo 8** | Validação Final | Terminal | Executar `go test ./...` em `services/management-api` e `npm test` + `npm run typecheck` em `web/`. |

---

## 6. Estratégia de Rollback e Migração
- **Migração:** Nenhuma migração de banco de dados ou nova variável de ambiente necessária (`RABBITMQ_URL` já existe no ambiente).
- **Rollback:** Reversão simples via `git revert` sem impacto em dados persistidos ou contratos públicos de API.

---

## 7. Critérios de Validação (Quality Gate)
- [ ] `go test ./...` passando 100% em `services/management-api`.
- [ ] `npm test` e verificação de tipos TypeScript passando 100% em `web/`.
- [ ] Validação em runtime: modal de Observabilidade lista corretamente filas do vhost configurado em `RABBITMQ_URL` e exibe badge `DLQ` + ações para filas `.dlq`.
