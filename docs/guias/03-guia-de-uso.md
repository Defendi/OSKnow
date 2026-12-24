# Capítulo 3 — Usando o OSKnow no dia a dia

Uma semana depois de instalar tudo, o OSKnow já fazia parte da rotina de Marina. De manhã, com o café, ela revisava suas leituras; à tarde, recortava reportagens e importava PDFs de estudo; à noite, ligava o tema escuro para descansar os olhos.

Neste capítulo, você vai acompanhar um dia completo de Marina dentro do OSKnow — e descobrir cada recurso sem pressa.

---

## 1. Entrando e deixando a tela com a sua cara

Marina abre o navegador em `http://localhost:3000` (ou `http://localhost:8080`) e entra usando **e-mail e senha**, o botão **Entrar com Google** ou a opção **Conta Corporativa** (quando o diretório LLDAP da empresa está conectado).

Logo no canto superior direito, o cabeçalho limpo destaca os controles essenciais para deixar o ambiente confortável:

- **Tema Escuro / Tema Claro:** alterna instantaneamente entre o visual claro (ótimo para o dia) e o modo escuro (perfeito para leituras à noite).
- **`☰` (na esquerda) e `Ocultar / Inspetor` (na direita):** recolhem ou mostram as barras laterais. Quando Marina quer ler um texto longo sem distrações, ela recolhe as duas e fica apenas com a página aberta na frente.

---

## 2. Entendendo a estante: Workspaces, Coleções e Cadernos

Antes de sair salvando tudo, Marina entendeu a lógica simples de organização do OSKnow. É exatamente como uma biblioteca física:

- **Workspace** é o **prédio** (ou o escritório). Você já começa com um Workspace pessoal, mas pode clicar em **+ Novo** no topo da barra esquerda para criar outros — por exemplo, separar `Vida Pessoal` de `Trabalho`.
- **Coleções** são as **estantes** dentro do prédio. Marina clicou em **+ Coleção** e criou duas: `Estudos` e `Projetos`.
- **Cadernos** são os **fichários** dentro de cada estante. Passando o mouse sobre a coleção `Estudos`, ela clicou no botão **`+`** e criou o caderno `Arquitetura & Design`.
  *(Ao lado do `+`, o ícone `✎` renomeia e o `×` exclui quando necessário.)*
- **Documentos** são as **folhas** dentro do caderno.

Para escrever sua primeira nota do zero, Marina abriu o caderno `Arquitetura & Design` e clicou em **+ Novo Documento** — ou escolheu um modelo pronto em **Templates** para não começar da folha em branco.

No editor, ela contou com uma **barra de formatação (Toolbar)**, o modo **Split View** (que mostra o texto Markdown à esquerda e a pré-visualização formatada à direita em tempo real) e **Drag & Drop** para arrastar imagens ou arquivos diretamente para dentro da nota como anexos. Ao terminar, clicou em **Criar documento**.

> **Dica de organização em lote:** Precisa mover várias notas de um caderno para outro? Marque a caixinha ao lado dos documentos desejados. Uma barra vai aparecer no topo permitindo escolher o caderno de destino e clicar em **Mover selecionados**.

---

## 3. Capturando páginas da internet com o OSKnow Clipper

No meio da tarde, Marina encontrou um artigo excelente sobre design editorial. Em vez de copiar e colar tudo manualmente, ela clicou no ícone do **OSKnow Clipper** na barra do navegador.

O Clipper já limpou anúncios e menus sozinho, deixando o texto pronto. Ela descobriu que podia escolher **6 modos de captura** no topo da janelinha:

- **Artigo** — extrai apenas o texto principal, limpo e organizado (o favorito de Marina).
- **Página** — captura a página inteira.
- **Trecho** — salva apenas o parágrafo que você selecionou com o mouse antes de clicar.
- **Elemento** — captura um bloco específico da página.
- **Imagem** — foca nas imagens da página.
- **Tabela** — transforma tabelas da página em formato legível.

Antes de enviar, Marina conferiu o **Workspace** e o **Caderno**, adicionou uma observação em **Anotações pessoais**, preencheu **Tags (vírgula)** (como `design, leitura`) e clicou em **Salvar no OSKnow**.

*(Se ela quiser apenas baixar o texto para o computador sem enviar para o servidor, basta clicar em **Exportar .md**.)*

> **E se a internet cair na hora?**
> O Clipper não perde nada! Ele guarda a captura em uma fila offline no próprio navegador e mostra o botão **Reenviar (1)** no topo. Assim que a conexão volta, ele sincroniza sozinho — ou quando você clicar em **Reenviar**.

