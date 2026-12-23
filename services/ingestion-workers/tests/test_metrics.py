"""Testes de métricas Prometheus (/metrics), ausência de PII e propagação traceparent."""

from __future__ import annotations

from fastapi.testclient import TestClient

from src.config import Settings
from src.health import create_health_app
from src.observability import METRICS, build_or_advance_traceparent


class _HealthyRepo:
    def acquire_job_for_processing(self, job_id: str) -> tuple[bool, int]:
        return False, 0

    def mark_job_completed(self, job_id: str, batch_id: str) -> None:
        pass

    def mark_job_retry_pending(self, job_id: str, error_message: str) -> None:
        pass

    def mark_job_failed(self, job_id: str, batch_id: str, error_message: str) -> None:
        pass

    def persist_extracted_documents(self, message: object, documents: object) -> list[str]:
        return []

    def get_document_version_for_indexing(
        self,
        workspace_id: str,
        document_id: str,
        version_number: int | None = None,
        version_id: str | None = None,
    ) -> tuple[str, int, str, str] | None:
        return None

    def save_document_index(self, *args: object, **kwargs: object) -> None:
        pass

    def ping(self) -> bool:
        return True


def test_metrics_endpoint_and_traceparent_propagation() -> None:
    settings = Settings(
        database_url="postgres://osknow:pass@postgres:5432/osknow?sslmode=disable",
        rabbitmq_url="amqp://osknow:pass@rabbitmq:5672/",
        ingestion_queue_name="osknow.ingestion.jobs",
        storage_root="/var/lib/osknow/library",
    )
    app = create_health_app(
        settings=settings, repository=_HealthyRepo(), rabbitmq_checker=lambda _: True
    )
    client = TestClient(app)

    METRICS.inc_counter("ingestion_jobs_total", "Total de jobs", {"status": "completed"})
    METRICS.inc_counter("indexing_jobs_total", "Total de indexacoes", {"status": "completed"})

    incoming_tp = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
    health_resp = client.get(
        "/health",
        headers={"X-Correlation-ID": "corr-metrics-1", "traceparent": incoming_tp},
    )
    assert health_resp.status_code == 200
    assert health_resp.headers["X-Correlation-ID"] == "corr-metrics-1"
    assert health_resp.headers["traceparent"].startswith("00-4bf92f3577b34da6a3ce929d0e0e4736-")

    metrics_resp = client.get("/metrics")
    assert metrics_resp.status_code == 200
    assert "text/plain" in metrics_resp.headers["content-type"]
    body = metrics_resp.text
    assert "http_requests_total" in body
    assert "ingestion_jobs_total" in body
    assert "indexing_jobs_total" in body
    assert "osknow:pass" not in body
    assert build_or_advance_traceparent(None).startswith("00-")
