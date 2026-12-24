"""Testes do servidor ASGI FastMCP (/health e autenticação de /mcp)."""

from __future__ import annotations

import json
from collections.abc import Callable, Sequence

import httpx
import pytest
from starlette.testclient import TestClient

from src.auth_client import AuthClient
from src.internal_client import InternalServiceClient
from src.mcp_app import MCPRateLimitMiddleware, create_asgi_app


def _build_test_client(
    auth_up: bool = True,
    core_up: bool = True,
    search_up: bool = True,
    *,
    rate_limit_rpm: int = 120,
    rate_limit_max_entries: int = 10_000,
    rate_limit_window_seconds: float = 60.0,
    rate_limit_clock: Callable[[], float] | None = None,
    allowed_hosts: Sequence[str] | None = None,
    allowed_origins: Sequence[str] | None = None,
    forwarded_allow_ips: str | None = None,
    base_url: str = "http://localhost",
    client: tuple[str, int] = ("testclient", 50000),
) -> TestClient:
    def _auth_handler(request: httpx.Request) -> httpx.Response:
        if request.url.path == "/health":
            return httpx.Response(200 if auth_up else 503)
        if request.url.path == "/internal/mcp-tokens/validate":
            body = json.loads(request.content.decode("utf-8"))
            if body.get("token") == "osk_mcp_valid_token":
                return httpx.Response(
                    200,
                    json={
                        "valid": True,
                        "token_id": "tok-1",
                        "workspace_id": "ws-1",
                        "user_id": "usr-1",
                        "role": "Membro",
                        "read_only": True,
                        "declared_scopes": {"collection_ids": [], "notebook_ids": []},
                        "effective_scopes": {"collection_ids": [], "notebook_ids": []},
                    },
                )
            return httpx.Response(401, json={"error": "invalid"})
        return httpx.Response(404)

    def _core_handler(request: httpx.Request) -> httpx.Response:
        if request.url.path == "/health":
            return httpx.Response(200 if core_up else 503)
        return httpx.Response(200, json={})

    def _search_handler(request: httpx.Request) -> httpx.Response:
        if request.url.path == "/health":
            return httpx.Response(200 if search_up else 503)
        return httpx.Response(200, json={})

    auth_client = AuthClient("http://auth:8081", transport=httpx.MockTransport(_auth_handler))
    internal_client = InternalServiceClient(
        core_service_url="http://core:8082",
        search_service_url="http://search-service:8085",
        core_transport=httpx.MockTransport(_core_handler),
        search_transport=httpx.MockTransport(_search_handler),
    )
    app_kwargs: dict[str, object] = {
        "auth_client": auth_client,
        "internal_client": internal_client,
        "rate_limit_rpm": rate_limit_rpm,
        "rate_limit_max_entries": rate_limit_max_entries,
        "rate_limit_window_seconds": rate_limit_window_seconds,
        "rate_limit_clock": rate_limit_clock,
        "allowed_hosts": allowed_hosts,
        "allowed_origins": allowed_origins,
    }
    if forwarded_allow_ips is not None:
        app_kwargs["forwarded_allow_ips"] = forwarded_allow_ips
    app = create_asgi_app(**app_kwargs)  # type: ignore[arg-type]
    return TestClient(app, base_url=base_url, client=client)


def test_health_fail_closed() -> None:
    with _build_test_client(auth_up=True, core_up=True, search_up=True) as client:
        resp = client.get("/health")
        assert resp.status_code == 200
        assert resp.json()["status"] == "healthy"

    with _build_test_client(auth_up=True, core_up=False, search_up=True) as client:
        resp = client.get("/health")
        assert resp.status_code == 503
        assert resp.json()["core"] == "unavailable"


def test_mcp_endpoint_rejects_missing_invalid_and_rest_api_key() -> None:
    with _build_test_client() as client:
        # Sem token -> 401
        no_auth = client.post("/mcp/", json={"jsonrpc": "2.0", "id": 1, "method": "initialize"})
        assert no_auth.status_code == 401

        # API Key REST no canal MCP -> 403
        rest_key = client.post(
            "/mcp/",
            headers={"Authorization": "Bearer osk_live_rest_secret"},
            json={"jsonrpc": "2.0", "id": 1, "method": "initialize"},
        )
        assert rest_key.status_code == 403

        # Token MCP inválido/revogado -> 401
        bad_mcp = client.post(
            "/mcp/",
            headers={"Authorization": "Bearer osk_mcp_revoked"},
            json={"jsonrpc": "2.0", "id": 1, "method": "initialize"},
        )
        assert bad_mcp.status_code == 401


