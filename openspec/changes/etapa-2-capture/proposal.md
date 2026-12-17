# Proposal

## Why

Após a fundação da Etapa 1, a inserção de conhecimento no OSKnow ainda depende exclusivamente de criação manual. Sem uma extensão de navegador para captura web e sem um pipeline estruturado para importar acervos existentes (Evernote `.enex`, PDF, Word e Markdown), a adoção da plataforma exige migração manual lenta e propensa a perdas.

## What Changes

- Introduzir o **`OSKnow Clipper`** como WebExtension (Manifest V3) para Chrome e Firefox com captura flexível, preview editável, organização em Cadernos, exportação local `.md` e cache offline em IndexedDB.
- Introduzir o pipeline assíncrono de **importação individual e em lote** no `Core` (Go) + **RabbitMQ** + workers **Python**, suportando `.enex`, `.pdf`, `.docx`/`.doc`, `.md`, `.txt` e `.html` com preservação integral do arquivo original via `StorageAdapter` (Filesystem/S3).
- Estender a política de versionamento para que **recapturas pelo Clipper** (mesma URL canônica no mesmo Caderno) e **reimportações** no mesmo contexto gerem automaticamente uma nova versão (`vN+1`), com acompanhamento detalhado por item do lote.

## Capabilities

### New Capabilities

- `web-clipper`: Captura web em Chrome e Firefox (página completa, artigo Readability, trecho, elemento, imagem, tabela), preview editável, exportação `.md` e retenção offline em IndexedDB.
- `document-import`: Upload individual/lote no Core, preservação isolada do arquivo original via `StorageAdapter`, enfileiramento no RabbitMQ e parsing em Python (`.enex` multi-nota, PDF, Word, Markdown).
- `capture-versioning`: Versionamento automático (`vN+1`) em recapturas do Clipper e reimportações no mesmo Caderno, além de rastreamento de status por lote e reprocessamento de falhas parciais.

### Modified Capabilities

<!-- Nenhuma capability arquivada em openspec/specs/ até o momento. -->

## Impact

- **Documentação de Origem:** `docs/prds/PRD-003-etapa-2-capture.md`, `docs/trds/TRD-002-etapa-2-capture.md`, `docs/decisions/0001`, `0002` e `0003`.
- **Serviços e Componentes Alvo:** Novo pacote `clipper/` (TypeScript/React/Tailwind/Vite/MV3), extensões no `core` (Go) para upload e `StorageAdapter`, filas RabbitMQ e novos containers `ingestion-workers` (Python).
