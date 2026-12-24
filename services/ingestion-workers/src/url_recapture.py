"""Agendador periódico de recaptura de URLs com anti-SSRF e deduplicação por SHA-256."""

from __future__ import annotations

import hashlib
import json
import logging
import re
import threading
import uuid
from dataclasses import dataclass
from datetime import UTC, datetime, timedelta
from typing import Any, Protocol

import httpx
import pika
import psycopg
from bs4 import BeautifulSoup
from markdownify import markdownify

from src.config import DEFAULT_MAX_RECAPTURE_BYTES
from src.ssrf import (
    SSRFBlockedError,
    SSRFValidator,
    build_pinned_request_target,
    create_ssrf_safe_client,
)

logger = logging.getLogger(__name__)


class ResponseTooLargeError(ValueError):
    """Erro levantado quando o corpo da resposta ultrapassa o limite máximo configurado."""


@dataclass(frozen=True)
class DueURLSchedule:
    """Agendamento vencido pronto para recaptura."""

    schedule_id: str
    workspace_id: str
    workspace_status: str
    document_id: str
    notebook_id: str
    title: str
    source_url: str
    interval_unit: str
    last_content_hash: str
    current_version: int
    author_user_id: str


class URLRecaptureRepositoryProtocol(Protocol):
    """Contrato de persistência para recaptura periódica de URLs."""

    def list_due_schedules(self, now: datetime, limit: int = 20) -> list[DueURLSchedule]: ...

    def create_new_document_version(
        self,
        workspace_id: str,
        document_id: str,
        title: str,
        content: str,
        author_user_id: str,
    ) -> int: ...

    def update_schedule_run(
        self,
        schedule_id: str,
        *,
        last_content_hash: str,
        last_status: str,
        last_error: str,
        last_run_at: datetime,
        next_run_at: datetime,
    ) -> None: ...


class WebhookEventPublisherProtocol(Protocol):
    """Publicador de eventos na fila osknow.webhooks.dispatch."""

    def publish_webhook_event(self, event: dict[str, Any]) -> None: ...


class RabbitMQWebhookPublisher:
    """Publica eventos de webhook no RabbitMQ (fila osknow.webhooks.dispatch)."""

    def __init__(self, rabbitmq_url: str, queue_name: str = "osknow.webhooks.dispatch") -> None:
        self._rabbitmq_url = rabbitmq_url
        self._queue_name = queue_name

    def publish_webhook_event(self, event: dict[str, Any]) -> None:
        params = pika.URLParameters(self._rabbitmq_url)
        conn = pika.BlockingConnection(params)
        try:
            ch = conn.channel()
            ch.basic_publish(
                exchange="",
                routing_key=self._queue_name,
                body=json.dumps(event, ensure_ascii=False).encode("utf-8"),
                properties=pika.BasicProperties(
                    delivery_mode=2,
                    content_type="application/json",
                ),
            )
        finally:
            conn.close()


