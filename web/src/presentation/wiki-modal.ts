import { renderSafeMarkdown } from '@/domain/security';

export interface WikiTopic {
  slug: string;
  title: string;
  summary: string;
  content: string;
}

export const WIKI_TOPICS: readonly WikiTopic[] = [
  {
    slug: 'guias-de-uso',
    title: 'Guias de Uso',
    summary: 'Primeiros passos, edição em Markdown, versionamento, diff e restauração.',
    content: `# Guias de Uso do OSKnow

Bem-vindo à base de conhecimento do **OSKnow**. Este guia reúne as operações essenciais do dia a dia no Backoffice.

## Primeiros Passos
- Selecione ou crie um **Workspace** no seletor da barra lateral esquerda ou pelo menu de contexto do seu perfil em **Editar Workspaces**.
- Organize sua biblioteca criando **Coleções** (grupos amplos por equipe ou domínio) e **Cadernos** dentro de cada coleção.
- Clique em **+ Novo Documento** para redigir notas técnicas, procedimentos operacionais, atas ou especificações diretamente em Markdown.

## Edição em Markdown e Formatação
- Use cabeçalhos (\`#\`, \`##\`, \`###\`), listas com \`-\`, citações com \`>\`, blocos de código cercados por três crases e ênfase com \`**negrito**\` ou \`*itálico*\`.
- O painel de visualização renderiza todo o conteúdo com sanitização estrita, garantindo leitura limpa tanto no tema claro quanto no tema escuro.

## Versionamento, Diff e Restauração
- Cada salvamento cria uma nova versão imutável do documento (v1, v2, v3...) com controle otimista de concorrência para evitar sobrescritas acidentais.
- Abra o **Inspetor** na lateral direita para navegar pelo histórico de versões, pré-visualizar qualquer revisão anterior ou clicar em **Comparar versões (Diff)** para inspecionar linhas adicionadas e removidas.
- Caso precise reverter uma alteração, utilize **Restaurar versão**: o sistema cria uma nova revisão com o conteúdo restaurado preservando integralmente o histórico.`,
  },
  {
    slug: 'conceitos',
    title: 'Conceitos do OSKnow',
    summary: 'Hierarquia de conteúdo, busca híbrida, cotas e papéis de acesso.',
    content: `# Conceitos Fundamentais do OSKnow

O OSKnow foi projetado para estruturar conhecimento técnico com isolamento multi-tenant, rastreabilidade e governança clara.

## Hierarquia de Organização
- **Workspace:** Unidade isolada de dados, membros, credenciais e cotas. Um usuário pode participar de múltiplos workspaces (pessoais ou de equipe).
- **Coleção:** Agrupamento de alto nível dentro de um workspace (por exemplo: Engenharia, Operações, Produto).
- **Caderno:** Subdivisão temática dentro de uma coleção que armazena documentos relacionados.
- **Documento:** Unidade versionada de conhecimento com título, conteúdo Markdown, tags, relações entre documentos e arquivo original anexado quando importado.

## Busca Híbrida (Textual + Vetorial)
- A busca do OSKnow combina correspondência lexical completa (Full-Text Search) com busca semântica vetorial e fusão de ranking (RRF).
- Você pode alternar entre os modos **Híbrida**, **Textual**, **Semântica** e **Metadados**, filtrando por caderno, tag ou origem do documento.

## Cotas e Governança
- Cada workspace possui limites configuráveis de armazenamento e quantidade máxima de documentos.
- Ao atingir **80%** de utilização, o Backoffice exibe um alerta preventivo; ao atingir **100%**, novas escritas e uploads são bloqueados temporariamente enquanto leitura, busca e exclusão permanecem disponíveis.

## Papéis e Permissões
- **Papel Global da Plataforma:** \`Administrador\` (acesso ao Painel Administrativo e Observabilidade) ou \`Usuário\`.
- **Papel no Workspace:** \`Administrador\` (gerencia membros, chaves e configurações do workspace) ou \`Membro\`.
- **Permissão Efetiva em Coleções e Cadernos:** \`Leitura\` ou \`Leitura e Edição\`.`,
  },
  {
    slug: 'clipper',
    title: 'Extensões e OSKnow Clipper',
    summary: 'Instalação da extensão, captura web, cache offline e importação de arquivos.',
    content: `# Extensões e OSKnow Clipper

Capture páginas web, artigos técnicos e documentos locais diretamente para seus cadernos no OSKnow.

## Instalação do OSKnow Clipper (Chrome e Firefox)
- Carregue a extensão oficial do OSKnow no navegador (Chrome/Chromium ou Firefox) a partir do pacote de distribuição da sua organização.
- Nas configurações da extensão, informe a URL da sua instância OSKnow e autentique-se com sua sessão ou chave de integração com escopo \`ingest\`.

## Captura Web e Cache Offline
- Ao clicar no ícone do **OSKnow Clipper** em qualquer página web, a extensão extrai o conteúdo principal em Markdown limpo, preservando título, URL de origem e tags.
- Se a conexão estiver indisponível no momento da captura, o item é mantido no **cache offline local** da extensão e sincronizado automaticamente assim que a rede retornar.

## Importação em Lote de Arquivos
- No Backoffice, abra o modal **Importar** no caderno desejado para enviar múltiplos arquivos simultaneamente.
- Formatos suportados: **Markdown (\`.md\`)**, **Evernote (\`.enex\`)**, **PDF (\`.pdf\`)** e **Word (\`.docx\`)**.
- O processamento ocorre de forma assíncrona com acompanhamento de status por item (\`pendente\`, \`processando\`, \`concluído\` ou \`erro\`) e opção de reprocessamento individual em caso de falha.`,
  },
  {
    slug: 'integracoes',
    title: 'Integrações API REST e MCP',
    summary: 'API Keys, tokens osk_mcp_*, escopos read/write/ingest e exemplos de uso.',
    content: `# Integrações API REST e MCP

Integre sistemas internos, pipelines de documentação e clientes externos ao OSKnow de forma segura e auditável.

## API Keys (REST)
- Acesse o menu de contexto do seu perfil no rodapé da sidebar e clique em **Integrações / Chaves**.
- Administradores de workspace podem emitir **API Keys** com escopos granulares: \`read\` (leitura e busca), \`write\` (criação e edição) e \`ingest\` (captura e importação).
- O segredo completo é exibido **uma única vez** no momento da criação ou rotação. Armazene-o em um cofre de segredos seguro.

### Exemplo de Consulta via API REST
\`\`\`bash
curl -s -X POST "https://seu-osknow.exemplo/api/v1/workspaces/<WORKSPACE_ID>/search" \\
  -H "X-API-Key: osk_key_seu_segredo" \\
  -H "Content-Type: application/json" \\
  -d '{"query":"arquitetura","mode":"hybrid","limit":10}'
\`\`\`

## Tokens MCP (\`osk_mcp_*\`)
- Na aba **Tokens MCP**, gere credenciais dedicadas com prefixo \`osk_mcp_\` restritas a coleções e cadernos específicos.
- Por padrão, tokens MCP são emitidos em modo **somente leitura** e podem ser rotacionados ou revogados instantaneamente sem interromper outros serviços.

### Configuração de Cliente MCP
\`\`\`json
{
  "url": "https://seu-osknow.exemplo/mcp",
  "headers": {
    "Authorization": "Bearer osk_mcp_seu_token"
  }
}
\`\`\`

## Auditoria e Segurança
- Todas as chamadas autenticadas por API Key ou Token MCP registram trilha de auditoria com workspace, operação, resultado e identificador de correlação.`,
  },
  {
    slug: 'atalhos',
    title: 'Atalhos de Teclado e Perguntas Frequentes',
    summary: 'Atalhos rápidos de navegação e respostas para dúvidas comuns.',
    content: `# Atalhos de Teclado e Perguntas Frequentes

Ganhe agilidade na navegação diária pelo Backoffice do OSKnow.

## Atalhos de Teclado
- **\`Ctrl + K\`** (ou **\`Cmd + K\`** no macOS): Abre ou fecha a janela de **Busca Híbrida** instantaneamente.
- **\`Esc\`**: Fecha o menu de contexto do usuário, a busca rápida ou qualquer modal aberto (Perfil, Workspaces, Integrações, Painel Administrativo, Observabilidade ou Wiki).
- **\`Tab\` / \`Shift + Tab\`**: Navega entre os controles de formulários, botões de ação e itens de menu com foco visível.
- **\`Enter\`**: Confirma formulários ativos ou seleciona o item em foco.

## Perguntas Frequentes (FAQ)
- **Por que não consigo alterar minha senha no modal Editar o Usuário?**  
  Contas autenticadas via **Google** ou **Conta Corporativa** têm a senha gerenciada exclusivamente pelo provedor de identidade. Apenas contas locais permitem alteração de senha dentro do OSKnow.
- **Por que o botão Deletar está desabilitado em Editar Workspaces?**  
  Para proteger sua conta contra perda total de contexto, o OSKnow exige que você mantenha pelo menos um workspace ativo. Crie outro workspace antes de excluir o atual.
- **Como alternar entre tema claro e tema escuro?**  
  Utilize o botão **Tema Escuro / Tema Claro** no canto superior direito do cabeçalho. Sua preferência é salva automaticamente no navegador.`,
  },
];

