# ADR-0005 — Editor Rico/Diff, Produtividade na Navegação, Portabilidade (OneNote/PDF/Share) e Ecossistema Open Source White-Label

## Metadados
- **Status:** ACEITO
- **Data:** 2026-12-24
- **Autores / Decisores:** Arquiteto de Software, Tech Lead
- **Issues do Jira:** `OSK-53`, `OSK-54`, `OSK-55`, `OSK-56`
- **Substitui:** —
- **Estende:** [`ADR-0001`](./0001-stack-microsservicos-e-backoffice.md), [`ADR-0002`](./0002-persistencia-mensageria-busca-e-observabilidade.md), [`ADR-0003`](./0003-modelo-dados-multitenant-sessao-e-licenca.md), [`ADR-0004`](./0004-sso-lldap-rbac-plataforma-e-governanca.md)

---

## 1. Contexto

Após a consolidação da Etapa 6 (`TRD-006` / `ADR-0004`), o OSKnow possui núcleo multi-tenant em Go (`gateway`, `auth`, `core`, `management-api`, `audit-service`), workers assíncronos em Python (`ingestion-workers`, `search-service`, `mcp-server`), armazenamento imutável em `StorageAdapter` (Filesystem/S3), RabbitMQ com DLQ e Backoffice minimalista em HTML5 + TypeScript + Vite (`zod` como única dependência de runtime).

O `PRD-008` define quatro frentes de evolução do produto (`OSK-53`, `OSK-54`, `OSK-55` e `OSK-56`) que exigem decisões arquiteturais pragmáticas, sem introduzir frameworks pesados ou dependências incompatíveis com a licença MIT:
1. **Experiência de escrita e leitura (`OSK-53`):** comparador visual de versões (Diff unificado e lado a lado), templates embutidos e por workspace, toolbar visual com modos Editar/Dividido/Leitura e preview sanitizado, além de Drag & Drop seguro de imagens e arquivos.
2. **Produtividade e proteção de conteúdo (`OSK-54`):** Command Palette (`Ctrl+K`/`Cmd+K`), Favoritos e Recentes na sidebar, Lixeira recuperável (30 dias sobre `documents.deleted_at`) com expurgo seguro e Backlinks automáticos via `[[Título da Nota]]`.
3. **Portabilidade e compartilhamento externo (`OSK-55`):** exportação multi-escopo (Nota, Seleção, Caderno, Workspace) em Markdown (`.md`/`.zip`), PDF editorial limpo e pacote compatível com Microsoft OneNote, além de links públicos somente-leitura `/share/:token`.
4. **Ecossistema reativo e White-Label (`OSK-56`):** gestor de Webhooks genéricos com assinatura HMAC-SHA256, retries via RabbitMQ e proteção anti-SSRF; recaptura periódica de URLs com detecção de mudança por hash; e endpoint `GET /api/v1/config/public` alimentado por variáveis de ambiente.

---

## 2. Declaração do Problema

Como entregar editor Markdown produtivo com Diff e anexos, navegação rápida com Lixeira e Backlinks, exportação portável (incluindo OneNote e PDF), compartilhamento público seguro, Webhooks resistentes a SSRF, recaptura periódica de URLs e personalização White-Label mantendo:
- Stack enxuta (Go 1.26, PostgreSQL, RabbitMQ, Python workers, TypeScript + Vite sem frameworks SPA/WYSIWYG pesados);
- Isolamento multi-tenant rigoroso em nível de banco de dados (FKs compostas) e aplicação;
- Defesa em profundidade contra XSS, upload malicioso (spoofing de MIME), vazamento de tokens e SSRF (incluindo DNS rebinding)?

---

## 3. Decisão

