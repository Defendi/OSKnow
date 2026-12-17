# Spec Delta

## Purpose

Proteger a disponibilidade multi-tenant aplicando quotas de armazenamento/documentos e rate limiting isolado por Workspace e credencial programática.

## ADDED Requirements

### Requirement: Quotas de armazenamento e documentos com alerta preventivo
The system SHALL enforce per-Workspace storage and document quotas, displaying a warning at 80% usage and blocking new writes/uploads at 100% while preserving read and delete operations.

#### Scenario: Bloqueio de escrita ao atingir 100% da quota
- **WHEN** um Workspace atinge 100% da quota de armazenamento e tenta enviar novo upload ou captura
- **THEN** o sistema rejeita a escrita informando quota excedida, mantendo leitura e exclusão funcionais

### Requirement: Rate limiting isolado por Workspace e credencial
The gateway MUST enforce isolated rate limits per Workspace and per API Key or MCP Token, returning `429` with `Retry-After` only to the exceeding caller without impacting other tenants.

#### Scenario: Rajada excessiva em um Token MCP isolado
- **WHEN** um Token MCP excede o limite de requisições por segundo
- **THEN** o Gateway retorna `429` com `Retry-After` para aquele token enquanto outros usuários e Workspaces operam normalmente
