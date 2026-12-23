"""Testes unitários de EmbeddingProvider, chunker, IndexingService e IndexingWorker."""

from __future__ import annotations

import json
import logging
import math
from io import StringIO
from typing import Any

import httpx
import pika
import pytest

from src.indexing.chunker import chunk_text
from src.indexing.embeddings import (
    DeterministicHashEmbeddingProvider,
    EmbeddingConfigError,
    EmbeddingProvider,
    EmbeddingTransientError,
    HttpEmbeddingProvider,
)
from src.indexing.service import IndexingService
from src.indexing.worker import IndexingWorker
from src.logging_utils import JsonLogFormatter
from src.models import ExtractedDocument, IngestionJobMessage


def _cosine_similarity(vec_a: list[float], vec_b: list[float]) -> float:
    return sum(a * b for a, b in zip(vec_a, vec_b, strict=True))


class FakeIndexingChannel:
    def __init__(self) -> None:
        self.acked: list[int] = []
        self.nacked: list[tuple[int, bool]] = []
        self.published: list[tuple[str, str, bytes, pika.BasicProperties | None]] = []

    def basic_ack(self, delivery_tag: int, multiple: bool = False) -> None:
        self.acked.append(delivery_tag)

    def basic_nack(self, delivery_tag: int, multiple: bool = False, requeue: bool = True) -> None:
        self.nacked.append((delivery_tag, requeue))

    def basic_publish(
        self,
        exchange: str,
        routing_key: str,
        body: bytes,
        properties: pika.BasicProperties | None = None,
    ) -> None:
        self.published.append((exchange, routing_key, body, properties))


class FakeIndexingRepository:
    def __init__(self, version_exists: bool = True) -> None:
        self.version_exists = version_exists
        self.saved_indexes: list[dict[str, Any]] = []

    def acquire_job_for_processing(self, job_id: str) -> tuple[bool, int]:
        return True, 1

    def mark_job_completed(self, job_id: str, batch_id: str) -> None:
        pass

    def mark_job_retry_pending(self, job_id: str, error_message: str) -> None:
        pass

    def mark_job_failed(self, job_id: str, batch_id: str, error_message: str) -> None:
        pass

    def persist_extracted_documents(
        self,
        message: IngestionJobMessage,
        documents: list[ExtractedDocument],
    ) -> list[str]:
        return []

    def get_document_version_for_indexing(
        self,
        workspace_id: str,
        document_id: str,
        version_number: int | None = None,
        version_id: str | None = None,
    ) -> tuple[str, int, str, str] | None:
        if not self.version_exists:
            return None
        return ("ver-1", version_number or 1, "Arquitetura OSKnow", "Busca híbrida com pgvector.")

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
        self.saved_indexes.append(
            {
                "workspace_id": workspace_id,
                "document_id": document_id,
                "version_id": version_id,
                "version_number": version_number,
                "title": title,
                "content": content,
                "model_id": model_id,
                "dimensions": dimensions,
                "chunks": chunks_with_vectors,
            }
        )

    def ping(self) -> bool:
        return True


class FailingEmbeddingProvider(EmbeddingProvider):
    @property
    def model_id(self) -> str:
        return "external-test"

    @property
    def dimensions(self) -> int:
        return 384

    def embed(self, texts: list[str]) -> list[list[float]]:
        raise EmbeddingTransientError("Provedor externo indisponível (HTTP 503)")


def test_deterministic_hash_embedding_provider_l2_normalized_and_reproducible() -> None:
    provider = DeterministicHashEmbeddingProvider()
    assert provider.model_id == "osknow-hash-v1"
    assert provider.dimensions == 384

    vecs1 = provider.embed(["Arquitetura híbrida PostgreSQL pgvector", "Receita de bolo"])
    vecs2 = provider.embed(["Arquitetura híbrida PostgreSQL pgvector", ""])

    assert len(vecs1) == 2
    assert len(vecs1[0]) == 384
    assert vecs1[0] == vecs2[0]
    assert math.isclose(math.sqrt(sum(v * v for v in vecs1[0])), 1.0, rel_tol=1e-6)
    assert math.isclose(math.sqrt(sum(v * v for v in vecs2[1])), 1.0, rel_tol=1e-6)

    query_vec = provider.embed(["busca híbrida PostgreSQL"])[0]
    assert _cosine_similarity(query_vec, vecs1[0]) > _cosine_similarity(query_vec, vecs1[1])


