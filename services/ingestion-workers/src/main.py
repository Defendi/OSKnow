"""Ponto de entrada do serviço ingestion-workers."""

from __future__ import annotations

import logging
import signal
import threading

import uvicorn

from src.config import load_settings
from src.consumer import RabbitMQConsumer
from src.health import create_health_app
from src.logging_utils import configure_logging
from src.processor import DocumentIngestionProcessor
from src.repository import PostgresImportJobRepository
from src.worker import IngestionWorker

logger = logging.getLogger(__name__)


def main() -> None:
    """Inicializa configuração fail-closed, consumidor RabbitMQ e healthcheck HTTP."""
    settings = load_settings()
    configure_logging(settings.log_level)

    repository = PostgresImportJobRepository(settings.database_url)
    processor = DocumentIngestionProcessor(
        storage_root=settings.storage_root,
        repository=repository,
    )
    worker = IngestionWorker(
        repository=repository,
        processor=processor,
        max_job_retries=settings.max_job_retries,
    )
    consumer = RabbitMQConsumer(settings=settings, worker=worker)

    consumer_thread = threading.Thread(
        target=consumer.run_forever,
        name="rabbitmq-consumer",
        daemon=True,
    )
    consumer_thread.start()

    def _shutdown_handler(signum: int, _frame: object) -> None:
        logger.info("shutdown_signal_received", extra={"signal": signum})
        consumer.stop()

    signal.signal(signal.SIGTERM, _shutdown_handler)
    signal.signal(signal.SIGINT, _shutdown_handler)

    app = create_health_app(settings=settings, repository=repository)
    try:
        uvicorn.run(
            app,
            host="0.0.0.0",
            port=settings.health_port,
            log_config=None,
            access_log=False,
        )
    finally:
        consumer.stop()
        consumer_thread.join(timeout=5.0)


if __name__ == "__main__":
    main()
