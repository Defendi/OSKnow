"""Testes unitários do worker de ingestão (idempotência, retry, DLQ e correlation_id)."""

from __future__ import annotations

import json
import logging
from io import StringIO
from typing import Any

from src.logging_utils import JsonLogFormatter
from src.models import (
    STATUS_CANCELLED,
    STATUS_COMPLETED,
    STATUS_COMPLETED_WITH_ERRORS,
    STATUS_ERROR,
    STATUS_PENDING,
    STATUS_PROCESSING,
    ExtractedDocument,
    IngestionJobMessage,
    PermanentParseError,
)
from src.repository import PostgresImportJobRepository, _compute_batch_status
from src.worker import IngestionWorker


class FakeChannel:
    def __init__(self) -> None:
        self.acked: list[int] = []
        self.nacked: list[tuple[int, bool]] = []

    def basic_ack(self, delivery_tag: int, multiple: bool = False) -> None:
        self.acked.append(delivery_tag)

    def basic_nack(self, delivery_tag: int, multiple: bool = False, requeue: bool = True) -> None:
        self.nacked.append((delivery_tag, requeue))


class FakeRepository:
    def __init__(
        self,
        initial_status: str = "pendente",
        initial_attempts: int = 0,
        exists: bool = True,
    ) -> None:
        self.status = initial_status
        self.attempts = initial_attempts
        self.exists = exists
        self.error_message = ""
        self.completed_calls: list[tuple[str, str]] = []
        self.retry_calls: list[tuple[str, str]] = []
        self.failed_calls: list[tuple[str, str, str]] = []

    def acquire_job_for_processing(self, job_id: str) -> tuple[bool, int]:
        if not self.exists:
            return False, 0
        if self.status in (STATUS_COMPLETED, STATUS_CANCELLED):
            return False, self.attempts
        self.status = STATUS_PROCESSING
        self.attempts += 1
        return True, self.attempts

    def mark_job_completed(self, job_id: str, batch_id: str) -> None:
        if self.status != STATUS_CANCELLED:
            self.status = STATUS_COMPLETED
            self.error_message = ""
        self.completed_calls.append((job_id, batch_id))

    def mark_job_retry_pending(self, job_id: str, error_message: str) -> None:
        if self.status != STATUS_CANCELLED:
            self.status = STATUS_PENDING
            self.error_message = error_message
        self.retry_calls.append((job_id, error_message))

    def mark_job_failed(self, job_id: str, batch_id: str, error_message: str) -> None:
        if self.status != STATUS_CANCELLED:
            self.status = STATUS_ERROR
            self.error_message = error_message
        self.failed_calls.append((job_id, batch_id, error_message))

    def persist_extracted_documents(
        self,
        message: IngestionJobMessage,
        documents: list[ExtractedDocument],
    ) -> list[str]:
        return [f"doc-{i}" for i in range(1, len(documents) + 1)]

    def get_document_version_for_indexing(
        self,
        workspace_id: str,
        document_id: str,
        version_number: int | None = None,
        version_id: str | None = None,
    ) -> tuple[str, int, str, str] | None:
        return None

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
        pass

    def ping(self) -> bool:
        return True


class RecordingProcessor:
    def __init__(self, error: Exception | None = None) -> None:
        self.error = error
        self.processed_job_ids: list[str] = []

    def process(self, message: IngestionJobMessage) -> None:
        self.processed_job_ids.append(message.job_id)
        if self.error is not None:
            raise self.error


def _sample_payload(correlation_id: str = "corr-123-abc") -> bytes:
    return json.dumps(
        {
            "job_id": "job-1",
            "batch_id": "batch-1",
            "workspace_id": "ws-1",
            "notebook_id": "nb-1",
            "user_id": "usr-1",
            "filename": "contrato.pdf",
            "content_type": "application/pdf",
            "extension": ".pdf",
            "size_bytes": 1024,
            "sha256": "a" * 64,
            "storage_key": "ws-1/nb-1/contrato.pdf",
            "correlation_id": correlation_id,
        }
    ).encode("utf-8")


def test_worker_skips_already_completed_job_idempotently() -> None:
    repo = FakeRepository(initial_status="concluído", initial_attempts=1)
    processor = RecordingProcessor()
    worker = IngestionWorker(repository=repo, processor=processor, max_job_retries=3)
    channel = FakeChannel()

    worker.handle_delivery(channel, delivery_tag=10, body=_sample_payload())

    assert processor.processed_job_ids == []
    assert channel.acked == [10]
    assert channel.nacked == []


