# Capítulo 2 — Instalando os plugins e conectando ferramentas

Com o OSKnow funcionando, Marina começou a navegar pela internet como sempre fazia. Logo no primeiro artigo interessante que encontrou, ela pensou:

*"Não seria maravilhoso se eu pudesse apertar um botão aqui no navegador e mandar este texto limpinho direto para o meu caderno?"*

É exatamente para isso que existe o **OSKnow Clipper** — um pequeno plugin (extensão) que mora na barra superior do Google Chrome ou do Mozilla Firefox.

Neste capítulo, Marina instala o Clipper nos dois navegadores e, de quebra, descobre como criar chaves seguras para conectar outros aplicativos e assistentes ao seu OSKnow.

---

## 1. Onde estão os arquivos do OSKnow Clipper?

Dentro da pasta do projeto que você baixou no Capítulo 1, existe um subdiretório especial:

```
src/clipper/dist/
```

Lá dentro já moram os pacotes prontos para os dois navegadores:

- **Para Google Chrome (ou Edge / Brave):** a pasta `src/clipper/dist/chrome/` (e o arquivo `src/clipper/dist/osknow-clipper-chrome-v0.1.0.zip`).
- **Para Mozilla Firefox:** a pasta `src/clipper/dist/firefox/` (e o arquivo `src/clipper/dist/osknow-clipper-firefox-v0.1.0.zip`).

> **E se a pasta `dist/` ainda não existir no meu computador?**
> Caso você tenha acabado de baixar o código puro e a pasta `src/clipper/dist/` ainda não tenha sido gerada, basta rodar três comandos no terminal (é preciso ter o **Node.js 20+** e o **pnpm** instalados):
> ```bash
> cd src/clipper
> pnpm install
> pnpm run package
> ```
> Em poucos segundos, as pastas `chrome/`, `firefox/` e os dois arquivos `.zip` aparecem prontinhos em `src/clipper/dist/`.

---

## 2. Instalando o OSKnow Clipper no Google Chrome

Marina usa o Google Chrome no dia a dia (o mesmo passo a passo vale para **Microsoft Edge**, **Brave** e **Chromium**). Como o plugin ainda é instalado diretamente da sua pasta local, ela seguiu estes 5 cliques:

1. Abriu uma nova aba no Chrome, digitou **`chrome://extensions/`** na barra de endereços e apertou **Enter**.
2. No canto superior direito da tela, ligou a chavinha chamada **Modo do desenvolvedor**.
   *(Não se assuste com o nome: ela apenas libera o botão para carregar extensões que estão no seu próprio computador.)*
3. No canto superior esquerdo, apareceu o botão **Carregar sem compactação**. Marina clicou nele.
4. Na janela de pastas que se abriu, ela navegou até a pasta do OSKnow e selecionou:
   ```
   OSKnow/src/clipper/dist/chrome
   ```
   e clicou em **Selecionar pasta**.
5. Pronto! O cartão do **OSKnow Clipper** apareceu instalado na lista.

> **Dica de ouro:** Clique no ícone de **peça de quebra-cabeça** no canto superior direito do Chrome e clique no **alfinete** ao lado de **OSKnow Clipper**. Assim, o ícone dele fica sempre visível ao lado da barra de endereços.

---

## 3. Instalando o OSKnow Clipper no Mozilla Firefox

No notebook pessoal, Marina prefere o Mozilla Firefox (versão 121 ou superior). O processo lá é igualmente rápido:

1. Abriu uma nova aba no Firefox, digitou **`about:debugging#/runtime/this-firefox`** e apertou **Enter**.
2. Clicou no botão **Carregar extensão temporária…**.
3. Na janela de arquivos, entrou na pasta do OSKnow e selecionou o arquivo:
   ```
   OSKnow/src/clipper/dist/firefox/manifest.json
   ```
   *(Também funciona selecionando o arquivo `OSKnow/src/clipper/dist/osknow-clipper-firefox-v0.1.0.zip`.)*
4. O **OSKnow Clipper** apareceu imediatamente na barra do Firefox.

> **Observação sobre o Firefox:** Por segurança do próprio Firefox, extensões carregadas por esse caminho funcionam durante toda a sessão em que o navegador estiver aberto. Se você fechar e abrir o Firefox outro dia, basta repetir esses 3 cliques — leva menos de 10 segundos.

---

## 4. Conectando o Clipper à sua biblioteca

Com o ícone do **OSKnow Clipper** brilhando na barra do navegador, Marina clicou nele pela primeira vez. Uma janelinha compacta e organizada se abriu.

1. **Conferindo o endereço da biblioteca:**
   Ela clicou no botão **Config** no topo da janelinha. O campo **URL da instância OSKnow** já veio preenchido com:
   ```
   http://localhost:8080
   ```
   Como o OSKnow dela estava rodando no próprio computador, não precisou mudar nada. *(Se um dia ela hospedar o OSKnow em um servidor na nuvem, basta trocar por `https://seu-endereco.com` e clicar em **Salvar**.)*

