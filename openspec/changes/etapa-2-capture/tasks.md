# Tasks

## 1. Extensão `OSKnow Clipper` (Chrome e Firefox — Manifest V3)

- [x] 1.1 Estruturar projeto `src/clipper/` com TypeScript, React, Tailwind CSS, Vite e configuração Manifest V3 para Chrome e Firefox, verificando build limpo para ambos os navegadores.
- [x] 1.2 Implementar content scripts e extratores para `Página Completa`, `Artigo` (Readability), `Trecho Selecionado`, `Elemento Específico`, `Imagem` e `Tabela` com captura automática de URL, título, domínio e data/hora, validando com testes unitários em `Vitest`.
- [x] 1.3 Implementar UI de preview editável, anotações, tags, categorias, seletor de Caderno filtrado por permissão de edição, exportação local `.md` e cache offline em IndexedDB, verificando retenção e reenvio em testes unitários/simulação offline.

## 2. `StorageAdapter` e Recepção de Capturas/Importações no `core` (Go)

- [x] 2.1 Implementar interface `StorageAdapter` em Go com implementação padrão para Filesystem (volume Docker) e estrutura plugável para S3, validando gravação imutável por hash/ID com testes unitários.
- [x] 2.2 Implementar endpoints de recepção do Clipper e upload individual/em lote (`.enex`, `.pdf`, `.docx`/`.doc`, `.md`, `.txt`, `.html`) com validação de tamanho/formato, criação de `vN+1` em recapturas/reimportações e publicação de jobs no RabbitMQ, verificando com testes de integração.
- [x] 2.3 Implementar endpoints e UI no `web-backoffice` para envio de lotes e acompanhamento de status (`pendente`, `processando`, `concluído`, `erro`) com reprocessamento de itens com falha, validando com testes de integração.

## 3. Workers Python de Ingestão e Parsing (`ingestion-workers`)

- [x] 3.1 Estruturar container Docker `ingestion-workers` em Python com consumidor RabbitMQ idempotente, tratamento de retry/DLQ e propagação de `correlation_id`, validando com `pytest` e container RabbitMQ.
- [ ] 3.2 Implementar parsers seguros (anti-XXE e limite de descompressão) para `.enex` (multi-nota, anexos/imagens, tags, datas), `.pdf`, `.docx`/`.doc`, `.md`, `.txt` e `.html`, gravando conteúdo extraído e anexos na `Library` e validando falhas isoladas (PDF criptografado/corrompido) com fixtures em `pytest`.
- [ ] 3.3 Executar teste ponta a ponta em runtime Docker cobrindo envio pelo `Clipper`, recaptura gerando `v2`, upload de lote misto (`.enex` + PDF válido + arquivo inválido) e preservação do original separado do processado.
