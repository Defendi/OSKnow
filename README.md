# OSKnow — Open Source Knowledge

[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](./LICENSE)
[![Docker Compose](https://img.shields.io/badge/Docker-Compose-2496ED.svg)](./docker-compose.yml)

Plataforma **open source** (Licença MIT) de infraestrutura de conhecimento multi-tenant para humanos e agentes, com captura web, importação documental, busca híbrida (Full-Text + vetorial `pgvector`), versionamento imutável, API REST e servidor **Model Context Protocol (MCP)**.

> **Guias para Iniciantes:** Nunca usou Docker, terminal ou extensões locais? Acompanhe a história passo a passo em [Guias do OSKnow](./docs/guias/README.md) (Instalação, Plugins Chrome/Firefox + MCP e Guia de Uso no dia a dia).

---

## Arquitetura dos Serviços

| Serviço | Stack | Porta Padrão | Responsabilidade |
|---|---|---|---|
| `gateway` | Go 1.26 | `8080` | Ponto único de entrada, validação de sessão (`HttpOnly`), API Keys, rate limiting e roteamento |
| `auth` | Go 1.26 | `8081` | Login local (throttling), SSO Google (OAuth 2.0 / OIDC), sessões e API Keys |
| `core` | Go 1.26 | `8082` | Workspaces multi-tenant, Coleções, Cadernos, Documentos, versões imutáveis e Library |
| `management-api` | Go 1.26 | `8083` | `/health` consolidado, `/metrics` Prometheus e gestão de filas/DLQ RabbitMQ |
| `audit-service` | Go 1.26 | `8087` | Consumidor assíncrono (RabbitMQ) de trilha de auditoria imutável no PostgreSQL |
| `ingestion-workers` | Python | `8084` | Parsing e ingestão assíncrona de `.enex`, `.pdf`, `.docx` e `.md` |
| `search-service` | Python (FastAPI) | `8085` | Busca híbrida PostgreSQL FTS + `pgvector` (RRF) e adaptador de embeddings |
| `mcp-server` | Python (FastMCP) | `8086` | Exposição de ferramentas de busca e conhecimento via protocolo MCP |
| `web-backoffice` | HTML5 + TypeScript (Nginx) | `3000` | Interface web para login, Workspaces, Cadernos, busca, auditoria e observabilidade |
| `postgres` | `pgvector/pgvector:pg16` | `5433` (host) / `5432` | Banco relacional multi-tenant + armazenamento vetorial |
| `rabbitmq` | `rabbitmq:3.13-management-alpine` | `5672` / `15672` | Broker de mensageria para ingestão e auditoria assíncrona |

---

## Pré-requisitos

- **Docker Engine** (`>= 24.0`) e **Docker Compose v2** (`docker compose`)
- **Git**
- *(Opcional, para empacotar a extensão Clipper localmente)* **Node.js `>= 20`**, **pnpm** e `zip`
- *(Opcional, para SSO Google)* Credenciais OAuth 2.0 (`GOOGLE_CLIENT_ID` e `GOOGLE_CLIENT_SECRET`)

---

## Guia de Self-Hosting (≤ 15 minutos)

### 1. Clonar e configurar variáveis de ambiente

```bash
git clone <URL_DO_REPOSITORIO> OSKnow
cd OSKnow
cp .env.example .env
```

Edite o arquivo `.env` e **altere obrigatoriamente** as credenciais e segredos de exemplo antes de subir o ambiente:

- `POSTGRES_PASSWORD` e `DATABASE_URL` (mantenha a mesma senha em ambos)
- `RABBITMQ_PASS` e `RABBITMQ_URL` (mantenha a mesma senha em ambos)
- `SESSION_SECRET` (mínimo de 32 caracteres aleatórios — ex.: `openssl rand -hex 32`)
- `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET` e `GOOGLE_REDIRECT_URI` (obrigatórios para o serviço `auth` iniciar; caso não utilize SSO Google em testes locais, preencha valores placeholder válidos no `.env` e utilize o login local)

> **Comportamento fail-closed:** Os serviços Go validam variáveis obrigatórias no startup e recusam iniciar caso alguma esteja ausente ou vazia.

### 2. Subir a plataforma com Docker Compose

```bash
docker compose up -d --build
```

Aguarde todos os containers ficarem saudáveis (`healthy`):

```bash
docker compose ps
```

### 3. Verificar `/health` dos serviços

```bash
curl -s http://127.0.0.1:8080/health   # gateway
curl -s http://127.0.0.1:8081/health   # auth
curl -s http://127.0.0.1:8082/health   # core
curl -s http://127.0.0.1:8083/health   # management-api (agregado)
curl -s http://127.0.0.1:8084/health   # ingestion-workers
curl -s http://127.0.0.1:8085/health   # search-service
curl -s http://127.0.0.1:8086/health   # mcp-server
curl -s http://127.0.0.1:8087/health   # audit-service
```

Todos devem retornar HTTP `200` com `"status": "saudável"` (ou `"ok"`).

### 4. Acessar o Backoffice Web

Abra no navegador:

- **Backoffice Web:** `http://localhost:3000` (ou via Gateway em `http://localhost:8080`)
- Crie sua conta local (ou entre com SSO Google) — um **Workspace pessoal** será criado automaticamente no primeiro acesso.

---

## Instalação da Extensão OSKnow Clipper (Chrome & Firefox)

### Gerar os pacotes reproduzíveis

```bash
cd src/clipper
pnpm install
pnpm run package
```

Os diretórios e pacotes `.zip` serão gerados em `src/clipper/dist/`:
- `src/clipper/dist/chrome/` e `src/clipper/dist/osknow-clipper-chrome-v0.1.0.zip`
- `src/clipper/dist/firefox/` e `src/clipper/dist/osknow-clipper-firefox-v0.1.0.zip`

### Carregar no navegador

- **Chrome / Chromium / Edge:**
  1. Acesse `chrome://extensions/` e ative o **Modo do desenvolvedor**.
  2. Clique em **Carregar sem compactação** e selecione `src/clipper/dist/chrome/`.
- **Firefox:**
  1. Acesse `about:debugging#/runtime/this-firefox`.
  2. Clique em **Carregar extensão temporária** e selecione `src/clipper/dist/firefox/manifest.json` (ou o arquivo `.zip` gerado).

Nas configurações do Clipper, informe a URL base do Gateway (`http://localhost:8080` em desenvolvimento ou seu domínio HTTPS em produção).

---

## Configuração de API Keys e MCP Server

### 1. Gerar uma API Key

1. Acesse o **Backoffice Web** (`http://localhost:3000`) e navegue até **Configurações → API Keys** do seu Workspace.
2. Crie uma nova chave selecionando os escopos desejados (`read`, `write`, `ingest`) e a data de expiração.
3. Copie o token gerado imediatamente (ele é exibido apenas uma vez e armazenado em hash seguro).

### 2. Conectar um cliente MCP ao `mcp-server`

Para conectar um cliente MCP, emita um **Token MCP** (`osk_mcp_*`) na aba **Tokens MCP** do modal **Integrações / Chaves** no Backoffice Web (API Keys REST retornam `403` no canal MCP).

O servidor MCP expõe transporte Streamable HTTP na porta `8086` (`http://localhost:8086/mcp`). Configure seu cliente MCP apontando para o endpoint do `mcp-server` com o header de autorização:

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

---

## Governança, Segurança e Contribuição

- **Licença:** [MIT](./LICENSE)
- **Contribuição:** Consulte [CONTRIBUTING.md](./CONTRIBUTING.md)
- **Segurança:** Consulte [SECURITY.md](./SECURITY.md)
- **Histórico de Versões:** Consulte [CHANGELOG.md](./CHANGELOG.md)
