# Spec Delta

## Purpose

Entregar a experiência completa de leitura, organização em lote, inspeção de versões e busca avançada em Cadernos no Backoffice HTML5.

## ADDED Requirements

### Requirement: Experiência completa de leitura e organização em Cadernos
The Backoffice HTML5 SHALL integrate global and contextual search, clean processed-content reading, metadata/tags/attachments panel, related documents list, version history access, and batch organization actions for editors.

#### Scenario: Leitura de documento longo ou com tabelas largas
- **WHEN** o usuário abre um documento extenso com tabelas largas no Backoffice HTML5
- **THEN** a interface mantém layout responsivo e legível sem quebra horizontal da página

#### Scenario: Ações em lote no Caderno
- **WHEN** um usuário com permissão de edição seleciona múltiplos documentos em um Caderno para aplicar tag ou mover
- **THEN** o Backoffice executa a organização em lote refletindo as alterações na listagem