### 3.1 Diff de Versões (LCS Server/Client), Templates por Workspace e Drag & Drop no Storage do `core` (`OSK-53`)
- **Diff de versões (LCS sem dependências pesadas):**
  - Reaproveitar e enriquecer o endpoint existente `GET /api/v1/workspaces/{workspaceID}/documents/{documentID}/versions/diff?from=A&to=B` no `services/core`, que utiliza algoritmo LCS (Longest Common Subsequence) em memória sobre linhas normalizadas (`\r\n` → `\n`).
  - Estender o payload de resposta com metadados das versões comparadas (`from_created_at`, `to_created_at`, `from_origin`, `to_origin`, `from_author_user_id`, `to_author_user_id`) e adicionar guarda de complexidade para documentos muito extensos (`len(fromLines)*len(toLines) > 2_000_000`: prefixo/sufixo comum + janela por blocos) evitando consumo excessivo de RAM.
  - No Backoffice (`web/`), implementar renderizador puro em TypeScript para alternância instantânea entre **Unificado (inline)** e **Lado a Lado (split)** com colapso de trechos inalterados (> 6 linhas de contexto) e prefixos acessíveis (`+` / `-`) sobre tokens semânticos claro/escuro.
- **Templates por workspace:**
  - Os 4 templates embutidos (**Ata de Reunião**, **Runbook**, **Procedimento Operacional**, **Especificação Técnica**) residem em catálogo imutável no `services/core` (marcados com `is_builtin: true`, não deletáveis).
  - Templates personalizados são persistidos na tabela `note_templates` isolada por `workspace_id`, com unicidade case-insensitive por `(workspace_id, LOWER(name))`.
- **Editor visual, Split View e sanitização XSS:**
  - O parser Markdown → HTML e o sanitizador estrito são implementados em módulo dedicado de TypeScript puro (`web/src/domain/markdown.ts`) com whitelist fechada de tags (`h1`–`h6`, `p`, `br`, `strong`, `em`, `code`, `pre`, `ul`, `ol`, `li`, `input[type=checkbox][disabled]`, `blockquote`, `table`, `thead`, `tbody`, `tr`, `th`, `td`, `a`, `img`, `hr`, `div[class=callout]`) e validação estrita de protocolos em `href`/`src` (`https:`, `http:`, `/api/v1/`, `/share/` — bloqueando `javascript:`, `data:text/html`, `vbscript:` e todos os atributos `on*`).
- **Drag & Drop de anexos reaproveitando `StorageAdapter`:**
  - Os uploads do editor (`POST /api/v1/workspaces/{workspaceID}/documents/{documentID}/attachments`) reutilizam o `storage.StorageAdapter` imutável do `services/core` (Filesystem/S3), gravando metadados em `document_attachments`.
  - O backend lê os primeiros bytes do fluxo para validar **magic bytes** reais via assinaturas binárias explícitas (`PNG`: `89 50 4E 47 0D 0A 1A 0A`, `JPEG`: `FF D8 FF`, `WebP`: `RIFF....WEBP`, `PDF`: `%PDF-`, além de texto simples/Markdown quando habilitado), rejeitando qualquer divergência ou SVG/executável com HTTP `415 Unsupported Media Type`.
  - Valida limite configurável `MAX_ATTACHMENT_BYTES` (padrão `10 MiB`), status `active` do workspace e cota aplicável antes de persistir.

### 3.2 Favoritos, Recentes, Lixeira (30 dias) e Backlinks (`OSK-54`)
- **Favoritos e Recentes:**
  - Persistidos por `(user_id, workspace_id, document_id)` em `user_document_favorites` e `user_document_recents` com FKs compostas `(document_id, workspace_id) -> documents(id, workspace_id) ON DELETE CASCADE`.
  - `user_document_recents` faz `UPSERT` (`ON CONFLICT (user_id, workspace_id, document_id) DO UPDATE SET accessed_at = now()`) e retorna até 10 itens ativos (`documents.deleted_at IS NULL`) ordenados por `accessed_at DESC`.
- **Lixeira (30 dias sobre `documents.deleted_at`):**
  - Reutiliza a coluna existente `documents.deleted_at` (criada na migração `0002`).
  - Retenção padrão de `30` dias (configurável por `TRASH_RETENTION_DAYS`), com rotina periódica de expurgo definitivo executada em background no `services/core` (ticker a cada 6 horas) e opção manual `DELETE /api/v1/workspaces/{workspaceID}/trash/{documentID}` (exclusão permanente).
  - **Preservação da imutabilidade de `document_versions`:** o trigger `trg_document_versions_immutable` é ajustado de forma controlada para permitir `DELETE` em `document_versions` **exclusivamente** quando a transação de expurgo definitivo define `SET LOCAL osknow.allow_hard_delete = 'true'` sobre um documento já marcado com `deleted_at IS NOT NULL`. Qualquer `UPDATE` ou `DELETE` direto continua bloqueado.
  - Restauração (`POST /api/v1/workspaces/{workspaceID}/trash/{documentID}/restore`) revalida obrigatoriamente `workspace.status == 'active'` e cota de documentos (`QuotaChecker`), devolvendo a nota ao caderno original ou ao primeiro caderno ativo do workspace caso o original não exista mais.
