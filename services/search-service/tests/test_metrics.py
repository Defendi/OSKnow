"""Testes de métricas Prometheus (/metrics), normalização de rotas e traceparent."""

from __future__ import annotations

from fastapi.testclient import TestClient

from src.config import Settings
from src.main import create_app
from src.models import SearchHit, SearchRequest
from src.observability import normalize_http_path


class _StubRepo:
    def ping(self) -> bool:
        return True

    def search(
        self,
        workspace_id: str,
        user_id: str,
        request: SearchRequest,
    ) -> tuple[list[SearchHit], int]:
        return [], 0


def test_metrics_endpoint_normalizes_paths_and_propagates_traceparent() -> None:
    settings = Settings(database_url="postgres://osknow:pass@postgres:5432/osknow?sslmode=disable")
    app = create_app(settings=settings, repository=_StubRepo())
    client = TestClient(app)

    ws_id = "11111111-1111-1111-1111-111111111111"
    usr_id = "22222222-2222-2222-2222-222222222222"
    incoming_tp = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"

    search_resp = client.get(
        f"/api/v1/workspaces/{ws_id}/search?q=segredo_usuario",
        headers={
            "X-User-ID": usr_id,
            "X-Correlation-ID": "corr-search-1",
            "traceparent": incoming_tp,
        },
    )
    assert search_resp.status_code == 200
    assert search_resp.headers["X-Correlation-ID"] == "corr-search-1"
    assert search_resp.headers["traceparent"].startswith("00-4bf92f3577b34da6a3ce929d0e0e4736-")

    metrics_resp = client.get("/metrics")
    assert metrics_resp.status_code == 200
    body = metrics_resp.text
    assert "http_requests_total" in body
    assert "http_request_duration_seconds_bucket" in body
    assert ":workspace_id/search" in body
    assert ws_id not in body
    assert usr_id not in body
    assert "segredo_usuario" not in body
    assert normalize_http_path(f"/api/v1/workspaces/{ws_id}/search") == (
        "/api/v1/workspaces/:workspace_id/search"
    )
