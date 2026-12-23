# GitHub Actions — Deploy Pipeline (OSKnow)

Este diretório contém o workflow de CI/CD para deploy do **OSKnow** em produção no servidor **GoTryx** (`/opt/gotryx/osknow`).

---

## Pré-requisitos no Servidor

1. **Rede Docker externa da GoTryx (`gotryx_net`) já existente:**
   ```bash
   docker network ls | grep gotryx_net
   ```

2. **Vhost `/osknow` e usuário dedicado no RabbitMQ da GoTryx:**
   ```bash
   docker exec rabbitmq rabbitmqctl add_vhost /osknow
   docker exec rabbitmq rabbitmqctl add_user osknow "<SENHA_FORTE>"
   docker exec rabbitmq rabbitmqctl set_permissions -p /osknow osknow ".*" ".*" ".*"
   ```

3. **Clonar o repositório e configurar `/opt/gotryx/osknow/.env`:**
   ```bash
   sudo mkdir -p /opt/gotryx
   cd /opt/gotryx
   git clone <URL_DO_REPOSITORIO> osknow
   cd /opt/gotryx/osknow
   cp .env.prod.example .env
   ```
   Preencha no `.env` todas as senhas e chaves reais (`POSTGRES_PASSWORD`, `DATABASE_URL`, `RABBITMQ_USER`, `RABBITMQ_PASS`, `RABBITMQ_URL`, `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`, `GOOGLE_REDIRECT_URI`, `SESSION_SECRET`).

---

## Secrets Necessários no GitHub

Configure em **Settings → Secrets and variables → Actions**:

| Secret | Obrigatório | Descrição |
|---|---|---|
| `SERVER_IP` | Sim | IP público ou hostname do servidor GoTryx |
| `SERVER_USER` | Sim | Usuário SSH com permissão no Docker |
| `SSH_PRIVATE_KEY` | Sim | Chave SSH privada dedicada ao deploy |
| `SSH_PORT` | Não | Porta SSH (usa `22` se omitido) |

---

## Como Disparar o Deploy

### Automático (`push` em `main`)
Qualquer push na branch `main` executa atualização do código, captura de imagens anteriores para rollback, build das imagens Go, Python e Web, subida com `docker compose -f docker-compose.prod.yml up -d --remove-orphans` e validação de `/health`.

### Manual (`workflow_dispatch`)
Em **Actions → Deploy OSKnow to Server → Run workflow**:

| `action` | Descrição |
|---|---|
| `update` | Atualiza código, faz build conforme `builds` e aplica `up -d --remove-orphans` |
| `update-restart` | Atualiza código, faz build conforme `builds`, executa `down` e `up -d --remove-orphans` |
| `restart` | Reinicia os containers de produção sem rebuild |
| `status` | Exibe `docker compose ps` e `docker stats --no-stream` |
| `logs` | Exibe as últimas 50 linhas de log dos serviços |

Opções do campo `builds` (para `update` e `update-restart`): `all`, `go`, `python`, `web`, `none`.

---

## Portas e Consumo na Rede GoTryx

### Portas locais para Reverse Proxy (Nginx — `acervo.gotryx.com.br`)
Todas expostas exclusivamente em `127.0.0.1`:
- **Backoffice Web:** `127.0.0.1:13000` (`OSKNOW_WEB_PORT`)
- **API Gateway:** `127.0.0.1:18080` (`OSKNOW_GATEWAY_PORT`)
- **MCP Server:** `127.0.0.1:18086` (`OSKNOW_MCP_PORT`)

### Consumo interno por outros serviços da GoTryx (`gotryx_net`)
- **Gateway REST:** `http://osknow-gateway:8080`
- **MCP Server (Streamable HTTP):** `http://osknow-mcp:8086/mcp`

> Os serviços `postgres`, `search-service` e `web-backoffice` permanecem isolados apenas na rede `osknow_net`.

---

## Troubleshooting

- **Falha no health check após deploy:** O workflow executa rollback automático restaurando as tags anteriores salvas em `.deploy_previous_images.env` e subindo os containers novamente.
- **Erro de conexão ao RabbitMQ:** Confirme que o vhost `/osknow` e as permissões do usuário existem no container `rabbitmq` da `gotryx_net`.
- **Rede `gotryx_net` não encontrada:** Verifique `GOTRYX_NETWORK` no `.env` e confirme que a rede externa já foi criada pela stack principal da GoTryx.
