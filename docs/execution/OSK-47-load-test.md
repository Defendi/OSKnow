# Relatório de Teste de Carga e Escalabilidade Horizontal — OSK-47 (`[E5-T08]`)

## 1. Objetivo e Escopo

Validar a escalabilidade horizontal do pipeline assíncrono de ingestão (`ingestion-workers` com 2 réplicas paralelas consumindo `osknow.ingestion.jobs` no RabbitMQ) e a latência sob carga concorrente da Busca Híbrida (`POST /api/v1/workspaces/{ws}/search`) através do Gateway (`http://127.0.0.1:8080`).

## 2. Script Reproduzível

- Arquivo: [`scripts/load_test.py`](../../scripts/load_test.py)
- Comando de execução:
  ```bash
  python3 scripts/load_test.py
  ```

## 3. Cenários Executados e Métricas Observadas

### 3.1 Escalabilidade Horizontal — Ingestão Concorrente (2 Réplicas)

- **Topologia:** `osknow-ingestion-workers` (réplica principal) + `osknow-ingestion-worker-2` (segunda réplica via `docker compose run -d --no-deps --rm --name osknow-ingestion-worker-2 ingestion-workers` na rede `osknow_osknow-net`).
- **Carga:** 2 lotes simultâneos com 10 arquivos `.md`/`.txt` cada (`20` jobs concorrentes).
- **Resultados:**
  - **Jobs concluídos:** `20/20` (`total_items == concluído`, `0` falhas, `0` jobs perdidos).
  - **Tempo total de processamento:** `5.06s` (**throughput:** `3.96 jobs/s`).
  - **Duplicidade:** `0` documentos duplicados (`20` documentos distintos persistidos).
  - **Idempotência:** `POST .../jobs/{job_id}/retry` em job já `concluído` retornou `200 OK` com `requeued: false`.

### 3.2 Carga Concorrente — Busca Híbrida (`POST /api/v1/workspaces/{ws}/search`)

- **Carga:** `30` requisições simultâneas distribuídas em `5` threads (`mode: "hybrid"`, 5 workspaces para isolamento do rate limit por tenant).
- **Resultados:**
  - **Sucesso:** `30/30` (`200 OK`, `0` erros `5xx`, `0` erros `4xx`).
  - **Latência `p50`:** `17.89 ms`.
  - **Latência `p95`:** `21.78 ms` (requisito: `<= 1500 ms`).
  - **Throughput:** `269.23 req/s`.

## 4. Limpeza Pós-Teste

- Réplica temporária `osknow-ingestion-worker-2` encerrada e removida.
- Registros de teste (`document_chunks`, `import_jobs`, `import_batches`, `permissions`, `invitations`, `sessions`, `workspace_members`) removidos do PostgreSQL e diretórios temporários removidos de `/var/lib/osknow/library`.

## 5. Veredito

**APROVADO** — Todos os critérios de escalabilidade horizontal, ausência de duplicidade/perda de jobs e latência (`p95 = 21.78 ms <= 1500 ms`) foram atendidos em runtime real.