def test_worker_acks_and_completes_on_success() -> None:
    repo = FakeRepository()
    processor = RecordingProcessor()
    worker = IngestionWorker(repository=repo, processor=processor, max_job_retries=3)
    channel = FakeChannel()

    worker.handle_delivery(channel, delivery_tag=11, body=_sample_payload())

    assert processor.processed_job_ids == ["job-1"]
    assert repo.status == "concluído"
    assert repo.attempts == 1
    assert repo.completed_calls == [("job-1", "batch-1")]
    assert channel.acked == [11]
    assert channel.nacked == []


def test_worker_retries_until_max_attempts_then_sends_to_dlq() -> None:
    repo = FakeRepository()
    processor = RecordingProcessor(
        error=RuntimeError("falha ao conectar em postgres://user:secret@db:5432/osknow")
    )
    worker = IngestionWorker(repository=repo, processor=processor, max_job_retries=3)
    channel = FakeChannel()
    payload = _sample_payload()

    # Tentativas 1 e 2 -> requeue=True
    worker.handle_delivery(channel, delivery_tag=1, body=payload)
    worker.handle_delivery(channel, delivery_tag=2, body=payload)

    assert repo.attempts == 2
    assert repo.status == "pendente"
    assert len(repo.retry_calls) == 2
    assert repo.failed_calls == []
    assert channel.nacked == [(1, True), (2, True)]

    # Tentativa 3 (atingiu MAX_JOB_RETRIES) -> erro + nack(requeue=False) para DLQ
    worker.handle_delivery(channel, delivery_tag=3, body=payload)

    assert repo.attempts == 3
    assert repo.status == "erro"
    assert len(repo.failed_calls) == 1
    assert "secret" not in repo.error_message
    assert "postgres://[REDACTED]" in repo.error_message
    assert channel.nacked == [(1, True), (2, True), (3, False)]


def test_worker_sends_permanent_parse_error_directly_to_dlq_without_retry() -> None:
    repo = FakeRepository()
    processor = RecordingProcessor(error=PermanentParseError("PDF criptografado"))
    worker = IngestionWorker(repository=repo, processor=processor, max_job_retries=3)
    channel = FakeChannel()

    worker.handle_delivery(channel, delivery_tag=55, body=_sample_payload())

    assert repo.attempts == 1
    assert repo.status == "erro"
    assert repo.retry_calls == []
    assert len(repo.failed_calls) == 1
    assert channel.nacked == [(55, False)]


def test_worker_sends_invalid_json_directly_to_dlq() -> None:
    repo = FakeRepository()
    processor = RecordingProcessor()
    worker = IngestionWorker(repository=repo, processor=processor, max_job_retries=3)
    channel = FakeChannel()

    worker.handle_delivery(channel, delivery_tag=99, body=b"{invalid-json")

    assert channel.acked == []
    assert channel.nacked == [(99, False)]
    assert repo.attempts == 0


def test_worker_propagates_correlation_id_to_structured_logs() -> None:
    stream = StringIO()
    handler = logging.StreamHandler(stream)
    handler.setFormatter(JsonLogFormatter())

    worker_logger = logging.getLogger("src.worker")
    old_handlers = worker_logger.handlers[:]
    old_level = worker_logger.level
    worker_logger.handlers = [handler]
    worker_logger.setLevel(logging.INFO)
    worker_logger.propagate = False

    try:
        repo = FakeRepository()
        processor = RecordingProcessor()
        worker = IngestionWorker(repository=repo, processor=processor, max_job_retries=3)
        channel = FakeChannel()

        worker.handle_delivery(
            channel,
            delivery_tag=7,
            body=_sample_payload(correlation_id="corr-trace-999"),
        )
    finally:
        worker_logger.handlers = old_handlers
        worker_logger.setLevel(old_level)
        worker_logger.propagate = True

    lines = [json.loads(line) for line in stream.getvalue().strip().splitlines()]
    assert len(lines) >= 2
    assert all(entry.get("correlation_id") == "corr-trace-999" for entry in lines)


