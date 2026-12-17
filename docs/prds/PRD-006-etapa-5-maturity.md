---
prd_number: "006"
status: pronto
priority: média
created: 2026-12-17
depends_on: ["002", "003", "004", "005"]
references:
  - "docs/prds/PRD-001-visao-e-requisitos-osknow.md"
  - "docs/prds/PRD-002-etapa-1-foundation.md"
  - "docs/prds/PRD-003-etapa-2-capture.md"
  - "docs/prds/PRD-004-etapa-3-knowledge.md"
  - "docs/prds/PRD-005-etapa-4-agents-e-integracoes.md"
  - "docs/architecture/ARCH-001-arquitetura-conceitual-osknow.md"
  - "docs/trd.md"
  - "docs/decisions/0002-persistencia-mensageria-busca-e-observabilidade.md"
  - "docs/decisions/0003-modelo-dados-multitenant-sessao-e-licenca.md"
---

# PRD 006: Etapa 5 — Maturity (Segurança, Auditoria, Quotas, Observabilidade, Escalabilidade e Governança Open Source)

## 1. Contexto

- **Produto/área:** OSKnow (Plataforma Completa: Segurança, Operação, Escalabilidade e Comunidade Open Source).
- **Estado atual:** Ao concluir as Etapas 1 a 4 (`PRD-002` a `PRD-005`), o OSKnow entrega captura, importação, biblioteca versionada, busca híbrida, Backoffice HTML5, REST API e MCP Server. Contudo, operar em produção multi-tenant e abrir o projeto para adoção comunitária exige endurecimento de segurança, trilha de auditoria, controle de recursos, observabilidade operacional consolidada e governança open source formal.
- **Problema:** Sem auditoria unificada de quem acessou ou alterou o conhecimento (humanos, sistemas ou agentes), sem quotas/rate limits para evitar abuso multi-tenant e sem documentação e licenciamento open source prontos para contribuição, a plataforma enfrenta riscos operacionais, de segurança e de baixa adoção pela comunidade.

> **Contexto técnico** (logs JSON com `correlation_id`, `/health`, `/metrics`, OpenTelemetry, Docker Compose e licença MIT) vive em [`docs/trd.md`](../trd.md), [`docs/decisions/0002-persistencia-mensageria-busca-e-observabilidade.md`](../decisions/0002-persistencia-mensageria-busca-e-observabilidade.md) e [`docs/decisions/0003-modelo-dados-multitenant-sessao-e-licenca.md`](../decisions/0003-modelo-dados-multitenant-sessao-e-licenca.md).

---

## 2. Solução Proposta

### Visão de produto

- Consolidar o **endurecimento de segurança** e a **trilha de auditoria unificada** cobrindo acessos e ações de usuários humanos (Backoffice/Clipper), sistemas externos (REST API) e agentes externos (MCP Server).
- Introduzir **quotas e limites multi-tenant** (armazenamento de arquivos, volume de documentos e controle de taxa de requisições) para garantir estabilidade justa entre Workspaces.
- Entregar **observabilidade operacional completa** via painel/endpoints de saúde e métricas dos microsserviços na API de Gerenciamento, além de validação de **desempenho e escalabilidade** sob carga.
- Formalizar a **governança open source** sob **Licença MIT**, com guias de contribuição, código de conduta, templates de issues/PRs e fluxo reproduzível de release público.

### Decisões de produto

1. **Auditoria imutável e separada por ator:** Todo evento auditável identifica claramente se o ator foi `humano`, `sistema (API Key)` ou `agente (Token MCP)`, registrando Workspace, recurso, ação, resultado (`permitido`/`negado`) e timestamp *(premissa — confirme ou corrija)*.
2. **Retenção configurável de logs de auditoria:** Administradores do Workspace podem consultar e exportar o histórico de auditoria dentro da janela de retenção padrão (ex.: 90 dias configuráveis por instância) *(premissa — confirme ou corrija)*.
3. **Quotas com aviso preventivo antes do bloqueio:** O Workspace recebe alertas visuais/operacionais ao atingir 80% da quota de armazenamento ou documentos, antes de atingir o limite rígido em 100% *(premissa — confirme ou corrija)*.
4. **Licença MIT uniforme e documentação pronta para self-hosting:** Qualquer pessoa da comunidade deve conseguir subir a plataforma completa em ambiente local/servidor seguindo a documentação oficial sem depender de componentes proprietários fechados.

