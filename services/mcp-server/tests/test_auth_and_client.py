"""Testes unitários do AuthClient e InternalServiceClient."""

from __future__ import annotations

import json

import httpx
import pytest

from src.auth_client import AuthClient, MCPAuthError, extract_bearer_token
from src.internal_client import InternalServiceClient
from src.models import MCPTokenContext, MCPTokenScopes


def test_extract_bearer_token_rejects_missing_and_rest_api_keys() -> None:
    with pytest.raises(MCPAuthError) as exc_missing:
        extract_bearer_token(None)
    assert exc_missing.value.status_code == 401

    with pytest.raises(MCPAuthError) as exc_scheme:
        extract_bearer_token("Basic abc")
    assert exc_scheme.value.status_code == 401

    for prefix in ("osk_live_secret123", "osk_api_secret456"):
        with pytest.raises(MCPAuthError) as exc_api_key:
            extract_bearer_token(f"Bearer {prefix}")
        assert exc_api_key.value.status_code == 403

    assert extract_bearer_token("Bearer osk_mcp_valid") == "osk_mcp_valid"


@pytest.mark.anyio
async def test_auth_client_validates_mcp_token_and_rejects_rest_key() -> None:
    def _handler(request: httpx.Request) -> httpx.Response:
        if request.url.path == "/internal/mcp-tokens/validate":
            body = json.loads(request.content.decode("utf-8"))
            if body["token"] == "osk_mcp_good":
                return httpx.Response(
                    200,
                    json={
                        "valid": True,
                        "token_id": "tok-1",
                        "workspace_id": "ws-1",
                        "user_id": "usr-1",
                        "role": "Membro",
                        "read_only": True,
                        "declared_scopes": {"collection_ids": ["col-1"], "notebook_ids": []},
                        "effective_scopes": {"collection_ids": ["col-1"], "notebook_ids": ["nb-1"]},
                    },
                )
            if body["token"] == "osk_other_channel":
                return httpx.Response(403, json={"error": "channel mismatch"})
            return httpx.Response(401, json={"error": "unauthorized"})
        return httpx.Response(404)

    client = AuthClient("http://auth:8081", transport=httpx.MockTransport(_handler))

    ctx = await client.validate_mcp_token("osk_mcp_good", correlation_id="corr-mcp-1")
    assert ctx.user_id == "usr-1"
    assert ctx.workspace_id == "ws-1"
    assert ctx.read_only is True
    assert ctx.effective_scopes.collection_ids == ["col-1"]
    assert ctx.effective_scopes.notebook_ids == ["nb-1"]
    assert ctx.correlation_id == "corr-mcp-1"

    with pytest.raises(MCPAuthError) as exc_rest:
        await client.validate_mcp_token("osk_live_abc")
    assert exc_rest.value.status_code == 403

    with pytest.raises(MCPAuthError) as exc_mismatch:
        await client.validate_mcp_token("osk_other_channel")
    assert exc_mismatch.value.status_code == 403

    with pytest.raises(MCPAuthError) as exc_invalid:
        await client.validate_mcp_token("osk_mcp_revoked")
    assert exc_invalid.value.status_code == 401


@pytest.mark.anyio
async def test_internal_service_client_injects_identity_headers() -> None:
    captured_headers: list[dict[str, str]] = []

    def _core_handler(request: httpx.Request) -> httpx.Response:
        captured_headers.append(dict(request.headers))
        return httpx.Response(200, json={"collections": []})

    def _search_handler(request: httpx.Request) -> httpx.Response:
        captured_headers.append(dict(request.headers))
        return httpx.Response(200, json={"items": [], "total": 0})

    internal = InternalServiceClient(
        core_service_url="http://core:8082",
        search_service_url="http://search-service:8085",
        core_transport=httpx.MockTransport(_core_handler),
        search_transport=httpx.MockTransport(_search_handler),
    )
    ctx = MCPTokenContext(
        valid=True,
        token_id="tok-1",
        workspace_id="ws-1",
        user_id="usr-1",
        read_only=True,
        effective_scopes=MCPTokenScopes(collection_ids=["col-1"]),
        correlation_id="corr-xyz",
    )

    await internal.get_core(ctx, "/api/v1/workspaces/ws-1/collections")
    await internal.post_search(ctx, "/api/v1/workspaces/ws-1/search", {"query": "osknow"})

    assert len(captured_headers) == 2
    for hdrs in captured_headers:
        assert hdrs["x-user-id"] == "usr-1"
        assert hdrs["x-tenant-id"] == "ws-1"
        assert hdrs["x-correlation-id"] == "corr-xyz"


@pytest.mark.anyio
@pytest.mark.parametrize(
    "bad_path",
    [
        "/api/v1/workspaces/ws-1/documents/../../ws-2/documents/1",
        "/api/v1/workspaces/ws-1/documents/%2e%2e/secret",
        "/api/v1/workspaces/ws-1/documents/%2E%2E/secret",
        "/api/v1/workspaces/ws-1\\documents\\1",
        "/api/v1/workspaces/ws-1/documents/%5csecret",
        "/api/v1/workspaces/other-ws/collections",
        "api/v1/workspaces/ws-1/collections",
    ],
)
async def test_internal_service_client_rejects_traversal_and_cross_workspace_paths(
    bad_path: str,
) -> None:
    called = False

    def _handler(_request: httpx.Request) -> httpx.Response:
        nonlocal called
        called = True
        return httpx.Response(200, json={})

    internal = InternalServiceClient(
        core_service_url="http://core:8082",
        search_service_url="http://search-service:8085",
        core_transport=httpx.MockTransport(_handler),
        search_transport=httpx.MockTransport(_handler),
    )
    ctx = MCPTokenContext(
        valid=True,
        token_id="tok-1",
        workspace_id="ws-1",
        user_id="usr-1",
        read_only=True,
        effective_scopes=MCPTokenScopes(),
        correlation_id="corr-1",
    )

    with pytest.raises(ValueError):
        await internal.get_core(ctx, bad_path)
    assert called is False
