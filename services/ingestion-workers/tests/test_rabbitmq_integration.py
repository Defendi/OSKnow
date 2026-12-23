"""Teste de integração com RabbitMQ real (topologia DLX/DLQ e nack requeue=False)."""

from __future__ import annotations

import os
import time
import uuid

import pika
import pytest

from src.config import Settings
from src.consumer import check_rabbitmq_connection, declare_ingestion_topology

RABBITMQ_TEST_URL = os.environ.get(
    "RABBITMQ_TEST_URL",
    "amqp://osknow:osknow_dev_pass@localhost:5672/",
)


@pytest.mark.skipif(
    not check_rabbitmq_connection(RABBITMQ_TEST_URL),
    reason="Broker RabbitMQ local indisponível para teste de integração",
)
def test_rabbitmq_topology_routes_nacked_message_to_dlq() -> None:
    suffix = uuid.uuid4().hex[:8]
    queue_name = f"osknow.ingestion.jobs.test.{suffix}"
    dlx_name = f"osknow.ingestion.dlx.test.{suffix}"
    dlq_name = f"osknow.ingestion.dlq.test.{suffix}"
    idx_queue_name = f"osknow.indexing.jobs.test.{suffix}"
    idx_dlq_name = f"osknow.indexing.dlq.test.{suffix}"

    settings = Settings(
        database_url="postgres://osknow:pass@localhost:5433/osknow?sslmode=disable",
        rabbitmq_url=RABBITMQ_TEST_URL,
        ingestion_queue_name=queue_name,
        storage_root="/var/lib/osknow/library",
        ingestion_dlx_name=dlx_name,
        ingestion_dlq_name=dlq_name,
        indexing_queue_name=idx_queue_name,
        indexing_dlq_name=idx_dlq_name,
    )

    conn = pika.BlockingConnection(pika.URLParameters(RABBITMQ_TEST_URL))
    ch = conn.channel()
    try:
        declare_ingestion_topology(ch, settings)

        payload = b'{"job_id":"test-dlq-job"}'
        ch.basic_publish(
            exchange="",
            routing_key=queue_name,
            body=payload,
            properties=pika.BasicProperties(delivery_mode=2),
        )

        method, _props, body = ch.basic_get(queue=queue_name, auto_ack=False)
        assert method is not None
        assert body == payload
        ch.basic_nack(delivery_tag=method.delivery_tag, requeue=False)

        dlq_method = None
        dlq_body = b""
        for _ in range(20):
            dlq_method, _dlq_props, dlq_body = ch.basic_get(queue=dlq_name, auto_ack=True)
            if dlq_method is not None:
                break
            time.sleep(0.05)

        assert dlq_method is not None
        assert dlq_body == payload
    finally:
        ch.queue_delete(queue=queue_name)
        ch.queue_delete(queue=dlq_name)
        ch.queue_delete(queue=idx_queue_name)
        ch.queue_delete(queue=idx_dlq_name)
        ch.exchange_delete(exchange=dlx_name)
        conn.close()