def test_mcp_endpoint_accepts_valid_mcp_token_handshake() -> None:
    with _build_test_client() as client:
        resp = client.post(
            "/mcp/",
            headers={
                "Authorization": "Bearer osk_mcp_valid_token",
                "Accept": "application/json, text/event-stream",
            },
            json={
                "jsonrpc": "2.0",
                "id": 1,
                "method": "initialize",
                "params": {
                    "protocolVersion": "2024-11-05",
                    "capabilities": {},
                    "clientInfo": {"name": "pytest-client", "version": "1.0.0"},
                },
            },
        )
        assert resp.status_code == 200
        assert "OSKnow" in resp.text


@pytest.mark.anyio
async def test_mcp_server_registers_all_6_required_tools() -> None:
    from src.mcp_app import create_mcp_server

    internal = InternalServiceClient("http://core:8082", "http://search-service:8085")
    mcp = create_mcp_server(internal)
    tools = await mcp.list_tools()
    names = {tool.name for tool in tools}
    assert names == {
        "list_collections",
        "search_knowledge",
        "search_by_collection",
        "get_document",
        "get_document_content",
        "get_related_documents",
    }


def _init_payload() -> dict[str, object]:
    return {
        "jsonrpc": "2.0",
        "id": 1,
        "method": "initialize",
        "params": {
            "protocolVersion": "2024-11-05",
            "capabilities": {},
            "clientInfo": {"name": "pytest-client", "version": "1.0.0"},
        },
    }


def test_mcp_dns_rebinding_protection_blocks_untrusted_host_and_origin() -> None:
    headers = {
        "Authorization": "Bearer osk_mcp_valid_token",
        "Accept": "application/json, text/event-stream",
    }

    with _build_test_client(base_url="http://evil.attacker.com") as client:
        resp = client.post("/mcp/", headers=headers, json=_init_payload())
        assert resp.status_code == 421

    with _build_test_client(base_url="http://localhost:8086") as client:
        bad_origin = client.post(
            "/mcp/",
            headers={**headers, "Origin": "https://evil.attacker.com"},
            json=_init_payload(),
        )
        assert bad_origin.status_code == 403

        ok_host = client.post("/mcp/", headers=headers, json=_init_payload())
        assert ok_host.status_code == 200

    with _build_test_client(base_url="http://osknow-mcp-server:8086") as client:
        ok_internal = client.post("/mcp/", headers=headers, json=_init_payload())
        assert ok_internal.status_code == 200

    with _build_test_client(
        base_url="https://mcp.custom.local",
        allowed_hosts=["mcp.custom.local"],
        allowed_origins=["https://app.custom.local"],
    ) as client:
        ok_custom = client.post(
            "/mcp/",
            headers={**headers, "Origin": "https://app.custom.local"},
            json=_init_payload(),
        )
        assert ok_custom.status_code == 200


def test_mcp_rate_limit_enforces_429_retry_after_and_resets_after_window() -> None:
    now = [1000.0]

    with _build_test_client(
        rate_limit_rpm=2,
        rate_limit_window_seconds=60.0,
        rate_limit_clock=lambda: now[0],
    ) as client:
        headers = {
            "Authorization": "Bearer osk_mcp_valid_token",
            "Accept": "application/json, text/event-stream",
        }
        assert client.post("/mcp/", headers=headers, json=_init_payload()).status_code == 200
        assert client.post("/mcp/", headers=headers, json=_init_payload()).status_code == 200

        limited = client.post("/mcp/", headers=headers, json=_init_payload())
        assert limited.status_code == 429
        assert int(limited.headers["Retry-After"]) >= 1

        # Outro cliente (IP diferente sem token) tem bucket independente
        other = client.post(
            "/mcp/",
            headers={"X-Forwarded-For": "203.0.113.10"},
            json={"jsonrpc": "2.0", "id": 1, "method": "initialize"},
        )
        assert other.status_code == 401

        # Avança o relógio além da janela -> bucket renovado
        now[0] += 61.0
        assert client.post("/mcp/", headers=headers, json=_init_payload()).status_code == 200


def test_mcp_rate_limit_evicts_entries_respecting_max_entries() -> None:
    now = [100.0]

    async def _noop_app(_scope: object, _receive: object, _send: object) -> None:
        return None

    mw = MCPRateLimitMiddleware(
        _noop_app,
        rpm=5,
        window_seconds=60.0,
        max_entries=3,
        clock=lambda: now[0],
    )
    for idx in range(10):
        allowed, _ = mw._consume(f"tok:key-{idx}")
        assert allowed is True
        assert len(mw._buckets) <= 3


