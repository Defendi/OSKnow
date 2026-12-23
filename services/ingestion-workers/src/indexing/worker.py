"""Worker consumidor da fila osknow.indexing.jobs com retry e DLQ."""

from __future__ import annotations

import logging
from typing import Any, Protocol

import pika
from pydantic import ValidationError

from src.indexing.embeddings import EmbeddingTransientError
from src.indexing.service import IndexingService
from src.logging_utils import clear_correlation_id, set_correlation_id
from src.models import IndexingJobMessage
from src.observability import METRICS
from src.repository import sanitize_error_message

logger = logging.getLogger(__name__)


class IndexingChannelAdapter(Protocol):
    """Subconjunto da interface de canal RabbitMQ para ack/nack e republicação."""

    def basic_ack(self, delivery_tag: int, multiple: bool = False) -> None: ...

    def basic_nack(
        self, delivery_tag: int, multiple: bool = False, requeue: bool = True
    ) -> None: ...

    def basic_publish(
        self,
        exchange: str,
        routing_key: str,
        body: bytes,
        properties: pika.BasicProperties | None = None,
    ) -> None: ...


class IndexingWorker:
    """Consome eventos de indexação com retry controlado para falhas de embedding."""

    def __init__(
        self,
        indexing_service: IndexingService,
        indexing_queue_name: str = "osknow.indexing.jobs",
        max_job_retries: int = 3,
    ) -> None:
        self._indexing_service = indexing_service
        self._indexing_queue_name = indexing_queue_name
        self._max_job_retries = max_job_retries

    def handle_delivery(
        self,
        channel: IndexingChannelAdapter,
        delivery_tag: int,
        body: bytes,
        header_correlation_id: str = "",
        headers: dict[str, Any] | None = None,
    ) -> None:
        """Processa um evento de indexação garantindo ack/retry/DLQ determinísticos."""
        try:
            message = IndexingJobMessage.model_validate_json(body.decode("utf-8"))
        except (ValueError, ValidationError) as exc:
            if header_correlation_id:
                set_correlation_id(header_correlation_id)
            logger.error(
                "invalid_indexing_message_sent_to_dlq",
                extra={"error": sanitize_error_message(str(exc))},
            )
            channel.basic_nack(delivery_tag=delivery_tag, requeue=False)
            clear_correlation_id()
            return

        correlation_id = message.correlation_id or header_correlation_id or message.document_id
        set_correlation_id(correlation_id)

        retry_count = self._extract_retry_count(headers)
        try:
            self._indexing_service.index_document(
                workspace_id=message.workspace_id,
                document_id=message.document_id,
                version_number=message.version_number,
                title=message.title,
                content=message.content,
                version_id=message.version_id,
            )
            channel.basic_ack(delivery_tag=delivery_tag)
            METRICS.inc_counter(
                "indexing_jobs_total",
                "Total de jobs de indexacao processados",
                {"status": "completed"},
            )
        except EmbeddingTransientError as exc:
            sanitized = sanitize_error_message(str(exc))
            if retry_count + 1 < self._max_job_retries:
                METRICS.inc_counter(
                    "indexing_jobs_total",
                    "Total de jobs de indexacao processados",
                    {"status": "retry"},
                )
                next_retry = retry_count + 1
                logger.warning(
                    "indexing_retry_scheduled",
                    extra={
                        "document_id": message.document_id,
                        "version_number": message.version_number,
                        "retry_count": next_retry,
                        "max_retries": self._max_job_retries,
                        "error": sanitized,
                    },
                )
                channel.basic_publish(
                    exchange="",
                    routing_key=self._indexing_queue_name,
                    body=body,
                    properties=pika.BasicProperties(
                        delivery_mode=2,
                        correlation_id=correlation_id,
                        headers={"x-retry-count": next_retry},
                    ),
                )
                channel.basic_ack(delivery_tag=delivery_tag)
            else:
                METRICS.inc_counter(
                    "indexing_jobs_total",
                    "Total de jobs de indexacao processados",
                    {"status": "failed"},
                )
                logger.error(
                    "indexing_moved_to_dlq",
                    extra={
                        "document_id": message.document_id,
                        "version_number": message.version_number,
                        "attempts": retry_count + 1,
                        "error": sanitized,
                    },
                )
                channel.basic_nack(delivery_tag=delivery_tag, requeue=False)
        except Exception as exc:
            METRICS.inc_counter(
                "indexing_jobs_total",
                "Total de jobs de indexacao processados",
                {"status": "failed"},
            )
            logger.error(
                "indexing_unexpected_error_moved_to_dlq",
                extra={
                    "document_id": message.document_id,
                    "version_number": message.version_number,
                    "error": sanitize_error_message(str(exc)),
                },
            )
            channel.basic_nack(delivery_tag=delivery_tag, requeue=False)
        finally:
            clear_correlation_id()

    @staticmethod
    def _extract_retry_count(headers: dict[str, Any] | None) -> int:
        if not headers:
            return 0
        raw_val = headers.get("x-retry-count", 0)
        try:
            return max(0, int(raw_val))
        except (TypeError, ValueError):
            return 0
