# Spec Delta

## Purpose

Organizar o conhecimento em Coleções e Cadernos dentro de cada Workspace com controle granular de permissões de leitura e edição por herança ou sobrescrita.

## ADDED Requirements

### Requirement: Hierarquia Coleção e Caderno dentro do Workspace
The system SHALL organize Notebooks inside Collections within a single Workspace, preventing cross-Workspace linking and requiring confirmation before deleting non-empty Collections.

#### Scenario: Bloqueio de vínculo entre Workspaces distintos
- **WHEN** uma requisição tenta vincular um Caderno a uma Coleção de outro Workspace
- **THEN** o sistema bloqueia a operação e registra violação de fronteira multi-tenant

#### Scenario: Exclusão de Coleção com Cadernos ativos
- **WHEN** um usuário solicita exclusão de uma Coleção que ainda contém Cadernos ativos sem confirmação explícita
- **THEN** o sistema impede a exclusão até confirmação ou movimentação prévia dos Cadernos

### Requirement: Permissões granulares de Leitura e Edição
The system MUST enforce granular permissions (`Leitura` or `Leitura e Edição`) at Collection level (inherited by child Notebooks unless overridden) and Notebook level.

#### Scenario: Bloqueio de escrita para usuário com permissão apenas de Leitura
- **WHEN** um usuário com permissão `Leitura` tenta criar, editar ou mover um documento no Caderno
- **THEN** o sistema rejeita a operação com erro de permissão insuficiente

#### Scenario: Sobrescrita de permissão no nível de Caderno
- **WHEN** uma Coleção concede `Leitura`, mas um Caderno específico concede `Leitura e Edição` ao usuário
- **THEN** o usuário consegue editar documentos naquele Caderno mantendo apenas leitura nos demais