def test_http_embedding_provider_fail_closed_and_transient_retry_error(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    with pytest.raises(EmbeddingConfigError):
        HttpEmbeddingProvider(api_url="", model_id="text-embedding-3-small")

    provider = HttpEmbeddingProvider(
        api_url="https://api.example.com/v1/embeddings",
        model_id="text-embedding-3-small",
        dimensions=3,
        api_key="super-secret-token",
    )

    def _raise_timeout(*_args: object, **_kwargs: object) -> httpx.Response:
        raise httpx.ReadTimeout("timeout")

    monkeypatch.setattr(httpx, "post", _raise_timeout)
    with pytest.raises(EmbeddingTransientError) as exc_info:
        provider.embed(["ola"])
    assert "super-secret-token" not in str(exc_info.value)

    def _return_503(*_args: object, **_kwargs: object) -> httpx.Response:
        return httpx.Response(status_code=503, json={"error": "overloaded"})

    monkeypatch.setattr(httpx, "post", _return_503)
    with pytest.raises(EmbeddingTransientError, match="503"):
        provider.embed(["ola"])

    def _return_200(*_args: object, **_kwargs: object) -> httpx.Response:
        return httpx.Response(
            status_code=200,
            json={
                "data": [
                    {"index": 1, "embedding": [0.0, 1.0, 0.0]},
                    {"index": 0, "embedding": [1.0, 0.0, 0.0]},
                ]
            },
        )

    monkeypatch.setattr(httpx, "post", _return_200)
    vectors = provider.embed(["primeiro", "segundo"])
    assert vectors == [[1.0, 0.0, 0.0], [0.0, 1.0, 0.0]]


def test_chunk_text_ordered_with_overlap() -> None:
    assert chunk_text("   ") == []

    short = chunk_text("Texto curto.", max_chars=200, overlap_chars=30)
    assert len(short) == 1
    assert short[0].chunk_index == 0
    assert short[0].content == "Texto curto."

    long_text = " ".join(f"palavra{i}" for i in range(120))
    chunks = chunk_text(long_text, max_chars=250, overlap_chars=40)
    assert len(chunks) > 2
    assert [c.chunk_index for c in chunks] == list(range(len(chunks)))
    assert all(len(c.content) <= 250 for c in chunks)
    # Verifica overlap entre chunks adjacentes
    tail_tokens = set(chunks[0].content.split()[-4:])
    head_tokens = set(chunks[1].content.split()[:8])
    assert tail_tokens & head_tokens


def test_indexing_worker_persists_chunks_and_propagates_correlation_id() -> None:
    stream = StringIO()
    handler = logging.StreamHandler(stream)
    handler.setFormatter(JsonLogFormatter())

    service_logger = logging.getLogger("src.indexing.service")
    old_handlers = service_logger.handlers[:]
    old_level = service_logger.level
    service_logger.handlers = [handler]
    service_logger.setLevel(logging.INFO)
    service_logger.propagate = False

    try:
        repo = FakeIndexingRepository()
        service = IndexingService(
            repository=repo,
            embedding_provider=DeterministicHashEmbeddingProvider(),
            chunk_size_chars=500,
            chunk_overlap_chars=50,
        )
        worker = IndexingWorker(indexing_service=service, max_job_retries=3)
        channel = FakeIndexingChannel()

        payload = json.dumps(
            {
                "document_id": "doc-1",
                "workspace_id": "ws-1",
                "notebook_id": "nb-1",
                "version_number": 2,
                "title": "Guia de Busca",
                "content": "Conteúdo indexável para FTS e pgvector.",
                "correlation_id": "corr-idx-42",
            }
        ).encode()

        worker.handle_delivery(channel, delivery_tag=1, body=payload)
    finally:
        service_logger.handlers = old_handlers
        service_logger.setLevel(old_level)
        service_logger.propagate = True

    assert channel.acked == [1]
    assert channel.nacked == []
    assert len(repo.saved_indexes) == 1
    saved = repo.saved_indexes[0]
    assert saved["document_id"] == "doc-1"
    assert saved["version_number"] == 2
    assert saved["model_id"] == "osknow-hash-v1"
    assert saved["dimensions"] == 384
    assert len(saved["chunks"]) == 1
    assert len(saved["chunks"][0][2]) == 384

    logs = [json.loads(line) for line in stream.getvalue().strip().splitlines()]
    assert any(entry.get("correlation_id") == "corr-idx-42" for entry in logs)


def test_indexing_worker_retries_transient_embedding_failure_then_dlq() -> None:
    repo = FakeIndexingRepository()
    service = IndexingService(
        repository=repo,
        embedding_provider=FailingEmbeddingProvider(),
    )
    worker = IndexingWorker(
        indexing_service=service,
        indexing_queue_name="osknow.indexing.jobs",
        max_job_retries=3,
    )
    channel = FakeIndexingChannel()
    payload = json.dumps(
        {
            "document_id": "doc-1",
            "workspace_id": "ws-1",
            "version_number": 1,
            "title": "Teste",
            "content": "Conteúdo para retry.",
            "correlation_id": "corr-retry",
        }
    ).encode()

    # 1ª tentativa (retry_count=0) -> republica com x-retry-count=1 e faz ack
    worker.handle_delivery(channel, delivery_tag=10, body=payload, headers={})
    assert channel.acked == [10]
    assert channel.nacked == []
    assert len(channel.published) == 1
    assert channel.published[0][1] == "osknow.indexing.jobs"
    assert channel.published[0][3] is not None
    assert channel.published[0][3].headers == {"x-retry-count": 1}

    # 2ª tentativa (retry_count=1) -> republica com x-retry-count=2 e faz ack
    worker.handle_delivery(channel, delivery_tag=11, body=payload, headers={"x-retry-count": 1})
    assert channel.acked == [10, 11]
    assert len(channel.published) == 2
    assert channel.published[1][3] is not None
    assert channel.published[1][3].headers == {"x-retry-count": 2}

    # 3ª tentativa (retry_count=2 == max_job_retries - 1) -> nack(requeue=False) para DLQ
    worker.handle_delivery(channel, delivery_tag=12, body=payload, headers={"x-retry-count": 2})
    assert channel.nacked == [(12, False)]
    assert repo.saved_indexes == []
