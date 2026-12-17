# Spec Delta

## Purpose

Viabilizar a importação individual e em lote de arquivos externos (Evernote .enex, PDF, Word, Markdown e textuais) preservando o arquivo original separado do conteúdo extraído.

## ADDED Requirements

### Requirement: Upload validado e preservação isolada do arquivo original
The system SHALL accept single or batch uploads of `.enex`, `.pdf`, `.docx`, `.doc`, `.md`, `.txt`, and `.html` files into an editable Notebook, validating file limits and persisting the raw original file separately from extracted content.

#### Scenario: Upload válido em lote preserva originais na Library
- **WHEN** um usuário com permissão de edição envia múltiplos arquivos válidos dentro do limite configurado
- **THEN** o Core persiste cada arquivo original via `StorageAdapter` e publica os respectivos jobs de parsing no RabbitMQ

#### Scenario: Arquivo excede o tamanho máximo permitido
- **WHEN** um arquivo enviado ultrapassa o limite máximo configurado
- **THEN** o sistema rejeita o arquivo antes da gravação e informa o limite vigente

### Requirement: Parsing assíncrono isolado por formato nos workers Python
The Python ingestion workers MUST parse `.enex` (extracting multiple notes, attachments/images, tags, dates, and notebooks), PDF, Word, and Markdown asynchronously, isolating per-item failures without aborting valid batch items.

#### Scenario: Importação de arquivo .enex com múltiplas notas e anexos
- **WHEN** um worker Python processa um arquivo `.enex` válido contendo múltiplas notas e imagens anexas
- **THEN** o worker extrai cada nota, seus anexos, tags e datas originais e persiste o conteúdo processado na Library

#### Scenario: Falha isolada em arquivo corrompido ou PDF protegido por senha
- **WHEN** um lote contém um PDF criptografado junto a arquivos válidos
- **THEN** o worker marca apenas o item inválido como `erro` com motivo legível e conclui normalmente os demais itens do lote