- **Backlinks (`document_links` extraído no save):**
  - Ao criar ou atualizar um documento no `services/core`, um extrator determinístico percorre o Markdown ignorando blocos cercados (` ``` ` / `~~~`) e inline code (`` `...` ``), captura padrões `[[Título da Nota]]` (ou `[[Título da Nota|Alias]]`), resolve `target_document_id` de forma case-insensitive dentro do mesmo `workspace_id` (desempate determinístico: mesmo caderno primeiro, depois `created_at ASC`) e substitui atomicamente os registros de `document_links` da nota de origem na mesma transação.
  - Referências não resolvidas são armazenadas com `target_document_id = NULL` e `raw_target` preservado; ao criar posteriormente uma nota com aquele título, o sistema reconcilia os links pendentes do mesmo workspace.

### 3.3 Portabilidade (Markdown, PDF e OneNote) e Share Links (`OSK-55`)
- **Empacotamento Markdown (`.md` / `.zip`):**
  - Nota única sem anexos: download direto `.md` com frontmatter YAML (`title`, `created_at`, `updated_at`, `notebook`, `collection`, `tags`, `source_url`).
  - Múltiplas notas, Caderno, Workspace ou nota com anexos: arquivo `.zip` gerado via `archive/zip` (stdlib Go) com estrutura `<Coleção>/<Caderno>/<Nota>.md` + `assets/<attachment_id>-<filename>`, nomes sanitizados contra caracteres inválidos e path traversal.
- **Empacotamento compatível com Microsoft OneNote (`.zip` estruturado hierárquico):**
  - O formato proprietário `.one` binário não possui especificação pública livre para escrita completa sem SDK proprietário. Para garantir interoperabilidade real e abertura/importação limpa no Microsoft OneNote (Desktop/Web) sem dependências proprietárias, o `services/core` gera um pacote `.zip` hierárquico no padrão **`<Caderno>/<Seção>/<Página>.mht`** (MIME HTML RFC 2557 com imagens/anexos embutidos em partes MIME `base64` e metadados OneNote/Office `meta name="ProgId" content="OneNote.File"` e `created`/`modified` ISO-8601) acompanhado de versão `.html` espelho, pasta `assets/` e `index.html` navegável na raiz listando Cadernos → Seções → Páginas.
  - Mapeamento hierárquico OSKnow → OneNote: **Coleção → Caderno (Notebook)**, **Caderno OSKnow → Seção (Section)** e **Documento → Página (Page)**.
- **PDF editorial limpo:**
  - Geração server-side limpa em Go puro (sem Chromium headless obrigatório no container `core`, evitando +400 MB de imagem Docker): um gerador PDF 1.4 enxuto em `services/core/internal/infrastructure/pdf_renderer.go` converte a árvore Markdown (títulos, parágrafos, listas, checklists, tabelas, callouts, blocos de código e metadados de cabeçalho/rodapé com paginação) em PDF vetorial válido (`%PDF-1.4`) usando fontes padrão Type1 (Helvetica/Courier) com suporte a acentuação Latin-1/WinAnsi.
  - Complementarmente, no Backoffice, a ação de impressão editorial (`@media print` em `styles.css`) oculta sidebar/toolbars para impressão direta do navegador com imagens renderizadas quando desejado pelo usuário.
- **Links de Compartilhamento Somente-Leitura (`/share/:token`):**
  - Geração de token de **256 bits** via `crypto/rand` codificado em `base64.RawURLEncoding` (43 caracteres), exibido uma única vez na criação.
  - Armazenamento exclusivo do hash `SHA-256` em `document_share_links.token_hash` (único), nunca em texto claro.
  - Validação em rota pública do `gateway` → `core` (`GET /api/v1/public/share/{token}` e `GET /api/v1/public/share/{token}/attachments/{attachmentID}`): exige link não revogado, não expirado, documento com `deleted_at IS NULL` e workspace com `status = 'active'`; caso contrário retorna `404 Not Found` neutro.
  - A view pública `/share/:token` no Backoffice é roteada publicamente pelo `gateway` (sem exigir cookie de sessão), injeta `<meta name="robots" content="noindex, nofollow">` e cabeçalho HTTP `X-Robots-Tag: noindex, nofollow`, e renderiza exclusivamente o conteúdo sanitizado da nota e seus anexos diretos.

### 3.4 Webhooks Genéricos, Anti-SSRF, Recaptura Periódica e White-Label (`OSK-56`)
- **Webhooks genéricos com fila assíncrona RabbitMQ:**
  - Eventos de domínio (`document.created`, `document.updated`, `document.versioned`, `document.deleted`, `ingestion.completed`, `ingestion.failed`, `workspace.quota_warning`) são publicados pelo `core` e `ingestion-workers` na fila durável `osknow.webhooks.dispatch` (com DLX `osknow.webhooks.dlx` e DLQ `osknow.webhooks.dlq`).
  - Um worker dedicado em `services/ingestion-workers` (reaproveitando o runtime Python + `pika` + `httpx` + `psycopg` já em produção, evitando criar um novo container desnecessário) consome `osknow.webhooks.dispatch`, carrega os webhooks ativos do workspace inscritos no evento, assina o corpo JSON bruto com `HMAC-SHA256` no header `X-OSKnow-Signature-256: sha256=<hex>`, envia `X-OSKnow-Event`, `X-OSKnow-Delivery-ID` e cabeçalhos customizados configurados, e registra cada tentativa em `webhook_deliveries`.
  - Retries automáticos com backoff exponencial (`5s`, `30s`, `120s`, `600s` — até 4 tentativas) em erros de rede, timeout (10s) ou HTTP `429`/`5xx`; respostas `2xx` encerram com sucesso; `4xx` (exceto `429`) encerram sem retry.
  - O segredo do webhook é armazenado cifrado com AES-256-GCM usando `WEBHOOK_SECRET_ENCRYPTION_KEY` (com fallback seguro documentado em dev) e exibido ao usuário apenas via `secret_prefix` após a criação.
- **Proteção Anti-SSRF com validação de IP resolvido (DNS Pinning):**
  - Aplicada em **dois pontos**: (1) no cadastro/edição/teste de Webhooks e agendamento de recaptura (Go `services/core/internal/infrastructure/ssrf.go`), e (2) imediatamente antes de abrir a conexão TCP no momento do disparo/recaptura (Go e Python `services/ingestion-workers/src/ssrf.py`), evitando ataques de *DNS Rebinding*.
  - Algoritmo: resolve todos os registros A/AAAA do hostname, rejeita qualquer IP em faixas bloqueadas (`127.0.0.0/8`, `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `169.254.0.0/16`, `100.64.0.0/10`, `0.0.0.0/8`, `::1/128`, `fc00::/7`, `fe80::/10`, IPv4-mapped IPv6), salvo se o host/CIDR constar explicitamente em `SSRF_ALLOWLIST` (lista separada por vírgula). Redirecionamentos HTTP (`3xx`) são revalidados a cada salto (máximo 3 saltos) e a conexão TCP fixa o IP validado (*dial pinning*).
