"""Servidor FastMCP com middleware fail-closed de Token MCP e /health."""

from __future__ import annotations

import asyncio
import contextlib
import logging
import time
import uuid
from collections.abc import AsyncIterator
from typing import Any

from mcp.server.fastmcp import FastMCP
from mcp.server.transport_security import TransportSecuritySettings
from starlette.applications import Starlette
from starlette.middleware.base import BaseHTTPMiddleware, RequestResponseEndpoint
from starlette.requests import Request
from starlette.responses import JSONResponse, PlainTextResponse, Response
from starlette.routing import Mount, Route
from starlette.types import ASGIApp, Receive, Scope, Send

from src.audit_publisher import AuditEmitter, AuditEvent, mask_credential_prefix
from src.auth_client import AuthClient, MCPAuthError, extract_bearer_token
from src.internal_client import InternalServiceClient
from src.logging_utils import clear_correlation_id, set_correlation_id
from src.models import MCPTokenContext, clear_mcp_context, get_mcp_context, set_mcp_context
from src.observability import (
    METRICS,
    build_or_advance_traceparent,
    clear_traceparent,
    normalize_http_path,
    set_traceparent,
)
from src.tools import MCPKnowledgeTools, MCPToolAccessError

logger = logging.getLogger(__name__)


class MCPAuthMiddleware:
    """Middleware ASGI fail-closed para validar Tokens MCP e rejeitar API Keys REST."""

    def __init__(
        self,
        app: ASGIApp,
        auth_client: AuthClient,
        audit_emitter: AuditEmitter | None = None,
    ) -> None:
        self._app = app
        self._auth_client = auth_client
        self._audit = audit_emitter

    async def __call__(self, scope: Scope, receive: Receive, send: Send) -> None:
        if scope["type"] != "http":
            await self._app(scope, receive, send)
            return

        headers = {
            k.decode("latin-1").lower(): v.decode("latin-1") for k, v in scope.get("headers", [])
        }
        correlation_id = headers.get("x-correlation-id", "").strip() or str(uuid.uuid4())
        set_correlation_id(correlation_id)

        try:
            token = extract_bearer_token(headers.get("authorization"))
            context = await self._auth_client.validate_mcp_token(
                token=token,
                correlation_id=correlation_id,
            )
            set_mcp_context(context)
            await self._app(scope, receive, send)
        except MCPAuthError as exc:
            logger.warning(
                "mcp_auth_rejected",
                extra={"status_code": exc.status_code, "reason": exc.detail},
            )
            if self._audit is not None:
                auth_hdr = headers.get("authorization", "")
                raw_tok = auth_hdr.split(None, 1)[1].strip() if " " in auth_hdr else ""
                self._audit.emit(
                    AuditEvent.create(
                        workspace_id="unknown",
                        actor_id="unknown",
                        credential_prefix=mask_credential_prefix(raw_tok),
                        resource_type="mcp_auth",
                        action="mcp_auth",
                        outcome="negado",
                        resource_id="",
                        correlation_id=correlation_id,
                        metadata={"status_code": exc.status_code, "reason": exc.detail},
                    )
                )
            response = JSONResponse(
                status_code=exc.status_code,
                content={"error": exc.detail},
                headers={"X-Correlation-ID": correlation_id},
            )
            await response(scope, receive, send)
        finally:
            clear_mcp_context()
            clear_correlation_id()


def _require_context() -> MCPTokenContext:
    ctx = get_mcp_context()
    if ctx is None:
        raise MCPToolAccessError("unauthorized", "contexto de token MCP ausente")
    return ctx


