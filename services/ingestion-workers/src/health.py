"""Servidor HTTP leve de healthcheck e métricas Prometheus (/health e /metrics)."""

from __future__ import annotations

import time
import uuid
from collections.abc import Callable

from fastapi import FastAPI, Request, Response, status
from fastapi.responses import JSONResponse, PlainTextResponse

from src.config import Settings
from src.consumer import check_rabbitmq_connection
from src.logging_utils import clear_correlation_id, set_correlation_id
from src.observability import (
    METRICS,
    build_or_advance_traceparent,
    clear_traceparent,
    normalize_http_path,
    set_traceparent,
)
from src.repository import ImportJobRepository


def create_health_app(
    settings: Settings,
    repository: ImportJobRepository,
    rabbitmq_checker: Callable[[str], bool] = check_rabbitmq_connection,
) -> FastAPI:
    """Cria a aplicação FastAPI para verificação de saúde e métricas do worker."""
    app = FastAPI(title="OSKnow Ingestion Workers Health", docs_url=None, redoc_url=None)

    @app.middleware("http")
    async def _observability_middleware(
        request: Request,
        call_next: Callable[[Request], object],
    ) -> Response:
        corr_id = request.headers.get("X-Correlation-ID", "").strip() or str(uuid.uuid4())
        traceparent = build_or_advance_traceparent(request.headers.get("traceparent"))
        set_correlation_id(corr_id)
        set_traceparent(traceparent)
        started = time.perf_counter()
        norm_path = normalize_http_path(request.url.path)
        try:
            response = await call_next(request)  # type: ignore[misc]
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
            return response  # type: ignore[no-any-return]
        finally:
            clear_traceparent()
            clear_correlation_id()

    @app.get("/health")
    def health() -> JSONResponse:
        pg_ok = repository.ping()
        rmq_ok = rabbitmq_checker(settings.rabbitmq_url)
        healthy = pg_ok and rmq_ok

        payload = {
            "status": "healthy" if healthy else "unhealthy",
            "postgres": "ok" if pg_ok else "unavailable",
            "rabbitmq": "ok" if rmq_ok else "unavailable",
        }
        code = status.HTTP_200_OK if healthy else status.HTTP_503_SERVICE_UNAVAILABLE
        return JSONResponse(status_code=code, content=payload)

    @app.get("/metrics")
    def metrics() -> PlainTextResponse:
        return PlainTextResponse(
            content=METRICS.render(),
            media_type="text/plain; version=0.0.4; charset=utf-8",
        )

    return app