### Fora do escopo

- Faturamento, cobrança ou planos comerciais SaaS (o foco do OSKnow é infraestrutura open source) *(premissa — confirme ou corrija)*.
- Criação de marketplace pago de plugins ou extensões de terceiros nesta etapa *(premissa — confirme ou corrija)*.

---

## 3. Funcionalidades

### US01: Trilha de Auditoria Unificada (Humanos, Sistemas e Agentes)

Como **administrador de Workspace ou responsável por segurança**, quero **consultar a trilha de auditoria de acessos, buscas, leituras, alterações e falhas de autorização de humanos, sistemas (REST) e agentes (MCP)**, para **garantir rastreabilidade e conformidade no uso do conhecimento**.

**Rules:**
- Eventos auditáveis mínimos incluem: login/logout, falhas de autenticação, criação/revogação de API Keys e Tokens MCP, criação/edição/restauração/exclusão de documentos, importações em lote, consultas de busca e acessos negados por falta de permissão.
- Cada registro de auditoria identifica o tipo de ator (`humano`, `sistema`, `agente`), identificador mascarado da credencial (nunca o segredo completo), Workspace, recurso alvo, ação e resultado.
- Administradores podem filtrar eventos por período, tipo de ator, ação e resultado no Backoffice ou via endpoint administrativo.

**Edge cases:**
- Tentativa de acesso não autorizado com token inválido ou fora de escopo → registrar evento de negação na auditoria sem expor conteúdo sensível do payload.
- Alto volume de consultas MCP em curto intervalo → registrar eventos de auditoria de forma assíncrona para não degradar a latência da resposta ao agente *(premissa — confirme ou corrija)*.

---

### US02: Quotas e Limites Multi-Tenant (Armazenamento, Documentos e Taxa de Requisições)

Como **operador da plataforma ou administrador de Workspace**, quero **definir e monitorar quotas de armazenamento, quantidade de documentos e limites de taxa (rate limiting) por Workspace e por credencial**, para **evitar que um tenant ou agente sobrecarregue o sistema**.

**Rules:**
- Cada Workspace possui limites configuráveis (com padrões globais da instância) para: espaço total de armazenamento na `Library`, quantidade máxima de documentos/versões e taxa de requisições para REST API e MCP Server *(premissa — confirme ou corrija)*.
- O Backoffice exibe o consumo atual do Workspace frente às quotas configuradas, com alerta visual ao atingir 80% da capacidade.
- Ao exceder limite de taxa (rate limit), o sistema rejeita temporariamente o excesso informando tempo de espera adequado; ao atingir 100% da quota de armazenamento, bloqueia novos uploads/capturas preservando leitura e exclusão.

**Edge cases:**
- Importação em lote iniciada quando o Workspace está a 95% da quota → validar espaço antes ou interromper novos itens ao atingir 100% com mensagem clara de quota excedida, sem corromper itens já persistidos.
- Agente externo em loop disparando dezenas de chamadas por segundo → aplicar rate limit por Token MCP isolado para não afetar outros usuários ou Workspaces.

---

### US03: Observabilidade Operacional e Saúde dos Microsserviços

Como **operador da plataforma**, quero **visualizar métricas operacionais, estado de filas e saúde detalhada de todos os microsserviços através da API de Gerenciamento**, para **identificar gargalos, falhas de processamento ou degradações antes que afetem os usuários**.

**Rules:**
- A API de Gerenciamento expõe visão consolidada e detalhada de todos os microsserviços (Go e Python), incluindo status de saúde, latência, taxa de erros, estado das filas de ingestão/indexação e itens em falha (DLQ).
- Logs e métricas preservam rastreabilidade ponta a ponta entre entrada no Gateway, processamento em fila e resposta final, sem jamais expor segredos ou tokens em texto claro.
- Operadores conseguem inspecionar e reprocessar mensagens que falharam após correção da causa raiz *(premissa — confirme ou corrija)*.

**Edge cases:**
- Um dos workers de ingestão ou busca entra em estado degradado ou cai → a API de Gerenciamento sinaliza o componente afetado imediatamente sem mascarar a falha no status global.

---

### US04: Endurecimento de Segurança, Desempenho e Escalabilidade

