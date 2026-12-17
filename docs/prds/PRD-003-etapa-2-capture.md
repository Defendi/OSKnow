---
prd_number: "003"
status: pronto
priority: alta
created: 2026-12-17
depends_on: ["002"]
references:
  - "docs/prds/PRD-001-visao-e-requisitos-osknow.md"
  - "docs/prds/PRD-002-etapa-1-foundation.md"
  - "docs/architecture/ARCH-001-arquitetura-conceitual-osknow.md"
  - "docs/trd.md"
  - "docs/decisions/0001-stack-microsservicos-e-backoffice.md"
  - "docs/decisions/0002-persistencia-mensageria-busca-e-observabilidade.md"
  - "docs/decisions/0003-modelo-dados-multitenant-sessao-e-licenca.md"
---

# PRD 003: Etapa 2 — Capture (`OSKnow Clipper` e Importação de Documentos)

## 1. Contexto

- **Produto/área:** OSKnow (`OSKnow Clipper` para Chrome e Firefox, e Pipeline de Importação/Ingestão no `Core`).
- **Estado atual:** Com a Etapa 1 (`PRD-002`), o OSKnow possui Workspaces, Coleções, Cadernos, usuários, permissões e versionamento base, mas a criação de documentos depende apenas de inserção manual.
- **Problema:** O conhecimento do usuário está espalhado em páginas web, artigos técnicos, notas legadas no Evernote (`.enex`), PDFs, documentos Word (`.docx`/`.doc`) e arquivos Markdown (`.md`). Sem captura direta no navegador e importação estruturada em lote/individual, a adoção da plataforma exige cópia manual exaustiva e propensa a perdas.

> **Contexto técnico** (Manifest V3, IndexedDB, Go Core e workers Python de ingestão via RabbitMQ) vive em [`docs/trd.md`](../trd.md) e [`docs/architecture/ARCH-001-arquitetura-conceitual-osknow.md`](../architecture/ARCH-001-arquitetura-conceitual-osknow.md). Este PRD cobre comportamento de produto, fluxos de captura e regras de importação.

---

## 2. Solução Proposta

### Visão de produto

- Disponibilizar o **`OSKnow Clipper`** para **Chrome** e **Firefox** permitindo capturar páginas completas, artigos limpos, trechos selecionados, elementos específicos, imagens e tabelas com preview e edição prévia antes do envio.
- Permitir que o usuário organize a captura no ato (anotações pessoais, tags, categorias e seleção de destino `Workspace → Coleção → Caderno`), com **cache offline/temporário** para garantir que nenhuma captura se perca por falta de conexão e exportação local em Markdown.
- Garantir que a **recaptura** de uma mesma URL/origem no mesmo Caderno reconheça o documento existente e gere automaticamente uma **nova versão** sem sobrescrever o histórico.
- Habilitar a **importação individual e em lote** no Core/Backoffice para **Evernote (`.enex`)**, **PDF**, **Word (`.docx`/`.doc`)**, **Markdown (`.md`)** e outros formatos textuais/estruturados, preservando integralmente o arquivo original, extraindo texto, anexos, tags e estrutura de Cadernos, e versionando reimportações.

### Decisões de produto

1. **Preview e edição obrigatórios antes do envio no Clipper:** O usuário sempre visualiza o conteúdo extraído e pode ajustar título, texto, anotações, tags, categorias e destino antes de enviar ao Core *(premissa — confirme ou corrija)*.
2. **Resiliência offline no Clipper:** Capturas não enviadas (por ausência de rede, sessão expirada ou fechamento do popup) ficam salvas localmente em cache temporário até confirmação de recebimento pelo Core ou descarte explícito pelo usuário.
3. **Preservação absoluta do arquivo original na importação:** Todo arquivo importado é mantido intacto em sua forma original, separado do texto normalizado e dos anexos extraídos para consulta e busca.
4. **Regra uniforme de versionamento em recapturas e reimportações:** Recapturar uma página (mesma URL canônica no mesmo Caderno) ou reimportar um arquivo/nota equivalente (mesmo identificador externo ou nome/origem no mesmo Caderno) gera nova versão (`vN+1`) do documento existente *(premissa alinhada à `ADR-0003` — confirme ou corrija)*.
5. **Processamento assíncrono com status visível em importações em lote:** Importações volumosas (como `.enex` com centenas de notas ou múltiplos PDFs) são aceitas imediatamente e processadas em segundo plano com acompanhamento de progresso e relatório de falhas por item.

### Fora do escopo