- **Recaptura periódica de URLs (`document_url_schedules`):**
  - Um loop agendador leve no `services/ingestion-workers` consulta periodicamente (a cada 60s) registros vencidos (`is_active = true AND next_run_at <= now()`) em `document_url_schedules` usando `FOR UPDATE SKIP LOCKED`.
  - Valida workspace `active` e cota antes de criar versão; busca a URL com proteção anti-SSRF + extração HTML→Markdown (`beautifulsoup4` + `markdownify`, já presentes em `pyproject.toml`); calcula `SHA-256` do Markdown normalizado.
  - Se o hash for igual a `last_content_hash`: atualiza apenas `last_run_at` e `next_run_at` sem criar versão.
  - Se o hash diferir: insere nova versão `vN+1` em `document_versions`, atualiza `documents.current_version`, `last_content_hash`, agenda reindexação (`osknow.indexing.jobs`) e publica `document.versioned` em `osknow.webhooks.dispatch`.
- **Configuração White-Label (`GET /api/v1/config/public`):**
  - Exposto publicamente pelo `services/gateway` (sem exigir cookie de sessão, agregando o status real dos provedores de autenticação e variáveis de ambiente de branding/políticas via whitelist explícita de campos).
  - As flags `LOCAL_AUTH_ENABLED`, `LOCAL_REGISTRATION_ENABLED`, `GOOGLE_AUTH_ENABLED` e `LLDAP_ENABLED` são enforçadas tanto no `services/auth` (retornando `403 Forbidden` quando desabilitadas) quanto na tela de login do Backoffice.