def test_mcp_rate_limit_can_be_disabled_with_zero_rpm() -> None:
    with _build_test_client(rate_limit_rpm=0) as client:
        for _ in range(5):
            resp = client.post("/mcp/", json={"jsonrpc": "2.0", "id": 1, "method": "initialize"})
            assert resp.status_code == 401


def test_mcp_rate_limit_ignores_spoofed_xff_from_untrusted_client() -> None:
    now = [2000.0]

    # Cliente não-confiável tentando forjar X-Forwarded-For / X-Real-IP não burla o rate limit
    with _build_test_client(
        rate_limit_rpm=2,
        rate_limit_window_seconds=60.0,
        rate_limit_clock=lambda: now[0],
        client=("203.0.113.10", 50000),
    ) as client:
        r1 = client.post(
            "/mcp/",
            headers={"X-Forwarded-For": "1.2.3.4", "X-Real-IP": "1.2.3.4"},
            json={"jsonrpc": "2.0", "id": 1, "method": "initialize"},
        )
        r2 = client.post(
            "/mcp/",
            headers={"X-Forwarded-For": "1.2.3.5", "X-Real-IP": "1.2.3.5"},
            json={"jsonrpc": "2.0", "id": 1, "method": "initialize"},
        )
        r3 = client.post(
            "/mcp/",
            headers={"X-Forwarded-For": "1.2.3.6", "X-Real-IP": "1.2.3.6"},
            json={"jsonrpc": "2.0", "id": 1, "method": "initialize"},
        )
        assert r1.status_code == 401
        assert r2.status_code == 401
        assert r3.status_code == 429
        assert int(r3.headers["Retry-After"]) >= 1

    # Proxy confiável (rede Docker) -> ProxyHeadersMiddleware sanitiza scope['client'] antes
    with _build_test_client(
        rate_limit_rpm=1,
        rate_limit_window_seconds=60.0,
        rate_limit_clock=lambda: now[0],
        client=("172.24.0.2", 50000),
    ) as client:
        c1_first = client.post(
            "/mcp/",
            headers={"X-Forwarded-For": "198.51.100.1"},
            json={"jsonrpc": "2.0", "id": 1, "method": "initialize"},
        )
        c1_second = client.post(
            "/mcp/",
            headers={"X-Forwarded-For": "198.51.100.1"},
            json={"jsonrpc": "2.0", "id": 1, "method": "initialize"},
        )
        c2_first = client.post(
            "/mcp/",
            headers={"X-Forwarded-For": "198.51.100.2"},
            json={"jsonrpc": "2.0", "id": 1, "method": "initialize"},
        )
        assert c1_first.status_code == 401
        assert c1_second.status_code == 429
        assert c2_first.status_code == 401


def test_mcp_redirect_respects_x_forwarded_proto_https_for_trusted_proxy() -> None:
    # Proxy confiável (rede privada Docker) -> redirect /mcp -> https://.../mcp/ (sem downgrade)
    with _build_test_client(
        base_url="http://mcp.example.com",
        allowed_hosts=["mcp.example.com"],
        client=("172.24.0.2", 50000),
    ) as client:
        resp = client.post(
            "/mcp",
            headers={
                "Authorization": "Bearer osk_mcp_valid_token",
                "X-Forwarded-Proto": "https",
                "X-Forwarded-For": "198.51.100.42",
            },
            json=_init_payload(),
            follow_redirects=False,
        )
        assert resp.status_code in (307, 308)
        location = resp.headers["location"]
        assert location.startswith("https://mcp.example.com/mcp/")
        assert not location.startswith("http://")

    # IP externo não confiável -> X-Forwarded-Proto spoofado não é aceito
    with _build_test_client(
        base_url="http://mcp.example.com",
        allowed_hosts=["mcp.example.com"],
        client=("203.0.113.10", 50000),
    ) as client:
        resp_untrusted = client.post(
            "/mcp",
            headers={
                "Authorization": "Bearer osk_mcp_valid_token",
                "X-Forwarded-Proto": "https",
            },
            json=_init_payload(),
            follow_redirects=False,
        )
        assert resp_untrusted.status_code in (307, 308)
        assert resp_untrusted.headers["location"].startswith("http://mcp.example.com/mcp/")