Como **operador em ambiente de produção**, quero **garantia validada de postura de segurança endurecida, metas de desempenho sob carga e escalabilidade horizontal dos serviços**, para **operar o OSKnow de forma confiável em acervos crescentes**.

**Rules:**
- Revisão e validação obrigatória de endurecimento de segurança cobrindo: proteção de sessões, validação estrita de entradas, isolamento multi-tenant, sanitização de uploads e menor privilégio em ferramentas MCP.
- Serviços stateless do Core, Ingestão, Search e MCP devem escalar horizontalmente sem perda de consistência ou duplicação indevida de processamento.
- Metas de desempenho (busca, captura, ingestão e recuperação MCP) devem ser validadas por testes de carga reproduzíveis antes do release final da Etapa 5.

**Edge cases:**
- Múltiplas instâncias de worker consumindo a mesma fila de ingestão → garantir processamento idempotente para que um mesmo documento/versão não seja duplicado por concorrência.

---

### US05: Governança Open Source (Licença MIT, Contribuição e Release)

Como **mantenedor ou contribuidor da comunidade open source**, quero **documentação completa de licença MIT, guias de instalação self-hosted, regras de contribuição, código de conduta e processo de release versionado**, para **adotar, auditar e contribuir com o OSKnow com clareza**.

**Rules:**
- O repositório raiz e todos os módulos mantêm arquivo de **Licença MIT** explícito e consistente (`ADR-0003`).
- Documentação pública obrigatória inclui: `README` completo com arquitetura e guia rápido de execução local, guia de contribuição (`CONTRIBUTING`), código de conduta, política de reporte de vulnerabilidades (`SECURITY`) e notas de versão (`CHANGELOG`) *(premissa — confirme ou corrija)*.
- O processo de release gera artefatos versionados reproduzíveis (imagens/pacotes e extensão `Clipper` empacotada para Chrome e Firefox).

**Edge cases:**
- Dependência externa com licença incompatível identificada durante auditoria de release → substituir ou remover a dependência antes de publicar a versão oficial sob MIT.

---

## 4. Fluxo de Negócio

```text
Requisição entra (Backoffice / Clipper / REST API / MCP)
   │
   ▼
Autenticação + Validação de Escopo + Rate Limit + Quota
   ├── Excedeu limite / Sem permissão ──▶ Bloqueia + Registra na Auditoria
   └── Autorizado ──▶ Executa operação + Propaga rastreio + Registra na Auditoria
                                           │
                                           ▼
                         API de Gerenciamento consolida Saúde & Métricas
```

---

## 5. Critérios de Aceite

### 5a. Critérios de aceite da feature

| Critério | Razão de negócio | Como verificar (observável) |
|---|---|---|
| Trilha de auditoria registra ações e negações de humanos, REST API e MCP sem vazar segredos | Garantir rastreabilidade e investigação de incidentes | Executar ações pelos 3 canais, consultar auditoria e confirmar presença de ator, recurso, resultado e ausência de tokens completos |
| Rate limiting e quotas multi-tenant bloqueiam excessos isoladamente | Proteger disponibilidade da plataforma contra abusos ou loops | Simular excesso de chamadas em um Token MCP e confirmar bloqueio apenas daquele token/tenant |
| API de Gerenciamento expõe saúde, métricas e status de filas/DLQ de todos os serviços | Permitir operação proativa em produção | Consultar painel/endpoints da API de Gerenciamento com todos os containers ativos e simular queda de um serviço |
| Testes de carga e segurança aprovados sem vulnerabilidades críticas/altas abertas | Garantir prontidão real para produção | Executar suíte de testes de carga e revisão de segurança registrando resultados sem bloqueadores |
| Repositório pronto para comunidade open source sob Licença MIT | Viabilizar adoção e contribuições externas sem barreiras | Verificar presença e consistência de `LICENSE` (MIT), guias de instalação, contribuição, segurança e changelog |

### 5b. Métricas de sucesso