class PostgresURLRecaptureRepository:
    """Repositório PostgreSQL para agendamentos de recaptura periódica."""

    def __init__(self, database_url: str) -> None:
        self._database_url = database_url

    def list_due_schedules(self, now: datetime, limit: int = 20) -> list[DueURLSchedule]:
        with psycopg.connect(self._database_url) as conn, conn.cursor() as cur:
            cur.execute(
                """
                SELECT s.id::text, s.workspace_id::text, ws.status, s.document_id::text,
                       d.notebook_id::text, d.title, s.source_url, s.interval_unit,
                       s.last_content_hash, d.current_version, d.author_user_id::text
                FROM document_url_schedules s
                INNER JOIN workspaces ws ON ws.id = s.workspace_id
                INNER JOIN documents d ON d.id = s.document_id AND d.workspace_id = s.workspace_id
                WHERE s.is_active = true
                  AND s.next_run_at <= %s
                  AND d.deleted_at IS NULL
                ORDER BY s.next_run_at ASC
                LIMIT %s
                """,
                (now, limit),
            )
            rows = cur.fetchall()

        return [
            DueURLSchedule(
                schedule_id=str(r[0]),
                workspace_id=str(r[1]),
                workspace_status=str(r[2]),
                document_id=str(r[3]),
                notebook_id=str(r[4]),
                title=str(r[5]),
                source_url=str(r[6]),
                interval_unit=str(r[7]),
                last_content_hash=str(r[8] or ""),
                current_version=int(r[9]),
                author_user_id=str(r[10]),
            )
            for r in rows
        ]

    def create_new_document_version(
        self,
        workspace_id: str,
        document_id: str,
        title: str,
        content: str,
        author_user_id: str,
    ) -> int:
        with psycopg.connect(self._database_url) as conn, conn.cursor() as cur:
            cur.execute(
                """
                SELECT current_version
                FROM documents
                WHERE id = %s::uuid AND workspace_id = %s::uuid AND deleted_at IS NULL
                FOR UPDATE
                """,
                (document_id, workspace_id),
            )
            row = cur.fetchone()
            if row is None:
                raise RuntimeError("documento não encontrado para recaptura")
            next_version = int(row[0]) + 1

            cur.execute(
                """
                INSERT INTO document_versions (
                    workspace_id, document_id, version_number, title, content,
                    content_format, origin, author_user_id
                )
                VALUES (%s::uuid, %s::uuid, %s, %s, %s, 'markdown', 'recapture', %s::uuid)
                """,
                (workspace_id, document_id, next_version, title, content, author_user_id),
            )
            cur.execute(
                """
                UPDATE documents
                SET current_version = %s, updated_at = now()
                WHERE id = %s::uuid AND workspace_id = %s::uuid
                """,
                (next_version, document_id, workspace_id),
            )
            conn.commit()
            return next_version

    def update_schedule_run(
        self,
        schedule_id: str,
        *,
        last_content_hash: str,
        last_status: str,
        last_error: str,
        last_run_at: datetime,
        next_run_at: datetime,
    ) -> None:
        with psycopg.connect(self._database_url) as conn, conn.cursor() as cur:
            cur.execute(
                """
                UPDATE document_url_schedules
                SET last_content_hash = %s,
                    last_status = %s,
                    last_error = %s,
                    last_run_at = %s,
                    next_run_at = %s
                WHERE id = %s::uuid
                """,
                (
                    last_content_hash,
                    last_status,
                    last_error[:500],
                    last_run_at,
                    next_run_at,
                    schedule_id,
                ),
            )
            conn.commit()


def extract_markdown_from_html(html: str) -> str:
    """Extrai conteúdo principal do HTML e converte para Markdown normalizado."""
    soup = BeautifulSoup(html, "html.parser")
    for tag in soup(["script", "style", "noscript", "iframe", "svg"]):
        tag.decompose()
    main = soup.find("article") or soup.find("main") or soup.body or soup
    md = str(markdownify(str(main), heading_style="ATX"))
    normalized = re.sub(r"\n{3,}", "\n\n", md).strip()
    return normalized


def compute_content_sha256(content: str) -> str:
    """Calcula SHA-256 hex do conteúdo normalizado."""
    normalized = re.sub(r"\s+", " ", content).strip()
    return hashlib.sha256(normalized.encode("utf-8")).hexdigest()


def compute_next_run(now: datetime, interval_unit: str) -> datetime:
    if interval_unit == "weekly":
        return now + timedelta(days=7)
    if interval_unit == "monthly":
        return now + timedelta(days=30)
    return now + timedelta(days=1)


