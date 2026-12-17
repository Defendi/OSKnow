---
prd_number: "004"
status: pronto
priority: alta
created: 2026-12-17
depends_on: ["002", "003"]
references:
  - "docs/prds/PRD-001-visao-e-requisitos-osknow.md"
  - "docs/prds/PRD-002-etapa-1-foundation.md"
  - "docs/prds/PRD-003-etapa-2-capture.md"
  - "docs/architecture/ARCH-001-arquitetura-conceitual-osknow.md"
  - "docs/trd.md"
  - "docs/decisions/0002-persistencia-mensageria-busca-e-observabilidade.md"
  - "docs/decisions/0003-modelo-dados-multitenant-sessao-e-licenca.md"
---

# PRD 004: Etapa 3 — Knowledge (`OSKnow Library`, `OSKnow Search` e Experiência Completa em Cadernos)

## 1. Contexto

- **Produto/área:** OSKnow (`OSKnow Library`, `OSKnow Search` e `Backoffice HTML5`).
- **Estado atual:** Após as Etapas 1 e 2 (`PRD-002` e `PRD-003`), o usuário consegue autenticar-se, navegar em Cadernos básicos, capturar páginas pelo `Clipper` e importar acervos (`.enex`, PDF, Word, Markdown), mas ainda não conta com gestão avançada da biblioteca, comparação/restauração de versões, relacionamentos entre documentos ou busca híbrida inteligente.
- **Problema:** Capturar e importar milhares de documentos sem um mecanismo robusto de organização e recuperação transforma a base em um repositório passivo onde é difícil encontrar informações relevantes, auditar mudanças entre versões ou conectar conteúdos relacionados.

> **Contexto técnico** (`PostgreSQL FTS + pgvector`, ranking híbrido RRF, adaptador de embeddings plugável e storage Library) vive em [`docs/trd.md`](../trd.md) e [`docs/decisions/0002-persistencia-mensageria-busca-e-observabilidade.md`](../decisions/0002-persistencia-mensageria-busca-e-observabilidade.md).

---

## 2. Solução Proposta

### Visão de produto

- Consolidar a **`OSKnow Library`** com separação completa e navegável entre conteúdo original (arquivo bruto/snapshot), conteúdo processado (texto limpo/estruturado), anexos/imagens, metadados, tags, categorias e relacionamentos cruzados entre documentos.
- Oferecer gestão completa do **histórico de versões**, permitindo consultar versões anteriores, comparar diferenças e restaurar uma versão anterior (gerando uma nova versão no topo do histórico, sem apagar o passado).
- Entregar o **`OSKnow Search`** com busca textual exata, busca por metadados, busca semântica/vetorial e **busca híbrida** com ranking de relevância e filtros combinados por Workspace, Coleção, Caderno, tag e origem — sempre respeitando estritamente as permissões do usuário.
- Evoluir o **Backoffice HTML5** para a experiência completa de leitura, organização e busca em **Cadernos**.

### Decisões de produto

1. **Restauração não destrutiva de versão:** Restaurar a versão `v1` de um documento que está na `v3` não apaga `v2` nem `v3`; cria uma versão `v4` com o conteúdo da `v1`, preservando a linha do tempo integral *(premissa — confirme ou corrija)*.
2. **Busca estritamente filtrada por permissão (Zero Leakage):** O `OSKnow Search` jamais pode retornar trechos, títulos ou contagem de documentos de Workspaces, Coleções ou Cadernos aos quais o usuário não tenha permissão de leitura.
3. **Transparência entre original e processado:** O usuário pode ler o conteúdo processado otimizado no Backoffice e, a qualquer momento, baixar ou visualizar o arquivo/snapshot original e seus anexos.
4. **Indexação automática e assíncrona:** Todo documento criado, atualizado, recapturado ou importado entra automaticamente no fluxo de indexação textual e vetorial sem exigir ação manual do usuário *(premissa — confirme ou corrija)*.

### Fora do escopo

- Exposição da busca e recuperação para sistemas externos via API Keys ou para agentes externos via MCP Server — cobertos na **Etapa 4 (`PRD-005`)**.
- Geração de respostas conversacionais (chat com LLM embutido) dentro do OSKnow — o OSKnow é infraestrutura de conhecimento e recuperação, independente de fornecedor de IA (`PRD-001`).
- Edição colaborativa em tempo real estilo Google Docs (múltiplos cursores simultâneos) *(premissa — confirme ou corrija)*.

