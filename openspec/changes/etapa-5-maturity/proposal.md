# Proposal

## Why

Ao concluir as Etapas 1 a 4, o OSKnow entrega todas as capacidades funcionais de captura, biblioteca, busca e acesso programático, mas operar em produção multi-tenant e publicar o projeto para a comunidade open source exige trilha de auditoria unificada, proteção contra abusos por quotas/rate limits, observabilidade operacional completa (incluindo filas/DLQ), endurecimento de segurança e governança formal sob Licença MIT.

## What Changes

- Introduzir **trilha de auditoria unificada assíncrona** (`audit-service` via RabbitMQ) cobrindo ações e negações de `humano`, `sistema` e `agente` sem vazar segredos.
- Introduzir **quotas multi-tenant** (alerta em 80%, bloqueio de escrita em 100%) e **rate limiting isolado** por Workspace e credencial no `gateway`.
- Expandir a **`management-api`** com observabilidade completa: `/metrics` (Prometheus/OpenMetrics), rastreio OpenTelemetry configurável e inspeção/reprocessamento de filas e DLQ no RabbitMQ.
- Formalizar endurecimento de segurança, testes de carga/escalabilidade horizontal e **governança open source sob Licença MIT** (`LICENSE`, `CONTRIBUTING.md`, `SECURITY.md`, `CHANGELOG.md`, guia self-hosted).

## Capabilities

### New Capabilities

- `audit-trail`: Registro assíncrono imutável de eventos críticos e negações por ator (`humano`, `sistema`, `agente`), consulta filtrada e retenção configurável.
- `tenant-quotas-ratelimit`: Controle de quotas de armazenamento/documentos (80% alerta / 100% bloqueio) e rate limiting isolado por Workspace e credencial (`429 Retry-After`).
- `observability-ops`: Consolidação de `/health`, `/metrics`, traces OpenTelemetry e monitoramento/reprocessamento de filas e DLQ RabbitMQ na API de Gerenciamento.
- `oss-governance-release`: Artefatos de comunidade sob Licença MIT, auditoria de licenças/segurança (`0` críticas/altas), testes de carga e empacotamento reproduzível de release.

### Modified Capabilities

<!-- Nenhuma capability arquivada em openspec/specs/ até o momento. -->

## Impact

- **Documentação de Origem:** `docs/prds/PRD-006-etapa-5-maturity.md`, `docs/trds/TRD-005-etapa-5-maturity.md`, `docs/decisions/0002` e `0003`.
- **Serviços e Componentes Alvo:** Novo `audit-service` (Go + RabbitMQ + PostgreSQL), middlewares no `gateway` (Go), expansão da `management-api` e `web-backoffice`, instrumentação OTel/Prometheus em Go e Python, e arquivos de governança na raiz do repositório.
