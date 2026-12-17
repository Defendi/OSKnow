"""Servidor HTTP leve de healthcheck fail-closed (PostgreSQL + RabbitMQ)."""

from __future__ import annotations

from collections.abc import Callable

from fastapi import FastAPI, status
from fastapi.responses import JSONResponse

from src.config import Settings
from src.consumer import check_rabbitmq_connection
from src.repository import ImportJobRepository


def create_health_app(
    settings: Settings,
    repository: ImportJobRepository,
    rabbitmq_checker: Callable[[str], bool] = check_rabbitmq_connection,
) -> FastAPI:
    """Cria a aplicação FastAPI para verificação de saúde do worker."""
    app = FastAPI(title="OSKnow Ingestion Workers Health", docs_url=None, redoc_url=None)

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

    return app
