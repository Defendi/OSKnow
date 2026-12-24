---
prd_number: "008"
status: pronto
priority: alta
created: 2026-12-24
issue: "OSK-53, OSK-54, OSK-55, OSK-56"
depends_on: ["002", "003", "004", "005", "006", "007"]
references:
  - "docs/prds/PRD-002-etapa-1-foundation.md"
  - "docs/prds/PRD-003-etapa-2-capture.md"
  - "docs/prds/PRD-004-etapa-3-knowledge.md"
  - "docs/prds/PRD-005-etapa-4-agents-e-integracoes.md"
  - "docs/prds/PRD-006-etapa-5-maturity.md"
  - "docs/prds/PRD-007-lldap-admin-e-menu-contexto.md"
  - "docs/trd.md"
  - "docs/decisions/0001-stack-microsservicos-e-backoffice.md"
  - "docs/decisions/0002-persistencia-mensageria-busca-e-observabilidade.md"
  - "docs/decisions/0003-modelo-dados-multitenant-sessao-e-licenca.md"
---

# PRD 008: Experiência de Escrita, Produtividade, Portabilidade e Ecossistema Open Source White-Label

## 1. Contexto

- **Produto/área:** OSKnow (`Backoffice HTML5`, `Core`, `API de Gerenciamento`, `Serviço de Ingestão`, `Mensageria/Workers` e `Camada de Configuração Pública`).
- **Estado atual:** O OSKnow já conta com núcleo multi-tenant, versionamento imutável de documentos, captura via extensão Web Clipper, organização em Coleções e Cadernos, busca híbrida, API REST/MCP, autenticação via Google SSO e LLDAP com segregação RBAC, Painel Administrativo com cotas dinâmicas por workspace e menu de contexto na sidebar. Entretanto, o editor ainda é baseado em texto Markdown simples sem barra visual ou pré-visualização dividida, não há comparador visual entre versões, faltam aceleradores de navegação e recuperação de notas apagadas, a exportação e o compartilhamento externo de conhecimento são limitados, não existe despacho de eventos via Webhooks nem recaptura automática de URLs, e a identidade visual e flags de autenticação da instância ainda possuem acoplamento estático.
- **Problema:**
  1. **Atrito na escrita, revisão e anexação de mídia (OSK-53):** Usuários precisam memorizar sintaxe Markdown sem preview simultâneo, não conseguem comparar visualmente o que mudou entre versões (incluindo páginas recapturadas pelo Web Clipper), repetem estruturas comuns por ausência de templates e não conseguem arrastar imagens ou arquivos diretamente para o editor.
  2. **Lentidão na navegação diária e risco de perda acidental (OSK-54):** Sem uma paleta de comandos por teclado, favoritos, histórico de recentes, lixeira recuperável e backlinks automáticos, o trabalho cotidiano em bases extensas exige cliques excessivos e aumenta o risco de exclusões irreversíveis ou notas isoladas.
  3. **Baixa portabilidade e compartilhamento restrito (OSK-55):** Equipes precisam levar notas, seleções, cadernos ou workspaces inteiros para fora da plataforma em formatos abertos (Markdown, PDF editorial) ou compatíveis com Microsoft OneNote, além de compartilhar notas específicas em modo somente-leitura com públicos externos sem criar contas.
  4. **Integração reativa limitada e barreiras para adoção open source (OSK-56):** Sistemas externos (GoTryx, n8n, NiFi, Zapier, Slack, Discord e backends próprios) não recebem notificações em tempo real via Webhooks assinados; páginas capturadas por URL ficam desatualizadas sem recaptura periódica; e organizações que hospedam o OSKnow em modo self-hosted não conseguem personalizar marca, textos, provedores de login e parâmetros padrão sem editar código-fonte.

> **Contexto técnico** (contratos REST, filas RabbitMQ para entregas/retries de webhooks e agendamentos, validação de magic bytes e armazenamento de anexos, proteção anti-SSRF, sanitização HTML e variáveis de ambiente) vive em [`docs/trd.md`](../trd.md) e nas especificações técnicas derivadas. Este PRD define exclusivamente o comportamento, as regras de negócio e os critérios de aceite de produto.

---

## 2. Solução Proposta

### Visão de produto

- **Experiência de Escrita e Leitura (OSK-53):** Evoluir o editor do Backoffice com comparador visual de versões (Diff unificado e lado a lado), biblioteca de templates embutidos e personalizados por workspace, toolbar visual em 1 clique com alternância entre modos **Editar**, **Dividido (Split View)** e **Leitura** (preview sanitizado em tempo real), e **Drag & Drop** seguro de imagens e arquivos com inserção automática no cursor.
- **Navegação e Produtividade (OSK-54):** Introduzir **Command Palette (`Ctrl+K` / `Cmd+K`)** operável 100% por teclado, seções **Favoritos** e **Recentes** na sidebar, **Lixeira recuperável (30 dias)** com restauração e exclusão definitiva, e detecção automática de **Backlinks (`[[Título da Nota]]`)** exibidos na coluna direita.
- **Portabilidade e Compartilhamento (OSK-55):** Disponibilizar exportação flexível (Nota atual, Notas selecionadas, Caderno inteiro ou Workspace) em **Markdown (`.md`/`.zip`)**, **PDF editorial limpo** e **padrão compatível com Microsoft OneNote** (hierarquia Caderno → Seções → Páginas com anexos), além de **links públicos somente-leitura** (`/share/:token`) com token de alta entropia, expiração opcional e revogação imediata.
- **Ecossistema, Webhooks e Open Source White-Label (OSK-56):** Entregar **Gestor de Webhooks genérico** (por workspace e visão global administrativa) com assinatura HMAC-SHA256, retries via RabbitMQ, histórico de entregas, envio de teste e proteção anti-SSRF; **recaptura periódica de URLs** versionando apenas quando o conteúdo mudar; e **configuração White-Label/Open Source abrangente** via `GET /api/v1/config/public` alimentado por variáveis de ambiente sem expor segredos.

### Decisões de produto

