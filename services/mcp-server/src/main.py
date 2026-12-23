"""Ponto de entrada do microsserviço mcp-server."""

from __future__ import annotations

import uvicorn

from src.auth_client import AuthClient
from src.config import load_settings
from src.internal_client import InternalServiceClient
from src.logging_utils import configure_logging
from src.mcp_app import create_asgi_app


def main() -> None:
    """Inicializa configuração fail-closed, clientes internos e servidor FastMCP."""
    settings = load_settings()
    configure_logging(settings.log_level)

    auth_client = AuthClient(
        auth_service_url=settings.auth_service_url,
        timeout_seconds=settings.http_timeout_seconds,
    )
    internal_client = InternalServiceClient(
        core_service_url=settings.core_service_url,
        search_service_url=settings.search_service_url,
        timeout_seconds=settings.http_timeout_seconds,
    )

    app = create_asgi_app(auth_client=auth_client, internal_client=internal_client)
    uvicorn.run(
        app,
        host="0.0.0.0",
        port=settings.port,
        log_config=None,
        access_log=False,
    )


if __name__ == "__main__":
    main()