2. **Fazendo o primeiro login:**
   Como ela ainda não tinha entrado pelo endereço `8080`, apareceu uma faixa simpática dizendo *"Faça login para salvar na nuvem"* com um botão **Entrar**.
   Marina clicou em **Entrar**, fez login com seu e-mail e senha na aba que abriu, voltou para a página que estava lendo e clicou no ícone do Clipper novamente.

Dessa vez, os campos **Workspace** e **Caderno** apareceram preenchidos com a biblioteca dela. Tudo conectado!

---

## 5. Conectando ferramentas externas (API Keys e Tokens MCP)

Dias depois, Marina quis ir além do navegador. Ela descobriu que podia conectar automações e assistentes externos diretamente à sua biblioteca — sem jamais compartilhar sua senha pessoal.

No OSKnow, existem **dois tipos de crachá de acesso**, cada um com um papel claro:

- **API Keys (REST):** são chaves para scripts, integrações técnicas e automações que conversam com a API do OSKnow.
- **Tokens MCP (`osk_mcp_*`):** são passes criados especialmente para o **Model Context Protocol (MCP)** — o padrão moderno usado por aplicativos e assistentes compatíveis para pesquisar e ler sua biblioteca com limites bem definidos.

> **Importante:** Cada chave só funciona no seu próprio canal. Uma API Key REST **não** funciona no servidor MCP (e vice-versa).

### Como Marina gerou um Token MCP (passo a passo)

1. No painel web do OSKnow (`http://localhost:3000`), Marina clicou no botão **Integrações / Chaves** na barra superior.
2. Abriu a janela **Integrações e Credenciais Programáticas**. Ela clicou na aba **Tokens MCP**.
3. Deu um nome fácil de lembrar, como `Meu Assistente Local`.
4. Manteve marcada a caixinha **Somente leitura (padrão seguro)** — assim o aplicativo externo só pode pesquisar e ler, nunca apagar ou alterar nada sem querer.
5. Em **Coleções permitidas** e **Cadernos permitidos**, marcou apenas as pastas que queria compartilhar.
6. Clicou em **Emitir Token MCP**.

Na mesma hora, apareceu um aviso verde no topo com o código começando em `osk_mcp_...` e um botão **Copiar**.

> **Atenção:** Por segurança, o OSKnow mostra o segredo **uma única vez**. Copie e guarde no aplicativo onde vai usar antes de fechar o aviso. Se perder, não tem problema: basta clicar em **Rotacionar** ou **Revogar** e emitir um novo.

### Onde colar o Token MCP no aplicativo externo

Todo cliente compatível com MCP pede apenas duas informações: o endereço do servidor (`http://localhost:8086/mcp`) e o seu token. Quando o aplicativo pedir um arquivo de configuração JSON, o formato é sempre este:

```json
{
  "mcpServers": {
    "osknow": {
      "url": "http://localhost:8086/mcp",
      "headers": {
        "Authorization": "Bearer <SEU_TOKEN_MCP>"
      }
    }
  }
}
```

Basta trocar `<SEU_TOKEN_MCP>` pelo código `osk_mcp_...` que você acabou de copiar.

### E se eu precisar de uma API Key (REST)?

O caminho é quase idêntico (disponível para administradores do Workspace):

1. Clique em **Integrações / Chaves** na barra superior e escolha a aba **API Keys (REST)**.
2. Dê um nome para a chave (ex.: `Importação Automática`).
3. Escolha os escopos de permissão desejados:
   - `read` — permite ler e buscar documentos.
   - `write` — permite criar e editar documentos.
   - `ingest` — permite enviar arquivos para importação.
4. Opcionalmente, marque **Somente leitura** e defina uma data de expiração.
5. Clique em **Gerar API Key** e clique em **Copiar** imediatamente.

---

## Se algo tropeçar

- **O Clipper diz "Faça login para salvar na nuvem" mesmo depois de eu logar em `localhost:3000`:**
  Por padrão, o Clipper conversa com `http://localhost:8080`. Clique no botão **Entrar** dentro do próprio Clipper para iniciar sessão na porta `8080` — depois disso ele reconhece você automaticamente.

- **Abri o Clipper em uma aba de configurações do navegador (`chrome://...` ou `about:...`) e ele não capturou a página:**
  Isso é normal! Os navegadores protegem suas páginas internas contra leitura. Mesmo assim, você pode digitar uma nota rápida manual ali dentro e salvar no OSKnow.

- **O servidor MCP retornou erro `403`:**
  Verifique se você gerou o código na aba **Tokens MCP** (que começa com `osk_mcp_`). Chaves criadas na aba **API Keys (REST)** são bloqueadas no canal MCP por segurança.

---

**Próximo capítulo:** Com a casa acesa e os plugins no lugar, é hora de ver como Marina usa o OSKnow todos os dias em [Capítulo 3 — Usando o OSKnow no dia a dia](./03-guia-de-uso.md).