1. **Entrega incremental em 4 marcos independentes de valor:** As melhorias são organizadas em 4 milestones sequenciais alinhados aos cards `OSK-53`, `OSK-54`, `OSK-55` e `OSK-56`, permitindo validação e liberação contínua de cada capacidade sem acoplamento desnecessário.
2. **Isolamento multi-tenant inegociável em todas as novas entidades:** Templates personalizados, favoritos, recentes, lixeira, backlinks, exportações, links de compartilhamento, webhooks e agendamentos de recaptura pertencem estritamente ao `workspace_id` de origem, respeitando também o status do workspace (`Ativo`/`Suspenso`) e a cota configurada.
3. **Segurança por padrão em conteúdo, compartilhamento e rede:** Todo preview Markdown e view pública passa por sanitização contra XSS; tokens de compartilhamento nunca são armazenados em texto claro (apenas hash SHA-256); e tanto Webhooks quanto recaptura de URLs aplicam proteção anti-SSRF por padrão, bloqueando endereços privados, loopback e metadata de nuvem salvo allowlist explícita.
4. **Versionamento sem ruído na recaptura periódica:** A recaptura agendada de URLs só cria nova versão imutável e dispara o evento `document.versioned` quando o hash do conteúdo extraído diferir da versão vigente, evitando poluição do histórico.
5. **White-label sem fork de código:** Toda personalização de marca, rótulos de autenticação corporativa, ativação independente de provedores de login e padrões operacionais da instância deve ser configurável por variáveis de ambiente e exposta de forma segura em `GET /api/v1/config/public`.

### Fora do escopo

- Edição colaborativa em tempo real estilo CRDT/multi-cursor simultâneo no mesmo documento *(premissa — confirme ou corrija)*.
- Sincronização bidirecional contínua via API proprietária da Microsoft Graph / OneNote Online (a entrega cobre exportação em pacote compatível estruturado) *(premissa — confirme ou corrija)*.
- Comentários públicos, edição colaborativa anônima ou proteção por senha individual em links `/share/:token` nesta entrega *(premissa — confirme ou corrija)*.
- Marketplace público de templates comunitários entre instâncias distintas do OSKnow.
- Personalização arbitrária de CSS/HTML customizado via painel web para White-Label (a configuração ocorre via variáveis de ambiente e tokens semânticos nativos).

---

## 3. Funcionalidades

### US01: Comparador Visual de Versões (Diff) (OSK-53)

Como **usuário do OSKnow**, quero **comparar visualmente quaisquer duas versões de um documento destacando adições e remoções em modo unificado ou lado a lado**, para **auditar alterações manuais ou atualizações recapturadas pelo Web Clipper com rapidez e precisão**.

**Rules:**
- Na tela de histórico de versões do documento, o usuário pode selecionar quaisquer duas versões disponíveis (`vA` como base e `vB` como comparação, ex.: `v1` vs `v2` ou `v2` vs versão atual).
- O comparador oferece alternância entre visualização **Unificada (inline)** e **Lado a Lado (split)**.
- Linhas ou trechos adicionados são destacados em **verde** e removidos em **vermelho**, com suporte completo aos temas claro e escuro e indicação visual não dependente apenas de cor (prefixos `+` e `-`).
- O comparador funciona tanto para documentos editados manualmente no Backoffice quanto para páginas capturadas e recapturadas pelo Web Clipper ou por recaptura periódica.
- Metadados básicos das duas versões comparadas (número da versão, data/hora e autor/origem) são exibidos no cabeçalho da comparação.

**Edge cases:**
- Documento possui apenas uma versão (`v1`) → desabilitar a comparação ou exibir aviso claro de que são necessárias ao menos duas versões para comparar.
- Duas versões selecionadas possuem conteúdo textual idêntico (ex.: apenas alteração de metadados) → exibir estado claro "Nenhuma diferença textual encontrada entre as versões selecionadas".
- Documento muito extenso com centenas de alterações → manter rolagem fluida e oferecer colapso de trechos inalterados *(premissa — confirme ou corrija)*.

---

### US02: Templates de Notas Embutidos e Personalizados por Workspace (OSK-53)

Como **usuário do OSKnow**, quero **criar notas a partir de templates prontos ou salvar meus próprios modelos reutilizáveis no workspace**, para **padronizar atas, runbooks, procedimentos e especificações sem reescrever estruturas repetitivas**.

**Rules:**
- A plataforma disponibiliza 4 templates embutidos prontos para uso em qualquer workspace:
  1. **Ata de Reunião**
  2. **Runbook**
  3. **Procedimento Operacional**
  4. **Especificação Técnica**
- Ao criar uma nova nota, o usuário pode iniciar em branco ou escolher um template (embutido ou personalizado do workspace ativo), pré-preenchendo título sugerido e corpo Markdown.
- O usuário pode **salvar uma nota atual como template personalizado** (informando nome e descrição opcional), **listar** todos os templates disponíveis e **deletar** templates personalizados do workspace.
- Templates personalizados são estritamente isolados por `workspace_id` — nenhum template criado em um workspace é visível ou acessível em outro workspace.
- Templates embutidos não podem ser deletados nem sobrescritos pelos usuários.
- Criar ou deletar templates personalizados respeita o status do workspace (`Suspenso` bloqueia escrita).

**Edge cases:**
- Tentativa de criar template personalizado com nome vazio ou duplicado no mesmo workspace → rejeitar com mensagem clara de validação.
- Exclusão de um template personalizado já utilizado para criar notas anteriores → remover apenas o template, mantendo intactas todas as notas já criadas a partir dele.
- Workspace suspenso tenta salvar ou excluir template personalizado → bloquear ação informando que o workspace está suspenso.

---

### US03: Toolbar Visual de Formatação e Split View Markdown (OSK-53)

Como **usuário do OSKnow**, quero **utilizar uma barra visual de formatação em 1 clique e alternar entre os modos Editar, Dividido (Split View) e Leitura com preview em tempo real**, para **escrever e revisar documentação rica com produtividade mesmo sem decorar sintaxe Markdown**.

**Rules:**
- O editor disponibiliza uma **toolbar visual** com ações em 1 clique para:
  - Títulos (`H1`, `H2`, `H3`)
  - **Negrito** e *Itálico*
  - Lista com marcadores e **Checklist** (`- [ ]`)
  - Bloco/trecho de **Código**
  - **Callout** (bloco de destaque/aviso)
  - **Link**
  - **Tabela**
- Ao acionar um botão da toolbar com texto selecionado, a formatação envolve a seleção; sem seleção, insere o marcador/snippet na posição do cursor mantendo o foco no editor.
- O cabeçalho do editor permite alternar livremente entre 3 modos de visualização:
  1. **Editar** (somente área de escrita Markdown)
  2. **Dividido (Split View)** (editor à esquerda e preview renderizado à direita, atualizados em tempo real)
  3. **Leitura** (somente conteúdo renderizado limpo).
