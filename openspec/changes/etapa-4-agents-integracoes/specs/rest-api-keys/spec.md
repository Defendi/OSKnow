# Spec Delta

## Purpose

Gerenciar e validar API Keys de integração vinculadas ao Tenant/Workspace para acesso seguro de sistemas externos à REST API pública.

## ADDED Requirements

### Requirement: Gestão de API Keys por Administradores do Workspace
The system SHALL allow Workspace Administrators to create, rotate, and revoke Workspace-scoped API Keys, displaying the full secret only once at creation time and storing only its cryptographic hash.

#### Scenario: Criação de API Key com exibição única
- **WHEN** um Administrador cria uma API Key com nome e escopos no Backoffice
- **THEN** o sistema exibe o segredo completo uma única vez e passa a mostrar apenas prefixo, escopos, criação e último uso

#### Scenario: Tentativa de uso após revogação ou expiração
- **WHEN** um sistema externo envia uma API Key revogada ou expirada para a REST API
- **THEN** o Gateway rejeita a requisição imediatamente com erro `401`

### Requirement: Isolamento por Tenant e separação do canal MCP
The system MUST restrict API Keys to their owning Workspace and reject any attempt to use a REST API Key to authenticate against the MCP Server.

#### Scenario: Rejeição de API Key de sistema no canal MCP
- **WHEN** um cliente tenta autenticar no MCP Server utilizando uma API Key de REST API
- **THEN** o sistema rejeita a autenticação imediatamente (fail-closed)
