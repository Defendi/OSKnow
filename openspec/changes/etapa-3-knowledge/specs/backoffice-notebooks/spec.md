# Spec Delta

## Purpose

Entregar a experiência completa de leitura, organização em lote, inspeção de versões e busca avançada em Cadernos no Backoffice HTML5.

## ADDED Requirements

### Requirement: Experiência completa de leitura e organização em Cadernos
The Backoffice HTML5 SHALL implement the 3-column collapsible Digital Binder layout (`cadernos.html`, `documento.html`, `busca.html`) with `Ctrl+K` quick search, clean editorial reading, right-hand metadata/tags/attachments/versions/relations inspector, and batch organization actions for editors.

#### Scenario: Leitura de documento longo ou com tabelas largas
- **WHEN** o usuário abre um documento extenso com tabelas largas no Backoffice HTML5
- **THEN** a interface mantém layout responsivo e legível sem quebra horizontal da página

#### Scenario: Ações em lote no Caderno
- **WHEN** um usuário com permissão de edição seleciona múltiplos documentos em um Caderno para aplicar tag ou mover
- **THEN** o Backoffice executa a organização em lote refletindo as alterações na listagem

### Requirement: Alternância de tema Claro e Escuro nas páginas de leitura e busca
The Backoffice HTML5 MUST maintain consistent Digital Binder Light (`#FAF9F6`) and Dark (`#141210`) theme tokens across all pages (`cadernos.html`, `documento.html`, `importar.html`, `busca.html`, `configuracoes.html`), preserving user preference.

#### Scenario: Leitura e busca com tema Escuro ativo
- **WHEN** o usuário ativa o Tema Escuro e navega entre `cadernos.html`, `documento.html` e `busca.html`
- **THEN** todas as páginas mantêm os tokens do Tema Escuro sem perda de contraste ou flash de tema claro