export interface WikiModalState {
  activeSlug: string;
  searchQuery: string;
}

export function createInitialWikiModalState(): WikiModalState {
  return {
    activeSlug: WIKI_TOPICS[0]?.slug ?? 'guias-de-uso',
    searchQuery: '',
  };
}

export interface WikiModalOptions {
  state: WikiModalState;
  onClose: () => void;
  onRender: () => void;
}

export function buildWikiModal(options: WikiModalOptions): HTMLElement {
  const { state, onClose, onRender } = options;

  const backdrop = document.createElement('div');
  backdrop.className = 'modal-backdrop';
  backdrop.addEventListener('click', (e) => {
    if (e.target === backdrop) {
      onClose();
    }
  });

  const card = document.createElement('div');
  card.className = 'modal-card modal-card-wiki';
  card.setAttribute('role', 'dialog');
  card.setAttribute('aria-modal', 'true');
  card.setAttribute('aria-label', 'Ajuda — Wiki do OSKnow');
  card.setAttribute('data-testid', 'wiki-modal');

  const header = document.createElement('div');
  header.className = 'modal-header-row';
  const titleWrap = document.createElement('div');
  const title = document.createElement('h3');
  title.style.margin = '0';
  title.textContent = 'Ajuda — Wiki do OSKnow';
  const subtitle = document.createElement('span');
  subtitle.className = 'form-hint';
  subtitle.textContent = 'Documentação de uso, conceitos, extensões, integrações e atalhos.';
  titleWrap.append(title, subtitle);

  const closeBtn = document.createElement('button');
  closeBtn.type = 'button';
  closeBtn.className = 'btn btn-ghost btn-sm';
  closeBtn.setAttribute('data-testid', 'wiki-close-btn');
  closeBtn.textContent = 'Fechar';
  closeBtn.addEventListener('click', onClose);
  header.append(titleWrap, closeBtn);
  card.appendChild(header);

  const body = document.createElement('div');
  body.className = 'wiki-layout';

  const navCol = document.createElement('aside');
  navCol.className = 'wiki-sidebar';

  const searchInput = document.createElement('input');
  searchInput.type = 'search';
  searchInput.className = 'input wiki-search-input';
  searchInput.placeholder = 'Buscar na Wiki...';
  searchInput.value = state.searchQuery;
  searchInput.setAttribute('aria-label', 'Buscar tópicos na Wiki');
  searchInput.setAttribute('data-testid', 'wiki-search-input');

  const navList = document.createElement('nav');
  navList.className = 'wiki-nav';
  navList.setAttribute('aria-label', 'Tópicos da Wiki');
  navList.setAttribute('data-testid', 'wiki-nav');

  const contentEl = document.createElement('article');
  contentEl.className = 'wiki-content markdown-body';
  contentEl.setAttribute('data-testid', 'wiki-content');

  const renderTopicsAndContent = (): void => {
    const query = state.searchQuery.trim().toLowerCase();
    const filtered = query
      ? WIKI_TOPICS.filter(
          (t) =>
            t.title.toLowerCase().includes(query) ||
            t.summary.toLowerCase().includes(query) ||
            t.content.toLowerCase().includes(query),
        )
      : [...WIKI_TOPICS];

    navList.replaceChildren();

    if (filtered.length === 0) {
      const emptyNav = document.createElement('p');
      emptyNav.className = 'wiki-empty';
      emptyNav.textContent = 'Nenhum tópico encontrado para a busca.';
      navList.appendChild(emptyNav);

      contentEl.replaceChildren();
      const emptyContent = document.createElement('p');
      emptyContent.className = 'wiki-empty';
      emptyContent.textContent = `Nenhum resultado encontrado para "${state.searchQuery}". Tente outros termos.`;
      contentEl.appendChild(emptyContent);
      return;
    }

    let activeTopic = filtered.find((t) => t.slug === state.activeSlug);
    if (!activeTopic) {
      activeTopic = filtered[0];
      if (activeTopic) {
        state.activeSlug = activeTopic.slug;
      }
    }

    for (const topic of filtered) {
      const btn = document.createElement('button');
      btn.type = 'button';
      btn.className = `wiki-nav-item${topic.slug === state.activeSlug ? ' active' : ''}`;
      btn.setAttribute('data-testid', `wiki-topic-${topic.slug}`);

      const tTitle = document.createElement('strong');
      tTitle.textContent = topic.title;
      const tSummary = document.createElement('span');
      tSummary.className = 'wiki-nav-summary';
      tSummary.textContent = topic.summary;

      btn.append(tTitle, tSummary);
      btn.addEventListener('click', () => {
        state.activeSlug = topic.slug;
        renderTopicsAndContent();
        contentEl.scrollTop = 0;
      });
      navList.appendChild(btn);
    }

    if (activeTopic) {
      contentEl.innerHTML = renderSafeMarkdown(activeTopic.content);
      contentEl.scrollTop = 0;
    }
  };

  searchInput.addEventListener('input', () => {
    state.searchQuery = searchInput.value;
    renderTopicsAndContent();
  });

  // Evita unused warning caso onRender seja útil futuramente
  void onRender;

  renderTopicsAndContent();

  navCol.append(searchInput, navList);
  body.append(navCol, contentEl);
  card.appendChild(body);
  backdrop.appendChild(card);

  return backdrop;
}