---

## 3. Funcionalidades

### US01: Gestão Completa na `OSKnow Library` (Original, Processado, Anexos e Metadados)

Como **usuário do OSKnow**, quero **acessar separadamente o conteúdo processado, o arquivo/snapshot original, os anexos e os metadados completos de um documento**, para **ler com conforto sem perder acesso à fonte autêntica**.

**Rules:**
- Cada documento exibe claramente: conteúdo processado formatado para leitura, metadados (autor, origem, URL/arquivo de origem, datas, tags, categorias), lista de anexos/imagens com download e acesso ao arquivo original bruto.
- O usuário com permissão de edição pode atualizar tags, categorias, metadados descritivos e mover o documento entre Cadernos/Coleções dentro do mesmo Workspace.
- Mover um documento para outro Caderno preserva todo o seu histórico de versões e anexos, passando a aplicar as permissões do novo Caderno de destino *(premissa — confirme ou corrija)*.

**Edge cases:**
- Documento recém-importado ainda em processamento de extração → exibir arquivo original disponível e indicação clara de "Processamento em andamento", atualizando automaticamente quando concluir.
- Tentativa de mover documento para Caderno onde o usuário só possui permissão de `Leitura` → bloquear movimentação com mensagem de permissão insuficiente.

---

### US02: Relacionamentos e Referências Cruzadas entre Documentos

Como **pesquisador ou gestor de conhecimento**, quero **vincular documentos relacionados e visualizar referências cruzadas dentro do Workspace**, para **navegar por tópicos conectados sem duplicar conteúdo**.

**Rules:**
- Usuários com permissão de edição podem criar e remover vínculos bidirecionais ou direcionados ("relacionado a", "substitui", "referencia") entre documentos do mesmo Workspace *(premissa — confirme ou corrija)*.
- Ao visualizar um documento, o usuário vê apenas os documentos relacionados aos quais possui permissão de leitura.
- Documentos capturados/importados da mesma fonte ou com referências detectadas podem sugerir ou registrar vínculos de origem.

**Edge cases:**
- Usuário tenta vincular documento de um Workspace diferente → bloquear vínculo para preservar isolamento multi-tenant.
- Um documento relacionado tem sua permissão restringida ou é excluído → remover da visualização de usuários não autorizados sem quebrar a leitura do documento principal.

---

### US03: Consulta, Comparação e Restauração de Histórico de Versões

Como **editor ou auditor de conteúdo**, quero **listar todas as versões de um documento, comparar diferenças entre duas versões e restaurar uma versão anterior**, para **reverter alterações indesejadas com total segurança**.

**Rules:**
- A aba/seção de histórico lista todas as versões (`v1` até `vN`) com data/hora, autor, origem da versão (manual, Clipper, importação ou restauração) e resumo/tamanho.
- O usuário pode visualizar o conteúdo de qualquer versão anterior e comparar lado a lado (diff textual) duas versões selecionadas.
- Usuários com permissão de edição podem restaurar qualquer versão anterior, o que cria uma nova versão (`vN+1`) com o conteúdo e metadados restaurados.

**Edge cases:**
- Documento possui apenas a versão `v1` → exibir histórico com `v1` e desabilitar comparação/restauração até haver ao menos duas versões.
- Restauração acionada em versão que possuía anexos diferentes → preservar referências aos anexos da versão restaurada na nova versão criada *(premissa — confirme ou corrija)*.

---

### US04: `OSKnow Search` (Textual, Metadados, Semântica e Híbrida)

Como **usuário buscando informação**, quero **pesquisar na biblioteca combinando palavras-chave, metadados, significado semântico e filtros estruturados**, para **encontrar exatamente o documento ou trecho necessário mesmo sem lembrar os termos exatos**.

