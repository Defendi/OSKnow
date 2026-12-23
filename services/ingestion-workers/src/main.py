"""Ponto de entrada do serviço ingestion-workers (ingestão + indexação)."""

from __future__ import annotations

import logging
import signal
import threading

import uvicorn

from src.config import load_settings
from src.consumer import RabbitMQConsumer
from src.health import create_health_app
from src.indexing.embeddings import build_embedding_provider
from src.indexing.service import IndexingService
from src.indexing.worker import IndexingWorker
from src.logging_utils import configure_logging
from src.processor import DocumentIngestionProcessor
from src.repository import PostgresImportJobRepository
from src.worker import IngestionWorker

logger = logging.getLogger(__name__)


def main() -> None:
    """Inicializa configuração fail-closed, consumidores RabbitMQ e healthcheck HTTP."""
    settings = load_settings()
    configure_logging(settings.log_level)

    repository = PostgresImportJobRepository(settings.database_url)
    embedding_provider = build_embedding_provider(settings)
    indexing_service = IndexingService(
        repository=repository,
        embedding_provider=embedding_provider,
        chunk_size_chars=settings.chunk_size_chars,
        chunk_overlap_chars=settings.chunk_overlap_chars,
    )

    processor = DocumentIngestionProcessor(
        storage_root=settings.storage_root,
        repository=repository,
        indexing_service=indexing_service,
    )
    ingestion_worker = IngestionWorker(
        repository=repository,
        processor=processor,
        max_job_retries=settings.max_job_retries,
    )
    indexing_worker = IndexingWorker(
        indexing_service=indexing_service,
        indexing_queue_name=settings.indexing_queue_name,
        max_job_retries=settings.max_job_retries,
    )

    ingestion_consumer = RabbitMQConsumer(
        settings=settings,
        worker=ingestion_worker,
        queue_name=settings.ingestion_queue_name,
    )
    indexing_consumer = RabbitMQConsumer(
        settings=settings,
        worker=indexing_worker,
        queue_name=settings.indexing_queue_name,
    )

    ingestion_thread = threading.Thread(
        target=ingestion_consumer.run_forever,
        name="rabbitmq-ingestion-consumer",
        daemon=True,
    )
    indexing_thread = threading.Thread(
        target=indexing_consumer.run_forever,
        name="rabbitmq-indexing-consumer",
        daemon=True,
    )
    ingestion_thread.start()
    indexing_thread.start()

    def _shutdown_handler(signum: int, _frame: object) -> None:
        logger.info("shutdown_signal_received", extra={"signal": signum})
        ingestion_consumer.stop()
        indexing_consumer.stop()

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
        ingestion_consumer.stop()
        indexing_consumer.stop()
        ingestion_thread.join(timeout=5.0)
        indexing_thread.join(timeout=5.0)


if __name__ == "__main__":
    main()
