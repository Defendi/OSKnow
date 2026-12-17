# Spec Delta

## Purpose

Prover visibilidade operacional completa na API de Gerenciamento com métricas padronizadas, rastreio distribuído e gerenciamento de filas e DLQ do RabbitMQ.

## ADDED Requirements

### Requirement: Métricas padronizadas e estado de filas/DLQ na API de Gerenciamento
The management API SHALL aggregate `/health`, `/metrics` (Prometheus/OpenMetrics), latency, error rates, and RabbitMQ queue/DLQ status across all Go and Python microservices.

#### Scenario: Degradação de worker refletida imediatamente
- **WHEN** um worker de ingestão ou busca entra em estado degradado ou falha
- **THEN** a API de Gerenciamento sinaliza o componente afetado sem mascarar a falha no status global

### Requirement: Reprocessamento seguro de mensagens em DLQ
The management API SHALL allow platform operators to inspect and safely reprocess failed messages from the RabbitMQ Dead Letter Queue after root-cause remediation.

#### Scenario: Reprocessamento de mensagem da DLQ
- **WHEN** um operador aciona o reprocessamento de uma mensagem específica da DLQ pela API de Gerenciamento
- **THEN** a mensagem é republicada na fila de processamento mantendo idempotência e rastreabilidade
