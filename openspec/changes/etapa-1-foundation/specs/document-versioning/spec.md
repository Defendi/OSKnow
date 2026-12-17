# Spec Delta

## Purpose

Gerenciar a criação e atualização de documentos dentro de Cadernos com versionamento sequencial imutável e detecção de conflitos concorrentes.

## ADDED Requirements

### Requirement: Criação de documento com versão inicial v1
The system SHALL create every document inside a specific Notebook starting at version `v1`, recording title, content, author, origin (`manual`), tags, categories, and timestamp.

#### Scenario: Criação válida de documento
- **WHEN** um usuário com permissão de edição cria um documento com título e Caderno válido
- **THEN** o sistema persiste o documento com versão `v1` e retorna seus metadados

#### Scenario: Rejeição de documento sem título ou sem Caderno
- **WHEN** uma requisição tenta criar documento sem título ou sem Caderno de destino
- **THEN** o sistema rejeita a requisição com erro de validação antes da persistência

### Requirement: Versionamento imutável e detecção de conflito concorrente
The system MUST generate a new sequential version (`vN+1`) on every document update while preserving all prior versions intact and detecting concurrent base-version conflicts.

#### Scenario: Atualização cria nova versão preservando histórico
- **WHEN** um editor atualiza um documento atualmente na versão `v1` informando a versão base correta
- **THEN** o sistema cria a versão `v2` como atual e mantém `v1` intacta e acessível

#### Scenario: Detecção de conflito de edição simultânea
- **WHEN** dois editores enviam atualizações baseadas na mesma versão `v1` e a segunda requisição chega após `v2` já existir
- **THEN** o sistema rejeita a sobrescrita silenciosa com erro de conflito (`409`)