---

## 4. Importando arquivos do Evernote, PDFs, Word e Markdown

Marina ainda tinha uma pasta antiga cheia de PDFs, relatórios em Word e um arquivo `.enex` exportado do Evernote. Em vez de recriar tudo na mão, ela usou o importador em lote:

1. Abriu o caderno onde queria guardar os arquivos.
2. Clicou no botão **Importar Arquivos** (ao lado de **+ Novo Documento**).
3. Na janela **Importação de Acervos em Lote**, selecionou vários arquivos de uma vez — o OSKnow aceita **`.enex`, `.pdf`, `.docx`, `.doc`, `.md`, `.txt` e `.html`**.
4. Clicou em **Enviar Lote**.

Enquanto os arquivos eram processados em segundo plano, a tabela mostrava o status de cada um (`pendente`, `processando`, `concluído`). Marina clicou em **Atualizar Status** e, em instantes, todos viraram documentos pesquisáveis dentro do caderno.

*(Se algum arquivo apresentar `erro`, aparece um botão **Reprocessar** na própria linha para tentar de novo. Além disso, o arquivo original nunca se perde: dentro de qualquer documento importado, basta clicar em **Baixar Original** ou **Baixar Arquivo Original** no Inspetor.)*

---

## 5. Encontrando qualquer ideia com a Busca Híbrida

Com dezenas de documentos salvos, Marina precisou achar uma citação que tinha lido dias antes, mas não lembrava o título nem as palavras exatas.

Ela apertou **`Ctrl + K`** (ou **`Cmd + K`** no Mac) para abrir a **Command Palette**, onde consegue tanto buscar documentos quanto acionar comandos rápidos do Workspace sem tirar as mãos do teclado.

Na barra lateral, Marina também passou a usar três atalhos de produtividade:

- **Favoritos:** fixa as notas mais consultadas no topo do seu dia.
- **Recentes:** volta rapidamente aos últimos documentos abertos.
- **Lixeira (30 dias):** guarda notas excluídas por até 30 dias antes da remoção definitiva, permitindo restaurar qualquer arquivo apagado por engano.

A janela de busca oferece quatro modos no seletor ao lado do campo de texto:

- **Híbrida** *(padrão)* — junta busca por palavras exatas com busca por sentido/contexto. É a melhor escolha para quase tudo.
- **Textual** — procura exatamente as palavras que você digitou.
- **Semântica** — procura ideias parecidas, mesmo quando as palavras são diferentes.
- **Metadados** — foca em títulos, tags e origens.

Para refinar ainda mais, Marina também pode filtrar por **Caderno**, **tag** ou **Origem** (por exemplo: `manual`, `clipper` ou `pdf`). Ao clicar em um resultado, o OSKnow abre o documento na hora.

---

## 6. Viajando no tempo: Histórico de Versões, Diff e Restauração

Toda vez que Marina clica em **Editar** em um documento, faz mudanças e clica em **Salvar nova versão**, o OSKnow **nunca apaga o que existia antes**. Ele cria uma nova versão (`v1`, `v2`, `v3`...) e guarda todas as anteriores intactas.

No painel direito (**Inspetor**), na seção **Histórico de Versões**:

- **Espiar uma versão antiga:** basta clicar em `v1` ou `v2` na lista. O texto antigo aparece na tela com o aviso *Visualizando histórico imutável*. Você pode clicar em **Voltar para versão atual** ou em **Restaurar v1** se quiser trazer aquele conteúdo de volta.
- **Comparar o que mudou:** quando o documento tem 2 ou mais versões, aparece o botão **Comparar**. Ele abre o **Comparador de Versões (Diff)**, mostrando em verde o que foi adicionado (`+`), em vermelho o que foi removido (`-`) e quantas linhas ficaram iguais. Ali mesmo também existe um botão **Restaurar** caso você mude de ideia.

> **Proteção contra atropelo:** Se você deixar a mesma nota aberta em duas abas diferentes e editar nas duas, o OSKnow avisa que houve um conflito de versão e oferece o botão **Recarregar versão atual** para ninguém sobrescrever o trabalho do outro sem querer.

---

## 7. Conectando notas entre si (Documentos Relacionados)

Enquanto relia seu resumo de arquitetura, Marina lembrou que tinha outra nota no mesmo caderno que complementava o assunto.

No painel direito (**Inspetor**), lá embaixo em **Documentos Relacionados**:

