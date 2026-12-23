# Tasks

## 1. Trilha de Auditoria Unificada (`audit-service`)

- [x] 1.1 Criar migração SQL para `audit_events` (ator `humano`/`sistema`/`agente`, prefixo mascarado, `tenant_id`, recurso, ação, resultado, `correlation_id`, timestamp) com política de retenção configurável.
- [x] 1.2 Implementar publicação assíncrona de eventos críticos no `gateway`, `core`, `auth` e `mcp-server` via RabbitMQ e consumidor/API de consulta e exportação no `audit-service` (Go), verificando `100%` de cobertura sem vazamento de segredos em testes de integração.

## 2. Quotas Multi-Tenant e Rate Limiting (`gateway`)

- [x] 2.1 Implementar contadores e validação de quotas de armazenamento/documentos por Workspace (alerta visual em `80%` no Backoffice e bloqueio de escrita em `100%` preservando leitura/exclusão), verificando cenários de lote a `95%` em testes de integração.
- [x] 2.2 Implementar rate limiting isolado por Workspace e por `API Key`/`Token MCP` no `gateway` retornando `429` + `Retry-After`, verificando isolamento contra rajadas em testes de integração.

## 3. Observabilidade Consolidada (`management-api` e OTel)

- [x] 3.1 Instrumentar todos os serviços Go e Python com `/metrics` (Prometheus/OpenMetrics) e exportador OpenTelemetry configurável propagando `correlation_id`, verificando coleta em runtime Docker.
- [x] 3.2 Expandir `management-api` e `web-backoffice` para exibir saúde, latência, erros, profundidade de filas RabbitMQ e inspeção/reprocessamento seguro de DLQ, verificando com simulação de falha de worker.

## 4. Endurecimento, Testes de Carga e Governança Open Source (MIT)

- [x] 4.1 Executar revisão de segurança e scans automatizados (`pnpm audit`, `govulncheck`, `pip-audit`) além de auditoria de licenças compatíveis com **MIT**, garantindo `0` vulnerabilidades críticas/altas.
- [x] 4.2 Executar testes de carga reproduzíveis validando escalabilidade horizontal idempotente dos workers e metas de latência, registrando resultados.
- [x] 4.3 Publicar `LICENSE` (MIT), `README.md` (self-hosting `<= 15 min`), `CONTRIBUTING.md`, `SECURITY.md`, `CHANGELOG.md` e validar empacotamento reproduzível das imagens Docker e extensão `Clipper` (Chrome/Firefox) em ambiente limpo.