class URLRecaptureScheduler:
    """Varre document_url_schedules vencidos, recaptura URLs e cria vN+1 apenas se SHA-256 mudar."""

    def __init__(
        self,
        repository: URLRecaptureRepositoryProtocol,
        ssrf_validator: SSRFValidator,
        webhook_publisher: WebhookEventPublisherProtocol | None = None,
        http_client: httpx.Client | None = None,
        poll_seconds: float = 60.0,
        max_recapture_bytes: int = DEFAULT_MAX_RECAPTURE_BYTES,
    ) -> None:
        if max_recapture_bytes < 1:
            raise ValueError("max_recapture_bytes deve ser maior ou igual a 1")
        self._repo = repository
        self._ssrf = ssrf_validator
        self._webhook_pub = webhook_publisher
        self._client = http_client or create_ssrf_safe_client(
            ssrf_validator,
            timeout=15.0,
            headers={"User-Agent": "OSKnow-Recapture/1.2"},
        )
        self._poll_seconds = max(5.0, poll_seconds)
        self._max_recapture_bytes = max_recapture_bytes
        self._stop_event = threading.Event()

    def stop(self) -> None:
        self._stop_event.set()

    def run_forever(self) -> None:
        while not self._stop_event.is_set():
            try:
                self.run_once()
            except Exception:
                logger.exception("url_recapture_tick_failed")
            self._stop_event.wait(timeout=self._poll_seconds)

    def run_once(self, now: datetime | None = None) -> int:
        ts = now or datetime.now(UTC)
        schedules = self._repo.list_due_schedules(ts)
        processed = 0
        for sched in schedules:
            self._process_schedule(sched, ts)
            processed += 1
        return processed

    def _process_schedule(self, sched: DueURLSchedule, now: datetime) -> None:
        next_run = compute_next_run(now, sched.interval_unit)

        if sched.workspace_status.lower() != "active":
            self._repo.update_schedule_run(
                sched.schedule_id,
                last_content_hash=sched.last_content_hash,
                last_status="skipped",
                last_error="workspace suspenso",
                last_run_at=now,
                next_run_at=next_run,
            )
            return

        try:
            validation = self._ssrf.validate_url(sched.source_url)
            pinned_url, pinned_headers, extensions = build_pinned_request_target(validation)
            with self._client.stream(
                "GET",
                pinned_url,
                headers=pinned_headers,
                extensions=extensions,
            ) as resp:
                resp.raise_for_status()
                content_length_raw = resp.headers.get("content-length", "").strip()
                if (
                    content_length_raw.isdigit()
                    and int(content_length_raw) > self._max_recapture_bytes
                ):
                    raise ResponseTooLargeError(
                        f"resposta excedeu o limite máximo de {self._max_recapture_bytes} bytes"
                    )

                buf = bytearray()
                for chunk in resp.iter_bytes(chunk_size=16384):
                    if not chunk:
                        continue
                    if len(buf) + len(chunk) > self._max_recapture_bytes:
                        raise ResponseTooLargeError(
                            f"resposta excedeu o limite máximo de {self._max_recapture_bytes} bytes"
                        )
                    buf.extend(chunk)

                encoding = resp.encoding or "utf-8"
                body_text = bytes(buf).decode(encoding, errors="replace")
                content_type = resp.headers.get("content-type", "").lower()

            if "html" in content_type or "<html" in body_text[:512].lower():
                extracted = extract_markdown_from_html(body_text)
            else:
                extracted = body_text.strip()
        except SSRFBlockedError as exc:
            self._repo.update_schedule_run(
                sched.schedule_id,
                last_content_hash=sched.last_content_hash,
                last_status="error",
                last_error=f"SSRF bloqueado: {exc}",
                last_run_at=now,
                next_run_at=next_run,
            )
            return
        except Exception as exc:
            self._repo.update_schedule_run(
                sched.schedule_id,
                last_content_hash=sched.last_content_hash,
                last_status="error",
                last_error=str(exc),
                last_run_at=now,
                next_run_at=next_run,
            )
            return

        new_hash = compute_content_sha256(extracted)
        if sched.last_content_hash and new_hash == sched.last_content_hash:
            self._repo.update_schedule_run(
                sched.schedule_id,
                last_content_hash=new_hash,
                last_status="unchanged",
                last_error="",
                last_run_at=now,
                next_run_at=next_run,
            )
            return

        new_version = self._repo.create_new_document_version(
            workspace_id=sched.workspace_id,
            document_id=sched.document_id,
            title=sched.title,
            content=extracted,
            author_user_id=sched.author_user_id,
        )

        self._repo.update_schedule_run(
            sched.schedule_id,
            last_content_hash=new_hash,
            last_status="updated",
            last_error="",
            last_run_at=now,
            next_run_at=next_run,
        )

        if self._webhook_pub is not None:
            try:
                self._webhook_pub.publish_webhook_event(
                    {
                        "delivery_id": uuid.uuid4().hex,
                        "workspace_id": sched.workspace_id,
                        "event_type": "document.versioned",
                        "occurred_at": now.isoformat(),
                        "payload": {
                            "document_id": sched.document_id,
                            "notebook_id": sched.notebook_id,
                            "title": sched.title,
                            "current_version": new_version,
                            "source_url": sched.source_url,
                            "origin": "recapture",
                        },
                    }
                )
            except Exception:
                logger.warning("url_recapture_webhook_publish_failed", exc_info=True)