def test_worker_acks_and_skips_cancelled_job() -> None:
    repo = FakeRepository(initial_status=STATUS_CANCELLED, initial_attempts=1)
    processor = RecordingProcessor()
    worker = IngestionWorker(repository=repo, processor=processor, max_job_retries=3)
    channel = FakeChannel()

    worker.handle_delivery(channel, delivery_tag=21, body=_sample_payload())

    assert processor.processed_job_ids == []
    assert repo.status == STATUS_CANCELLED
    assert repo.attempts == 1
    assert repo.completed_calls == []
    assert repo.retry_calls == []
    assert repo.failed_calls == []
    assert channel.acked == [21]
    assert channel.nacked == []


def test_worker_acks_and_skips_missing_job() -> None:
    repo = FakeRepository(exists=False)
    processor = RecordingProcessor()
    worker = IngestionWorker(repository=repo, processor=processor, max_job_retries=3)
    channel = FakeChannel()

    worker.handle_delivery(channel, delivery_tag=22, body=_sample_payload())

    assert processor.processed_job_ids == []
    assert channel.acked == [22]
    assert channel.nacked == []


def test_compute_batch_status_with_cancelled_jobs() -> None:
    assert _compute_batch_status([]) == STATUS_PENDING
    assert _compute_batch_status([STATUS_PENDING, STATUS_CANCELLED]) == STATUS_PROCESSING
    assert _compute_batch_status([STATUS_PROCESSING, STATUS_COMPLETED]) == STATUS_PROCESSING
    assert _compute_batch_status([STATUS_COMPLETED, STATUS_COMPLETED]) == STATUS_COMPLETED
    assert _compute_batch_status([STATUS_ERROR, STATUS_ERROR]) == STATUS_ERROR
    assert _compute_batch_status([STATUS_CANCELLED, STATUS_CANCELLED]) == STATUS_CANCELLED
    assert _compute_batch_status([STATUS_COMPLETED, STATUS_CANCELLED]) == (
        STATUS_COMPLETED_WITH_ERRORS
    )
    assert _compute_batch_status([STATUS_ERROR, STATUS_CANCELLED]) == STATUS_COMPLETED_WITH_ERRORS
    assert _compute_batch_status([STATUS_COMPLETED, STATUS_ERROR]) == STATUS_COMPLETED_WITH_ERRORS
    assert _compute_batch_status([STATUS_COMPLETED, STATUS_ERROR, STATUS_CANCELLED]) == (
        STATUS_COMPLETED_WITH_ERRORS
    )


class _StubCursor:
    def __init__(self, state: dict[str, Any]) -> None:
        self._state = state
        self._last_rows: list[tuple[Any, ...]] = []
        self.executed: list[tuple[str, tuple[Any, ...]]] = []

    def __enter__(self) -> _StubCursor:
        return self

    def __exit__(self, *args: object) -> None:
        return None

    def execute(self, query: str, params: tuple[Any, ...] = ()) -> None:
        normalized = " ".join(query.split())
        self.executed.append((normalized, params))
        self._last_rows = []

        jobs: dict[str, dict[str, Any]] = self._state["jobs"]
        batches: dict[str, str] = self._state["batches"]

        if normalized.startswith("SELECT status, attempts, batch_id FROM import_jobs"):
            job = jobs.get(str(params[0]))
            if job is not None:
                self._last_rows = [(job["status"], job["attempts"], job["batch_id"])]
            return

        if normalized.startswith("UPDATE import_jobs SET status = %s, attempts = attempts + 1"):
            new_status, job_id = str(params[0]), str(params[1])
            job = jobs.get(job_id)
            if job is not None:
                job["status"] = new_status
                job["attempts"] += 1
                self._last_rows = [(job["attempts"],)]
            return

        if normalized.startswith("UPDATE import_jobs SET status = %s, error_message = ''"):
            new_status, job_id, excluded_status = str(params[0]), str(params[1]), str(params[2])
            job = jobs.get(job_id)
            if job is not None and job["status"] != excluded_status:
                job["status"] = new_status
                job["error_message"] = ""
            return

        if normalized.startswith("UPDATE import_jobs SET status = %s, error_message = %s"):
            new_status, err_msg, job_id, excluded_status = (
                str(params[0]),
                str(params[1]),
                str(params[2]),
                str(params[3]),
            )
            job = jobs.get(job_id)
            if job is not None and job["status"] != excluded_status:
                job["status"] = new_status
                job["error_message"] = err_msg
            return

        if normalized.startswith("SELECT status FROM import_jobs WHERE batch_id = %s"):
            batch_id = str(params[0])
            self._last_rows = [
                (job["status"],) for job in jobs.values() if job["batch_id"] == batch_id
            ]
            return

        if normalized.startswith("UPDATE import_batches SET status = %s"):
            new_status, batch_id = str(params[0]), str(params[1])
            if len(params) == 3:
                expected_status = str(params[2])
                if batches.get(batch_id) == expected_status:
                    batches[batch_id] = new_status
            else:
                batches[batch_id] = new_status

    def fetchone(self) -> tuple[Any, ...] | None:
        return self._last_rows[0] if self._last_rows else None

    def fetchall(self) -> list[tuple[Any, ...]]:
        return list(self._last_rows)