- Todo o HTML renderizado no preview (Split View e Leitura) passa obrigatoriamente por **sanitização estrita contra XSS** (bloqueando scripts inline, manipuladores `on*` e URIs perigosas).
- A barra visual, o editor e o preview respeitam integralmente os temas claro e escuro do Backoffice.

**Edge cases:**
- Documento contém HTML malicioso ou `<script>` inserido no Markdown → sanitizar removendo elementos/atributos inseguros sem quebrar a renderização do restante da nota.
- Viewport estreito/mobile em modo **Dividido** → empilhar painéis verticalmente ou sugerir alternância entre Editar e Leitura para preservar legibilidade *(premissa — confirme ou corrija)*.

---

### US04: Drag & Drop de Imagens e Arquivos no Editor (OSK-53)

Como **usuário do OSKnow**, quero **arrastar e soltar imagens ou arquivos diretamente no editor para anexá-los ao documento e inseri-los automaticamente na posição do cursor**, para **enriquecer notas com diagramas, capturas de tela e PDFs sem etapas manuais de hospedagem externa**.

**Rules:**
- O usuário pode arrastar e soltar arquivos diretamente sobre a área do editor (além de botão de upload na toolbar e colar imagem da área de transferência *(premissa — confirme ou corrija)*).
- Formatos aceitos inicialmente: imagens (`PNG`, `JPEG`, `WebP`) e documentos/anexos (`PDF` e demais tipos permitidos pela política de segurança da instância).
- No backend, todo upload valida obrigatoriamente:
  1. **Magic bytes** reais do arquivo (não confiando apenas na extensão ou `Content-Type` informado pelo cliente);
  2. **Limite máximo de tamanho** por arquivo configurado na instância;
  3. **Status do workspace** (bloqueando se `Suspenso`) e **cota do workspace** aplicável.
- Após upload bem-sucedido, o arquivo é salvo como anexo vinculado ao documento e ao `workspace_id`, e o editor insere automaticamente na posição atual do cursor:
  - Para imagens: sintaxe Markdown de imagem com **preview inline seguro**;
  - Para PDFs e demais arquivos: link Markdown identificado para visualização/download autenticado.
- O acesso aos anexos exige autenticação e pertencimento ao `workspace_id` proprietário (exceto quando a nota for servida via link de compartilhamento válido, restrito aos anexos daquela nota).

**Edge cases:**
- Arquivo com extensão `.png` cujo conteúdo real (magic bytes) é executável, SVG com script ou tipo não permitido → rejeitar com HTTP `400`/`415` e mensagem clara sem salvar o arquivo.
- Arquivo acima do limite de tamanho ou workspace suspenso/sem cota → exibir alerta claro ao usuário preservando o texto não salvo no editor.
- Falha de rede durante o upload → remover placeholder de carregamento no editor e informar erro permitindo nova tentativa.

---

### US05: Command Palette Global (`Ctrl+K` / `Cmd+K`) (OSK-54)

Como **usuário do OSKnow**, quero **pressionar `Ctrl+K` (ou `Cmd+K`) de qualquer tela para buscar notas, trocar de workspace, criar documentos, abrir modais e alternar o tema usando apenas o teclado**, para **navegar pela plataforma em segundos sem tirar as mãos do teclado**.

**Rules:**
- O atalho global `Ctrl+K` (Windows/Linux) e `Cmd+K` (macOS) abre o modal de **Command Palette** em qualquer tela autenticada do Backoffice (também acessível por botão discreto na interface).
- A paleta permite, em uma única caixa de comando filtrada em tempo real:
  1. **Busca global de notas** no workspace ativo (por título e conteúdo);
  2. **Troca rápida de workspace** entre os workspaces acessíveis ao usuário;
  3. **Criação de nova nota** (em branco ou via template);
  4. **Abertura de modais** da aplicação (Editar Perfil, Editar Workspaces, Integrações / Chaves, Ajuda / Wiki; e, exclusivamente para Administradores, Observabilidade e Painel Administrativo);
  5. **Alternância de tema** (Claro / Escuro).
- A navegação é 100% operável por teclado: `↑` e `↓` movem a seleção, `Enter` executa o item selecionado e `Esc` fecha a paleta devolvendo o foco anterior.
- Itens restritos a Administradores nunca aparecem na paleta para Usuários Comuns.

**Edge cases:**
- Nenhum resultado encontrado para o termo digitado → exibir estado vazio informativo com ação rápida sugerida (ex.: "Criar nova nota com este título") *(premissa — confirme ou corrija)*.
- Usuário pressiona `Ctrl+K` enquanto está com outro modal aberto → não sobrepor modais de forma quebrada; priorizar fechamento ou foco determinístico *(premissa — confirme ou corrija)*.
- Usuário troca de workspace pela paleta → atualizar contexto da sidebar, favoritos, recentes e limpar resultados anteriores do workspace antigo.

---

### US06: Favoritos e Notas Recentes na Sidebar (OSK-54)

Como **usuário do OSKnow**, quero **fixar minhas notas mais importantes em Favoritos e ver automaticamente as notas que acessei recentemente na sidebar**, para **retomar meu trabalho diário sem precisar navegar novamente pela árvore de coleções e cadernos**.

**Rules:**
- Cada documento possui ação de **Fixar / Desfixar como Favorito** (ícone de estrela no cabeçalho do documento e/ou menu de item).
- A sidebar exibe a seção **Favoritos** listando todas as notas fixadas pelo usuário autenticado no workspace ativo, com acesso em 1 clique.
- A sidebar exibe a seção **Recentes** listando automaticamente as últimas notas acessadas pelo usuário no workspace ativo (ex.: até 10 itens mais recentes *(premissa — confirme ou corrija)*), ordenadas da mais recente para a mais antiga.
- Tanto **Favoritos** quanto **Recentes** são individuais por usuário e estritamente isolados por `workspace_id`.
- Notas movidas para a Lixeira ou excluídas permanentemente são removidas automaticamente das listas de Favoritos e Recentes (caso restauradas, podem voltar a ser acessadas normalmente).

**Edge cases:**
- Usuário ainda não fixou nenhum favorito ou não abriu notas no workspace → exibir estado vazio compacto e discreto sem poluir a sidebar.
- Nota favoritada tem seu título renomeado → refletir o novo título imediatamente na seção Favoritos e Recentes.
- Nota acessada repetidamente → mover a nota para o topo da lista de Recentes sem duplicar entradas.

---

### US07: Lixeira Recuperável com Retenção de 30 Dias (OSK-54)