- Busca semântica/híbrida e interface completa de leitura/comparação de versões na `Library` — cobertos na **Etapa 3 (`PRD-004`)**.
- Ingestão automatizada via API Keys de terceiros ou ferramentas MCP de escrita por agentes externos — cobertos na **Etapa 4 (`PRD-005`)**.
- OCR avançado de manuscritos ou transcrição de áudio/vídeo nesta etapa *(premissa — confirme ou corrija)*.

---

## 3. Funcionalidades

### US01: Captura Flexível de Conteúdo Web no `OSKnow Clipper` (Chrome e Firefox)

Como **pesquisador ou desenvolvedor**, quero **capturar páginas completas, artigos limpos, trechos selecionados, imagens ou tabelas diretamente do Chrome ou Firefox**, para **salvar conhecimento da web sem perder formatação ou contexto**.

**Rules:**
- O `Clipper` deve oferecer modos distintos de captura: `Página Completa`, `Artigo (leitura limpa)`, `Trecho Selecionado`, `Elemento Específico` (seleção visual na página), `Imagem` e `Tabela` *(premissa — confirme ou corrija)*.
- Toda captura registra automaticamente metadados de origem: URL da página, título, data/hora da captura e domínio de origem.
- O comportamento funcional e visual deve ser equivalente nos navegadores **Chrome** e **Firefox**.

**Edge cases:**
- Página com conteúdo restrito ou protegido contra scripts da extensão (ex.: páginas internas do navegador) → informar ao usuário que a página não permite captura automática e oferecer captura manual/nota rápida.
- Página muito extensa com dezenas de imagens → extrair conteúdo progressivamente e alertar caso o tamanho exceda o limite configurado pelo Workspace *(premissa — confirme ou corrija)*.

---

### US02: Preview, Edição, Organização e Exportação Local no `Clipper`

Como **usuário do `OSKnow Clipper`**, quero **revisar e editar o conteúdo capturado, adicionar anotações, tags, categorias e escolher o Workspace/Coleção/Caderno de destino (ou exportar para Markdown)**, para **enviar apenas informações limpas e bem organizadas ao OSKnow**.

**Rules:**
- Antes de salvar no servidor, o Clipper exibe o preview editável do conteúdo extraído em formato legível.
- O usuário pode adicionar **anotações próprias**, **tags**, **categorias** e selecionar o destino (`Workspace → Coleção → Caderno`) respeitando suas permissões de edição (`PRD-002`).
- O usuário pode exportar o conteúdo capturado diretamente para um arquivo **Markdown (`.md`)** local, mesmo sem enviar ao servidor.

**Edge cases:**
- Usuário possui apenas permissão de `Leitura` em um Caderno → o Caderno não deve aparecer como destino válido para salvamento (ou deve aparecer desabilitado com indicação clara).
- Usuário altera o texto no preview e acidentalmente apaga parte do conteúdo → oferecer opção de "Recapturar/Resetar preview" a partir da aba ativa antes do envio *(premissa — confirme ou corrija)*.

---

### US03: Cache Offline/Temporário e Recaptura com Versionamento

Como **usuário do `OSKnow Clipper`**, quero **que minhas capturas fiquem armazenadas localmente caso eu esteja sem conexão e que recapturar uma página já salva crie uma nova versão**, para **nunca perder trabalho em andamento nem sobrescrever versões anteriores**.

**Rules:**
- Rascunhos em edição e capturas pendentes de envio são persistidos em cache local temporário no navegador.
- Ao restabelecer conexão ou autenticação, o usuário pode reenviar as capturas pendentes com um clique ou sincronização automática configurável *(premissa — confirme ou corrija)*.
- Ao enviar uma captura cuja URL canônica já exista como documento no mesmo Caderno de destino, o sistema cria automaticamente uma **nova versão** (`vN+1`) preservando a versão anterior na `Library`.
- Após confirmação de persistência pelo Core, o item enviado é removido do cache temporário (ou marcado como sincronizado).

**Edge cases:**
- Sessão do usuário expira no momento do envio → manter a captura intacta no cache local, solicitar nova autenticação e permitir reenvio sem perda de dados.
- Quota de armazenamento local do navegador próxima do limite → alertar o usuário para enviar ou limpar rascunhos antigos acumulados.

---

### US04: Importação Individual e em Lote de Documentos no Core

Como **usuário autenticado no Backoffice**, quero **importar arquivos individuais ou em lote nos formatos Evernote (`.enex`), PDF, Word (`.docx`/`.doc`), Markdown (`.md`) e outros formatos textuais**, para **migrar acervos existentes para o OSKnow sem trabalho manual**.

