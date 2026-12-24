"""Testes unitários de sanitização e emissão assíncrona de eventos de auditoria."""

from __future__ import annotations

import json

import httpx
import pytest

from src.audit_publisher import (
    AuditEvent,
    AuditPublisher,
    mask_credential_prefix,
    sanitize_audit_metadata,
)
from src.internal_client import InternalServiceClient
from src.models import MCPTokenContext, MCPTokenScopes
from src.tools import MCPKnowledgeTools, MCPToolAccessError


class RecordingAuditEmitter:
    def __init__(self) -> None:
        self.events: list[AuditEvent] = []

    def emit(self, event: AuditEvent) -> None:
        self.events.append(event)


def test_mask_and_sanitize_audit_metadata_never_expose_raw_secrets() -> None:
    raw_mcp = "osk_mcp_super_secret_token_987654"
    masked = mask_credential_prefix(raw_mcp)
    assert masked.startswith("osk_mcp_")
    assert masked.endswith("...")
    assert "987654" not in masked

    sanitized = sanitize_audit_metadata(
        {
            "authorization": f"Bearer {raw_mcp}",
            "api_key": "osk_live_secret_123456",
            "query": "buscando osk_mcp_leak123 e Bearer abc.def",
            "nested": {"token": "segredo", "safe": "ok"},
            "items": ["osk_api_secret999", "normal"],
        }
    )
    serialized = json.dumps(sanitized)
    assert raw_mcp not in serialized
    assert "osk_live_secret_123456" not in serialized
    assert "osk_mcp_leak123" not in serialized
    assert "osk_api_secret999" not in serialized
    assert "segredo" not in serialized
    assert sanitized["nested"]["safe"] == "ok"


def test_audit_publisher_degrades_safely_without_rabbitmq_url() -> None:
    publisher = AuditPublisher(rabbitmq_url="")
    publisher.start()
    publisher.emit(
        AuditEvent.create(
            workspace_id="ws-1",
            actor_id="usr-1",
            credential_prefix="osk_mcp_1234...",
            resource_type="mcp_tool",
            resource_id="",
            action="list_collections",
            outcome="sucesso",
        )
    )
    publisher.stop()


@pytest.mark.anyio
async def test_mcp_tools_emit_audit_events_for_success_and_denied() -> None:
    col_allowed = "11111111-1111-1111-1111-111111111111"
    col_forbidden = "22222222-2222-2222-2222-222222222222"
    nb_allowed = "33333333-3333-3333-3333-333333333333"

    def _core_handler(request: httpx.Request) -> httpx.Response:
        if request.url.path.endswith("/collections"):
            return httpx.Response(200, json={"collections": [{"id": col_allowed, "name": "C1"}]})
        if request.url.path.endswith("/notebooks"):
            return httpx.Response(
                200,
                json={
                    "notebooks": [
                        {"id": nb_allowed, "collection_id": col_allowed, "name": "N1"}
                    ]
                },
            )
        return httpx.Response(404)

    def _search_handler(_request: httpx.Request) -> httpx.Response:
        return httpx.Response(200, json={"mode": "hybrid", "total": 0, "items": []})

    emitter = RecordingAuditEmitter()
    client = InternalServiceClient(
        core_service_url="http://core:8082",
        search_service_url="http://search-service:8085",
        core_transport=httpx.MockTransport(_core_handler),
        search_transport=httpx.MockTransport(_search_handler),
    )
    tools = MCPKnowledgeTools(client, audit_emitter=emitter)
    ctx = MCPTokenContext(
        valid=True,
        token_id="tok-1",
        workspace_id="ws-1",
        user_id="usr-1",
        credential_prefix="osk_mcp_abcd...",
        declared_scopes=MCPTokenScopes(collection_ids=[col_allowed]),
        effective_scopes=MCPTokenScopes(collection_ids=[col_allowed]),
        correlation_id="corr-audit-1",
    )

    await tools.list_collections(ctx)
    assert len(emitter.events) == 1
    ev_ok = emitter.events[0]
    assert ev_ok.actor_type == "agente"
    assert ev_ok.actor_id == "usr-1"
    assert ev_ok.credential_prefix == "osk_mcp_abcd..."
    assert ev_ok.action == "list_collections"
    assert ev_ok.outcome == "sucesso"
    assert ev_ok.correlation_id == "corr-audit-1"

    with pytest.raises(MCPToolAccessError):
        await tools.search_by_collection(ctx, collection_id=col_forbidden, query="teste")

    assert len(emitter.events) == 2
    ev_denied = emitter.events[1]
    assert ev_denied.action == "search_by_collection"
    assert ev_denied.outcome == "negado"
    assert ev_denied.resource_id == col_forbidden
