# Spec Delta

## Purpose

Permitir consulta do histórico completo de versões de um documento, comparação textual lado a lado e restauração não destrutiva de versões anteriores.

## ADDED Requirements

### Requirement: Listagem de histórico e comparação textual (diff)
The system SHALL list all versions (`v1` to `vN`) with timestamp, author, and origin, and SHALL provide a textual diff between any two selected versions.

#### Scenario: Documento com apenas versão inicial v1
- **WHEN** um documento possui somente a versão `v1`
- **THEN** o sistema exibe `v1` no histórico e desabilita comparação e restauração até existir ao menos duas versões

### Requirement: Restauração não destrutiva de versão anterior
The system MUST restore a selected prior version by creating a new sequential version (`vN+1`) containing the restored content, metadata, and attachment references without deleting intermediate versions.

#### Scenario: Restauração de v1 a partir de v3
- **WHEN** um editor solicita restaurar a versão `v1` de um documento atualmente em `v3`
- **THEN** o sistema cria a versão `v4` com o conteúdo e referências de anexos de `v1`, mantendo `v1`, `v2` e `v3` intactas
