"""Worker de ingestão com idempotência, retry controlado e encaminhamento para DLQ."""

from __future__ import annotations

import logging
from typing import Protocol

from pydantic import ValidationError

from src.logging_utils import clear_correlation_id, set_correlation_id
from src.models import IngestionJobMessage, JobProcessor, PermanentParseError
from src.observability import METRICS
from src.repository import ImportJobRepository, sanitize_error_message

logger = logging.getLogger(__name__)


class ChannelAdapter(Protocol):
    """Subconjunto da interface de canal RabbitMQ usado para ack/nack."""

    def basic_ack(self, delivery_tag: int, multiple: bool = False) -> None: ...

    def basic_nack(
        self, delivery_tag: int, multiple: bool = False, requeue: bool = True
    ) -> None: ...


class DefaultJobProcessor:
    """Processador padrão até a integração dos parsers específicos por formato."""

    def __init__(self, storage_root: str) -> None:
        self._storage_root = storage_root

    def process(self, message: IngestionJobMessage) -> None:
        logger.info(
            "job_processed_by_default_handler",
            extra={
                "job_id": message.job_id,
                "batch_id": message.batch_id,
                "extension": message.extension,
                "storage_key": message.storage_key,
                "storage_root": self._storage_root,
            },
        )


class IngestionWorker:
    """Orquestra o consumo idempotente de jobs de ingestão."""

    def __init__(
        self,
        repository: ImportJobRepository,
        processor: JobProcessor,
        max_job_retries: int = 3,
    ) -> None:
        self._repository = repository
        self._processor = processor
        self._max_job_retries = max_job_retries

    def handle_delivery(
        self,
        channel: ChannelAdapter,
        delivery_tag: int,
        body: bytes,
        header_correlation_id: str = "",
    ) -> None:
        """Processa uma entrega RabbitMQ garantindo ack/nack determinístico."""
        try:
            message = self._parse_message(body)
        except (ValueError, ValidationError) as exc:
            if header_correlation_id:
                set_correlation_id(header_correlation_id)
            logger.error(
                "invalid_ingestion_message_sent_to_dlq",
                extra={"error": sanitize_error_message(str(exc))},
            )
            channel.basic_nack(delivery_tag=delivery_tag, requeue=False)
            clear_correlation_id()
            return

        correlation_id = message.correlation_id or header_correlation_id or message.job_id
        set_correlation_id(correlation_id)

        try:
            should_process, attempts = self._repository.acquire_job_for_processing(message.job_id)
            if not should_process:
                METRICS.inc_counter(
                    "ingestion_jobs_total",
                    "Total de jobs de ingestao processados",
                    {"status": "skipped"},
                )
                logger.info(
                    "job_skipped_idempotent",
                    extra={
                        "job_id": message.job_id,
                        "batch_id": message.batch_id,
                        "attempts": attempts,
                    },
                )
                channel.basic_ack(delivery_tag=delivery_tag)
                return

            logger.info(
                "job_processing_started",
                extra={
                    "job_id": message.job_id,
                    "batch_id": message.batch_id,
                    "attempts": attempts,
                    "extension": message.extension,
                },
            )

            try:
                self._processor.process(message)
            except PermanentParseError as exc:
                self._handle_permanent_failure(channel, delivery_tag, message, attempts, exc)
                return
            except Exception as exc:
                self._handle_processing_failure(channel, delivery_tag, message, attempts, exc)
                return

            self._repository.mark_job_completed(message.job_id, message.batch_id)
            channel.basic_ack(delivery_tag=delivery_tag)
            METRICS.inc_counter(
                "ingestion_jobs_total",
                "Total de jobs de ingestao processados",
                {"status": "completed"},
            )
            logger.info(
                "job_completed",
                extra={
                    "job_id": message.job_id,
                    "batch_id": message.batch_id,
                    "attempts": attempts,
                },
            )
        finally:
            clear_correlation_id()

    def _handle_permanent_failure(
        self,
        channel: ChannelAdapter,
        delivery_tag: int,
        message: IngestionJobMessage,
        attempts: int,
        exc: PermanentParseError,
    ) -> None:
        sanitized_error = sanitize_error_message(str(exc))
        self._repository.mark_job_failed(message.job_id, message.batch_id, sanitized_error)
        METRICS.inc_counter(
            "ingestion_jobs_total",
            "Total de jobs de ingestao processados",
            {"status": "failed"},
        )
        logger.error(
            "job_permanent_error_moved_to_dlq",
            extra={
                "job_id": message.job_id,
                "batch_id": message.batch_id,
                "attempts": attempts,
                "error": sanitized_error,
            },
        )
        channel.basic_nack(delivery_tag=delivery_tag, requeue=False)

    def _handle_processing_failure(
        self,
        channel: ChannelAdapter,
        delivery_tag: int,
        message: IngestionJobMessage,
        attempts: int,
        exc: Exception,
    ) -> None:
        sanitized_error = sanitize_error_message(str(exc))
        if attempts < self._max_job_retries:
            self._repository.mark_job_retry_pending(message.job_id, sanitized_error)
            METRICS.inc_counter(
                "ingestion_jobs_total",
                "Total de jobs de ingestao processados",
                {"status": "retry"},
            )
            logger.warning(
                "job_retry_scheduled",
                extra={
                    "job_id": message.job_id,
                    "batch_id": message.batch_id,
                    "attempts": attempts,
                    "max_retries": self._max_job_retries,
                    "error": sanitized_error,
                },
            )
            channel.basic_nack(delivery_tag=delivery_tag, requeue=True)
            return

        self._repository.mark_job_failed(message.job_id, message.batch_id, sanitized_error)
        METRICS.inc_counter(
            "ingestion_jobs_total",
            "Total de jobs de ingestao processados",
            {"status": "failed"},
        )
        logger.error(
            "job_moved_to_dlq",
            extra={
                "job_id": message.job_id,
                "batch_id": message.batch_id,
                "attempts": attempts,
                "max_retries": self._max_job_retries,
                "error": sanitized_error,
            },
        )
        channel.basic_nack(delivery_tag=delivery_tag, requeue=False)

    @staticmethod
    def _parse_message(body: bytes) -> IngestionJobMessage:
        decoded = body.decode("utf-8")
        return IngestionJobMessage.model_validate_json(decoded)
