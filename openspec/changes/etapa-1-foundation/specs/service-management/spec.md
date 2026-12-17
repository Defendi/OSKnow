# Spec Delta

## Purpose

Prover uma API de Gerenciamento de Microsserviços que monitore a saúde individual dos serviços do Core e exponha o status consolidado em runtime.

## ADDED Requirements

### Requirement: Verificação individual de saúde fail-closed nos microsserviços
Each Core microservice SHALL expose a `/health` endpoint reporting `saudável`, `degradado`, or `indisponível` along with critical dependency status, failing closed on write traffic when critical dependencies are down.

#### Scenario: Dependência crítica indisponível
- **WHEN** o PostgreSQL está inacessível para um microsserviço do Core
- **THEN** o endpoint `/health` do serviço reporta estado `indisponível` e operações de escrita são rejeitadas

### Requirement: Agregação consolidada na API de Gerenciamento
The management API SHALL poll all registered Core microservices and return a consolidated ecosystem health report in under 2 seconds without failing when one service times out.

#### Scenario: Um microsserviço não responde ao health check
- **WHEN** um dos microsserviços do Core deixa de responder dentro da janela de tolerância
- **THEN** a API de Gerenciamento marca apenas aquele serviço como `indisponível` e retorna o status dos demais serviços saudáveis em menos de 2 segundos