class _StubTx:
    def __enter__(self) -> _StubTx:
        return self

    def __exit__(self, *args: object) -> None:
        return None


class _StubConnection:
    def __init__(self, cursor: _StubCursor) -> None:
        self._cursor = cursor

    def __enter__(self) -> _StubConnection:
        return self

    def __exit__(self, *args: object) -> None:
        return None

    def transaction(self) -> _StubTx:
        return _StubTx()

    def cursor(self) -> _StubCursor:
        return self._cursor


class _InMemoryPostgresRepository(PostgresImportJobRepository):
    def __init__(self, state: dict[str, Any]) -> None:
        super().__init__("postgresql://stub")
        self.cursor = _StubCursor(state)

    def _connect(self) -> Any:
        return _StubConnection(self.cursor)


def test_postgres_repo_acquire_skips_cancelled_and_missing_jobs() -> None:
    state: dict[str, Any] = {
        "jobs": {
            "job-cancelled": {
                "status": STATUS_CANCELLED,
                "attempts": 2,
                "batch_id": "batch-1",
                "error_message": "Cancelado pelo administrador",
            },
            "job-pending": {
                "status": STATUS_PENDING,
                "attempts": 0,
                "batch_id": "batch-2",
                "error_message": "",
            },
        },
        "batches": {"batch-1": STATUS_CANCELLED, "batch-2": STATUS_PENDING},
    }
    repo = _InMemoryPostgresRepository(state)

    assert repo.acquire_job_for_processing("job-cancelled") == (False, 2)
    assert state["jobs"]["job-cancelled"]["status"] == STATUS_CANCELLED
    assert state["jobs"]["job-cancelled"]["attempts"] == 2

    assert repo.acquire_job_for_processing("job-missing") == (False, 0)

    assert repo.acquire_job_for_processing("job-pending") == (True, 1)
    assert state["jobs"]["job-pending"]["status"] == STATUS_PROCESSING
    assert state["batches"]["batch-2"] == STATUS_PROCESSING


def test_postgres_repo_guards_against_overwriting_cancelled_job() -> None:
    state: dict[str, Any] = {
        "jobs": {
            "job-1": {
                "status": STATUS_CANCELLED,
                "attempts": 1,
                "batch_id": "batch-1",
                "error_message": "Cancelado pelo administrador",
            }
        },
        "batches": {"batch-1": STATUS_PROCESSING},
    }
    repo = _InMemoryPostgresRepository(state)

    repo.mark_job_completed("job-1", "batch-1")
    assert state["jobs"]["job-1"]["status"] == STATUS_CANCELLED
    assert state["jobs"]["job-1"]["error_message"] == "Cancelado pelo administrador"
    assert state["batches"]["batch-1"] == STATUS_CANCELLED

    repo.mark_job_retry_pending("job-1", "erro transitório")
    assert state["jobs"]["job-1"]["status"] == STATUS_CANCELLED
    assert state["jobs"]["job-1"]["error_message"] == "Cancelado pelo administrador"

    repo.mark_job_failed("job-1", "batch-1", "erro definitivo")
    assert state["jobs"]["job-1"]["status"] == STATUS_CANCELLED
    assert state["jobs"]["job-1"]["error_message"] == "Cancelado pelo administrador"
    assert state["batches"]["batch-1"] == STATUS_CANCELLED

    update_queries = [q for q, _ in repo.cursor.executed if q.startswith("UPDATE import_jobs")]
    assert len(update_queries) == 3
    assert all("AND status != %s" in q for q in update_queries)
