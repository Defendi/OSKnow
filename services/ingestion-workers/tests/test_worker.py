"""Testes unitários do worker de ingestão (idempotência, retry, DLQ e correlation_id)."""

from __future__ import annotations

import json
import logging
from io import StringIO

from src.logging_utils import JsonLogFormatter
from src.models import ExtractedDocument, IngestionJobMessage, PermanentParseError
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
    def __init__(self, initial_status: str = "pendente", initial_attempts: int = 0) -> None:
        self.status = initial_status
        self.attempts = initial_attempts
        self.error_message = ""
        self.completed_calls: list[tuple[str, str]] = []
        self.retry_calls: list[tuple[str, str]] = []
        self.failed_calls: list[tuple[str, str, str]] = []

    def acquire_job_for_processing(self, job_id: str) -> tuple[bool, int]:
        if self.status == "concluído":
            return False, self.attempts
        self.status = "processando"
        self.attempts += 1
        return True, self.attempts

    def mark_job_completed(self, job_id: str, batch_id: str) -> None:
        self.status = "concluído"
        self.error_message = ""
        self.completed_calls.append((job_id, batch_id))

    def mark_job_retry_pending(self, job_id: str, error_message: str) -> None:
        self.status = "pendente"
        self.error_message = error_message
        self.retry_calls.append((job_id, error_message))

    def mark_job_failed(self, job_id: str, batch_id: str, error_message: str) -> None:
        self.status = "erro"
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