**Rules:**
- A importação aceita envio individual ou em lote (múltiplos arquivos simultâneos) para um destino (`Workspace → Coleção → Caderno`) onde o usuário tenha permissão de edição.
- Formatos suportados obrigatoriamente nesta etapa: **`.enex` (Evernote)**, **`.pdf`**, **`.docx`/`.doc` (Word)**, **`.md` (Markdown)** e arquivos textuais estruturados comuns (ex.: `.txt`, `.html`) *(premissa — confirme ou corrija)*.
- No caso de arquivos **`.enex`**, o sistema deve respeitar e extrair múltiplas notas contidas no pacote, preservando títulos, conteúdo, anexos/imagens, datas originais, tags e mapeamento para Cadernos quando aplicável.
- O arquivo original enviado é preservado integralmente na `Library`, separado do conteúdo textual extraído e dos anexos.

**Edge cases:**
- Arquivo corrompido, protegido por senha (PDF criptografado) ou em formato não suportado → rejeitar ou sinalizar falha apenas para aquele item específico, sem interromper o processamento dos demais arquivos válidos do lote.
- Arquivo excede o tamanho máximo permitido por upload → rejeitar antes do processamento informando o limite vigente.

---

### US05: Versionamento Automático em Reimportações e Acompanhamento de Lote

Como **usuário que realiza importações recorrentes**, quero **acompanhar o progresso das importações em lote e ter garantia de que reimportações criam novas versões**, para **saber o que foi importado com sucesso e manter o histórico íntegro**.

**Rules:**
- Cada lote de importação gera um registro de acompanhamento exibindo status geral e status por item (`pendente`, `processando`, `concluído`, `erro` com motivo legível).
- Reimportar um arquivo ou nota já existente no mesmo Caderno/contexto (identificado por origem/identificador externo ou mesmo nome de arquivo no contexto) cria uma **nova versão** do documento, mantendo arquivo original e conteúdo extraído de cada versão *(premissa — confirme ou corrija)*.
- Falhas parciais em um lote permitem reprocessamento ou correção apenas dos itens que falharam.

**Edge cases:**
- Reimportação de arquivo idêntico sem nenhuma alteração de conteúdo (mesmo hash) → registrar evento informativo ou evitar duplicação desnecessária de versão idêntica conforme política configurada *(premissa — confirme ou corrija)*.
- Worker de ingestão indisponível no momento do upload → enfileirar solicitação de forma durável para processamento automático assim que o serviço retornar, mantendo status `pendente` visível ao usuário.

---

## 4. Fluxo de Negócio

```text
[Origem 1: Clipper]                           [Origem 2: Importação no Backoffice]
Captura página/trecho                         Seleciona .enex / PDF / Word / .md (1 ou lote)
   │                                             │
   ▼                                             ▼
Preview + Edição + Tags + Destino             Valida formato, tamanho e permissão no Caderno
   │                                             │
   ├── Sem rede/auth ──▶ Cache local             └── Preserva arquivo original na Library
   └── Online ─────────▶ Envia ao Core                  │
                             │                          ▼
                             └──────────┬───────────────┘
                                        ▼
                         Documento já existe no Caderno?
                            ├── Sim ──▶ Cria nova versão (vN+1) + extrai conteúdo/anexos
                            └── Não ──▶ Cria documento (v1) + extrai conteúdo/anexos
```

---

## 5. Critérios de Aceite

### 5a. Critérios de aceite da feature

| Critério | Razão de negócio | Como verificar (observável) |
|---|---|---|
| `OSKnow Clipper` funciona nos navegadores Chrome e Firefox em todos os modos de captura | Garantir adoção nos dois principais navegadores alvo | Executar captura de página, artigo, trecho, imagem e tabela em ambos os navegadores |
| Preview editável com tags, categorias, anotações, destino e exportação `.md` | Evitar poluição da base de conhecimento com lixo visual | Editar captura no preview, adicionar tag, exportar `.md` e salvar no Caderno |
| Cache offline preserva captura quando API está inacessível e permite reenvio posterior | Evitar perda de conteúdo pesquisado em conexões instáveis | Simular queda de rede, capturar página, reabrir extensão e enviar ao reconectar |
| Importação de `.enex` extrai todas as notas, tags e anexos preservando arquivo original | Viabilizar migração real de acervos do Evernote | Importar arquivo `.enex` multi-nota e conferir notas, imagens anexas e arquivo original preservado |
| Importação de PDF, `.docx`/`.doc` e `.md` (individual e em lote) extrai conteúdo e trata falhas por item | Permitir migração heterogênea sem travar lote por um arquivo ruim | Enviar lote misto contendo 1 arquivo inválido e verificar processamento dos válidos + erro claro no inválido |
| Recaptura no Clipper e reimportação de arquivo no mesmo Caderno criam versão `v2` | Preservar histórico sem sobrescrita destrutiva | Recapturar mesma URL e reimportar mesmo documento e confirmar criação de nova versão mantendo `v1` |

