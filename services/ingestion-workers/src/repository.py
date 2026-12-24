"""Repositório PostgreSQL idempotente para controle de import_jobs e import_batches."""

from __future__ import annotations

import re
from typing import Any, Protocol

import psycopg

from src.models import (
    STATUS_CANCELLED,
    STATUS_COMPLETED,
    STATUS_COMPLETED_WITH_ERRORS,
    STATUS_ERROR,
    STATUS_PENDING,
    STATUS_PROCESSING,
    ExtractedDocument,
    IngestionJobMessage,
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

    def persist_extracted_documents(
        self,
        message: IngestionJobMessage,
        documents: list[ExtractedDocument],
    ) -> list[str]:
        """Persiste documentos, versões e tags extraídos dentro do workspace do job."""
        ...

    def get_document_version_for_indexing(
        self,
        workspace_id: str,
        document_id: str,
        version_number: int | None = None,
        version_id: str | None = None,
    ) -> tuple[str, int, str, str] | None:
        """Retorna (version_id, version_number, title, content) da versão, ou None."""
        ...

    def save_document_index(
        self,
        workspace_id: str,
        document_id: str,
        version_id: str,
        version_number: int,
        title: str,
        content: str,
        model_id: str,
        dimensions: int,
        chunks_with_vectors: list[tuple[int, str, list[float]]],
    ) -> None:
        """Atualiza search_vector e substitui chunks/vetores da versão em transação."""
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
    if all(status == STATUS_CANCELLED for status in statuses):
        return STATUS_CANCELLED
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

            if current_status in (STATUS_COMPLETED, STATUS_CANCELLED):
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
                    WHERE id = %s AND status != %s
                    """,
                (STATUS_COMPLETED, job_id, STATUS_CANCELLED),
            )
            self._refresh_batch_status(cur, batch_id)

    def mark_job_retry_pending(self, job_id: str, error_message: str) -> None:
        sanitized = sanitize_error_message(error_message)
        with self._connect() as conn, conn.transaction(), conn.cursor() as cur:
            cur.execute(
                """
                    UPDATE import_jobs
                    SET status = %s, error_message = %s, updated_at = now()
                    WHERE id = %s AND status != %s
                    """,
                (STATUS_PENDING, sanitized, job_id, STATUS_CANCELLED),
            )

    def mark_job_failed(self, job_id: str, batch_id: str, error_message: str) -> None:
        sanitized = sanitize_error_message(error_message)
        with self._connect() as conn, conn.transaction(), conn.cursor() as cur:
            cur.execute(
                """
                    UPDATE import_jobs
                    SET status = %s, error_message = %s, updated_at = now()
                    WHERE id = %s AND status != %s
                    """,
                (STATUS_ERROR, sanitized, job_id, STATUS_CANCELLED),
            )
            self._refresh_batch_status(cur, batch_id)

    def persist_extracted_documents(
        self,
        message: IngestionJobMessage,
        documents: list[ExtractedDocument],
    ) -> list[str]:
        doc_ids: list[str] = []
        with self._connect() as conn, conn.transaction(), conn.cursor() as cur:
            for doc in documents:
                cur.execute(
                    """
                    SELECT id, current_version
                    FROM documents
                    WHERE workspace_id = %s
                      AND notebook_id = %s
                      AND title = %s
                      AND origin = %s
                      AND deleted_at IS NULL
                    ORDER BY created_at DESC
                    LIMIT 1
                    FOR UPDATE
                    """,
                    (message.workspace_id, message.notebook_id, doc.title, doc.origin),
                )
                existing = cur.fetchone()
                if existing is not None:
                    document_id = str(existing[0])
                    next_version = int(existing[1]) + 1
                    cur.execute(
                        """
                        UPDATE documents
                        SET current_version = %s, updated_at = now()
                        WHERE id = %s AND workspace_id = %s
                        """,
                        (next_version, document_id, message.workspace_id),
                    )
                else:
                    cur.execute(
                        """
                        INSERT INTO documents (
                            workspace_id, notebook_id, title, origin, current_version,
                            author_user_id
                        )
                        VALUES (%s, %s, %s, %s, 1, %s)
                        RETURNING id
                        """,
                        (
                            message.workspace_id,
                            message.notebook_id,
                            doc.title,
                            doc.origin,
                            message.user_id,
                        ),
                    )
                    inserted = cur.fetchone()
                    if inserted is None:
                        raise RuntimeError("Falha ao inserir documento extraído")
                    document_id = str(inserted[0])
                    next_version = 1

                cur.execute(
                    """
                    INSERT INTO document_versions (
                        workspace_id, document_id, version_number, title,
                        content, content_format, origin, author_user_id
                    )
                    VALUES (%s, %s, %s, %s, %s, %s, %s, %s)
                    """,
                    (
                        message.workspace_id,
                        document_id,
                        next_version,
                        doc.title,
                        doc.content,
                        doc.content_format,
                        doc.origin,
                        message.user_id,
                    ),
                )

                for tag_name in doc.tags:
                    cur.execute(
                        """
                        INSERT INTO tags (workspace_id, name)
                        VALUES (%s, %s)
                        ON CONFLICT (workspace_id, name)
                        DO UPDATE SET name = EXCLUDED.name
                        RETURNING id
                        """,
                        (message.workspace_id, tag_name),
                    )
                    tag_row = cur.fetchone()
                    if tag_row is not None:
                        cur.execute(
                            """
                            INSERT INTO document_tags (workspace_id, document_id, tag_id)
                            VALUES (%s, %s, %s)
                            ON CONFLICT (document_id, tag_id) DO NOTHING
                            """,
                            (message.workspace_id, document_id, str(tag_row[0])),
                        )

                doc_ids.append(document_id)

            if doc_ids:
                cur.execute(
                    """
                    UPDATE import_jobs
                    SET document_id = %s, updated_at = now()
                    WHERE id = %s
                    """,
                    (doc_ids[0], message.job_id),
                )

        return doc_ids

    def get_document_version_for_indexing(
        self,
        workspace_id: str,
        document_id: str,
        version_number: int | None = None,
        version_id: str | None = None,
    ) -> tuple[str, int, str, str] | None:
        with self._connect() as conn, conn.cursor() as cur:
            if version_id:
                cur.execute(
                    """
                    SELECT dv.id, dv.version_number, dv.title, dv.content
                    FROM document_versions dv
                    JOIN documents d ON d.id = dv.document_id AND d.workspace_id = dv.workspace_id
                    WHERE dv.id = %s
                      AND dv.workspace_id = %s
                      AND dv.document_id = %s
                      AND d.deleted_at IS NULL
                    """,
                    (version_id, workspace_id, document_id),
                )
            elif version_number is not None:
                cur.execute(
                    """
                    SELECT dv.id, dv.version_number, dv.title, dv.content
                    FROM document_versions dv
                    JOIN documents d ON d.id = dv.document_id AND d.workspace_id = dv.workspace_id
                    WHERE dv.workspace_id = %s
                      AND dv.document_id = %s
                      AND dv.version_number = %s
                      AND d.deleted_at IS NULL
                    """,
                    (workspace_id, document_id, version_number),
                )
            else:
                cur.execute(
                    """
                    SELECT dv.id, dv.version_number, dv.title, dv.content
                    FROM document_versions dv
                    JOIN documents d
                      ON d.id = dv.document_id
                     AND d.workspace_id = dv.workspace_id
                     AND dv.version_number = d.current_version
                    WHERE dv.workspace_id = %s
                      AND dv.document_id = %s
                      AND d.deleted_at IS NULL
                    """,
                    (workspace_id, document_id),
                )
            row = cur.fetchone()
            if row is None:
                return None
            return str(row[0]), int(row[1]), str(row[2]), str(row[3])

    def save_document_index(
        self,
        workspace_id: str,
        document_id: str,
        version_id: str,
        version_number: int,
        title: str,
        content: str,
        model_id: str,
        dimensions: int,
        chunks_with_vectors: list[tuple[int, str, list[float]]],
    ) -> None:
        with self._connect() as conn, conn.transaction(), conn.cursor() as cur:
            cur.execute(
                """
                UPDATE documents
                SET search_vector = to_tsvector(
                        'portuguese',
                        coalesce(%s, '') || ' ' || coalesce(%s, '')
                    ),
                    updated_at = now()
                WHERE id = %s AND workspace_id = %s
                """,
                (title, content, document_id, workspace_id),
            )
            cur.execute(
                """
                DELETE FROM document_chunks
                WHERE workspace_id = %s AND document_id = %s
                """,
                (workspace_id, document_id),
            )
            for chunk_index, chunk_content, vector in chunks_with_vectors:
                vector_literal = "[" + ",".join(f"{val:.8f}" for val in vector) + "]"
                cur.execute(
                    """
                    INSERT INTO document_chunks (
                        workspace_id, document_id, version_id, version_number,
                        model_id, dimensions, chunk_index, content, embedding
                    )
                    VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s::vector)
                    """,
                    (
                        workspace_id,
                        document_id,
                        version_id,
                        version_number,
                        model_id,
                        dimensions,
                        chunk_index,
                        chunk_content,
                        vector_literal,
                    ),
                )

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
