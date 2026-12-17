# Spec Delta

## Purpose

Fornecer Tokens MCP vinculados ao Usuário e Workspace com escopos granulares por Coleção/Caderno, perfil somente leitura por padrão e interseção dinâmica de permissões.

## ADDED Requirements

### Requirement: Emissão e perfil somente leitura padrão de Tokens MCP
The system SHALL allow users and Administrators to issue MCP tokens bound to `(User, Workspace)` with explicit Collection/Notebook scopes, defaulting to `somente leitura` and rejecting write operations unless explicitly enabled.

#### Scenario: Bloqueio de operação de escrita em token somente leitura
- **WHEN** um cliente autenticado com token MCP `somente leitura` tenta executar operação de escrita
- **THEN** o sistema bloqueia a operação com erro de autorização insuficiente

### Requirement: Interseção dinâmica com permissões do usuário
The system MUST compute effective MCP token authorization as the live intersection of the token's declared scopes and the owning user's current Collection/Notebook permissions.

#### Scenario: Perda de permissão do usuário revoga alcance do token
- **WHEN** um usuário perde acesso a um Caderno após ter emitido um token MCP que incluía aquele Caderno
- **THEN** chamadas subsequentes com aquele token perdem imediatamente o acesso ao Caderno restrito

#### Scenario: Token restrito a um Caderno específico
- **WHEN** um token MCP é emitido apenas para o Caderno X e busca ou tenta ler o Caderno Y do mesmo Workspace
- **THEN** a busca retorna apenas itens do Caderno X e o acesso direto ao Caderno Y é negado
