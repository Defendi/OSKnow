"""Testes unitários das 6 ferramentas MCP, escopos, proveniência e bloqueio read_only."""

from __future__ import annotations

import json
from typing import Any

import httpx
import pytest

from src.internal_client import InternalServiceClient
from src.models import MCPTokenContext, MCPTokenScopes
from src.tools import MCPKnowledgeTools, MCPToolAccessError, ensure_write_allowed


def _build_client_and_tools() -> MCPKnowledgeTools:
    collections = [
        {"id": "col-allowed", "name": "Arquitetura", "description": "Docs técnicos"},
        {"id": "col-secret", "name": "RH Confidencial", "description": "Restrito"},
    ]
    notebooks = [
        {"id": "nb-allowed", "collection_id": "col-allowed", "name": "Especificações"},
        {"id": "nb-secret", "collection_id": "col-secret", "name": "Folha"},
    ]
    documents: dict[str, dict[str, Any]] = {
        "doc-1": {
            "id": "doc-1",
            "workspace_id": "ws-1",
            "notebook_id": "nb-allowed",
            "title": "ADR-001",
            "origin": "manual",
            "current_version": 2,
            "categories": ["arquitetura"],
            "tags": ["adr"],
            "content": "0123456789ABCDEFGHIJ",
            "content_format": "markdown",
        },
        "doc-secret": {
            "id": "doc-secret",
            "workspace_id": "ws-1",
            "notebook_id": "nb-secret",
            "title": "Salários",
            "origin": "import:pdf",
            "current_version": 1,
            "categories": [],
            "tags": [],
            "content": "Confidencial",
            "content_format": "markdown",
        },
    }
    versions: dict[tuple[str, int], dict[str, Any]] = {
        ("doc-1", 1): {
            "id": "ver-1",
            "document_id": "doc-1",
            "version_number": 1,
            "title": "ADR-001 (v1)",
            "content": "Versao inicial",
            "content_format": "markdown",
            "origin": "manual",
        }
    }
    relations = [
        {
            "id": "rel-1",
            "source_document_id": "doc-1",
            "target_document_id": "doc-1",
            "relation_type": "related",
        },
        {
            "id": "rel-2",
            "source_document_id": "doc-1",
            "target_document_id": "doc-secret",
            "relation_type": "references",
        },
    ]

    def _core_handler(request: httpx.Request) -> httpx.Response:
        path = request.url.path
        if path == "/api/v1/workspaces/ws-1/collections":
            return httpx.Response(200, json={"collections": collections})
        if path == "/api/v1/workspaces/ws-1/notebooks":
            return httpx.Response(200, json={"notebooks": notebooks})
        if path.startswith("/api/v1/workspaces/ws-1/documents/") and path.endswith("/relations"):
            return httpx.Response(200, json={"relations": relations})
        if "/versions/" in path:
            parts = path.split("/")
            doc_id = parts[-3]
            ver_num = int(parts[-1])
            ver = versions.get((doc_id, ver_num))
            if ver is None:
                return httpx.Response(404, json={"error": "not found"})
            return httpx.Response(200, json={"version": ver})
        if path.startswith("/api/v1/workspaces/ws-1/documents/"):
            doc_id = path.rsplit("/", 1)[-1]
            doc = documents.get(doc_id)
            if doc is None:
                return httpx.Response(404, json={"error": "not found"})
            return httpx.Response(200, json={"document": doc})
        return httpx.Response(404)

    def _search_handler(request: httpx.Request) -> httpx.Response:
        if request.url.path == "/api/v1/workspaces/ws-1/search":
            body = json.loads(request.content.decode("utf-8"))
            all_hits = [
                {
                    "document_id": "doc-1",
                    "workspace_id": "ws-1",
                    "notebook_id": "nb-allowed",
                    "title": "ADR-001",
                    "origin": "manual",
                    "current_version": 2,
                    "score": 0.95,
                    "snippet": "Arquitetura base",
                    "tags": ["adr"],
                },
                {
                    "document_id": "doc-secret",
                    "workspace_id": "ws-1",
                    "notebook_id": "nb-secret",
                    "title": "Salários",
                    "origin": "import:pdf",
                    "current_version": 1,
                    "score": 0.90,
                    "snippet": "Confidencial",
                    "tags": [],
                },
            ]
            if body.get("collection_id") == "col-allowed":
                all_hits = [all_hits[0]]
            return httpx.Response(
                200,
                json={
                    "mode": body.get("mode", "hybrid"),
                    "total": len(all_hits),
                    "items": all_hits,
                },
            )
        return httpx.Response(404)

    client = InternalServiceClient(
        core_service_url="http://core:8082",
        search_service_url="http://search-service:8085",
        core_transport=httpx.MockTransport(_core_handler),
        search_transport=httpx.MockTransport(_search_handler),
    )
    return MCPKnowledgeTools(client)