| Métrica | Baseline (fonte) | Meta | Prazo | Mín. aceitável | Responsável |
|---|---|---|---|---|---|
| Cobertura de eventos críticos na trilha de auditoria | 0% (antes da Etapa 5) | 100% dos eventos críticos definidos em US01 | Fim da Etapa 5 | 100% dos eventos de auth, escrita e negação | Segurança / QA |
| Vulnerabilidades críticas ou altas conhecidas no release v1.0 | A levantar na auditoria da Etapa 5 | 0 críticas / 0 altas | Fim da Etapa 5 | 0 críticas / 0 altas | Segurança |
| Tempo de onboarding local self-hosted por novo contribuidor seguindo o guia | A levantar no teste de documentação | <= 15 minutos | Fim da Etapa 5 | <= 30 minutos | Mantenedores |

---

## 6. Milestones

### Milestone 1: Auditoria, Quotas e Endurecimento de Segurança

**Por que é um marco:** Garante que a plataforma suporte uso multi-tenant real com rastreabilidade, proteção contra abusos e postura de segurança validada.

**Funcionalidades:** US01, US02, US04 (parte de segurança)

**Checklist de aceite:**
- [ ] Trilha de auditoria unificada registrando ações de humanos, sistemas REST e agentes MCP
- [ ] Quotas de armazenamento/documentos e rate limiting por Workspace/credencial operacionais
- [ ] Auditoria de segurança concluída sem vulnerabilidades críticas ou altas pendentes

**Aprovador:** Product Owner / Responsável de Segurança

### Milestone 2: Observabilidade Completa, Escalabilidade e Lançamento Open Source

**Por que é um marco:** Consolida a operação em produção e entrega o OSKnow oficialmente como projeto open source pronto para adoção comunitária.

**Funcionalidades:** US03, US04 (desempenho/escalabilidade), US05

**Checklist de aceite:**
- [ ] API de Gerenciamento consolidando saúde, métricas e status de filas/DLQ de todos os microsserviços
- [ ] Validação de desempenho e escalabilidade horizontal concluída com sucesso
- [ ] Licença MIT, guias de contribuição, segurança, self-hosting e pacote de release publicados

**Aprovador:** Product Owner / Tech Lead

---

## 7. Riscos e Dependências

| Risco | Impacto | Mitigação | Status |
|---|---|---|---|
| Volume alto de eventos de auditoria impactar espaço em banco ou performance | Médio | Gravação assíncrona e política clara de retenção configurável | Monitorando |
| Configuração complexa de self-hosting afastar primeiros usuários open source | Médio | Testar guia de instalação em ambiente limpo antes do release | Pendente |
| Dependências de terceiros com licenças conflitantes com MIT | Alto | Verificação automatizada de licenças das dependências antes do release | Pendente |

**Dependências:**

| Dependência | Tipo | Status | Impacto se bloqueado |
|---|---|---|---|
| `PRD-002`, `PRD-003`, `PRD-004`, `PRD-005` (Etapas 1 a 4) | Interna | Rascunho | A maturidade operacional, auditoria e release v1.0 consolidam todas as etapas anteriores |

---

## 8. Referências

- [PRD-001: Visão Mestre e Requisitos do OSKnow](./PRD-001-visao-e-requisitos-osknow.md)
- [PRD-002: Etapa 1 — Foundation](./PRD-002-etapa-1-foundation.md)
- [PRD-003: Etapa 2 — Capture](./PRD-003-etapa-2-capture.md)
- [PRD-004: Etapa 3 — Knowledge](./PRD-004-etapa-3-knowledge.md)
- [PRD-005: Etapa 4 — Agents & Integrations](./PRD-005-etapa-4-agents-e-integracoes.md)
- [ARCH-001: Arquitetura Conceitual](../architecture/ARCH-001-arquitetura-conceitual-osknow.md)
- [TRD — Technical Requirements Document](../trd.md)
- [ADR-0002](../decisions/0002-persistencia-mensageria-busca-e-observabilidade.md), [ADR-0003](../decisions/0003-modelo-dados-multitenant-sessao-e-licenca.md)

---

## 9. Registro de Decisões

- **2026-12-17:** Definido `depends_on: ["002", "003", "004", "005"]` pois a Etapa 5 consolida segurança, auditoria, quotas, observabilidade e empacotamento open source sobre toda a plataforma entregue nas Etapas 1 a 4.
- **2026-12-17:** Adotado aviso preventivo em 80% da quota antes do bloqueio em 100% para evitar interrupções abruptas durante importações ou capturas *(premissa de produto sujeita à confirmação)*.
