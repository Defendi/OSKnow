# Spec Delta

## Purpose

Disponibilizar a interface web inicial em HTML5 e TypeScript para autenticação e navegação humana pela hierarquia Workspace, Coleção, Caderno e Documento.

## ADDED Requirements

### Requirement: Navegação hierárquica Workspace, Coleção, Caderno e Documento
The system SHALL provide an HTML5 + TypeScript Backoffice where authenticated users select an active Workspace, browse authorized Collections and Notebooks, and read or edit basic documents.

#### Scenario: Navegação e edição no Backoffice HTML5
- **WHEN** o usuário autenticado seleciona um Workspace, abre uma Coleção e seleciona um Caderno com permissão de edição
- **THEN** o Backoffice exibe os documentos do Caderno e permite ler, criar ou editar documentos via API do Core

#### Scenario: Estado vazio quando usuário não possui Coleções autorizadas
- **WHEN** um usuário autenticado não possui permissão em nenhuma Coleção do Workspace ativo
- **THEN** o Backoffice exibe estado vazio informativo orientando solicitar acesso ao Administrador

### Requirement: Tratamento seguro de URLs diretas sem permissão
The system MUST deny direct URL access to unauthorized or nonexistent Notebooks and Documents without leaking resource titles or existence when permission is lacking.

#### Scenario: Acesso direto a recurso sem permissão
- **WHEN** o usuário acessa diretamente a URL de um Caderno ou Documento para o qual não tem permissão
- **THEN** o Backoffice exibe erro apropriado (`403`/`404`) sem expor título ou metadados do recurso
