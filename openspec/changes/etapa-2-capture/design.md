# Design

## Context

Ver `proposal.md` para motivação. Esta etapa conecta a captura web (`OSKnow Clipper`) e a ingestão documental em lote ao núcleo multi-tenant construído na `etapa-1-foundation`, utilizando `StorageAdapter` (Filesystem/S3), `RabbitMQ` e workers `Python` em containers Docker (`ADR-0001`, `ADR-0002`, `ADR-0003`).

## Goals / Non-Goals

**Goals:**
- Entregar extensão `OSKnow Clipper` compatível com Chrome e Firefox (Manifest V3) com cache offline em IndexedDB;
- Implementar `StorageAdapter` abstrato no Core (Go) com implementação padrão em volume Docker (Filesystem) e interface preparada para S3;
- Orquestrar parsing assíncrono via RabbitMQ com workers Python isolados por item e DLQ;
- Garantir criação de `vN+1` em recapturas e reimportações no mesmo Caderno.

**Non-Goals:**
- Indexação vetorial semântica (`pgvector`) e busca híbrida — `etapa-3-knowledge`;
- OCR avançado de manuscritos ou transcrição de áudio/vídeo.

## Decisions

1. **Separação upload (Go) vs. parsing (Python via RabbitMQ):**
   - *Racional:* Go valida permissões, grava o arquivo original de forma rápida/segura e libera a resposta HTTP imediatamente; Python usa seu ecossistema maduro para `.enex` (XML), PDF e `.docx`/`.doc` em workers escaláveis sem travar o Gateway.
   - *Alternativa considerada:* Parsing síncrono no upload — rejeitado por causar timeouts em `.enex` ou PDFs grandes.
2. **Idempotência e isolamento por item em lotes:**
   - *Racional:* Cada arquivo/nota de um lote gera uma mensagem rastreável (`batch_id`, `item_id`), garantindo que um item corrompido vá para erro/DLQ sem afetar o restante do lote.
3. **Deduplicação por contexto de Caderno (`canonical_url` / `external_origin`):**
   - *Racional:* Permite manter versões independentes caso o usuário salve a mesma URL em Cadernos diferentes, mas versiona (`vN+1`) quando atualiza no mesmo Caderno.

## Risks / Trade-offs

- **Diferenças de Manifest V3 entre Chrome e Firefox** → Mitigar utilizando polyfill padrão de WebExtensions e executando build/testes nos dois alvos.
- **Ataques via XML/arquivos malformados (XXE, zip bomb em `.enex`/`.docx`)** → Mitigar desabilitando entidades externas nos parsers XML e impondo limites de tamanho descomprimido e memória por container worker.