**Rules:**
- O mecanismo de busca suporta quatro modos/capacidades integráveis: busca textual exata, busca por metadados (título, autor, origem), busca semântica/vetorial e busca híbrida (combinando relevância lexical e semântica).
- Filtros obrigatórios disponíveis: `Workspace`, `Coleção`, `Caderno`, `Tag`, `Categoria`, `Origem` (Clipper, `.enex`, PDF, Word, Markdown, manual) e intervalo de datas *(premissa — confirme ou corrija)*.
- Os resultados são ordenados por relevância e exibem título, Caderno/Coleção, tags, origem e trecho destacado (snippet) correspondente à consulta.
- Todos os resultados respeitam rigorosamente as permissões de leitura do usuário autenticado.

**Edge cases:**
- Consulta sem resultados → retornar lista vazia com sugestão de remover filtros ativos ou alternar modo de busca, sem erro.
- Documento ainda sem vetor semântico gerado (em fila de indexação) → permanecer encontrável via busca textual e por metadados imediatamente após extração.
- Consulta com caracteres especiais ou operadores inválidos de busca → sanitizar entrada e tratar como busca literal segura sem gerar erro interno.

---

### US05: Experiência Completa de Leitura, Organização e Busca em Cadernos no Backoffice HTML5

Como **usuário final do Backoffice HTML5**, quero **uma interface fluida para ler documentos em Cadernos, organizar tags/categorias/relacionamentos, inspecionar versões e realizar buscas filtradas**, para **usar o OSKnow como minha ferramenta diária de consulta e gestão de conhecimento**.

**Rules:**
- O Backoffice HTML5 integra barra de busca global e filtros contextuais (por Coleção/Caderno atual ou em todo o Workspace).
- A tela de leitura de documento apresenta navegação por Caderno, visualizador limpo do conteúdo processado, painel de metadados/tags/anexos, lista de documentos relacionados e acesso direto ao histórico de versões e ao arquivo original.
- Ações de organização em lote no Caderno (ex.: aplicar tag ou mover múltiplos documentos) estão disponíveis para usuários com permissão de edição *(premissa — confirme ou corrija)*.

**Edge cases:**
- Conteúdo processado muito longo ou com tabelas largas → manter layout responsivo e legível no Backoffice HTML5 sem quebra horizontal da página.

---

## 4. Fluxo de Negócio

```text
Usuário digita consulta no Backoffice Search
   │
   ▼
Aplica filtros (Workspace / Coleção / Caderno / Tag / Origem)
   │
   ▼
Motor Search executa consulta (Textual / Semântica / Híbrida)
   │  (Filtra estritamente por permissões de leitura do usuário)
   ▼
Retorna resultados rankeados com snippets
   │
   ▼
Usuário abre Documento na Library (Backoffice)
   ├── Lê conteúdo processado / baixa original ou anexos
   ├── Navega em documentos relacionados
   ├── Edita tags / categorias / move de Caderno
   └── Abre Histórico ──▶ Compara versões ──▶ Restaura versão (gera vN+1)
```

---

## 5. Critérios de Aceite

### 5a. Critérios de aceite da feature

| Critério | Razão de negócio | Como verificar (observável) |
|---|---|---|
| Separação visível entre conteúdo original, processado, anexos e metadados | Garantir integridade da fonte e conforto de leitura | Abrir documento importado (PDF ou `.enex`) e verificar leitura formatada + download do original e anexos |
| Comparação e restauração de versão cria `vN+1` sem apagar histórico | Permitir recuperação segura de erros de edição/importação | Comparar `v1` e `v2`, restaurar `v1` e confirmar criação de `v3` mantendo `v1` e `v2` intactas |
| Busca híbrida retorna resultados relevantes em < 1,5s para biblioteca padrão do Workspace | Garantir fluidez na experiência de consulta humana | Executar busca com e sem filtros no Backoffice e medir tempo até exibição dos resultados |
| Busca respeita estritamente permissões de Coleção/Caderno | Evitar vazamento de títulos ou snippets restritos | Buscar termo presente em Caderno privado com usuário sem acesso e confirmar 0 resultados retornados |
| Filtros por Workspace, Coleção, Caderno, tag e origem combináveis | Permitir refino preciso em bibliotecas extensas | Aplicar filtros combinados e confirmar que todos os resultados atendem simultaneamente aos critérios |

### 5b. Métricas de sucesso

