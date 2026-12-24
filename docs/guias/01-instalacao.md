# Capítulo 1 — Preparando a casa e ligando o OSKnow

Era um sábado de manhã quando Marina decidiu colocar ordem em anos de leituras e anotações. Ela tinha ouvido falar que o **OSKnow** rodava no próprio computador, sem depender de mensalidades nem entregar seus arquivos para terceiros.

Havia apenas um detalhe: Marina nunca tinha usado Docker nem aberto uma janela de terminal na vida.

Respirou fundo, preparou um café e descobriu que, no fim das contas, instalar o OSKnow é como montar uma estante modular: você só precisa de duas ferramentas básicas, um caderno de senhas e um comando para acender as luzes.

---

## 1. O que Marina precisou antes de começar

Para o OSKnow funcionar, o computador precisa de apenas dois programas gratuitos:

1. **Git** — pense nele como um correio rápido que baixa a pasta completa do projeto para o seu computador.
   - Baixe em: https://git-scm.com/downloads
2. **Docker Desktop** (ou Docker Engine com Docker Compose v2 no Linux) — imagine o Docker como uma estante mágica cheia de caixinhas prontas. Em vez de instalar banco de dados, servidor web e buscador um por um, o Docker liga todas as caixinhas juntas, já configuradas.
   - Baixe em: https://www.docker.com/products/docker-desktop/

> **Importante:** Depois de instalar o Docker Desktop (no Windows ou Mac), **abra o aplicativo** e espere o ícone da baleia ficar parado e verde/ativo na barra do sistema. Ele precisa estar aberto antes de continuarmos.

---

## 2. Abrindo o terminal sem medo

Marina abriu o **terminal** — aquela janelinha onde a gente digita comandos simples, como se estivesse fazendo um pedido no balcão:

- **No Windows:** aperte a tecla Windows, digite `PowerShell` e aperte **Enter**.
- **No Mac:** aperte `Command + Espaço`, digite `Terminal` e aperte **Enter**.
- **No Linux:** aperte `Ctrl + Alt + T`.

Pronto. A partir daqui, basta copiar cada comando abaixo, colar no terminal e apertar **Enter**.

---

## 3. Baixando o OSKnow para o computador

Marina escolheu uma pasta tranquila (como a pasta `Documentos`) e pediu para o Git trazer o OSKnow:

```bash
git clone <URL_DO_REPOSITORIO> OSKnow
cd OSKnow
```

*(Substitua `<URL_DO_REPOSITORIO>` pelo endereço oficial do repositório do OSKnow de onde você está baixando o projeto.)*

O primeiro comando cria uma pasta chamada `OSKnow`. O segundo (`cd OSKnow`) entra dentro dela.

---

## 4. Preparando o caderno de senhas (`.env`)

Antes de ligar a biblioteca, Marina precisou criar um arquivo chamado `.env`. Ele funciona como o **caderno de senhas da casa**: guarda as senhas do banco de dados, das filas internas e a chave secreta que protege seu login.

O projeto já vem com um rascunho pronto chamado `.env.example`. Marina fez uma cópia dele:

**No Mac ou Linux:**
```bash
cp .env.example .env
```

**No Windows (PowerShell):**
```powershell
Copy-Item .env.example .env
```

Agora, abra o arquivo `.env` no Bloco de Notas (Windows), Editor de Texto (Mac) ou qualquer editor simples e faça **quatro pequenos ajustes obrigatórios**:

1. **Senha do banco de dados:**
   Encontre `POSTGRES_PASSWORD` e `DATABASE_URL`. Troque `change_me_local_dev_password` por uma senha sua (use apenas letras e números para evitar dor de cabeça). **Atenção:** coloque a **mesma senha** nas duas linhas.
   ```env
   POSTGRES_PASSWORD=MinhaSenhaSegura2026
   DATABASE_URL=postgres://osknow:MinhaSenhaSegura2026@postgres:5432/osknow?sslmode=disable
   ```

2. **Senha da mensageria (RabbitMQ):**
   Encontre `RABBITMQ_PASS` e `RABBITMQ_URL`. Troque `change_me_local_dev_password` por uma senha sua — novamente, a **mesma senha** nas duas linhas.
   ```env
   RABBITMQ_PASS=MinhaSenhaFila2026
   RABBITMQ_URL=amqp://osknow:MinhaSenhaFila2026@rabbitmq:5672/
   ```

3. **Segredo de sessão (`SESSION_SECRET`):**
   Escreva uma frase longa e aleatória com **pelo menos 32 caracteres** (letras e números misturados). Ela serve para lacrar sua sessão de login.
   ```env
   SESSION_SECRET=biblioteca_da_marina_segredo_unico_com_mais_de_32_caracteres
   ```

4. **Login com Google (opcional, mas os campos precisam estar preenchidos):**
   Se você só vai usar e-mail e senha no seu computador, **não apague** as três linhas abaixo — deixe os valores de exemplo preenchidos exatamente como vieram no `.env.example`, pois o serviço de autenticação verifica se elas existem antes de ligar:
   ```env
   GOOGLE_CLIENT_ID=your_google_client_id
   GOOGLE_CLIENT_SECRET=your_google_client_secret
   GOOGLE_REDIRECT_URI=http://localhost:8080/auth/google/callback
   ```