def _scoped_ctx(read_only: bool = True) -> MCPTokenContext:
    return MCPTokenContext(
        valid=True,
        token_id="tok-1",
        workspace_id="ws-1",
        user_id="usr-1",
        read_only=read_only,
        declared_scopes=MCPTokenScopes(collection_ids=["col-allowed"], notebook_ids=[]),
        effective_scopes=MCPTokenScopes(collection_ids=["col-allowed"], notebook_ids=[]),
        correlation_id="corr-1",
    )


@pytest.mark.anyio
async def test_list_collections_respects_scopes_and_pagination() -> None:
    tools = _build_client_and_tools()
    ctx = _scoped_ctx()

    result = await tools.list_collections(ctx, limit=1, offset=0)
    assert result["total"] == 1
    assert result["has_more"] is False
    assert len(result["items"]) == 1
    assert result["items"][0]["id"] == "col-allowed"
    assert [nb["id"] for nb in result["items"][0]["notebooks"]] == ["nb-allowed"]


@pytest.mark.anyio
async def test_search_knowledge_and_search_by_collection_enforce_scopes_and_provenance() -> None:
    tools = _build_client_and_tools()
    ctx = _scoped_ctx()

    res = await tools.search_knowledge(ctx, query="arquitetura")
    assert res["total"] == 1
    assert res["items"][0]["document_id"] == "doc-1"
    assert res["items"][0]["version"] == 2
    assert res["items"][0]["origin"] == "manual"

    with pytest.raises(MCPToolAccessError) as exc_nb:
        await tools.search_knowledge(ctx, query="folha", notebook_id="nb-secret")
    assert exc_nb.value.code == "forbidden"

    col_res = await tools.search_by_collection(ctx, collection_id="col-allowed", query="adr")
    assert col_res["total"] == 1
    assert col_res["items"][0]["document_id"] == "doc-1"

    with pytest.raises(MCPToolAccessError) as exc_col:
        await tools.search_by_collection(ctx, collection_id="col-secret", query="folha")
    assert exc_col.value.code == "forbidden"


@pytest.mark.anyio
async def test_get_document_and_content_enforce_scope_and_slice_versions() -> None:
    tools = _build_client_and_tools()
    ctx = _scoped_ctx()

    meta = await tools.get_document(ctx, "doc-1")
    assert meta["document_id"] == "doc-1"
    assert meta["version"] == 2
    assert meta["origin"] == "manual"

    with pytest.raises(MCPToolAccessError) as exc_doc:
        await tools.get_document(ctx, "doc-secret")
    assert exc_doc.value.code == "forbidden"

    chunk = await tools.get_document_content(ctx, "doc-1", max_chars=10, offset=5)
    assert chunk["content"] == "56789ABCDE"
    assert chunk["has_more"] is True
    assert chunk["total_chars"] == 20
    assert chunk["version"] == 2
    assert chunk["origin"] == "manual"

    v1 = await tools.get_document_content(ctx, "doc-1", version=1)
    assert v1["version"] == 1
    assert v1["content"] == "Versao inicial"


@pytest.mark.anyio
async def test_get_related_documents_omits_out_of_scope_relations() -> None:
    tools = _build_client_and_tools()
    ctx = _scoped_ctx()

    rels = await tools.get_related_documents(ctx, "doc-1")
    assert rels["total"] == 1
    assert len(rels["items"]) == 1
    assert rels["items"][0]["document_id"] == "doc-1"
    assert rels["items"][0]["version"] == 2
    assert rels["items"][0]["origin"] == "manual"


def test_ensure_write_allowed_blocks_read_only_token() -> None:
    with pytest.raises(MCPToolAccessError) as exc_ro:
        ensure_write_allowed(_scoped_ctx(read_only=True))
    assert exc_ro.value.code == "forbidden"

    ensure_write_allowed(_scoped_ctx(read_only=False))