1. Ela escolheu o outro documento na lista.
2. Clicou em **Vincular**.

Pronto! Agora as duas notas têm uma ponte direta entre si: um clique no nome leva de uma para a outra. E se um dia o vínculo não fizer mais sentido, basta clicar no **`×`** ao lado para remover.

Marina também descobriu os **Backlinks automáticos**: sempre que ela escreve `[[Título da Nota]]` dentro do texto, o OSKnow cria a ligação automaticamente e lista no painel de Backlinks todas as notas que citam aquela página.

---

## 7.1 Exportando notas, compartilhando links e conectando Webhooks

Quando precisou levar uma coleção de estudos para fora do OSKnow ou mostrar uma nota para um colega sem conta na plataforma, Marina usou três recursos práticos:

- **Exportar (Markdown, ZIP, PDF e OneNote):** permite baixar um único documento, um caderno inteiro ou o Workspace completo nos formatos `.md`, `.zip`, `.pdf` ou compatível com **OneNote**.
- **Compartilhar link público (`/share/...`):** gera um endereço somente leitura (com prazo de validade opcional e revogação a qualquer momento) para enviar a qualquer pessoa.
- **Webhooks e Recaptura Periódica:** para quem automatiza fluxos externos, o Workspace permite configurar **Webhooks** (assinados com HMAC-SHA256) notificando criações/atualizações de notas e agendar a recaptura automática de páginas web salvas.

---

## 8. Acompanhando o espaço da biblioteca (Quotas)

No rodapé da barra lateral esquerda, Marina sempre bate o olho na barrinha **Uso do Workspace**, que mostra a porcentagem usada e quantos documentos existem em relação ao limite do Workspace.

- **A partir de 80%:** o OSKnow mostra um aviso amigável amarelo no topo para você saber que o espaço está chegando perto do fim.
- **Ao chegar em 100%:** para proteger o sistema, a criação de novos documentos e importações fica pausada temporariamente — mas **você continua podendo ler, buscar e excluir documentos antigos** para liberar espaço.

Logo abaixo da barrinha de uso, no rodapé da barra lateral, fica o **Menu de Contexto do Usuário** ao lado do botão **Sair** (sempre visível para encerrar a sessão com um clique). Ao abrir o menu do seu perfil, Marina encontra três atalhos rápidos:

- **Editar Usuário:** atualiza nome, e-mail de contato, cargo, avatar e uma breve bio.
- **Editar Workspaces:** cria novos Workspaces ou edita nome, descrição e detalhes dos Workspaces que ela gerencia.
- **Ajuda / Wiki:** abre a central de ajuda integrada dentro do próprio OSKnow, sem precisar sair da tela para consultar como usar cada recurso.

---

## 9. Visão rápida para administradores: Painel de Saúde e Governança

Quando uma conta possui o perfil **Administrador da plataforma** (atribuído diretamente ou sincronizado pelo grupo administrativo da Conta Corporativa), ela passa a ver o acesso exclusivo ao painel de **Observabilidade e Administração**.

Ali, o administrador acompanha toda a operação em um só lugar:

- **Saúde dos Microsserviços e Filas RabbitMQ & DLQ:** monitora o status (`healthy` / `ok`) de cada serviço, tempos de resposta e filas de processamento, podendo clicar em **Inspecionar DLQ** ou **Reprocessar DLQ** em caso de falhas.
- **Usuários e Vínculos:** ativa ou suspende contas, ajusta papéis globais e gerencia os vínculos de cada usuário aos Workspaces direto no painel do topo da aba.
- **Workspaces Globais e Cotas:** visualiza todos os Workspaces da instância e ajusta limites de documentos (cota padrão de 100 documentos por Workspace).
- **Conexões API/MCP e Gráficos de Usabilidade:** audita integrações ativas e acompanha gráficos diários de documentos criados, importados, buscas e atividade dos usuários.

---

## A biblioteca viva de Marina

O que antes eram dezenas de abas abertas e arquivos perdidos agora virou um lugar calmo, rápido e 100% sob o controle de Marina. E o melhor: a cada artigo recortado, PDF importado ou nota revisada, a biblioteca fica ainda mais útil.

Se precisar rever algum passo anterior:
- [Voltar ao índice da história](./README.md)
- [Capítulo 1 — Preparando a casa e ligando o OSKnow](./01-instalacao.md)
- [Capítulo 2 — Instalando os plugins e conectando ferramentas](./02-instalacao-plugins.md)
