# Spec Delta

## Purpose

Permitir a captura flexível de conteúdos web nos navegadores Chrome e Firefox com preview editável, organização prévia, exportação Markdown e resiliência offline.

## ADDED Requirements

### Requirement: Modos de captura web em Chrome e Firefox
The `OSKnow Clipper` SHALL operate equivalently on Chrome and Firefox (Manifest V3), supporting capture modes for full page, clean article, selected excerpt, specific DOM element, image, and table with automatic origin metadata.

#### Scenario: Captura de artigo limpo com metadados
- **WHEN** o usuário aciona o modo `Artigo` em uma página web suportada no Chrome ou Firefox
- **THEN** o Clipper extrai o conteúdo principal e registra URL, título, domínio e data/hora da captura

#### Scenario: Página interna protegida pelo navegador
- **WHEN** o usuário tenta capturar uma página restrita contra scripts de extensão
- **THEN** o Clipper informa a restrição e oferece opção de nota manual rápida sem falhar silenciosamente

### Requirement: Preview editável, seleção de destino e exportação Markdown
The `OSKnow Clipper` MUST display an editable preview before sending, filter destination Notebooks to those with edit permission, and allow local export to Markdown (`.md`).

#### Scenario: Seleção de destino respeitando permissão de edição
- **WHEN** o usuário abre o seletor de destino no preview do Clipper
- **THEN** apenas Cadernos onde o usuário possui permissão `Leitura e Edição` são habilitados para salvamento

#### Scenario: Exportação local em Markdown sem envio ao servidor
- **WHEN** o usuário clica em exportar para `.md` no preview
- **THEN** o Clipper gera e baixa o arquivo Markdown local mantendo conteúdo, anotações e metadados

### Requirement: Cache offline temporário em IndexedDB
The `OSKnow Clipper` SHALL persist unsent drafts and failed submissions in local IndexedDB until confirmed receipt by the Core or explicit discard by the user.

#### Scenario: Retenção e reenvio após queda de rede ou sessão expirada
- **WHEN** o envio falha por ausência de rede ou sessão expirada
- **THEN** a captura permanece íntegra no IndexedDB local e pode ser reenviada após reconexão ou nova autenticação sem perda de dados

### Requirement: Identidade visual Digital Binder e alternador de tema
The `OSKnow Clipper` SHALL follow the Digital Binder design system (`Inter`, `JetBrains Mono`, Light `#FAF9F6` default and Dark `#141210` optional) with a persisted theme toggle in the extension interface.

#### Scenario: Alternância de tema no popup do Clipper
- **WHEN** o usuário alterna o tema Claro/Escuro no cabeçalho do Clipper
- **THEN** o popup atualiza os tokens visuais imediatamente e preserva a escolha ao reabrir a extensão
