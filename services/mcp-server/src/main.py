"""Ponto de entrada do microsserviço mcp-server."""

from __future__ import annotations

import uvicorn

from src.audit_publisher import AuditPublisher
from src.auth_client import AuthClient
from src.config import load_settings
from src.internal_client import InternalServiceClient
from src.logging_utils import configure_logging
from src.mcp_app import create_asgi_app


def main() -> None:
    """Inicializa configuração fail-closed, clientes internos, auditoria e FastMCP."""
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
    audit_publisher = AuditPublisher(
        rabbitmq_url=settings.rabbitmq_url,
        queue_name=settings.audit_queue_name,
    )
    audit_publisher.start()

    app = create_asgi_app(
        auth_client=auth_client,
        internal_client=internal_client,
        audit_emitter=audit_publisher,
    )
    try:
        uvicorn.run(
            app,
            host="0.0.0.0",
            port=settings.port,
            log_config=None,
            access_log=False,
        )
    finally:
        audit_publisher.stop()


if __name__ == "__main__":
    main()
