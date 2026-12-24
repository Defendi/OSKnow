"""Testes unitários das 6 ferramentas MCP, escopos, proveniência e bloqueio read_only."""

from __future__ import annotations

import json
from typing import Any

import httpx
import pytest

from src.internal_client import InternalServiceClient
from src.models import MCPTokenContext, MCPTokenScopes
from src.tools import MCPKnowledgeTools, MCPToolAccessError, _validate_uuid, ensure_write_allowed

COL_ALLOWED = "11111111-1111-1111-1111-111111111111"
COL_SECRET = "22222222-2222-2222-2222-222222222222"
NB_ALLOWED = "33333333-3333-3333-3333-333333333333"
NB_OTHER_IN_ALLOWED_COL = "33333333-3333-3333-3333-333333333334"
NB_SECRET = "44444444-4444-4444-4444-444444444444"
DOC_1 = "55555555-5555-5555-5555-555555555555"
DOC_2_IN_OTHER_NB = "55555555-5555-5555-5555-555555555556"
DOC_SECRET = "66666666-6666-6666-6666-666666666666"


def _build_client_and_tools() -> MCPKnowledgeTools:
    collections = [
        {"id": COL_ALLOWED, "name": "Arquitetura", "description": "Docs técnicos"},
        {"id": COL_SECRET, "name": "RH Confidencial", "description": "Restrito"},
    ]
    notebooks = [
        {"id": NB_ALLOWED, "collection_id": COL_ALLOWED, "name": "Especificações"},
        {"id": NB_OTHER_IN_ALLOWED_COL, "collection_id": COL_ALLOWED, "name": "Privado"},
        {"id": NB_SECRET, "collection_id": COL_SECRET, "name": "Folha"},
    ]
    documents: dict[str, dict[str, Any]] = {
        DOC_1: {
            "id": DOC_1,
            "workspace_id": "ws-1",
            "notebook_id": NB_ALLOWED,
            "title": "ADR-001",
            "origin": "manual",
            "current_version": 2,
            "categories": ["arquitetura"],
            "tags": ["adr"],
            "content": "0123456789ABCDEFGHIJ",
            "content_format": "markdown",
        },
        DOC_SECRET: {
            "id": DOC_SECRET,
            "workspace_id": "ws-1",
            "notebook_id": NB_SECRET,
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
        (DOC_1, 1): {
            "id": "ver-1",
            "document_id": DOC_1,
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
            "source_document_id": DOC_1,
            "target_document_id": DOC_1,
            "relation_type": "related",
        },
        {
            "id": "rel-2",
            "source_document_id": DOC_1,
            "target_document_id": DOC_SECRET,
            "relation_type": "references",
        },
        {
            "id": "rel-bad",
            "source_document_id": DOC_1,
            "target_document_id": "../../other-ws/documents/x",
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
                    "document_id": DOC_1,
                    "workspace_id": "ws-1",
                    "notebook_id": NB_ALLOWED,
                    "title": "ADR-001",
                    "origin": "manual",
                    "current_version": 2,
                    "score": 0.95,
                    "snippet": "Arquitetura base",
                    "tags": ["adr"],
                },
                {
                    "document_id": DOC_2_IN_OTHER_NB,
                    "workspace_id": "ws-1",
                    "notebook_id": NB_OTHER_IN_ALLOWED_COL,
                    "title": "ADR-Privado",
                    "origin": "manual",
                    "current_version": 1,
                    "score": 0.92,
                    "snippet": "Caderno restrito na mesma colecao",
                    "tags": [],
                },
                {
                    "document_id": DOC_SECRET,
                    "workspace_id": "ws-1",
                    "notebook_id": NB_SECRET,
                    "title": "Salários",
                    "origin": "import:pdf",
                    "current_version": 1,
                    "score": 0.90,
                    "snippet": "Confidencial",
                    "tags": [],
                },
            ]
            if body.get("collection_id") == COL_ALLOWED:
                col_hits = [all_hits[0], all_hits[1]]
                return httpx.Response(
                    200,
                    json={
                        "mode": body.get("mode", "hybrid"),
                        "total": 42,  # Simula contagem global maior fora do escopo do token
                        "items": col_hits,
                    },
                )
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
        declared_scopes=MCPTokenScopes(collection_ids=[COL_ALLOWED], notebook_ids=[]),
        effective_scopes=MCPTokenScopes(collection_ids=[COL_ALLOWED], notebook_ids=[]),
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
    assert result["items"][0]["id"] == COL_ALLOWED
    assert [nb["id"] for nb in result["items"][0]["notebooks"]] == [
        NB_ALLOWED,
        NB_OTHER_IN_ALLOWED_COL,
    ]


@pytest.mark.anyio
async def test_search_knowledge_and_search_by_collection_enforce_scopes_and_provenance() -> None:
    tools = _build_client_and_tools()
    ctx = _scoped_ctx()

    res = await tools.search_knowledge(ctx, query="arquitetura")
    assert res["total"] == 2
    assert res["items"][0]["document_id"] == DOC_1
    assert res["items"][0]["version"] == 2
    assert res["items"][0]["origin"] == "manual"

    with pytest.raises(MCPToolAccessError) as exc_nb:
        await tools.search_knowledge(ctx, query="folha", notebook_id=NB_SECRET)
    assert exc_nb.value.code == "forbidden"

    col_res = await tools.search_by_collection(ctx, collection_id=COL_ALLOWED, query="adr")
    assert col_res["total"] == 2
    assert col_res["items"][0]["document_id"] == DOC_1

    with pytest.raises(MCPToolAccessError) as exc_col:
        await tools.search_by_collection(ctx, collection_id=COL_SECRET, query="folha")
    assert exc_col.value.code == "forbidden"


@pytest.mark.anyio
async def test_search_by_collection_scoped_notebook_does_not_leak_global_total() -> None:
    tools = _build_client_and_tools()
    nb_scoped_ctx = MCPTokenContext(
        valid=True,
        token_id="tok-nb",
        workspace_id="ws-1",
        user_id="usr-1",
        read_only=True,
        declared_scopes=MCPTokenScopes(collection_ids=[], notebook_ids=[NB_ALLOWED]),
        effective_scopes=MCPTokenScopes(collection_ids=[], notebook_ids=[NB_ALLOWED]),
        correlation_id="corr-nb",
    )

    col_res = await tools.search_by_collection(
        nb_scoped_ctx, collection_id=COL_ALLOWED, query="adr", limit=10, offset=0
    )
    assert col_res["total"] == 1
    assert col_res["has_more"] is False
    assert [item["document_id"] for item in col_res["items"]] == [DOC_1]


@pytest.mark.anyio
async def test_get_document_and_content_enforce_scope_and_slice_versions() -> None:
    tools = _build_client_and_tools()
    ctx = _scoped_ctx()

    meta = await tools.get_document(ctx, DOC_1)
    assert meta["document_id"] == DOC_1
    assert meta["version"] == 2
    assert meta["origin"] == "manual"

    with pytest.raises(MCPToolAccessError) as exc_doc:
        await tools.get_document(ctx, DOC_SECRET)
    assert exc_doc.value.code == "forbidden"

    chunk = await tools.get_document_content(ctx, DOC_1, max_chars=10, offset=5)
    assert chunk["content"] == "56789ABCDE"
    assert chunk["has_more"] is True
    assert chunk["total_chars"] == 20
    assert chunk["version"] == 2
    assert chunk["origin"] == "manual"

    v1 = await tools.get_document_content(ctx, DOC_1, version=1)
    assert v1["version"] == 1
    assert v1["content"] == "Versao inicial"


@pytest.mark.anyio
async def test_get_related_documents_omits_out_of_scope_and_malformed_relations() -> None:
    tools = _build_client_and_tools()
    ctx = _scoped_ctx()

    rels = await tools.get_related_documents(ctx, DOC_1)
    assert rels["total"] == 1
    assert len(rels["items"]) == 1
    assert rels["items"][0]["document_id"] == DOC_1
    assert rels["items"][0]["version"] == 2
    assert rels["items"][0]["origin"] == "manual"


@pytest.mark.anyio
async def test_tools_reject_invalid_uuids_and_invalid_version() -> None:
    tools = _build_client_and_tools()
    ctx = _scoped_ctx()

    assert _validate_uuid(DOC_1.upper(), "document_id") == DOC_1

    bad_ids = [
        "../other-ws/documents/1",
        "not-a-uuid",
        "%2e%2e/secret",
        "",
        "doc-1",
    ]
    for bad in bad_ids:
        with pytest.raises(ValueError, match="notebook_id"):
            await tools.search_knowledge(ctx, query="q", notebook_id=bad)
        with pytest.raises(ValueError, match="collection_id"):
            await tools.search_by_collection(ctx, collection_id=bad, query="q")
        with pytest.raises(ValueError, match="document_id"):
            await tools.get_document(ctx, bad)
        with pytest.raises(ValueError, match="document_id"):
            await tools.get_document_content(ctx, bad)
        with pytest.raises(ValueError, match="document_id"):
            await tools.get_related_documents(ctx, bad)

    for bad_ver in (0, -1, -99, True):
        with pytest.raises(ValueError, match="version"):
            await tools.get_document_content(ctx, DOC_1, version=bad_ver)


def test_ensure_write_allowed_blocks_read_only_token() -> None:
    with pytest.raises(MCPToolAccessError) as exc_ro:
        ensure_write_allowed(_scoped_ctx(read_only=True))
    assert exc_ro.value.code == "forbidden"

    ensure_write_allowed(_scoped_ctx(read_only=False))
