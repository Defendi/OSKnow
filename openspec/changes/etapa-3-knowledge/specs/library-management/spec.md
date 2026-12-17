# Spec Delta

## Purpose

Prover gestão completa da OSKnow Library com acesso separado a original e processado, movimentação segura entre Cadernos e relacionamentos cruzados entre documentos.

## ADDED Requirements

### Requirement: Acesso separado a conteúdo processado, arquivo original e anexos
The system SHALL expose processed content, raw original file, attachments/images, and full metadata separately for each document, indicating processing status while extraction is pending.

#### Scenario: Documento recém-importado em processamento
- **WHEN** um usuário abre um documento cuja extração em fila ainda não terminou
- **THEN** o sistema disponibiliza o arquivo original para download e exibe o estado "Processamento em andamento"

### Requirement: Movimentação entre Cadernos do mesmo Workspace
The system SHALL allow editors to move documents between Notebooks within the same Workspace where they hold edit permission, preserving version history and attachments.

#### Scenario: Tentativa de mover para Caderno somente leitura
- **WHEN** um editor tenta mover um documento para um Caderno onde possui apenas permissão de `Leitura`
- **THEN** o sistema bloqueia a movimentação com erro de permissão insuficiente

### Requirement: Relacionamentos cruzados isolados por Workspace e permissão
The system SHALL allow creating and removing relationships between documents in the same Workspace and MUST filter displayed related documents by the caller's read permissions.

#### Scenario: Vínculo entre Workspaces distintos bloqueado
- **WHEN** um usuário tenta vincular um documento do Workspace A a um documento do Workspace B
- **THEN** o sistema rejeita o vínculo preservando o isolamento multi-tenant

#### Scenario: Omissão de documento relacionado sem permissão
- **WHEN** um documento relacionado passa a pertencer a um Caderno restrito ao usuário
- **THEN** o sistema omite o documento restrito da lista de relacionados sem quebrar a leitura do documento principal