def create_mcp_server(
    internal_client: InternalServiceClient,
    audit_emitter: AuditEmitter | None = None,
) -> FastMCP:
    """Instancia o servidor FastMCP do OSKnow com as 6 ferramentas padronizadas."""
    mcp = FastMCP(
        "OSKnow",
        streamable_http_path="/",
        transport_security=TransportSecuritySettings(enable_dns_rebinding_protection=False),
    )
    tools = MCPKnowledgeTools(internal_client, audit_emitter=audit_emitter)

    @mcp.tool(
        name="list_collections",
        description="Lista colecoes e cadernos autorizados no escopo do token MCP com paginacao.",
    )
    async def list_collections(limit: int = 20, offset: int = 0) -> dict[str, Any]:
        return await tools.list_collections(_require_context(), limit=limit, offset=offset)

    @mcp.tool(
        name="search_knowledge",
        description="Busca conhecimento no workspace respeitando os escopos do token MCP.",
    )
    async def search_knowledge(
        query: str,
        mode: str = "hybrid",
        notebook_id: str | None = None,
        tag: str | None = None,
        origin: str | None = None,
        limit: int = 10,
        offset: int = 0,
    ) -> dict[str, Any]:
        return await tools.search_knowledge(
            _require_context(),
            query=query,
            mode=mode,
            notebook_id=notebook_id,
            tag=tag,
            origin=origin,
            limit=limit,
            offset=offset,
        )

    @mcp.tool(
        name="search_by_collection",
        description="Busca conhecimento restrito a uma colecao dentro do escopo do token MCP.",
    )
    async def search_by_collection(
        collection_id: str,
        query: str,
        mode: str = "hybrid",
        limit: int = 10,
        offset: int = 0,
    ) -> dict[str, Any]:
        return await tools.search_by_collection(
            _require_context(),
            collection_id=collection_id,
            query=query,
            mode=mode,
            limit=limit,
            offset=offset,
        )

    @mcp.tool(
        name="get_document",
        description="Obtem metadados e proveniencia de um documento autorizado.",
    )
    async def get_document(document_id: str) -> dict[str, Any]:
        return await tools.get_document(_require_context(), document_id=document_id)

    @mcp.tool(
        name="get_document_content",
        description="Obtem conteudo processado paginado e versao de um documento autorizado.",
    )
    async def get_document_content(
        document_id: str,
        version: int | None = None,
        max_chars: int = 20000,
        offset: int = 0,
    ) -> dict[str, Any]:
        return await tools.get_document_content(
            _require_context(),
            document_id=document_id,
            version=version,
            max_chars=max_chars,
            offset=offset,
        )

    @mcp.tool(
        name="get_related_documents",
        description="Lista documentos relacionados omitindo itens fora do escopo do token MCP.",
    )
    async def get_related_documents(
        document_id: str,
        limit: int = 20,
        offset: int = 0,
    ) -> dict[str, Any]:
        return await tools.get_related_documents(
            _require_context(),
            document_id=document_id,
            limit=limit,
            offset=offset,
        )

    return mcp


def create_asgi_app(
    auth_client: AuthClient,
    internal_client: InternalServiceClient,
    mcp_server: FastMCP | None = None,
    audit_emitter: AuditEmitter | None = None,
) -> Starlette:
    """Monta a aplicação ASGI com /health e /mcp protegido por Token MCP."""
    mcp = mcp_server or create_mcp_server(internal_client, audit_emitter=audit_emitter)
    mcp_http_app = mcp.streamable_http_app()
    protected_mcp = MCPAuthMiddleware(mcp_http_app, auth_client, audit_emitter=audit_emitter)

    async def health(_request: Request) -> JSONResponse:
        auth_ok, core_ok, search_ok = await asyncio.gather(
            auth_client.check_health(),
            internal_client.check_core_health(),
            internal_client.check_search_health(),
        )
        healthy = auth_ok and core_ok and search_ok
        payload: dict[str, Any] = {
            "status": "healthy" if healthy else "unhealthy",
            "auth": "ok" if auth_ok else "unavailable",
            "core": "ok" if core_ok else "unavailable",
            "search-service": "ok" if search_ok else "unavailable",
        }
        return JSONResponse(status_code=200 if healthy else 503, content=payload)

    async def metrics(_request: Request) -> PlainTextResponse:
        return PlainTextResponse(
            content=METRICS.render(),
            media_type="text/plain; version=0.0.4; charset=utf-8",
        )

    class _ObservabilityMiddleware(BaseHTTPMiddleware):
        async def dispatch(
            self,
            request: Request,
            call_next: RequestResponseEndpoint,
        ) -> Response:
            corr_id = request.headers.get("X-Correlation-ID", "").strip() or str(uuid.uuid4())
            traceparent = build_or_advance_traceparent(request.headers.get("traceparent"))
            set_correlation_id(corr_id)
            set_traceparent(traceparent)
            started = time.perf_counter()
            norm_path = normalize_http_path(request.url.path)
            try:
                response = await call_next(request)
                elapsed = time.perf_counter() - started
                status_str = str(response.status_code)
                METRICS.inc_counter(
                    "http_requests_total",
                    "Total de requisicoes HTTP",
                    {"method": request.method, "path": norm_path, "status": status_str},
                )
                METRICS.observe_histogram(
                    "http_request_duration_seconds",
                    "Latencia das requisicoes HTTP em segundos",
                    {"method": request.method, "path": norm_path},
                    elapsed,
                )
                if response.status_code >= 500:
                    METRICS.inc_counter(
                        "http_errors_total",
                        "Total de erros HTTP 5xx",
                        {"method": request.method, "path": norm_path, "status": status_str},
                    )
                response.headers["X-Correlation-ID"] = corr_id
                response.headers["traceparent"] = traceparent
                return response
            finally:
                clear_traceparent()
                clear_correlation_id()

    @contextlib.asynccontextmanager
    async def lifespan(_app: Starlette) -> AsyncIterator[None]:
        async with mcp.session_manager.run():
            yield

    routes = [
        Route("/health", health, methods=["GET"]),
        Route("/metrics", metrics, methods=["GET"]),
        Mount("/mcp", app=protected_mcp),
    ]
    app = Starlette(routes=routes, lifespan=lifespan)
    app.add_middleware(_ObservabilityMiddleware)
    return app
