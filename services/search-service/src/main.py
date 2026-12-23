"""Aplicação FastAPI do serviço de busca híbrida (OSKnow Search)."""

from __future__ import annotations

import logging
import time
import uuid
from datetime import datetime
from typing import Annotated

import uvicorn
from fastapi import FastAPI, Header, HTTPException, Query, Request, status
from fastapi.responses import JSONResponse, PlainTextResponse

from src.config import Settings, load_settings
from src.embeddings import build_embedding_provider
from src.logging_utils import clear_correlation_id, configure_logging, set_correlation_id
from src.models import SearchMode, SearchRequest, SearchResponse
from src.observability import (
    METRICS,
    build_or_advance_traceparent,
    clear_traceparent,
    normalize_http_path,
    set_traceparent,
)
from src.repository import (
    InvalidFilterError,
    PostgresSearchRepository,
    SearchRepository,
    WorkspaceAccessDeniedError,
)
from src.sanitizer import is_valid_uuid

logger = logging.getLogger(__name__)


def create_app(settings: Settings, repository: SearchRepository) -> FastAPI:
    """Cria a aplicação FastAPI do search-service."""
    app = FastAPI(title="OSKnow Search Service", docs_url=None, redoc_url=None)

    @app.middleware("http")
    async def _correlation_middleware(request: Request, call_next: object) -> object:
        corr_id = request.headers.get("X-Correlation-ID", "").strip() or str(uuid.uuid4())
        traceparent = build_or_advance_traceparent(request.headers.get("traceparent"))
        set_correlation_id(corr_id)
        set_traceparent(traceparent)
        started = time.perf_counter()
        norm_path = normalize_http_path(request.url.path)
        try:
            response = await call_next(request)  # type: ignore[operator]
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

    @app.get("/metrics")
    def metrics() -> PlainTextResponse:
        return PlainTextResponse(
            content=METRICS.render(),
            media_type="text/plain; version=0.0.4; charset=utf-8",
        )

    @app.get("/health")
    def health() -> JSONResponse:
        pg_ok = repository.ping()
        code = status.HTTP_200_OK if pg_ok else status.HTTP_503_SERVICE_UNAVAILABLE
        return JSONResponse(
            status_code=code,
            content={
                "status": "healthy" if pg_ok else "unhealthy",
                "postgres": "ok" if pg_ok else "unavailable",
            },
        )

    @app.get(
        "/api/v1/workspaces/{workspace_id}/search",
        response_model=SearchResponse,
    )
    def search_get(
        workspace_id: str,
        x_user_id: Annotated[str | None, Header(alias="X-User-ID")] = None,
        q: Annotated[str, Query()] = "",
        mode: Annotated[SearchMode, Query()] = SearchMode.HYBRID,
        collection_id: Annotated[str | None, Query()] = None,
        notebook_id: Annotated[str | None, Query()] = None,
        tag: Annotated[str | None, Query()] = None,
        category: Annotated[str | None, Query()] = None,
        origin: Annotated[str | None, Query()] = None,
        date_from: Annotated[datetime | None, Query()] = None,
        date_to: Annotated[datetime | None, Query()] = None,
        limit: Annotated[int, Query(ge=1, le=100)] = 20,
        offset: Annotated[int, Query(ge=0)] = 0,
    ) -> SearchResponse:
        req = SearchRequest(
            query=q,
            mode=mode,
            collection_id=collection_id,
            notebook_id=notebook_id,
            tag=tag,
            category=category,
            origin=origin,
            date_from=date_from,
            date_to=date_to,
            limit=limit,
            offset=offset,
        )
        return _execute_search(repository, workspace_id, x_user_id, req)

    @app.post(
        "/api/v1/workspaces/{workspace_id}/search",
        response_model=SearchResponse,
    )
    def search_post(
        workspace_id: str,
        req: SearchRequest,
        x_user_id: Annotated[str | None, Header(alias="X-User-ID")] = None,
    ) -> SearchResponse:
        return _execute_search(repository, workspace_id, x_user_id, req)

    return app


def _execute_search(
    repository: SearchRepository,
    workspace_id: str,
    x_user_id: str | None,
    req: SearchRequest,
) -> SearchResponse:
    if not x_user_id or not is_valid_uuid(x_user_id):
        raise HTTPException(
            status_code=status.HTTP_401_UNAUTHORIZED,
            detail="identidade do usuário ausente ou inválida",
        )
    if not is_valid_uuid(workspace_id):
        raise HTTPException(
            status_code=status.HTTP_400_BAD_REQUEST,
            detail="workspace_id inválido",
        )

    started = time.perf_counter()
    try:
        items, total = repository.search(
            workspace_id=workspace_id,
            user_id=x_user_id,
            request=req,
        )
    except WorkspaceAccessDeniedError as exc:
        raise HTTPException(
            status_code=status.HTTP_403_FORBIDDEN,
            detail="acesso negado ao workspace",
        ) from exc
    except InvalidFilterError as exc:
        raise HTTPException(
            status_code=status.HTTP_400_BAD_REQUEST,
            detail=str(exc),
        ) from exc

    took_ms = round((time.perf_counter() - started) * 1000.0, 2)
    logger.info(
        "search_executed",
        extra={
            "workspace_id": workspace_id,
            "mode": req.mode.value,
            "total": total,
            "took_ms": took_ms,
        },
    )
    return SearchResponse(
        mode=req.mode,
        query=req.query,
        total=total,
        took_ms=took_ms,
        items=items,
    )


def main() -> None:
    """Ponto de entrada do servidor FastAPI/uvicorn."""
    settings = load_settings()
    configure_logging(settings.log_level)

    embedding_provider = build_embedding_provider(settings)
    repository = PostgresSearchRepository(
        database_url=settings.database_url,
        embedding_provider=embedding_provider,
        rrf_k=settings.rrf_k,
    )
    app = create_app(settings=settings, repository=repository)
    uvicorn.run(
        app,
        host="0.0.0.0",
        port=settings.port,
        log_config=None,
        access_log=False,
    )


if __name__ == "__main__":
    main()
