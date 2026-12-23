"""Testes unitários dos endpoints FastAPI (/health e /api/v1/workspaces/{id}/search)."""

from __future__ import annotations

from datetime import UTC, datetime

from fastapi.testclient import TestClient

from src.config import Settings
from src.main import create_app
from src.models import SearchHit, SearchRequest
from src.repository import WorkspaceAccessDeniedError


class StubSearchRepo:
    def __init__(self, healthy: bool = True, deny_access: bool = False) -> None:
        self.healthy = healthy
        self.deny_access = deny_access
        self.calls: list[tuple[str, str, SearchRequest]] = []

    def ping(self) -> bool:
        return self.healthy

    def search(
        self,
        workspace_id: str,
        user_id: str,
        request: SearchRequest,
    ) -> tuple[list[SearchHit], int]:
        self.calls.append((workspace_id, user_id, request))
        if self.deny_access:
            raise WorkspaceAccessDeniedError("negado")
        return (
            [
                SearchHit(
                    document_id="33333333-3333-3333-3333-333333333333",
                    workspace_id=workspace_id,
                    notebook_id="44444444-4444-4444-4444-444444444444",
                    title="Guia Busca Híbrida",
                    origin="manual",
                    current_version=1,
                    score=0.032,
                    fts_rank=1,
                    semantic_rank=1,
                    snippet="Busca com PostgreSQL FTS e pgvector.",
                    tags=["arquitetura"],
                    updated_at=datetime.now(UTC),
                )
            ],
            1,
        )


def _settings() -> Settings:
    return Settings(database_url="postgres://osknow:pass@postgres:5432/osknow?sslmode=disable")


def test_health_fail_closed() -> None:
    ok_client = TestClient(create_app(_settings(), StubSearchRepo(healthy=True)))
    assert ok_client.get("/health").status_code == 200

    fail_client = TestClient(create_app(_settings(), StubSearchRepo(healthy=False)))
    assert fail_client.get("/health").status_code == 503


def test_search_requires_valid_user_id_and_enforces_workspace_access() -> None:
    ws_id = "11111111-1111-1111-1111-111111111111"
    user_id = "22222222-2222-2222-2222-222222222222"

    client = TestClient(create_app(_settings(), StubSearchRepo()))
    unauth = client.get(f"/api/v1/workspaces/{ws_id}/search?q=teste")
    assert unauth.status_code == 401

    denied_client = TestClient(create_app(_settings(), StubSearchRepo(deny_access=True)))
    denied = denied_client.post(
        f"/api/v1/workspaces/{ws_id}/search",
        headers={"X-User-ID": user_id},
        json={"query": "teste", "mode": "hybrid"},
    )
    assert denied.status_code == 403


def test_search_get_and_post_return_hits() -> None:
    ws_id = "11111111-1111-1111-1111-111111111111"
    user_id = "22222222-2222-2222-2222-222222222222"
    repo = StubSearchRepo()
    client = TestClient(create_app(_settings(), repo))

    get_resp = client.get(
        f"/api/v1/workspaces/{ws_id}/search?q=pgvector&mode=hybrid&tag=arquitetura",
        headers={"X-User-ID": user_id},
    )
    assert get_resp.status_code == 200
    body = get_resp.json()
    assert body["total"] == 1
    assert body["items"][0]["title"] == "Guia Busca Híbrida"

    post_resp = client.post(
        f"/api/v1/workspaces/{ws_id}/search",
        headers={"X-User-ID": user_id},
        json={"query": "pgvector", "mode": "semantic"},
    )
    assert post_resp.status_code == 200
    assert len(repo.calls) == 2
