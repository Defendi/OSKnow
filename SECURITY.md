# Política de Segurança

## Divulgação Responsável de Vulnerabilidades

A segurança do **OSKnow** e dos dados armazenados por seus usuários é prioridade máxima. Caso encontre uma vulnerabilidade de segurança, **não abra uma issue pública** no GitHub.

Reporte em privado seguindo os passos abaixo:
1. Utilize o canal **GitHub Security Advisories** ("Report a vulnerability" na aba *Security* do repositório) ou envie um relato detalhado para a equipe mantenedora.
2. Inclua na descrição:
   - Tipo de vulnerabilidade e componente afetado (`gateway`, `auth`, `core`, `search-service`, `mcp-server`, `clipper`, etc.);
   - Passos reproduzíveis ou prova de conceito (PoC);
   - Impacto estimado e eventuais sugestões de mitigação.
3. Você receberá confirmação de recebimento em até **48 horas** e atualizações periódicas até a publicação da correção e do respectivo aviso de segurança.

---

## Escopo de Segurança

Estão no escopo de análise todos os componentes do repositório oficial:
- Gateway, Auth/SSO, Core, Management API e Audit Service (Go);
- Ingestion Workers, Search Service e MCP Server (Python);
- Backoffice Web (`web/`) e Extensão Clipper (`src/clipper/`);
- Migrações SQL, configurações Docker e pipelines de build.

---

## Boas Práticas para Deployment em Produção

Ao operar o OSKnow em ambiente produtivo (self-hosted), siga rigorosamente estas recomendações:

1. **TLS Obrigatório na Borda:**
   - Exponha o `gateway` e o `web-backoffice` exclusivamente atrás de um proxy reverso com **HTTPS/TLS 1.2+** (Nginx, Caddy ou Traefik) e mantenha `COOKIE_SECURE=true`.
   - Nunca exponha portas internas (`5432`, `5672`, `15672`, `8081`, `8082`, `8084`, `8085`, `8087`) diretamente para a internet.

2. **Gestão e Rotação de Segredos:**
   - Substitua **todas** as senhas de exemplo do `.env.example` antes de subir em produção (`POSTGRES_PASSWORD`, `RABBITMQ_PASS`, `SESSION_SECRET`, `GOOGLE_CLIENT_SECRET`).
   - Gere `SESSION_SECRET` com no mínimo 32 bytes aleatórios criptograficamente seguros (ex.: `openssl rand -hex 32`).
   - Rotacione periodicamente `SESSION_SECRET`, credenciais de banco e API Keys de agentes/integrações.

3. **Comportamento Fail-Closed:**
   - Todos os microsserviços validam variáveis obrigatórias na inicialização e falham explicitamente se ausentes.
   - Endpoints `/health` reportam `indisponível` (`HTTP 503`) e bloqueiam operações de escrita caso PostgreSQL ou RabbitMQ estejam inacessíveis.

4. **Isolamento Multi-Tenant e Rate Limiting:**
   - Todo acesso a documentos, coleções, cadernos, busca e MCP exige vínculo ativo ao Workspace (`tenant_id`), validado no `gateway` e reforçado nas queries SQL.
   - Ajuste `RATE_LIMIT_WORKSPACE_RPM` e `RATE_LIMIT_CREDENTIAL_RPM` de acordo com o perfil de carga para prevenir abuso ou saturação por credencial/tenant.

5. **Trilha de Auditoria:**
   - Monitore o serviço `audit-service` e a fila `osknow.audit.events` no RabbitMQ; configure `AUDIT_RETENTION_DAYS` conforme os requisitos de conformidade da sua organização.
