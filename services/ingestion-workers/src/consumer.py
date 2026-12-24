"""Consumidor RabbitMQ com declaração de fila/DLX/DLQ e reconexão."""

from __future__ import annotations

import contextlib
import logging
import threading
import time
from typing import Any

import pika
from pika.adapters.blocking_connection import BlockingChannel
from pika.exceptions import AMQPError
from pika.spec import Basic, BasicProperties

from src.config import Settings
from src.indexing.worker import IndexingWorker
from src.webhooks_worker import WebhooksWorker
from src.worker import IngestionWorker

logger = logging.getLogger(__name__)


def declare_ingestion_topology(channel: BlockingChannel, settings: Settings) -> None:
    """Declara DLX, DLQs e filas principais (ingestão e indexação) alinhadas ao core."""
    channel.exchange_declare(
        exchange=settings.ingestion_dlx_name,
        exchange_type="direct",
        durable=True,
    )
    channel.queue_declare(queue=settings.ingestion_dlq_name, durable=True)
    channel.queue_bind(
        queue=settings.ingestion_dlq_name,
        exchange=settings.ingestion_dlx_name,
        routing_key=settings.ingestion_queue_name,
    )
    channel.queue_declare(
        queue=settings.ingestion_queue_name,
        durable=True,
        arguments={
            "x-dead-letter-exchange": settings.ingestion_dlx_name,
            "x-dead-letter-routing-key": settings.ingestion_queue_name,
        },
    )

    channel.queue_declare(queue=settings.indexing_dlq_name, durable=True)
    channel.queue_bind(
        queue=settings.indexing_dlq_name,
        exchange=settings.ingestion_dlx_name,
        routing_key=settings.indexing_queue_name,
    )
    channel.queue_declare(
        queue=settings.indexing_queue_name,
        durable=True,
        arguments={
            "x-dead-letter-exchange": settings.ingestion_dlx_name,
            "x-dead-letter-routing-key": settings.indexing_queue_name,
        },
    )

    channel.exchange_declare(
        exchange="osknow.webhooks.dlx",
        exchange_type="direct",
        durable=True,
    )
    channel.queue_declare(queue="osknow.webhooks.dlq", durable=True)
    channel.queue_bind(
        queue="osknow.webhooks.dlq",
        exchange="osknow.webhooks.dlx",
        routing_key=settings.webhook_queue_name,
    )
    channel.queue_declare(
        queue=settings.webhook_queue_name,
        durable=True,
        arguments={
            "x-dead-letter-exchange": "osknow.webhooks.dlx",
            "x-dead-letter-routing-key": settings.webhook_queue_name,
        },
    )


def check_rabbitmq_connection(rabbitmq_url: str) -> bool:
    """Verifica conectividade ativa com o broker RabbitMQ."""
    try:
        params = pika.URLParameters(rabbitmq_url)
        params.socket_timeout = 2
        params.blocked_connection_timeout = 2
        conn = pika.BlockingConnection(params)
        try:
            return conn.is_open
        finally:
            if conn.is_open:
                conn.close()
    except AMQPError:
        return False


class RabbitMQConsumer:
    """Gerencia o loop de consumo RabbitMQ em thread dedicada."""

    def __init__(
        self,
        settings: Settings,
        worker: IngestionWorker | IndexingWorker | WebhooksWorker,
        queue_name: str | None = None,
    ) -> None:
        self._settings = settings
        self._worker = worker
        self._queue_name = queue_name or settings.ingestion_queue_name
        self._stop_event = threading.Event()
        self._connection: pika.BlockingConnection | None = None
        self._channel: BlockingChannel | None = None

    def run_forever(self) -> None:
        """Executa o loop de consumo com reconexão em falhas transitórias."""
        while not self._stop_event.is_set():
            try:
                self._consume_once()
            except AMQPError as exc:
                if self._stop_event.is_set():
                    break
                logger.warning(
                    "rabbitmq_connection_lost_retrying",
                    extra={"error": type(exc).__name__},
                )
                self._stop_event.wait(timeout=3.0)
            except Exception as exc:
                if self._stop_event.is_set():
                    break
                logger.error(
                    "rabbitmq_consumer_unexpected_error",
                    extra={"error": type(exc).__name__},
                )
                self._stop_event.wait(timeout=3.0)
            finally:
                self._close_connection()

    def stop(self) -> None:
        """Sinaliza parada graciosa do consumidor."""
        self._stop_event.set()
        conn = self._connection
        if conn is not None and conn.is_open:
            with contextlib.suppress(AMQPError):
                conn.add_callback_threadsafe(self._stop_consuming_on_thread)

    def _stop_consuming_on_thread(self) -> None:
        if self._channel is not None and self._channel.is_open:
            self._channel.stop_consuming()

    def _consume_once(self) -> None:
        params = pika.URLParameters(self._settings.rabbitmq_url)
        params.heartbeat = 30
        params.blocked_connection_timeout = 30

        connection = pika.BlockingConnection(params)
        channel = connection.channel()
        self._connection = connection
        self._channel = channel

        declare_ingestion_topology(channel, self._settings)
        channel.basic_qos(prefetch_count=self._settings.prefetch_count)

        def _on_message(
            ch: Any,
            method: Basic.Deliver,
            properties: BasicProperties,
            body: bytes,
        ) -> None:
            header_corr_id = getattr(properties, "correlation_id", "") or ""
            delivery_tag = method.delivery_tag or 0
            if isinstance(self._worker, IndexingWorker):
                raw_headers = getattr(properties, "headers", None)
                headers = raw_headers if isinstance(raw_headers, dict) else None
                self._worker.handle_delivery(
                    channel=ch,
                    delivery_tag=delivery_tag,
                    body=body,
                    header_correlation_id=header_corr_id,
                    headers=headers,
                )
            else:
                self._worker.handle_delivery(
                    channel=ch,
                    delivery_tag=delivery_tag,
                    body=body,
                    header_correlation_id=header_corr_id,
                )

        channel.basic_consume(
            queue=self._queue_name,
            on_message_callback=_on_message,
            auto_ack=False,
        )
        logger.info(
            "rabbitmq_consumer_started",
            extra={
                "queue": self._queue_name,
                "dlx": self._settings.ingestion_dlx_name,
                "prefetch_count": self._settings.prefetch_count,
            },
        )
        while not self._stop_event.is_set() and channel.is_open:
            connection.process_data_events(time_limit=1)
            time.sleep(0.01)

    def _close_connection(self) -> None:
        if self._channel is not None:
            try:
                if self._channel.is_open:
                    self._channel.close()
            except AMQPError:
                pass
            self._channel = None

        if self._connection is not None:
            try:
                if self._connection.is_open:
                    self._connection.close()
            except AMQPError:
                pass
            self._connection = None
