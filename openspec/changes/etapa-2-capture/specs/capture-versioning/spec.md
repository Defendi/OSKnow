# Spec Delta

## Purpose

Garantir versionamento não destrutivo em recapturas do Clipper e reimportações de arquivos no mesmo Caderno, além de visibilidade de progresso e retentativa de lotes.

## ADDED Requirements

### Requirement: Versionamento automático em recapturas e reimportações
The system MUST create a new document version (`vN+1`) whenever a Clipper capture shares a canonical URL or an imported item matches an existing origin/identifier in the same destination Notebook.

#### Scenario: Recaptura de página existente no mesmo Caderno
- **WHEN** o usuário envia pelo Clipper uma captura cuja URL canônica já existe no Caderno de destino
- **THEN** o Core cria uma nova versão (`vN+1`) preservando integralmente a versão anterior na Library

#### Scenario: Reimportação de arquivo existente no mesmo contexto
- **WHEN** o usuário reimporta um documento ou nota equivalente no mesmo Caderno
- **THEN** o sistema gera uma nova versão (`vN+1`) preservando tanto o arquivo original quanto o conteúdo extraído de cada versão

### Requirement: Acompanhamento de lote e durabilidade na fila
The system SHALL track batch import progress per item (`pendente`, `processando`, `concluído`, `erro`), queue jobs durably when workers are unavailable, and allow retrying failed items.

#### Scenario: Worker indisponível no momento do upload
- **WHEN** um upload válido é concluído enquanto os workers Python estão indisponíveis
- **THEN** o job permanece durável no RabbitMQ com status `pendente` visível ao usuário e é processado automaticamente quando o worker retornar
