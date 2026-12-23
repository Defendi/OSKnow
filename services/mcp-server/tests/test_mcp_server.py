"""Testes do servidor ASGI FastMCP (/health e autenticação de /mcp)."""

from __future__ import annotations

import json

import httpx
import pytest
from starlette.testclient import TestClient

from src.auth_client import AuthClient
from src.internal_client import InternalServiceClient
from src.mcp_app import create_asgi_app


def _build_test_client(
    auth_up: bool = True,
    core_up: bool = True,
    search_up: bool = True,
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
    app = create_asgi_app(auth_client=auth_client, internal_client=internal_client)
    return TestClient(app)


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
