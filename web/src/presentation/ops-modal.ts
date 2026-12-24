import type { DLQInspectResponse, OpsOverview } from '@/domain/models';
import type { ApiClient } from '@/infrastructure/api-client';

export interface OpsModalState {
  overview: OpsOverview | null;
  dlqInspect: DLQInspectResponse | null;
  feedback: string | null;
  loading: boolean;
}

export interface OpsModalProps {
  api: ApiClient;
  state: OpsModalState;
  onClose: () => void;
  onRefresh: () => Promise<void>;
  onError: (err: unknown) => void;
  onRender: () => void;
}

export function buildOpsModal(props: OpsModalProps): HTMLElement {
  const { api, state, onClose, onRefresh, onError, onRender } = props;

  const backdrop = document.createElement('div');
  backdrop.className = 'modal-backdrop';
  backdrop.addEventListener('click', (e) => {
    if (e.target === backdrop) {
      onClose();
    }
  });

  const card = document.createElement('div');
  card.className = 'modal-card';
  card.style.maxWidth = '780px';
  card.style.maxHeight = '85vh';
  card.style.overflowY = 'auto';
  card.setAttribute('data-testid', 'ops-modal');

  const headerRow = document.createElement('div');
  headerRow.style.display = 'flex';
  headerRow.style.justifyContent = 'space-between';
  headerRow.style.alignItems = 'center';

  const h3 = document.createElement('h3');
  h3.style.margin = '0';
  h3.textContent = 'Observabilidade e Filas (Admin)';

  const rightBtns = document.createElement('div');
  rightBtns.style.display = 'flex';
  rightBtns.style.gap = '0.4rem';

  const refreshBtn = document.createElement('button');
  refreshBtn.type = 'button';
  refreshBtn.className = 'btn btn-secondary btn-sm';
  refreshBtn.textContent = state.loading ? 'Atualizando...' : 'Atualizar';
  refreshBtn.disabled = state.loading;
  refreshBtn.addEventListener('click', () => {
    void onRefresh();
  });

  const closeBtn = document.createElement('button');
  closeBtn.type = 'button';
  closeBtn.className = 'btn btn-ghost btn-sm';
  closeBtn.textContent = 'Fechar';
  closeBtn.addEventListener('click', onClose);

  rightBtns.append(refreshBtn, closeBtn);
  headerRow.append(h3, rightBtns);
  card.appendChild(headerRow);

  if (state.feedback) {
    const fb = document.createElement('div');
    fb.className = 'alert alert-success';
    fb.setAttribute('data-testid', 'ops-feedback-banner');
    fb.textContent = state.feedback;
    card.appendChild(fb);
  }

  if (!state.overview) {
    const loading = document.createElement('p');
    loading.style.color = 'var(--text-secondary)';
    loading.textContent = 'Carregando métricas e status das filas...';
    card.appendChild(loading);
    backdrop.appendChild(card);
    return backdrop;
  }

  // Saúde dos Serviços
  const svcTitle = document.createElement('h4');
  svcTitle.style.margin = '0.5rem 0 0.25rem 0';
  svcTitle.textContent = 'Saúde dos Microsserviços';
  card.appendChild(svcTitle);

  const svcWrap = document.createElement('div');
  svcWrap.className = 'import-table-wrap';
  const svcTable = document.createElement('table');
  svcTable.className = 'import-table';

  const svcHead = document.createElement('thead');
  const svcHr = document.createElement('tr');
  for (const col of ['Serviço', 'Status', 'Latência (ms)', 'Requisições', 'Erros']) {
    const th = document.createElement('th');
    th.textContent = col;
    svcHr.appendChild(th);
  }
  svcHead.appendChild(svcHr);
  svcTable.appendChild(svcHead);

  const svcBody = document.createElement('tbody');
  for (const svc of state.overview.services) {
    const tr = document.createElement('tr');

    const tdName = document.createElement('td');
    tdName.className = 'mono';
    tdName.textContent = svc.name;

    const tdStatus = document.createElement('td');
    const badge = document.createElement('span');
    const isHealthy = svc.status === 'healthy' || svc.status === 'ok';
    badge.className = `badge ${isHealthy ? 'badge-status-concluido' : 'badge-status-erro'}`;
    badge.textContent = svc.status;
    tdStatus.appendChild(badge);

    const tdLat = document.createElement('td');
    tdLat.className = 'mono';
    tdLat.textContent = `${svc.latency_ms.toFixed(1)} ms`;

    const tdReq = document.createElement('td');
    tdReq.className = 'mono';
    tdReq.textContent = String(svc.requests_total);

    const tdErr = document.createElement('td');
    tdErr.className = 'mono';
    tdErr.textContent = String(svc.errors_total);

    tr.append(tdName, tdStatus, tdLat, tdReq, tdErr);
    svcBody.appendChild(tr);
  }
  svcTable.appendChild(svcBody);
  svcWrap.appendChild(svcTable);
  card.appendChild(svcWrap);

  // Filas RabbitMQ & DLQ
  const qTitle = document.createElement('h4');
  qTitle.style.margin = '0.75rem 0 0.25rem 0';
  qTitle.textContent = 'Filas RabbitMQ & DLQ';
  card.appendChild(qTitle);

  const qWrap = document.createElement('div');
  qWrap.className = 'import-table-wrap';
  const qTable = document.createElement('table');
  qTable.className = 'import-table';

  const qHead = document.createElement('thead');
  const qHr = document.createElement('tr');
  for (const col of ['Fila', 'Mensagens', 'Consumidores', 'Tipo', 'Ações']) {
    const th = document.createElement('th');
    th.textContent = col;
    qHr.appendChild(th);
  }
  qHead.appendChild(qHr);
  qTable.appendChild(qHead);

  const qBody = document.createElement('tbody');
  for (const q of state.overview.queues) {
    const tr = document.createElement('tr');

    const tdName = document.createElement('td');
    tdName.className = 'mono';
    tdName.textContent = q.name;

    const tdMsgs = document.createElement('td');
    tdMsgs.className = 'mono';
    tdMsgs.textContent = String(q.messages);

    const tdCons = document.createElement('td');
    tdCons.className = 'mono';
    tdCons.textContent = String(q.consumers);

    const tdType = document.createElement('td');
    const typeBadge = document.createElement('span');
    typeBadge.className = `badge ${q.is_dlq ? 'badge-status-erro' : 'badge-neutral'}`;
    typeBadge.textContent = q.is_dlq ? 'DLQ' : 'Principal';
    tdType.appendChild(typeBadge);

    const tdAct = document.createElement('td');
    tdAct.style.display = 'flex';
    tdAct.style.gap = '0.35rem';

    if (q.is_dlq) {
      const inspectBtn = document.createElement('button');
      inspectBtn.type = 'button';
      inspectBtn.className = 'btn btn-secondary btn-sm';
      inspectBtn.setAttribute('data-testid', `inspect-dlq-${q.name}`);
      inspectBtn.textContent = 'Inspecionar DLQ';
      inspectBtn.addEventListener('click', async () => {
        try {
          state.dlqInspect = await api.inspectDLQ(q.name, 10);
          onRender();
        } catch (err: unknown) {
          onError(err);
        }
      });

      const reprocessBtn = document.createElement('button');
      reprocessBtn.type = 'button';
      reprocessBtn.className = 'btn btn-primary btn-sm';
      reprocessBtn.setAttribute('data-testid', `reprocess-dlq-${q.name}`);
      reprocessBtn.textContent = 'Reprocessar DLQ';
      reprocessBtn.addEventListener('click', async () => {
        try {
          const res = await api.reprocessDLQ(q.name, Math.max(q.messages, 1));
          state.feedback = `${res.reprocessed_count} mensagem(ns) reprocessada(s) da fila ${res.queue}.`;
          state.dlqInspect = null;
          await onRefresh();
        } catch (err: unknown) {
          onError(err);
        }
      });

      tdAct.append(inspectBtn, reprocessBtn);
    }

    tr.append(tdName, tdMsgs, tdCons, tdType, tdAct);
    qBody.appendChild(tr);
  }
  qTable.appendChild(qBody);
  qWrap.appendChild(qTable);
  card.appendChild(qWrap);

  if (state.dlqInspect) {
    const inspectBox = document.createElement('div');
    inspectBox.className = 'editorial-card';
    inspectBox.style.padding = '0.85rem';
    inspectBox.setAttribute('data-testid', 'dlq-inspect-panel');

    const iTitle = document.createElement('h4');
    iTitle.style.margin = '0 0 0.5rem 0';
    iTitle.textContent = `Mensagens em ${state.dlqInspect.queue} (${state.dlqInspect.messages.length})`;
    inspectBox.appendChild(iTitle);

    if (state.dlqInspect.messages.length === 0) {
      const empty = document.createElement('p');
      empty.style.margin = '0';
      empty.style.fontSize = '0.82rem';
      empty.textContent = 'Nenhuma mensagem pendente nesta DLQ.';
      inspectBox.appendChild(empty);
    } else {
      for (const msg of state.dlqInspect.messages) {
        const row = document.createElement('div');
        row.className = 'relation-row';
        row.style.flexDirection = 'column';
        row.style.alignItems = 'flex-start';

        const meta = document.createElement('strong');
        meta.className = 'mono';
        meta.textContent = `${msg.message_id || 'sem-id'} (${msg.routing_key}) — ${msg.error_reason || 'erro não especificado'}`;

        const payload = document.createElement('code');
        payload.className = 'mono';
        payload.style.fontSize = '0.75rem';
        payload.style.wordBreak = 'break-all';
        payload.textContent = msg.payload_preview;

        row.append(meta, payload);
        inspectBox.appendChild(row);
      }
    }

    card.appendChild(inspectBox);
  }

  backdrop.appendChild(card);
  return backdrop;
}