---

## 4. Alternativas Consideradas

### Alternativa A: Adotar editor WYSIWYG pesado (TipTap / ProseMirror / Milkdown) e Chromium headless para PDF
- **Prós:** Edição rica WYSIWYG nativa e fidelidade CSS total no PDF.
- **Contras:** Adicionaria dezenas de pacotes npm ao Backoffice (atualmente com apenas `zod` em runtime) e exigiria container Chromium (~450 MB RAM/disco) apenas para gerar PDFs, elevando custo operacional em servidores self-hosted.
- **Razão da rejeição:** Editor Markdown com toolbar 1-clique + Split View sanitizado em TypeScript puro e gerador PDF 1.4 leve em Go atendem 100% do `PRD-008` mantendo build rápido e footprint mínimo.

### Alternativa B: Criar microsserviço separado em Go para Webhooks e Recaptura de URLs
- **Prós:** Isolamento completo de processo.
- **Contras:** Aumenta número de containers no Docker Compose e duplica código de parsing HTML→Markdown (já consolidado em `services/ingestion-workers` com `beautifulsoup4`, `markdownify`, `httpx` e `pika`).
- **Razão da rejeição:** Executar os workers de Webhooks e Recaptura como consumidores dedicados dentro de `services/ingestion-workers` reaproveita toda a infraestrutura existente de RabbitMQ, PostgreSQL, parsers e observabilidade.

### Alternativa C: Armazenar segredos de Webhooks e tokens de Share Link em texto claro
- **Prós:** Simplicidade de implementação.
- **Contras:** Exposição crítica em caso de vazamento de banco ou backup.
- **Razão da rejeição:** Incompatível com os requisitos de segurança do projeto (`PRD-008` e `ADR-0003`). Share Links usam exclusivamente `SHA-256` (unidirecional) e segredos de Webhooks usam cifragem autenticada `AES-256-GCM` para permitir assinatura HMAC na entrega.

---

## 5. Consequências

### Impactos Positivos
- **Zero frameworks pesados adicionados:** Mantém o Backoffice leve, rápido e 100% compatível com o Design System *Digital Binder* (Claro/Escuro).
- **Segurança homogênea:** Magic bytes no upload, sanitização XSS em Split View e `/share/:token`, `SHA-256` para share links, `HMAC-SHA256` + anti-SSRF com DNS pinning para Webhooks e recaptura.
- **Interoperabilidade real:** Exportação estruturada para Markdown, PDF e OneNote elimina lock-in de dados.
- **Implantação White-Label instantânea:** Qualquer organização personaliza marca, logos, textos e provedores de login apenas por variáveis de ambiente.

### Impactos Negativos e Custos
- **PDF server-side focado em tipografia editorial limpa:** O gerador PDF 1.4 em Go prioriza texto, títulos, listas, tabelas e blocos de código com baixo consumo de memória; layouts visuais complexos dependem complementarmente da impressão editorial do navegador (`@media print`).
- **Rotação de `WEBHOOK_SECRET_ENCRYPTION_KEY`:** Requer cuidado operacional em produção para não invalidar segredos já cifrados sem migração prévia.

---

## 6. Referências e Links
- PRD de Origem: `docs/prds/PRD-008-editor-produtividade-portabilidade-ecossistema.md`
- TRD Global: `docs/trd.md`
- TRD da Etapa 7: `docs/trds/TRD-007-etapa-7-editor-produtividade-portabilidade-ecossistema.md`
- Especificações OpenSPEC: `docs/specs/OSK-53-editor-diff-templates-dragdrop.md`, `docs/specs/OSK-54-productivity-palette-trash-backlinks.md`, `docs/specs/OSK-55-export-onenote-and-share-links.md`, `docs/specs/OSK-56-webhooks-url-recapture-whitelabel.md`
