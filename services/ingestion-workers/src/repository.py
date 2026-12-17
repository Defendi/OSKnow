"""Repositório PostgreSQL idempotente para controle de import_jobs e import_batches."""

from __future__ import annotations

import re
from typing import Any, Protocol

import psycopg

from src.models import (
    STATUS_COMPLETED,
    STATUS_COMPLETED_WITH_ERRORS,
    STATUS_ERROR,
    STATUS_PENDING,
    STATUS_PROCESSING,
)

_CREDENTIAL_URL_RE = re.compile(r"(postgres(?:ql)?|amqps?)://[^\s\"']+", re.IGNORECASE)
_CONTROL_CHARS_RE = re.compile(r"[\x00-\x1f\x7f]+")


def sanitize_error_message(message: str, max_length: int = 500) -> str:
    """Remove caracteres de controle e mascara URLs com credenciais."""
    cleaned = _CONTROL_CHARS_RE.sub(" ", message).strip()
    cleaned = _CREDENTIAL_URL_RE.sub(r"\1://[REDACTED]", cleaned)
    if len(cleaned) > max_length:
        return cleaned[: max_length - 3] + "..."
    return cleaned or "erro desconhecido no processamento"


class ImportJobRepository(Protocol):
    """Contrato de persistência para controle de estado e idempotência de jobs."""

    def acquire_job_for_processing(self, job_id: str) -> tuple[bool, int]:
        """Adquire o job para processamento de forma idempotente."""
        ...

    def mark_job_completed(self, job_id: str, batch_id: str) -> None:
        """Marca o job como concluído e atualiza o status consolidado do lote."""
        ...

    def mark_job_retry_pending(self, job_id: str, error_message: str) -> None:
        """Registra falha transitória mantendo o job elegível para nova tentativa."""
        ...

    def mark_job_failed(self, job_id: str, batch_id: str, error_message: str) -> None:
        """Marca o job como erro definitivo e atualiza o status consolidado do lote."""
        ...

    def ping(self) -> bool:
        """Verifica conectividade com o banco de dados."""
        ...


def _compute_batch_status(statuses: list[str]) -> str:
    if not statuses:
        return STATUS_PENDING
    if any(status in (STATUS_PENDING, STATUS_PROCESSING) for status in statuses):
        return STATUS_PROCESSING
    if all(status == STATUS_COMPLETED for status in statuses):
        return STATUS_COMPLETED
    if all(status == STATUS_ERROR for status in statuses):
        return STATUS_ERROR
    return STATUS_COMPLETED_WITH_ERRORS


class PostgresImportJobRepository:
    """Implementação PostgreSQL com lock transacional FOR UPDATE."""

    def __init__(self, database_url: str) -> None:
        self._database_url = database_url

    def _connect(self) -> psycopg.Connection[tuple[Any, ...]]:
        return psycopg.connect(self._database_url, connect_timeout=5)

    def acquire_job_for_processing(self, job_id: str) -> tuple[bool, int]:
        with self._connect() as conn, conn.transaction(), conn.cursor() as cur:
            cur.execute(
                "SELECT status, attempts, batch_id FROM import_jobs WHERE id = %s FOR UPDATE",
                (job_id,),
            )
            row = cur.fetchone()
            if row is None:
                return False, 0

            current_status = str(row[0])
            current_attempts = int(row[1])
            batch_id = str(row[2])

            if current_status == STATUS_COMPLETED:
                return False, current_attempts

            cur.execute(
                """
                    UPDATE import_jobs
                    SET status = %s, attempts = attempts + 1, updated_at = now()
                    WHERE id = %s
                    RETURNING attempts
                    """,
                (STATUS_PROCESSING, job_id),
            )
            updated_row = cur.fetchone()
            new_attempts = int(updated_row[0]) if updated_row else current_attempts + 1

            cur.execute(
                """
                    UPDATE import_batches
                    SET status = %s, updated_at = now()
                    WHERE id = %s AND status = %s
                    """,
                (STATUS_PROCESSING, batch_id, STATUS_PENDING),
            )
            return True, new_attempts

    def mark_job_completed(self, job_id: str, batch_id: str) -> None:
        with self._connect() as conn, conn.transaction(), conn.cursor() as cur:
            cur.execute(
                """
                    UPDATE import_jobs
                    SET status = %s, error_message = '', updated_at = now()
                    WHERE id = %s
                    """,
                (STATUS_COMPLETED, job_id),
            )
            self._refresh_batch_status(cur, batch_id)

    def mark_job_retry_pending(self, job_id: str, error_message: str) -> None:
        sanitized = sanitize_error_message(error_message)
        with self._connect() as conn, conn.transaction(), conn.cursor() as cur:
            cur.execute(
                """
                    UPDATE import_jobs
                    SET status = %s, error_message = %s, updated_at = now()
                    WHERE id = %s
                    """,
                (STATUS_PENDING, sanitized, job_id),
            )

    def mark_job_failed(self, job_id: str, batch_id: str, error_message: str) -> None:
        sanitized = sanitize_error_message(error_message)
        with self._connect() as conn, conn.transaction(), conn.cursor() as cur:
            cur.execute(
                """
                    UPDATE import_jobs
                    SET status = %s, error_message = %s, updated_at = now()
                    WHERE id = %s
                    """,
                (STATUS_ERROR, sanitized, job_id),
            )
            self._refresh_batch_status(cur, batch_id)

    def ping(self) -> bool:
        try:
            with (
                psycopg.connect(self._database_url, connect_timeout=2) as conn,
                conn.cursor() as cur,
            ):
                cur.execute("SELECT 1")
                cur.fetchone()
            return True
        except psycopg.Error:
            return False

    @staticmethod
    def _refresh_batch_status(
        cur: psycopg.Cursor[tuple[Any, ...]],
        batch_id: str,
    ) -> None:
        cur.execute(
            "SELECT status FROM import_jobs WHERE batch_id = %s FOR UPDATE",
            (batch_id,),
        )
        statuses = [str(row[0]) for row in cur.fetchall()]
        batch_status = _compute_batch_status(statuses)
        cur.execute(
            """
            UPDATE import_batches
            SET status = %s, updated_at = now()
            WHERE id = %s
            """,
            (batch_status, batch_id),
        )
