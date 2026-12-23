"""Publicador assíncrono não-bloqueante de eventos de auditoria para RabbitMQ."""

from __future__ import annotations

import contextlib
import logging
import queue
import re
import threading
from datetime import UTC, datetime
from typing import Any, Protocol

import pika
from pika.exceptions import AMQPError
from pydantic import BaseModel, Field

logger = logging.getLogger(__name__)

_SECRET_KEY_RE = re.compile(r"(token|secret|password|authorization|api_key|key)", re.IGNORECASE)
_CREDENTIAL_VALUE_RE = re.compile(
    r"(osk_(?:mcp|live|api)_[A-Za-z0-9_-]+|Bearer\s+[A-Za-z0-9_.-]+)",
    re.IGNORECASE,
)


def mask_credential_prefix(raw_token: str) -> str:
    """Retorna apenas os primeiros caracteres mascarados da credencial, nunca o segredo."""
    cleaned = raw_token.strip()
    if not cleaned:
        return ""
    prefix_len = min(12, max(4, len(cleaned) // 3))
    return f"{cleaned[:prefix_len]}..."


def sanitize_audit_metadata(metadata: dict[str, Any]) -> dict[str, Any]:
    """Remove ou mascara segredos e tokens nos metadados de auditoria."""
    sanitized: dict[str, Any] = {}
    for key, value in metadata.items():
        if _SECRET_KEY_RE.search(key):
            sanitized[key] = "[REDACTED]"
            continue
        if isinstance(value, str):
            sanitized[key] = _CREDENTIAL_VALUE_RE.sub("[REDACTED]", value)
        elif isinstance(value, dict):
            sanitized[key] = sanitize_audit_metadata(value)
        elif isinstance(value, list):
            sanitized[key] = [
                _CREDENTIAL_VALUE_RE.sub("[REDACTED]", item) if isinstance(item, str) else item
                for item in value
            ]
        else:
            sanitized[key] = value
    return sanitized


class AuditEvent(BaseModel):
    """Contrato JSON do evento publicado na fila osknow.audit.events."""

    model_config = {"frozen": True}

    workspace_id: str
    actor_type: str = "agente"
    actor_id: str
    credential_prefix: str = ""
    resource_type: str
    resource_id: str = ""
    action: str
    outcome: str
    correlation_id: str = ""
    metadata: dict[str, Any] = Field(default_factory=dict)
    occurred_at: str = Field(default_factory=lambda: datetime.now(UTC).isoformat())

    @classmethod
    def create(
        cls,
        *,
        workspace_id: str,
        actor_id: str,
        credential_prefix: str,
        resource_type: str,
        resource_id: str,
        action: str,
        outcome: str,
        correlation_id: str = "",
        metadata: dict[str, Any] | None = None,
    ) -> AuditEvent:
        return cls(
            workspace_id=workspace_id,
            actor_type="agente",
            actor_id=actor_id,
            credential_prefix=credential_prefix,
            resource_type=resource_type,
            resource_id=resource_id,
            action=action,
            outcome=outcome,
            correlation_id=correlation_id,
            metadata=sanitize_audit_metadata(metadata or {}),
        )


class AuditEmitter(Protocol):
    """Interface de emissão assíncrona de eventos de auditoria."""

    def emit(self, event: AuditEvent) -> None: ...


class AuditPublisher:
    """Enfileira eventos em memória e publica em thread dedicada sem bloquear chamadas MCP."""

    def __init__(
        self,
        rabbitmq_url: str = "",
        queue_name: str = "osknow.audit.events",
        max_queue_size: int = 2048,
    ) -> None:
        self._rabbitmq_url = rabbitmq_url.strip()
        self._queue_name = queue_name.strip() or "osknow.audit.events"
        self._queue: queue.Queue[AuditEvent] = queue.Queue(maxsize=max_queue_size)
        self._stop_event = threading.Event()
        self._thread: threading.Thread | None = None

    def start(self) -> None:
        """Inicia a thread de publicação em background quando RABBITMQ_URL está configurada."""
        if not self._rabbitmq_url or self._thread is not None:
            return
        self._thread = threading.Thread(
            target=self._run_loop,
            name="mcp-audit-publisher",
            daemon=True,
        )
        self._thread.start()

    def stop(self) -> None:
        """Encerra a thread de publicação de forma graciosa."""
        self._stop_event.set()
        if self._thread is not None:
            self._thread.join(timeout=3.0)
            self._thread = None

    def emit(self, event: AuditEvent) -> None:
        """Enfileira evento de auditoria de forma não-bloqueante."""
        if not self._rabbitmq_url:
            return
        try:
            self._queue.put_nowait(event)
        except queue.Full:
            logger.warning("audit_queue_full_event_dropped", extra={"action": event.action})

    def _run_loop(self) -> None:
        connection: pika.BlockingConnection | None = None
        channel: Any = None
        while not self._stop_event.is_set():
            try:
                event = self._queue.get(timeout=0.5)
            except queue.Empty:
                if connection is not None and connection.is_open:
                    try:
                        connection.process_data_events(time_limit=0)
                    except AMQPError:
                        connection = None
                        channel = None
                continue

            try:
                if (
                    connection is None
                    or not connection.is_open
                    or channel is None
                    or not channel.is_open
                ):
                    params = pika.URLParameters(self._rabbitmq_url)
                    params.heartbeat = 30
                    params.blocked_connection_timeout = 10
                    connection = pika.BlockingConnection(params)
                    channel = connection.channel()
                    channel.queue_declare(queue=self._queue_name, durable=True)

                body = event.model_dump_json().encode("utf-8")
                channel.basic_publish(
                    exchange="",
                    routing_key=self._queue_name,
                    body=body,
                    properties=pika.BasicProperties(
                        delivery_mode=2,
                        content_type="application/json",
                        correlation_id=event.correlation_id or None,
                    ),
                )
            except AMQPError as exc:
                logger.warning(
                    "audit_publish_failed_retrying",
                    extra={"error": type(exc).__name__, "action": event.action},
                )
                connection = None
                channel = None
                self._stop_event.wait(timeout=1.0)
            except Exception as exc:
                logger.warning(
                    "audit_publish_unexpected_error",
                    extra={"error": type(exc).__name__, "action": event.action},
                )

        if connection is not None and connection.is_open:
            with contextlib.suppress(AMQPError):
                connection.close()
