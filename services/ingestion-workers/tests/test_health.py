"""Testes unitários do endpoint HTTP /health (fail-closed)."""

from __future__ import annotations

from fastapi.testclient import TestClient

from src.config import Settings
from src.health import create_health_app


class _StubRepo:
    def __init__(self, healthy: bool) -> None:
        self._healthy = healthy

    def acquire_job_for_processing(self, job_id: str) -> tuple[bool, int]:
        return False, 0

    def mark_job_completed(self, job_id: str, batch_id: str) -> None:
        pass

    def mark_job_retry_pending(self, job_id: str, error_message: str) -> None:
        pass

    def mark_job_failed(self, job_id: str, batch_id: str, error_message: str) -> None:
        pass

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
        return self._healthy


def _settings() -> Settings:
    return Settings(
        database_url="postgres://osknow:pass@postgres:5432/osknow?sslmode=disable",
        rabbitmq_url="amqp://osknow:pass@rabbitmq:5672/",
        ingestion_queue_name="osknow.ingestion.jobs",
        storage_root="/var/lib/osknow/library",
    )


def test_health_returns_200_when_postgres_and_rabbitmq_are_ok() -> None:
    app = create_health_app(
        settings=_settings(),
        repository=_StubRepo(healthy=True),
        rabbitmq_checker=lambda _url: True,
    )
    client = TestClient(app)

    response = client.get("/health")

    assert response.status_code == 200
    assert response.json() == {
        "status": "healthy",
        "postgres": "ok",
        "rabbitmq": "ok",
    }


def test_health_returns_503_when_postgres_is_unavailable() -> None:
    app = create_health_app(
        settings=_settings(),
        repository=_StubRepo(healthy=False),
        rabbitmq_checker=lambda _url: True,
    )
    client = TestClient(app)

    response = client.get("/health")

    assert response.status_code == 503
    assert response.json() == {
        "status": "unhealthy",
        "postgres": "unavailable",
        "rabbitmq": "ok",
    }


def test_health_returns_503_when_rabbitmq_is_unavailable() -> None:
    app = create_health_app(
        settings=_settings(),
        repository=_StubRepo(healthy=True),
        rabbitmq_checker=lambda _url: False,
    )
    client = TestClient(app)

    response = client.get("/health")

    assert response.status_code == 503
    assert response.json() == {
        "status": "unhealthy",
        "postgres": "ok",
        "rabbitmq": "unavailable",
    }