> **Dica de segurança:** Nunca compartilhe o seu arquivo `.env` com outras pessoas nem o envie para a internet. Ele é só seu.

Salve e feche o arquivo `.env`.

---

## 5. Acendendo as luzes com um comando

Chegou a hora mágica. Ainda dentro da pasta `OSKnow` no terminal, Marina digitou:

```bash
docker compose up -d --build
```

Na primeira vez, o computador vai baixar as peças necessárias e montar cada serviço. Isso costuma levar de **2 a 5 minutos** — tempo perfeito para Marina terminar o café.

Quando o terminal voltar a ficar livre para digitar, o sistema já estará de pé.

---

## 6. Conferindo se tudo acendeu verde

Marina queria ter certeza de que nenhuma peça tinha ficado para trás. Ela digitou:

```bash
docker compose ps
```

Na tela, apareceu uma lista com os serviços do OSKnow (`osknow-postgres`, `osknow-rabbitmq`, `osknow-core`, `osknow-auth`, `osknow-gateway`, `osknow-management-api`, `osknow-web-backoffice`, `osknow-ingestion-workers`, `osknow-search-service`, `osknow-mcp-server` e `osknow-audit-service`).

Quando tudo está pronto, a coluna de status mostra **`Up ... (healthy)`**.

Para um teste extra de tranquilidade, Marina também abriu este endereço no navegador (ou rodou `curl` no terminal):

```bash
curl -s http://127.0.0.1:8080/health
```

A resposta mostrou `"status": "ok"` (ou `"saudável"`). A casa estava oficialmente viva!

---

## 7. Abrindo a porta pela primeira vez

Marina abriu seu navegador favorito (Chrome, Edge ou Firefox) e digitou na barra de endereços:

```
http://localhost:3000
```

*(Ela também descobriu que `http://localhost:8080` leva exatamente para o mesmo lugar, passando pela porta principal do Gateway.)*

A tela de boas-vindas do **OSKnow** apareceu, limpa e serena, dizendo: *"Entre no seu fichário digital de conhecimento"*.

Como era a primeira vez dela:

1. Clicou em **Criar conta** (logo abaixo do botão principal, onde diz *"Ainda não tem conta?"*).
2. Preencheu **Nome completo**, **E-mail** e uma **Senha** (com no mínimo 8 caracteres).
3. Clicou no botão **Criar conta**.

Num piscar de olhos, o OSKnow criou automaticamente o primeiro **Workspace pessoal** de Marina e abriu o painel principal.

> **Credenciais padrão para testes em ambiente local (LLDAP de desenvolvimento):**
> Quando o serviço LLDAP local está ativo via `docker-compose.yml` (`scripts/lldap-init.sh`), duas contas de exemplo ficam disponíveis na aba **Conta Corporativa** exclusivamente para desenvolvimento e testes locais:
>
> | Perfil | Usuário | Senha padrão (local) |
> | :--- | :--- | :--- |
> | Administrador da plataforma | `admin.gotryx` | `Admin@123456` |
> | Usuário padrão | `cliente.gotryx` | `Cliente@123456` |
>
> **Atenção:** essas credenciais são **exclusivas para ambiente local de desenvolvimento**. Nunca utilize senhas padrão em servidores expostos ou ambientes de produção.

---

## Se algo tropeçar

Mesmo nos melhores sábados, pequenos tropeços acontecem. Veja como Marina resolve os mais comuns:

- **"O comando `docker` não é reconhecido" ou "Cannot connect to the Docker daemon":**
  O Docker Desktop provavelmente não está aberto. Abra o aplicativo do Docker, aguarde ele terminar de iniciar e rode `docker compose up -d --build` novamente.

- **Um serviço apareceu como `Exit` ou reiniciando sem parar no `docker compose ps`:**
  Quase sempre é uma linha vazia no arquivo `.env` ou senhas diferentes entre `POSTGRES_PASSWORD` e `DATABASE_URL` (ou entre `RABBITMQ_PASS` e `RABBITMQ_URL`). Revise o passo 4, salve o `.env` e rode `docker compose up -d`.

- **"Não consegui fazer login no navegador em `http://localhost:3000`":**
  Alguns navegadores bloqueiam cookies marcados como seguros quando o endereço começa com `http://` em vez de `https://`. Se isso acontecer, abra o `.env`, mude `COOKIE_SECURE=true` para `COOKIE_SECURE=false` e reinicie com:
  ```bash
  docker compose up -d auth
  ```

- **Quero desligar o OSKnow no fim do dia:**
  No terminal, dentro da pasta `OSKnow`, digite:
  ```bash
  docker compose down
  ```
  Fique tranquila: **nenhum documento seu é apagado**. Suas notas e arquivos ficam guardados em segurança. No dia seguinte, basta rodar `docker compose up -d` (sem o `--build`, agora liga em segundos!).

---

**Próximo capítulo:** A biblioteca está ligada. Agora vamos instalar o recortador no navegador e aprender a conectar ferramentas externas em [Capítulo 2 — Instalando os plugins e conectando ferramentas](./02-instalacao-plugins.md).
