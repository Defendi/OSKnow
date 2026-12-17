# Spec Delta

## Purpose

Registrar de forma assíncrona e imutável todas as ações críticas e falhas de autorização de humanos, sistemas REST e clientes MCP para rastreabilidade e auditoria.

## ADDED Requirements

### Requirement: Registro assíncrono de eventos por tipo de ator
The system SHALL asynchronously record critical events (authentication, credential lifecycle, document mutations, batch imports, searches, and authorization denials) identifying actor type (`humano`, `sistema`, `agente`), masked credential prefix, Workspace, resource, and outcome.

#### Scenario: Auditoria de ações e negações nos três canais
- **WHEN** ocorrem ações ou tentativas negadas via Backoffice/Clipper, REST API e MCP Server
- **THEN** a trilha de auditoria registra cada evento com ator, recurso, resultado e sem expor segredos completos

### Requirement: Consulta filtrada e retenção configurável
The system MUST allow Workspace Administrators to filter and export audit logs by period, actor type, action, and outcome within the configured retention window.

#### Scenario: Consulta de eventos de negação por Administrador
- **WHEN** um Administrador filtra a auditoria por resultado `negado` no Backoffice
- **THEN** o sistema retorna apenas os eventos de negação do seu Workspace dentro da janela de retenção