Como **usuário do OSKnow**, quero **visualizar notas excluídas nos últimos 30 dias em uma Lixeira com opção de restaurar ou excluir permanentemente**, para **recuperar conteúdo apagado por engano sem depender de suporte técnico ou backup de banco**.

**Rules:**
- Ao excluir uma nota no fluxo normal, ela entra em estado **soft-deleted** (movida para a **Lixeira**), deixando de aparecer na navegação principal, busca padrão, favoritos, recentes e backlinks.
- A sidebar disponibiliza a seção **Lixeira** listando os itens removidos do workspace ativo dentro da janela de retenção (padrão de **30 dias**, configurável via ambiente no Milestone 4), exibindo título, data da exclusão e tempo restante até o expurgo automático.
- Para cada item na Lixeira, o usuário pode:
  1. **Restaurar:** devolve a nota ao seu caderno original (ou caderno padrão/raiz caso o caderno original não exista mais *(premissa — confirme ou corrija)*), validando previamente o **status do workspace** (`Ativo`) e a **cota de documentos** disponível.
  2. **Excluir permanentemente:** exige confirmação explícita em diálogo seguro e apaga definitivamente a nota, suas versões, anexos órfãos e links associados.
- Itens cujo prazo de retenção (30 dias) expira são elegíveis a expurgo definitivo automático em rotina periódica.
- Documentos na Lixeira não são contabilizados contra a cota ativa do workspace (ou, ao restaurar, a cota é revalidada antes de reativar o documento).

**Edge cases:**
- Usuário tenta restaurar uma nota quando o workspace está em `100%` da cota de documentos ou `Suspenso` → bloquear restauração com mensagem clara explicando que é necessário liberar espaço, ampliar a cota ou reativar o workspace.
- Lixeira vazia → exibir estado vazio informativo explicando a política de retenção de 30 dias.
- Tentativa de restaurar ou excluir permanentemente item pertencente a outro workspace → bloquear no backend com `403`/`404`.

---

### US08: Backlinks Automáticos e Notas Relacionadas (OSK-54)

Como **usuário do OSKnow**, quero **criar referências internas usando `[[Título da Nota]]` e ver automaticamente na coluna direita todas as notas que apontam para a nota atual**, para **navegar pelo grafo de conhecimento do workspace sem manter índices manuais**.

**Rules:**
- Ao salvar um documento, o sistema analisa o conteúdo Markdown em busca de referências internas no formato `[[Título da Nota]]` (suportando correspondência case-insensitive e ignorando ocorrências dentro de blocos de código cercados *(premissa — confirme ou corrija)*).
- As referências resolvidas vinculam a nota de origem à nota de destino exclusivamente dentro do mesmo `workspace_id`.
- Na visualização e edição de uma nota, a coluna direita exibe o painel **Notas Relacionadas / Backlinks** listando todas as notas ativas (não deletadas) do mesmo workspace que apontam para a nota atual, com título e trecho de contexto opcional.
- Clicar em um backlink na coluna direita ou em um link `[[Título da Nota]]` renderizado no corpo da nota navega diretamente para o documento referenciado.
- Ao remover uma referência `[[...]]` de uma nota ou excluir a nota de origem, o backlink correspondente deixa de aparecer imediatamente após o salvamento/exclusão.

**Edge cases:**
- Referência `[[Nota Inexistente]]` aponta para um título que ainda não existe no workspace → renderizar visualmente como link pendente/não resolvido sem gerar erro ao salvar.
- Duas notas no mesmo workspace possuem títulos idênticos → resolver de forma determinística (ex.: priorizando mesmo caderno ou nota mais antiga) sem quebrar o salvamento *(premissa — confirme ou corrija)*.
- Nota referenciada é movida para a Lixeira → ocultar o backlink enquanto estiver na Lixeira e reexibir caso a nota seja restaurada.

---

### US09: Exportação Flexível (Markdown, PDF e Padrão Compatível com Microsoft OneNote) (OSK-55)

Como **usuário do OSKnow**, quero **exportar uma nota, múltiplas notas selecionadas, um caderno inteiro ou todo o workspace em Markdown, PDF ou formato compatível com Microsoft OneNote**, para **garantir portabilidade total do meu conhecimento e interoperabilidade com ferramentas externas**.

**Rules:**
- O fluxo de exportação suporta 4 escopos selecionáveis:
  1. **Nota atual**
  2. **Notas selecionadas (múltipla seleção)** na listagem/árvore de documentos
  3. **Caderno inteiro**
  4. **Workspace completo**
- O usuário pode escolher entre 3 formatos de saída:
  1. **Markdown (`.md` para nota única sem anexos, ou `.zip` para múltiplas notas/caderno/workspace/com anexos):** preserva frontmatter YAML (título, datas, tags, caderno/coleção), estrutura de pastas correspondente à hierarquia e pasta de anexos com links relativos funcionais.
  2. **PDF (`.pdf` / impressão editorial limpa):** gera documento com tipografia editorial limpa, cabeçalho/título, tabelas, blocos de código e imagens renderizadas corretamente, sem elementos de UI do Backoffice (sidebar, toolbars, menus).
  3. **Padrão compatível com Microsoft OneNote (`.zip` estruturado / MHT / HTML-OneNote hierárquico):** organiza o pacote na hierarquia **Caderno → Seções → Páginas**, preservando títulos, datas de criação/atualização, formatação rica (títulos, listas, checklists, tabelas, callouts, código) e anexos/imagens embutidos ou referenciados para uma ou várias notas e cadernos.
- A exportação respeita rigorosamente o isolamento de `workspace_id` e exclui automaticamente itens que estejam na Lixeira.
- Exportações de grande volume (ex.: Workspace inteiro) fornecem feedback claro de progresso ou preparação do download.

