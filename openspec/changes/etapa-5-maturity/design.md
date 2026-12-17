# Design

## Context

Ver `proposal.md` para motivação. A Etapa 5 consolida segurança, observabilidade e governança sobre todos os serviços construídos nas Etapas 1 a 4 (`ADR-0002`, `ADR-0003`).

## Goals / Non-Goals

**Goals:**
- Garantir `100%` de cobertura de auditoria em eventos de auth, escrita e negação sem impactar latência de leitura/MCP;
- Isolar falhas e excessos de taxa por Workspace/credencial (`429 Retry-After`);
- Unificar métricas `/metrics`, `/health`, OpenTelemetry e gestão de DLQ na `management-api`;
- Entregar release v1.0 sob Licença MIT com `0` vulnerabilidades críticas/altas.

**Non-Goals:**
- Faturamento, cobrança ou planos SaaS comerciais;
- Marketplace pago de plugins ou extensões de terceiros.

## Decisions

1. **Auditoria assíncrona via RabbitMQ (`audit-service`):**
   - *Racional:* Gravar eventos de auditoria diretamente em transação síncrona degradaria a latência de buscas REST/MCP. Publicar em fila durável no RabbitMQ garante baixa latência na borda e persistência confiável no PostgreSQL.
2. **Rate limiting na borda (`gateway` em Go) com chave composta (`tenant_id` + `credential_prefix`):**
   - *Racional:* Garante isolamento contra "noisy neighbor" antes mesmo de a requisição atingir serviços Python ou o banco.

## Risks / Trade-offs

- **Crescimento acelerado da tabela de auditoria** → Mitigar com particionamento/índice por data e rotina de expurgo respeitando a retenção configurável (ex.: 90 dias).
- **Dependência de terceiros incompatível com MIT** → Mitigar integrando checagem automatizada de licenças no pipeline de release.
