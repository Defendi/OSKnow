# Spec Delta

## Purpose

Garantir isolamento multi-tenant estrito por Workspace, criação automática de Workspace pessoal no primeiro login, gestão de membros e convites com papéis definidos.

## ADDED Requirements

### Requirement: Isolamento estrito entre Workspaces (Multi-Tenant)
The system MUST isolate all collections, notebooks, documents, and tags by Workspace (`tenant_id`), denying any cross-tenant access.

#### Scenario: Tentativa de acesso cruzado entre Workspaces
- **WHEN** um usuário autenticado apenas no Workspace A tenta consultar recurso pertencente ao Workspace B
- **THEN** o sistema nega a operação sem vazar existência ou metadados do recurso

### Requirement: Criação automática de Workspace pessoal e gestão de administradores
The system SHALL create a private personal Workspace on the user's first login and MUST maintain at least one active Administrator per Workspace.

#### Scenario: Criação de Workspace pessoal no primeiro login
- **WHEN** um novo usuário conclui seu primeiro login (local ou SSO Google)
- **THEN** o sistema provisiona automaticamente um Workspace pessoal privado onde o usuário é Administrador

#### Scenario: Tentativa de remover último Administrador
- **WHEN** um Administrador tenta remover ou rebaixar o único Administrador ativo do Workspace
- **THEN** o sistema rejeita a operação mantendo o Administrador ativo

### Requirement: Convite de membros e revogação imediata
The system SHALL allow Administrators to invite members (with 7-day pending invitations for unregistered users) and MUST revoke access immediately upon member removal.

#### Scenario: Convite pendente para usuário ainda não cadastrado
- **WHEN** um Administrador convida um e-mail ainda não cadastrado no OSKnow
- **THEN** o sistema registra convite pendente válido por 7 dias e ativa o vínculo automaticamente no primeiro login do convidado

#### Scenario: Remoção de membro com sessão ativa
- **WHEN** um Administrador remove um membro do Workspace
- **THEN** o usuário removido perde acesso aos recursos daquele Workspace imediatamente na próxima requisição