**Edge cases:**
- Usuário tenta exportar em modo "Notas selecionadas" sem nenhuma nota marcada → desabilitar ação ou solicitar seleção de ao menos uma nota.
- Caderno ou workspace vazio (sem notas ativas) → informar ao usuário que não há documentos ativos para exportar, evitando gerar arquivo corrompido.
- Títulos de notas ou cadernos com caracteres inválidos para sistemas de arquivos (`/`, `\`, `:`, `*`, `?`) → sanitizar nomes de arquivos/pastas no `.zip` preservando o título original no frontmatter e no cabeçalho do conteúdo.

---

### US10: Links de Compartilhamento Somente-Leitura (OSK-55)

Como **usuário do OSKnow**, quero **gerar links públicos somente-leitura com expiração opcional e revogação imediata para compartilhar notas específicas**, para **enviar documentação a clientes ou parceiros externos sem exigir criação de conta nem expor o restante do workspace**.

**Rules:**
- A partir de qualquer nota ativa, o usuário pode abrir o diálogo **Compartilhar** e criar um link público somente-leitura, informando opcionalmente uma data/prazo de expiração (ex.: 24h, 7 dias, 30 dias, data personalizada ou sem expiração).
- O token público possui alta entropia criptográfica, é exibido para cópia na criação e **armazenado no banco exclusivamente como hash SHA-256** (nunca em texto claro).
- O diálogo lista todos os links ativos criados para a nota (com data de criação, expiração e status) e oferece botão de **Revogar** com efeito imediato.
- A rota pública `/share/:token` apresenta uma visualização de leitura limpa e responsiva (suportando tema padrão/alternância), contendo apenas o conteúdo sanitizado da nota e seus anexos diretos, **sem expor sidebar, árvore de cadernos, busca, nome de outros documentos ou controles de edição**.
- A página `/share/:token` inclui obrigatoriamente metadados/cabeçalhos `noindex, nofollow` para impedir indexação por mecanismos de busca.
- Caso a nota seja movida para a Lixeira, excluída permanentemente ou o workspace seja suspenso, o link público deixa imediatamente de exibir o conteúdo.

**Edge cases:**
- Acesso a `/share/:token` com token inválido, revogado ou expirado → retornar status `404`/`410` com página neutra informando que o link não está mais disponível, sem revelar se a nota existe.
- Usuário tenta criar link de compartilhamento em um workspace suspenso → bloquear criação informando que o workspace está suspenso.
- Nota compartilhada contém links internos `[[Outra Nota]]` → exibir o texto sem quebrar a página e sem permitir acesso não autorizado a outras notas privadas do workspace.

---

### US11: Gestor de Webhooks Genérico com Assinatura HMAC, Retries e Proteção Anti-SSRF (OSK-56)

Como **usuário de workspace ou administrador do OSKnow**, quero **cadastrar e monitorar Webhooks para receber eventos da plataforma em sistemas externos com assinatura criptográfica, retries automáticos e proteção anti-SSRF**, para **integrar o OSKnow de forma confiável a ferramentas como GoTryx, n8n, NiFi, Zapier, Slack, Discord ou backends próprios**.

**Rules:**
- O gestor de Webhooks oferece CRUD completo (criar, listar, editar, ativar/desativar e excluir) em dois níveis:
  - **Por Workspace:** acessível em **Integrações / Chaves** no menu de contexto do usuário, restrito ao workspace ativo;
  - **Visão Global Administrativa:** aba/seção dedicada no **Painel Administrativo** (exclusiva para Administradores) listando e gerenciando webhooks de todos os workspaces.
- Cada webhook permite configurar:
  - Nome/descrição e URL de destino (`https://` recomendado; `http://` apenas se permitido pela política);
  - Seleção de um ou mais eventos assinados: `document.created`, `document.updated`, `document.versioned`, `document.deleted`, `ingestion.completed`, `ingestion.failed`, `workspace.quota_warning`;
  - Cabeçalhos HTTP customizados opcionais (ex.: tokens de autorização ou roteamento);
  - Segredo de assinatura (gerado automaticamente ou informado, armazenado de forma segura e exibido apenas na criação/rotação).
- Toda entrega enviada inclui o cabeçalho `X-OSKnow-Signature-256` contendo a assinatura **HMAC-SHA256** do payload para verificação de autenticidade pelo receptor.
- Falhas de entrega (timeout ou resposta HTTP 5xx/429) são reprocessadas automaticamente com **retries e backoff exponencial via RabbitMQ**, registrando cada tentativa no **Histórico de Entregas** (timestamp, evento, status HTTP, latência, tentativa e resumo de erro).
- Cada webhook disponibiliza botão **Enviar Teste** que dispara um evento sintético de verificação e exibe o resultado imediato no histórico.
- **Proteção anti-SSRF obrigatória:** por padrão, o backend bloqueia URLs que apontem (diretamente ou após resolução DNS) para IPs privados RFC 1918, loopback (`127.0.0.0/8`, `::1`), link-local e endpoints de metadata de nuvem (`169.254.169.254`), suportando uma **allowlist configurável por variável de ambiente** para ambientes internos autorizados.

**Edge cases:**
- Cadastro ou disparo de webhook apontando para `http://169.254.169.254/latest/meta-data` ou `http://127.0.0.1` fora da allowlist → rejeitar imediatamente com erro claro de segurança anti-SSRF e registrar na auditoria.
- Endpoint externo permanece indisponível após esgotar todas as tentativas de retry → marcar entrega como falha definitiva no Histórico de Entregas sem bloquear a fila de outros webhooks.
- Workspace suspenso → pausar entregas de eventos de escrita daquele workspace até reativação *(premissa — confirme ou corrija)*.

---

### US12: Recaptura Periódica de URLs com Versionamento por Alteração de Conteúdo (OSK-56)

Como **usuário do OSKnow**, quero **agendar a recaptura periódica (diária, semanal ou mensal) de páginas capturadas por URL**, para **manter referências externas sempre atualizadas com histórico limpo de versões e notificação automática quando houver mudanças**.

**Rules:**
- Documentos cuja origem seja uma URL capturada (via Web Clipper ou ingestão de URL) exibem controle para configurar **Recaptura Periódica** com opções: **Desativado**, **Diário**, **Semanal** ou **Mensal**.
- A interface exibe o status do agendamento: frequência ativa, data/hora da última verificação, resultado da última captura e próxima execução prevista.
- A cada ciclo agendado, o worker busca e extrai o conteúdo da URL (respeitando estritamente a **proteção anti-SSRF** e timeouts seguros) e calcula o hash do conteúdo normalizado:
  - Se o hash for **igual** ao da versão mais recente: atualiza apenas o timestamp de última verificação, **sem criar nova versão**;
  - Se o hash for **diferente**: cria uma **nova versão imutável** do documento (comparável no Diff da US01) e dispara o evento de webhook `document.versioned`.
- Agendamentos de workspaces com status `Suspenso` ou com cota excedida não criam novas versões enquanto permanecerem bloqueados, registrando o motivo no log da captura.

**Edge cases:**
- URL de origem retorna `404`, `500` ou timeout na recaptura agendada → registrar a falha na última verificação sem apagar nem corromper a versão vigente do documento.
- URL redireciona para endereço interno bloqueado pela política anti-SSRF → abortar a recaptura imediatamente e registrar bloqueio de segurança.
- Documento criado manualmente (sem URL de origem associada) → não exibir opção de recaptura periódica.

---

### US13: Configuração White-Label e Governança Open Source Abrangente (OSK-56)

Como **administrador ou mantenedor de uma instância self-hosted do OSKnow**, quero **configurar marca, logos, provedores de login habilitados, cotas padrão, idioma, tema e prazos de retenção por variáveis de ambiente expostas de forma segura**, para **implantar o OSKnow com a identidade visual e as políticas da minha organização sem modificar código-fonte**.

**Rules:**
- O backend expõe o endpoint público `GET /api/v1/config/public` (acessível antes do login) retornando exclusivamente configurações públicas da instância — **zero segredos, tokens, senhas ou chaves privadas**.
- As configurações são alimentadas por variáveis de ambiente com valores padrão saudáveis do OSKnow:
  - **Identidade e Marca:** `APP_NAME`, `APP_TAGLINE`, URLs de logos para tema claro e tema escuro, favicon e link de suporte;
  - **Autenticação Corporativa e Flags Independentes:** `CORPORATE_AUTH_LABEL` (rótulo exibido no botão/formulário do provedor corporativo), `LOCAL_AUTH_ENABLED`, `LOCAL_REGISTRATION_ENABLED`, `GOOGLE_AUTH_ENABLED`, `LLDAP_ENABLED`;
  - **Padrões Operacionais:** `DEFAULT_WORKSPACE_MAX_DOCUMENTS`, `DEFAULT_THEME` (`light`/`dark`), `DEFAULT_LOCALE`, prazo de retenção da Lixeira (padrão `30` dias) e prazo de retenção da trilha de auditoria.
- O Backoffice consome `GET /api/v1/config/public` na inicialização para renderizar dinamicamente título da aba, favicon, logotipos (claro/escuro), tagline, link de suporte, tema inicial e quais métodos de login/cadastro ficam visíveis na tela de autenticação.
- As flags de autenticação (`LOCAL_AUTH_ENABLED`, `LOCAL_REGISTRATION_ENABLED`, `GOOGLE_AUTH_ENABLED`, `LLDAP_ENABLED`) são aplicadas **tanto na UI quanto no backend** — rotas de um provedor desabilitado retornam erro explícito (`403`/`404`) mesmo quando chamadas diretamente via API.

**Edge cases:**
- Todas as flags de autenticação são acidentalmente definidas como `false` → backend registra alerta crítico no boot e tela de login exibe mensagem clara de configuração de autenticação ausente sem quebrar a renderização.
- URL de logo customizado configurada retorna erro de carregamento (404) → aplicar fallback seguro para o nome da aplicação (`APP_NAME`) sem quebrar o layout do cabeçalho ou login.
- Tentativa de cadastro local via endpoint de registro quando `LOCAL_REGISTRATION_ENABLED=false` → rejeitar no backend com `403 Forbidden`.

---

## 4. Fluxo de Negócio

```text
Escrita & Leitura (OSK-53)
   Nota aberta no Editor
      ├── Alternar modo: Editar | Dividido (Split View) | Leitura (HTML sanitizado)
      ├── Toolbar visual (1 clique) ou Drag & Drop de imagem/arquivo
      │      └── Valida magic bytes + tamanho + status/cota ──▶ Salva anexo e insere no cursor
      ├── Templates ──▶ Novo a partir de Embutido/Workspace ou Salvar nota como template
      └── Histórico ──▶ Selecionar vA vs vB ──▶ Diff visual (Unificado | Lado a Lado)

Produtividade & Navegação (OSK-54)
   Ctrl+K / Cmd+K ──▶ Busca global | Trocar Workspace | Nova Nota | Modais | Tema
   Sidebar ──▶ Favoritos | Recentes | Lixeira (30 dias)
                                         ├── Restaurar (valida status + cota)
                                         └── Excluir permanentemente (confirmação)
   Salvar Nota com [[Título]] ──▶ Indexa backlinks no workspace ──▶ Exibe na coluna direita

Portabilidade & Compartilhamento (OSK-55)
   Exportar (Nota | Seleção | Caderno | Workspace) ──▶ Markdown (.md/.zip) | PDF | OneNote (.zip/MHT/HTML)
   Compartilhar Nota ──▶ Gera token alta entropia (hash SHA-256) + expiração opcional
      └── Visitante acessa /share/:token ──▶ Leitura limpa (noindex, nofollow) | Revogar invalida na hora

Ecossistema & White-Label (OSK-56)
   Evento no OSKnow (ou Recaptura periódica com hash alterado ──▶ document.versioned)
      └── Worker RabbitMQ ──▶ Valida anti-SSRF ──▶ Assina X-OSKnow-Signature-256 ──▶ Entrega + Retries + Histórico
   Boot do Backoffice ──▶ GET /api/v1/config/public (zero segredos) ──▶ Aplica marca, tema e flags de auth
```

---

## 5. Critérios de Aceite

### 5a. Critérios de aceite da feature

| Critério | Razão de negócio | Como verificar (observável) |
|---|---|---|
| Comparador visual de versões (Diff) funcional em modos Unificado e Lado a Lado | Permitir auditoria rápida de mudanças em notas editadas e páginas recapturadas | Criar/editar documento com múltiplas versões (e recapturar via Web Clipper), selecionar duas versões e validar destaque verde/vermelho em ambos os modos nos temas claro e escuro |
| Templates embutidos (4 modelos) e personalizados isolados por workspace | Acelerar criação padronizada sem vazamento entre tenants | Criar notas a partir dos 4 templates embutidos, salvar template personalizado no Workspace A, confirmar criação/exclusão no Workspace A e ausência total no Workspace B |
| Toolbar visual em 1 clique + Split View + Leitura com preview sanitizado | Elevar produtividade de escrita mantendo proteção contra XSS | Acionar todos os botões da toolbar, alternar entre Editar/Dividido/Leitura e testar payload HTML malicioso verificando neutralização no preview |
| Drag & Drop de imagens e arquivos validando magic bytes, limite, status e cota | Viabilizar anexos seguros diretamente no fluxo de escrita | Arrastar PNG/JPEG/WebP e PDF no editor confirmando inserção no cursor e preview inline; tentar enviar arquivo com magic bytes adulterados ou acima do limite verificando rejeição |
| Command Palette (`Ctrl+K` / `Cmd+K`) 100% navegável por teclado | Reduzir atrito de navegação e ações recorrentes | Abrir paleta via atalho, navegar com `↑`/`↓`/`Enter`/`Esc` executando busca, troca de workspace, criação de nota, abertura de modal e alternância de tema |
| Favoritos, Recentes, Lixeira (30 dias) e Backlinks `[[Título]]` isolados por workspace | Garantir produtividade diária, recuperação segura e navegação por grafo | Fixar/desfixar favorito, verificar atualização de Recentes, excluir nota e restaurar/excluir permanentemente na Lixeira (validando bloqueio por cota), e salvar `[[Nota B]]` verificando aparição no painel de Backlinks |
| Exportação nos 4 escopos e 3 formatos (Markdown, PDF editorial, pacote OneNote) | Assegurar portabilidade completa e ausência de lock-in | Exportar Nota, Múltipla Seleção, Caderno e Workspace em Markdown (`.md`/`.zip` com frontmatter/anexos), PDF limpo e pacote hierárquico OneNote (Caderno → Seções → Páginas com anexos) |
| Links `/share/:token` com hash SHA-256, `noindex, nofollow`, expiração e revogação | Permitir compartilhamento externo seguro sem expor o workspace | Criar link público, abrir em aba anônima validando ausência de sidebar/outras notas e presença de `noindex, nofollow`, verificar hash no banco e confirmar bloqueio imediato após revogação ou expiração |
| Gestor de Webhooks com HMAC-SHA256, retries RabbitMQ, teste, histórico e anti-SSRF | Integrar OSKnow de forma confiável e segura a sistemas externos | Cadastrar webhook no workspace e inspecionar no Painel Admin, enviar teste verificando assinatura `X-OSKnow-Signature-256` e Histórico de Entregas, simular falha verificando retry e testar URL loopback/metadata verificando bloqueio anti-SSRF |
| Recaptura periódica de URLs versionando apenas quando o hash mudar | Manter páginas externas atualizadas sem criar versões duplicadas | Agendar recaptura em documento de URL, executar sem mudança no alvo (confirmar que não cria versão) e após mudança no alvo (confirmar nova versão imutável e disparo de `document.versioned`) |
| Configuração White-Label via `GET /api/v1/config/public` e flags de auth no backend | Viabilizar implantação open source personalizada sem editar código | Alterar variáveis de ambiente (`APP_NAME`, logos, `CORPORATE_AUTH_LABEL`, flags de auth, `DEFAULT_WORKSPACE_MAX_DOCUMENTS`), validar payload público sem segredos, reflexo na UI e bloqueio no backend para provedor desabilitado |

### 5b. Métricas de sucesso

| Métrica | Baseline (fonte) | Meta | Prazo | Mín. aceitável | Responsável |
|---|---|---|---|---|---|
| Cobertura de validação de segurança em uploads, preview, share links e anti-SSRF | N/A (novos fluxos) | 100% dos vetores críticos (magic bytes, XSS, hash SHA-256, SSRF) cobertos por testes automatizados | Entrega da release | 100% nos testes de integração/segurança | Engenharia / Segurança |
| Confiabilidade na entrega de Webhooks (assinatura HMAC e retries RabbitMQ) | N/A (novo recurso) | 100% das entregas assinadas com `X-OSKnow-Signature-256` e retentativa automática em falhas transitórias | Entrega da release | 100% em testes ponta a ponta | Engenharia / QA |
| Paridade de personalização White-Label via ambiente | Marca e flags parcialmente estáticas | 100% dos parâmetros especificados configuráveis via env sem rebuild de código | Entrega da release | 100% dos parâmetros de `GET /api/v1/config/public` ativos | Engenharia / Produto |

---

## 6. Milestones

### Milestone 1: Experiência de Escrita e Leitura (OSK-53)

**Por que é um marco:** Transforma o editor do OSKnow em uma ferramenta completa de autoria e revisão, reunindo comparação visual de versões, templates reutilizáveis, barra visual com Split View sanitizado e anexação direta por Drag & Drop.

**Funcionalidades:** US01, US02, US03, US04

**Checklist de aceite:**
- [ ] Comparador visual de versões (Diff) funcionando em modo Unificado e Lado a Lado para notas editadas e páginas recapturadas
- [ ] Templates embutidos (Ata de Reunião, Runbook, Procedimento Operacional, Especificação Técnica) e CRUD de templates personalizados isolados por `workspace_id`
- [ ] Toolbar visual em 1 clique + alternância Editar / Dividido (Split View) / Leitura com preview Markdown sanitizado em tempo real
- [ ] Drag & Drop de imagens e arquivos validando magic bytes, tamanho, status/cota e inserindo no cursor com preview inline seguro

**Aprovador:** Product Owner / Tech Lead

### Milestone 2: Navegação e Produtividade (OSK-54)

**Por que é um marco:** Elimina atritos de navegação diária no Backoffice e introduz rede de segurança contra exclusões acidentais e conexão orgânica entre notas do workspace.

**Funcionalidades:** US05, US06, US07, US08

**Checklist de aceite:**
- [ ] Command Palette (`Ctrl+K` / `Cmd+K`) operando busca global, troca de workspace, criação de nota, abertura de modais e troca de tema 100% por teclado
- [ ] Seções Favoritos (fixar/desfixar) e Recentes funcionando na sidebar isoladas por usuário e workspace
- [ ] Lixeira recuperável (30 dias) listando itens soft-deleted com Restaurar (respeitando cota e status) e Excluir permanentemente (com confirmação)
- [ ] Detecção automática de `[[Título da Nota]]` exibindo Backlinks na coluna direita com navegação direta no mesmo workspace

**Aprovador:** Product Owner / Tech Lead

### Milestone 3: Portabilidade e Compartilhamento (OSK-55)

**Por que é um marco:** Garante liberdade total sobre os dados armazenados no OSKnow (incluindo interoperabilidade com OneNote, Markdown e PDF) e habilita compartilhamento externo seguro de conhecimento.

**Funcionalidades:** US09, US10

**Checklist de aceite:**
- [ ] Exportação funcionando nos 4 escopos (Nota atual, Notas selecionadas, Caderno inteiro, Workspace)
- [ ] Exportação em Markdown (`.md`/`.zip` com frontmatter, pastas e anexos), PDF editorial limpo e padrão compatível com Microsoft OneNote (Caderno → Seções → Páginas com anexos)
- [ ] Criação, listagem e revogação imediata de links públicos somente-leitura com token de alta entropia (hash SHA-256 no banco) e expiração opcional
- [ ] View pública `/share/:token` limpa, com `noindex, nofollow`, sem expor sidebar ou outras notas do workspace

**Aprovador:** Product Owner / Responsável de Segurança

### Milestone 4: Ecossistema, Webhooks e Open Source White-Label (OSK-56)

**Por que é um marco:** Abre o OSKnow para automações externas confiáveis via Webhooks, mantém páginas capturadas vivas por recaptura periódica e consolida a plataforma como solução open source white-label pronta para qualquer organização.

**Funcionalidades:** US11, US12, US13

**Checklist de aceite:**
- [ ] Gestor de Webhooks genérico operando por workspace (Integrações / Chaves) e globalmente no Painel Admin com seleção de eventos, cabeçalhos customizados, `X-OSKnow-Signature-256`, retries RabbitMQ, Enviar Teste, Histórico de Entregas e proteção anti-SSRF com allowlist
- [ ] Recaptura periódica de URLs (diário, semanal, mensal) criando nova versão imutável apenas quando o hash do conteúdo mudar e disparando `document.versioned`
- [ ] Endpoint `GET /api/v1/config/public` (zero segredos) aplicando marca, logos claro/escuro, favicon, tagline, suporte, rótulo corporativo, flags independentes de autenticação e padrões de cota/tema/locale/retenção no frontend e backend

**Aprovador:** Product Owner / Tech Lead / Responsável de Segurança

---

## 7. Riscos e Dependências

| Risco | Impacto | Mitigação | Status |
|---|---|---|---|
| Vetores de XSS no preview Markdown, anexos ou view pública `/share/:token` | Alto | Aplicar sanitização HTML estrita, validação de magic bytes no upload e cabeçalhos de segurança consistentes | Pendente |
| Exploração de SSRF via URLs cadastradas em Webhooks ou recaptura periódica | Alto | Bloquear IPs privados, loopback e metadata de nuvem após resolução DNS por padrão, exigindo allowlist explícita por ambiente | Pendente |
| Exportação de workspaces extensos ou pacotes OneNote causar lentidão ou timeout | Médio | Gerar pacotes em streaming/arquivos temporários controlados com feedback visual e limites claros de memória | Pendente |
| Vazamento de segredos ou configurações sensíveis no endpoint público White-Label | Alto | Whitelist explícita de campos no serializer de `GET /api/v1/config/public` validada por testes automatizados | Pendente |

**Dependências:**

| Dependência | Tipo | Status | Impacto se bloqueado |
|---|---|---|---|
| `PRD-002` (Etapa 1 — Foundation) | Interna | Pronto | Núcleo multi-tenant, versionamento imutável de documentos e Backoffice HTML5 |
| `PRD-003` (Etapa 2 — Capture) | Interna | Pronto | Fluxos de Web Clipper, captura de URLs e ingestão de arquivos/anexos |
| `PRD-004` (Etapa 3 — Knowledge) | Interna | Pronto | Hierarquia Coleção/Caderno/Documento, busca híbrida e tela principal do editor |
| `PRD-005` (Etapa 4 — Integrations) | Interna | Pronto | Estrutura de Integrações / Chaves por workspace |
| `PRD-006` (Etapa 5 — Maturity) | Interna | Pronto | Trilha de auditoria, quotas e padrões de governança open source |
| `PRD-007` (LLDAP, Admin & Menu de Contexto) | Interna | Pronto | Painel Administrativo global, cotas dinâmicas, status de workspace (`Ativo`/`Suspenso`) e Menu de Contexto |

---

## 8. Referências

- [PRD-002: Etapa 1 — Foundation](./PRD-002-etapa-1-foundation.md) — Base multi-tenant, versionamento e Backoffice
- [PRD-003: Etapa 2 — Capture](./PRD-003-etapa-2-capture.md) — Web Clipper, captura de URLs e importação
- [PRD-004: Etapa 3 — Knowledge](./PRD-004-etapa-3-knowledge.md) — Cadernos, editor e busca híbrida
- [PRD-005: Etapa 4 — Agents & Integrations](./PRD-005-etapa-4-agents-e-integracoes.md) — Integrações e chaves por workspace
- [PRD-006: Etapa 5 — Maturity](./PRD-006-etapa-5-maturity.md) — Segurança, auditoria, quotas e governança open source
- [PRD-007: LLDAP, Admin e Menu de Contexto](./PRD-007-lldap-admin-e-menu-contexto.md) — Painel Administrativo, cotas dinâmicas e menu da sidebar
- [TRD — Technical Requirements Document](../trd.md) — Restrições técnicas e arquitetura de serviços
- [ADR-0001](../decisions/0001-stack-microsservicos-e-backoffice.md), [ADR-0002](../decisions/0002-persistencia-mensageria-busca-e-observabilidade.md), [ADR-0003](../decisions/0003-modelo-dados-multitenant-sessao-e-licenca.md)
- Cards Jira: `OSK-53`, `OSK-54`, `OSK-55`, `OSK-56`

---

## 9. Registro de Decisões

- **2026-12-24:** Definido `depends_on: ["002", "003", "004", "005", "006", "007"]` pois este PRD evolui diretamente o versionamento e Backoffice (`PRD-002`), captura de URLs/Web Clipper (`PRD-003`), experiência em cadernos e busca (`PRD-004`), área de integrações (`PRD-005`), auditoria/governança (`PRD-006`) e Painel Administrativo/cotas dinâmicas/status de workspace (`PRD-007`).
- **2026-12-24:** Consolidados os cards `OSK-53`, `OSK-54`, `OSK-55` e `OSK-56` em um único PRD (`PRD-008`) estruturado em 4 milestones sequenciais que formam o ciclo completo de evolução de produto (autoria, produtividade, portabilidade e ecossistema open source).
- **2026-12-24:** Definido que tokens de links públicos `/share/:token` devem ser persistidos apenas como hash SHA-256 e servidos com `noindex, nofollow`, e que tanto Webhooks quanto recaptura periódica de URLs devem aplicar proteção anti-SSRF por padrão com allowlist configurável.
- **2026-12-24:** Definido que decisões técnicas sobre formato de empacotamento OneNote, algoritmo de diff, engine de geração PDF, filas/dead-letter no RabbitMQ e esquema de tabelas serão detalhadas no TRD/ADRs e especificações técnicas pela equipe de arquitetura.
