"""Testes de métricas Prometheus (/metrics) e propagação de traceparent no mcp-server."""

from __future__ import annotations

import httpx
import pytest
from starlette.testclient import TestClient

from src.auth_client import AuthClient
from src.internal_client import InternalServiceClient
from src.mcp_app import create_asgi_app
from src.models import MCPTokenContext, MCPTokenScopes
from src.observability import set_traceparent
from src.tools import MCPKnowledgeTools


def test_metrics_endpoint_and_traceparent_response_headers() -> None:
    def _ok_handler(_request: httpx.Request) -> httpx.Response:
        return httpx.Response(200, json={})

    auth_client = AuthClient("http://auth:8081", transport=httpx.MockTransport(_ok_handler))
    internal = InternalServiceClient(
        "http://core:8082",
        "http://search-service:8085",
        core_transport=httpx.MockTransport(_ok_handler),
        search_transport=httpx.MockTransport(_ok_handler),
    )
    app = create_asgi_app(auth_client=auth_client, internal_client=internal)
    incoming_tp = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"

    with TestClient(app) as client:
        health_resp = client.get(
            "/health",
            headers={"X-Correlation-ID": "corr-mcp-metrics", "traceparent": incoming_tp},
        )
        assert health_resp.status_code == 200
        assert health_resp.headers["X-Correlation-ID"] == "corr-mcp-metrics"
        assert health_resp.headers["traceparent"].startswith("00-4bf92f3577b34da6a3ce929d0e0e4736-")

        metrics_resp = client.get("/metrics")
        assert metrics_resp.status_code == 200
        body = metrics_resp.text
        assert "http_requests_total" in body
        assert "http_request_duration_seconds_bucket" in body


@pytest.mark.anyio
async def test_mcp_tool_metrics_and_internal_traceparent_propagation() -> None:
    captured_traceparent: list[str] = []

    def _core_handler(request: httpx.Request) -> httpx.Response:
        captured_traceparent.append(request.headers.get("traceparent", ""))
        if request.url.path.endswith("/collections"):
            return httpx.Response(200, json={"collections": []})
        return httpx.Response(200, json={"notebooks": []})

    internal = InternalServiceClient(
        "http://core:8082",
        "http://search-service:8085",
        core_transport=httpx.MockTransport(_core_handler),
    )
    tools = MCPKnowledgeTools(internal)
    ctx = MCPTokenContext(
        valid=True,
        token_id="tok-1",
        workspace_id="ws-1",
        user_id="usr-1",
        credential_prefix="osk_mcp_1234...",
        effective_scopes=MCPTokenScopes(),
        correlation_id="corr-1",
    )

    set_traceparent("00-4bf92f3577b34da6a3ce929d0e0e4736-1111111111111111-01")
    await tools.list_collections(ctx)
    assert len(captured_traceparent) == 2
    assert all(
        tp == "00-4bf92f3577b34da6a3ce929d0e0e4736-1111111111111111-01"
        for tp in captured_traceparent
    )

    auth_client = AuthClient("http://auth:8081")
    app = create_asgi_app(auth_client=auth_client, internal_client=internal)
    with TestClient(app) as client:
        body = client.get("/metrics").text
        assert 'mcp_tool_calls_total{outcome="sucesso",tool="list_collections"}' in body
        assert "osk_mcp_" not in body


def test_metrics_endpoint_enforces_bearer_token_and_production_policy() -> None:
    def _ok_handler(_request: httpx.Request) -> httpx.Response:
        return httpx.Response(200, json={})

    auth_client = AuthClient("http://auth:8081", transport=httpx.MockTransport(_ok_handler))
    internal = InternalServiceClient(
        "http://core:8082",
        "http://search-service:8085",
        core_transport=httpx.MockTransport(_ok_handler),
        search_transport=httpx.MockTransport(_ok_handler),
    )

    # 1. Com METRICS_AUTH_TOKEN configurado -> exige Bearer exato
    app_with_token = create_asgi_app(
        auth_client=auth_client,
        internal_client=internal,
        metrics_auth_token="metrics-secret-123",
    )
    with TestClient(app_with_token) as client:
        assert client.get("/metrics").status_code == 401
        assert (
            client.get("/metrics", headers={"Authorization": "Bearer wrong-token"}).status_code
            == 401
        )
        ok_resp = client.get(
            "/metrics", headers={"Authorization": "Bearer metrics-secret-123"}
        )
        assert ok_resp.status_code == 200
        assert "http_requests_total" in ok_resp.text

    # 2. Em produção sem METRICS_AUTH_TOKEN -> fail-closed (403)
    app_prod_no_token = create_asgi_app(
        auth_client=auth_client,
        internal_client=internal,
        metrics_auth_token="",
        app_env="production",
    )
    with TestClient(app_prod_no_token) as client:
        assert client.get("/metrics").status_code == 403