| Métrica | Baseline (fonte) | Meta | Prazo | Mín. aceitável | Responsável |
|---|---|---|---|---|---|
| Latência de resposta da busca híbrida no Backoffice (p95) | A levantar (Etapa 3) | <= 1,0s | Fim da Etapa 3 | <= 2,0s | Engenharia / QA |
| Precisão de autorização em buscas (documentos indevidos retornados) | 0 tolerados | 0 vazamentos | Fim da Etapa 3 | 0 vazamentos | Segurança / QA |
| Cobertura de indexação de documentos ingeridos na Etapa 2 | 0% (antes da Etapa 3) | 100% dos documentos válidos indexados | Fim da Etapa 3 | >= 99% | Engenharia |

---

## 6. Milestones

### Milestone 1: `OSKnow Library` Completa (Original/Processado, Relacionamentos e Versionamento)

**Por que é um marco:** Transforma o repositório em uma biblioteca viva, rastreável e navegável com controle total de versões e vínculos.

**Funcionalidades:** US01, US02, US03

**Checklist de aceite:**
- [ ] Acesso separado a conteúdo processado, arquivo original, anexos e metadados
- [ ] Criação e visualização de relacionamentos entre documentos respeitando permissões
- [ ] Histórico de versões com comparação textual e restauração não destrutiva (`vN+1`)

**Aprovador:** Product Owner / Tech Lead

### Milestone 2: `OSKnow Search` Híbrido e Experiência Completa em Cadernos

**Por que é um marco:** Entrega busca textual, semântica e híbrida com filtros completos integrada à experiência definitiva de Cadernos no Backoffice HTML5.

**Funcionalidades:** US04, US05

**Checklist de aceite:**
- [ ] Busca textual, por metadados, semântica e híbrida operacionais com ranking de relevância
- [ ] Filtros por Workspace, Coleção, Caderno, tag e origem funcionais e isolados por permissão
- [ ] Backoffice HTML5 completo para leitura, organização, busca e gestão de versões em Cadernos

**Aprovador:** Product Owner / Tech Lead

---

## 7. Riscos e Dependências

| Risco | Impacto | Mitigação | Status |
|---|---|---|---|
| Qualidade ou idioma dos embeddings afetar relevância semântica em português/inglês | Médio | Combinar busca semântica com FTS lexical (busca híbrida) e manter provedor de embeddings plugável | Monitorando |
| Reindexação de grandes acervos impactar tempo de resposta da busca online | Médio | Processar indexação e geração de vetores de forma assíncrona via fila | Monitorando |
| Filtros de permissão tornarem consultas de busca lentas em bibliotecas grandes | Alto | Projetar autorização integrada à consulta desde o desenho da especificação | Pendente |

**Dependências:**

| Dependência | Tipo | Status | Impacto se bloqueado |
|---|---|---|---|
| `PRD-002` (Etapa 1 — Núcleo Multi-Tenant, Permissões e Versionamento Base) | Interna | Rascunho | Bloqueia estrutura de permissões, Cadernos e versões |
| `PRD-003` (Etapa 2 — Captura e Importação de Documentos) | Interna | Rascunho | Bloqueia disponibilidade de originais, anexos e conteúdos extraídos para a `Library` e `Search` |

---

## 8. Referências

- [PRD-001: Visão Mestre e Requisitos do OSKnow](./PRD-001-visao-e-requisitos-osknow.md)
- [PRD-002: Etapa 1 — Foundation](./PRD-002-etapa-1-foundation.md)
- [PRD-003: Etapa 2 — Capture](./PRD-003-etapa-2-capture.md)
- [ARCH-001: Arquitetura Conceitual](../architecture/ARCH-001-arquitetura-conceitual-osknow.md)
- [TRD — Technical Requirements Document](../trd.md)
- [ADR-0002](../decisions/0002-persistencia-mensageria-busca-e-observabilidade.md), [ADR-0003](../decisions/0003-modelo-dados-multitenant-sessao-e-licenca.md)

---

## 9. Registro de Decisões

- **2026-12-17:** Definido `depends_on: ["002", "003"]` pois a organização completa da `Library` e a busca híbrida operam sobre os documentos, anexos e originais capturados/importados na Etapa 2 (`PRD-003`) e sobre a estrutura multi-tenant da Etapa 1 (`PRD-002`).
- **2026-12-17:** Formalizada a regra de restauração não destrutiva (`vN+1`) para manter consistência com o princípio de histórico imutável da `ADR-0003`.