### 5b. Métricas de sucesso

| Métrica | Baseline (fonte) | Meta | Prazo | Mín. aceitável | Responsável |
|---|---|---|---|---|---|
| Taxa de sucesso na captura de páginas web comuns (artigos/docs) no Clipper | A levantar (Etapa 2) | >= 95% em páginas padrão | Fim da Etapa 2 | >= 90% | Product Owner / QA |
| Taxa de sucesso na extração de lotes `.enex`, PDF, Word e Markdown válidos | A levantar (Etapa 2) | >= 98% dos arquivos válidos | Fim da Etapa 2 | >= 95% | Engenharia / QA |
| Perda de capturas em cenários de falha de rede durante uso do Clipper | 0 perdas toleradas | 0 perdas (100% retidas em cache local) | Fim da Etapa 2 | 0 perdas | QA |

---

## 6. Milestones

### Milestone 1: `OSKnow Clipper` (Chrome e Firefox) Completo

**Por que é um marco:** Permite aos usuários capturar conhecimento diretamente da web com qualidade, organização prévia e resiliência offline.

**Funcionalidades:** US01, US02, US03

**Checklist de aceite:**
- [ ] Captura de página completa, artigo, trecho, elemento, imagem e tabela funcionando no Chrome e Firefox
- [ ] Preview editável, anotações, tags, categorias, seleção de destino e exportação `.md` funcionais
- [ ] Cache offline/temporário preservando capturas pendentes e recaptura gerando nova versão no Core

**Aprovador:** Product Owner / Tech Lead

### Milestone 2: Pipeline de Importação Individual e em Lote no Core

**Por que é um marco:** Habilita a migração de bibliotecas existentes (Evernote, PDFs, Word, Markdown) com preservação de originais e versionamento seguro.

**Funcionalidades:** US04, US05

**Checklist de aceite:**
- [ ] Importação funcional de `.enex`, PDF, `.docx`/`.doc` e `.md` (individual e em lote)
- [ ] Arquivos originais preservados separadamente do conteúdo extraído e anexos
- [ ] Painel/consulta de status do lote com detalhamento por item e versionamento em reimportações

**Aprovador:** Product Owner / Tech Lead

---

## 7. Riscos e Dependências

| Risco | Impacto | Mitigação | Status |
|---|---|---|---|
| Diferenças de APIs WebExtensions entre Chrome e Firefox causarem regressões | Médio | Validar build e testes nos dois navegadores a cada entrega | Monitorando |
| Arquivos `.enex` ou PDFs muito grandes/complexos causarem timeout ou falha de memória | Alto | Processamento assíncrono em fila com limites explícitos e isolamento por item | Monitorando |
| Sites com renderização dinâmica pesada (SPAs) dificultarem extração Readability | Médio | Oferecer captura por trecho/elemento selecionado como alternativa imediata | Mitigado |

**Dependências:**

| Dependência | Tipo | Status | Impacto se bloqueado |
|---|---|---|---|
| `PRD-002` (Etapa 1 — Foundation: Auth, Cadernos, Permissões e Versionamento Base) | Interna | Rascunho | Bloqueia envio autenticado do Clipper, seleção de Cadernos e persistência de versões |

---

## 8. Referências

- [PRD-001: Visão Mestre e Requisitos do OSKnow](./PRD-001-visao-e-requisitos-osknow.md)
- [PRD-002: Etapa 1 — Foundation](./PRD-002-etapa-1-foundation.md)
- [ARCH-001: Arquitetura Conceitual](../architecture/ARCH-001-arquitetura-conceitual-osknow.md)
- [TRD — Technical Requirements Document](../trd.md)
- [ADR-0001](../decisions/0001-stack-microsservicos-e-backoffice.md), [ADR-0002](../decisions/0002-persistencia-mensageria-busca-e-observabilidade.md), [ADR-0003](../decisions/0003-modelo-dados-multitenant-sessao-e-licenca.md)

---

## 9. Registro de Decisões

- **2026-12-17:** Definido `depends_on: ["002"]` porque tanto o `Clipper` quanto o pipeline de importação dependem da autenticação, permissões por Caderno e base de versionamento entregues na Etapa 1 (`PRD-002`).
- **2026-12-17:** Incluída a exportação local em Markdown e o cache offline como requisitos de primeira classe do `Clipper` para garantir autonomia do usuário mesmo fora de linha.
