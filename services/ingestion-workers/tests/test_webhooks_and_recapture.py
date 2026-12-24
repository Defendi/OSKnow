"""Testes unitários de Anti-SSRF, Webhooks Worker (HMAC + retries) e Recaptura Periódica."""

from __future__ import annotations

import json
from collections.abc import Iterator
from datetime import UTC, datetime
from typing import Any

import httpx
import pytest

from src.ssrf import (
    SSRFBlockedError,
    SSRFValidationResult,
    SSRFValidator,
    build_pinned_request_target,
    create_ssrf_safe_client,
)
from src.url_recapture import (
    DueURLSchedule,
    URLRecaptureScheduler,
    compute_content_sha256,
    extract_markdown_from_html,
)
from src.webhooks_worker import (
    DeliveryAttemptResult,
    WebhookRecord,
    WebhooksWorker,
    compute_webhook_signature,
)


def _stub_resolver(host: str) -> list[str]:
    if host == "hooks.example.com" or host == "docs.example.com":
        return ["93.184.216.34"]
    if host == "rebind.example.com":
        return ["93.184.216.34", "169.254.169.254"]
    return ["127.0.0.1"]


def test_ssrf_blocks_private_loopback_metadata_and_ipv6() -> None:
    validator = SSRFValidator(allowlist_csv="", resolver=_stub_resolver)

    blocked = [
        "http://127.0.0.1:8080/hook",
        "http://localhost/hook",
        "http://169.254.169.254/latest/meta-data",
        "http://10.0.0.5/internal",
        "http://172.16.0.1/internal",
        "http://192.168.1.1/internal",
        "http://[::1]:8080/hook",
        "http://[fc00::1]/hook",
        "http://[fe80::1]/hook",
        "https://rebind.example.com/hook",
    ]
    for url in blocked:
        with pytest.raises(SSRFBlockedError):
            validator.validate_url(url)

    res = validator.validate_url("https://hooks.example.com/osknow")
    assert res.pinned_ip == "93.184.216.34"


def test_ssrf_allowlist_permits_explicit_host() -> None:
    validator = SSRFValidator(allowlist_csv="n8n.internal,10.20.0.0/16", resolver=_stub_resolver)
    validator.validate_url("http://n8n.internal:5678/webhook/test")
    validator.validate_url("http://10.20.5.1/hook")
    with pytest.raises(SSRFBlockedError):
        validator.validate_url("http://169.254.169.254/latest/meta-data")


class _MemoryWebhookRepo:
    def __init__(self, webhooks: list[WebhookRecord]) -> None:
        self._webhooks = webhooks
        self.deliveries: list[DeliveryAttemptResult] = []

    def list_active_webhooks_for_event(
        self, workspace_id: str, event_type: str
    ) -> list[WebhookRecord]:
        return [
            w
            for w in self._webhooks
            if w.workspace_id == workspace_id and event_type in w.events
        ]

    def record_delivery(self, attempt: DeliveryAttemptResult) -> None:
        self.deliveries.append(attempt)


def test_webhooks_worker_signs_hmac_and_retries_on_500() -> None:
    calls: list[dict[str, Any]] = []
    responses = [httpx.Response(500), httpx.Response(200)]

    def handler(request: httpx.Request) -> httpx.Response:
        calls.append(
            {
                "headers": dict(request.headers),
                "body": request.content,
            }
        )
        return responses.pop(0)

    client = httpx.Client(transport=httpx.MockTransport(handler))
    secret = "whsec_test_secret_123456"
    repo = _MemoryWebhookRepo(
        [
            WebhookRecord(
                id="wh-1",
                workspace_id="ws-1",
                name="n8n",
                target_url="https://hooks.example.com/osknow",
                secret_ciphertext=secret,
                events=["document.created"],
                custom_headers={"X-Env": "prod", "X-OSKnow-Event": "spoofed"},
            )
        ]
    )
    sleeps: list[float] = []
    worker = WebhooksWorker(
        repository=repo,
        ssrf_validator=SSRFValidator(resolver=_stub_resolver),
        encryption_key="dev-key",
        http_client=client,
        retry_backoffs=(5.0, 30.0, 120.0, 600.0),
        sleep_fn=sleeps.append,
    )

    msg = json.dumps(
        {
            "delivery_id": "deliv-1",
            "workspace_id": "ws-1",
            "event_type": "document.created",
            "payload": {"document_id": "doc-1"},
        }
    ).encode("utf-8")

    assert worker.handle_delivery(msg) is True
    assert len(calls) == 2
    assert sleeps == [5.0]
    assert len(repo.deliveries) == 2
    assert repo.deliveries[0].attempt == 1 and repo.deliveries[0].status_code == 500
    assert repo.deliveries[1].attempt == 2 and repo.deliveries[1].status_code == 200

    for call in calls:
        expected_sig = compute_webhook_signature(secret, call["body"])
        assert call["headers"]["x-osknow-signature-256"] == expected_sig
        assert call["headers"]["x-osknow-event"] == "document.created"
        assert call["headers"]["x-env"] == "prod"


def test_webhooks_worker_blocks_ssrf_without_http_call() -> None:
    called = False

    def handler(_request: httpx.Request) -> httpx.Response:
        nonlocal called
        called = True
        return httpx.Response(200)

    repo = _MemoryWebhookRepo(
        [
            WebhookRecord(
                id="wh-ssrf",
                workspace_id="ws-1",
                name="SSRF",
                target_url="http://169.254.169.254/latest/meta-data",
                secret_ciphertext="whsec_test_secret_123456",
                events=["document.created"],
                custom_headers={},
            )
        ]
    )
    worker = WebhooksWorker(
        repository=repo,
        ssrf_validator=SSRFValidator(resolver=_stub_resolver),
        encryption_key="dev-key",
        http_client=httpx.Client(transport=httpx.MockTransport(handler)),
    )

    msg = json.dumps(
        {
            "delivery_id": "deliv-2",
            "workspace_id": "ws-1",
            "event_type": "document.created",
            "payload": {},
        }
    ).encode("utf-8")

    worker.handle_delivery(msg)
    assert called is False
    assert len(repo.deliveries) == 1
    assert repo.deliveries[0].status_code == 0
    assert "SSRF" in repo.deliveries[0].error_message


class _MemoryRecaptureRepo:
    def __init__(self, schedules: list[DueURLSchedule]) -> None:
        self._schedules = schedules
        self.created_versions: list[tuple[str, str, str]] = []
        self.updates: list[dict[str, Any]] = []

    def list_due_schedules(self, now: datetime, limit: int = 20) -> list[DueURLSchedule]:
        _ = (now, limit)
        return list(self._schedules)

    def create_new_document_version(
        self,
        workspace_id: str,
        document_id: str,
        title: str,
        content: str,
        author_user_id: str,
    ) -> int:
        _ = (title, author_user_id)
        self.created_versions.append((workspace_id, document_id, content))
        return 2

    def update_schedule_run(
        self,
        schedule_id: str,
        *,
        last_content_hash: str,
        last_status: str,
        last_error: str,
        last_run_at: datetime,
        next_run_at: datetime,
    ) -> None:
        self.updates.append(
            {
                "schedule_id": schedule_id,
                "last_content_hash": last_content_hash,
                "last_status": last_status,
                "last_error": last_error,
                "last_run_at": last_run_at,
                "next_run_at": next_run_at,
            }
        )


class _StubWebhookPub:
    def __init__(self) -> None:
        self.events: list[dict[str, Any]] = []

    def publish_webhook_event(self, event: dict[str, Any]) -> None:
        self.events.append(event)


def test_url_recapture_deduplicates_by_sha256_and_publishes_versioned() -> None:
    html_v1 = "<html><body><article><h1>Guia</h1><p>Conteudo original</p></article></body></html>"
    html_v2 = "<html><body><article><h1>Guia</h1><p>Conteudo atualizado</p></article></body></html>"
    hash_v1 = compute_content_sha256(extract_markdown_from_html(html_v1))

    # 1. Conteúdo inalterado -> unchanged, sem nova versão
    repo_same = _MemoryRecaptureRepo(
        [
            DueURLSchedule(
                schedule_id="sch-1",
                workspace_id="ws-1",
                workspace_status="active",
                document_id="doc-1",
                notebook_id="nb-1",
                title="Guia",
                source_url="https://docs.example.com/guide",
                interval_unit="daily",
                last_content_hash=hash_v1,
                current_version=1,
                author_user_id="user-1",
            )
        ]
    )
    pub_same = _StubWebhookPub()
    sched_same = URLRecaptureScheduler(
        repository=repo_same,
        ssrf_validator=SSRFValidator(resolver=_stub_resolver),
        webhook_publisher=pub_same,
        http_client=httpx.Client(
            transport=httpx.MockTransport(
                lambda _req: httpx.Response(
                    200, text=html_v1, headers={"content-type": "text/html"}
                )
            )
        ),
    )
    assert sched_same.run_once(datetime.now(UTC)) == 1
    assert repo_same.created_versions == []
    assert repo_same.updates[0]["last_status"] == "unchanged"
    assert pub_same.events == []

    # 2. Conteúdo alterado -> cria v2 e publica document.versioned
    repo_changed = _MemoryRecaptureRepo(
        [
            DueURLSchedule(
                schedule_id="sch-1",
                workspace_id="ws-1",
                workspace_status="active",
                document_id="doc-1",
                notebook_id="nb-1",
                title="Guia",
                source_url="https://docs.example.com/guide",
                interval_unit="daily",
                last_content_hash=hash_v1,
                current_version=1,
                author_user_id="user-1",
            )
        ]
    )
    pub_changed = _StubWebhookPub()
    sched_changed = URLRecaptureScheduler(
        repository=repo_changed,
        ssrf_validator=SSRFValidator(resolver=_stub_resolver),
        webhook_publisher=pub_changed,
        http_client=httpx.Client(
            transport=httpx.MockTransport(
                lambda _req: httpx.Response(
                    200, text=html_v2, headers={"content-type": "text/html"}
                )
            )
        ),
    )
    assert sched_changed.run_once(datetime.now(UTC)) == 1
    assert len(repo_changed.created_versions) == 1
    assert repo_changed.updates[0]["last_status"] == "updated"
    assert len(pub_changed.events) == 1
    assert pub_changed.events[0]["event_type"] == "document.versioned"

    # 3. Workspace suspenso -> skipped
    repo_susp = _MemoryRecaptureRepo(
        [
            DueURLSchedule(
                schedule_id="sch-2",
                workspace_id="ws-2",
                workspace_status="suspended",
                document_id="doc-2",
                notebook_id="nb-2",
                title="Guia",
                source_url="https://docs.example.com/guide",
                interval_unit="weekly",
                last_content_hash="",
                current_version=1,
                author_user_id="user-1",
            )
        ]
    )
    sched_susp = URLRecaptureScheduler(
        repository=repo_susp,
        ssrf_validator=SSRFValidator(resolver=_stub_resolver),
    )
    assert sched_susp.run_once(datetime.now(UTC)) == 1
    assert repo_susp.updates[0]["last_status"] == "skipped"


def test_build_pinned_request_target_and_transport_enforce_dns_pinning() -> None:
    # 1. HTTPS IPv4 com porta customizada
    url_v4, hdrs_v4, ext_v4 = build_pinned_request_target(
        SSRFValidationResult(
            url="https://hooks.example.com:8443/v1/hook?a=1",
            host="hooks.example.com",
            pinned_ip="93.184.216.34",
        )
    )
    assert url_v4 == "https://93.184.216.34:8443/v1/hook?a=1"
    assert hdrs_v4 == {"Host": "hooks.example.com:8443"}
    assert ext_v4 == {"sni_hostname": b"hooks.example.com"}

    # 2. HTTPS IPv6
    url_v6, hdrs_v6, ext_v6 = build_pinned_request_target(
        SSRFValidationResult(
            url="https://hooks.example.com/hook",
            host="hooks.example.com",
            pinned_ip="2606:2800:220:1:248:1893:25c8:1946",
        )
    )
    assert url_v6 == "https://[2606:2800:220:1:248:1893:25c8:1946]/hook"
    assert hdrs_v6 == {"Host": "hooks.example.com"}
    assert ext_v6 == {"sni_hostname": b"hooks.example.com"}

    # 3. HTTP (sem SNI)
    url_http, hdrs_http, ext_http = build_pinned_request_target(
        SSRFValidationResult(
            url="http://hooks.example.com/hook",
            host="hooks.example.com",
            pinned_ip="93.184.216.34",
        )
    )
    assert url_http == "http://93.184.216.34/hook"
    assert hdrs_http == {"Host": "hooks.example.com"}
    assert ext_http == {}

    # 4. SSRFPinnedTransport resolve DNS uma única vez e envia ao pinned_ip
    resolve_calls = 0

    def counting_resolver(host: str) -> list[str]:
        nonlocal resolve_calls
        resolve_calls += 1
        return _stub_resolver(host)

    captured: list[httpx.Request] = []

    def mock_inner(request: httpx.Request) -> httpx.Response:
        captured.append(request)
        return httpx.Response(200, text="ok")

    validator = SSRFValidator(resolver=counting_resolver)
    with create_ssrf_safe_client(
        validator, inner_transport=httpx.MockTransport(mock_inner)
    ) as client:
        resp = client.get("https://hooks.example.com/osknow")
        assert resp.status_code == 200
        assert resolve_calls == 1
        assert len(captured) == 1
        assert captured[0].url.host == "93.184.216.34"
        assert captured[0].headers["host"] == "hooks.example.com"
        assert captured[0].extensions["sni_hostname"] == b"hooks.example.com"

        with pytest.raises(SSRFBlockedError):
            client.get("http://169.254.169.254/latest/meta-data")


def test_webhooks_worker_pins_dns_without_second_resolution() -> None:
    resolve_calls = 0

    def counting_resolver(host: str) -> list[str]:
        nonlocal resolve_calls
        resolve_calls += 1
        return _stub_resolver(host)

    captured: list[httpx.Request] = []

    def handler(request: httpx.Request) -> httpx.Response:
        captured.append(request)
        return httpx.Response(200)

    validator = SSRFValidator(resolver=counting_resolver)
    repo = _MemoryWebhookRepo(
        [
            WebhookRecord(
                id="wh-pin",
                workspace_id="ws-1",
                name="Pinned",
                target_url="https://hooks.example.com/osknow",
                secret_ciphertext="whsec_secret_123456",
                events=["document.created"],
                custom_headers={},
            )
        ]
    )
    worker = WebhooksWorker(
        repository=repo,
        ssrf_validator=validator,
        encryption_key="dev-key",
        http_client=create_ssrf_safe_client(
            validator, inner_transport=httpx.MockTransport(handler)
        ),
    )
    msg = json.dumps(
        {
            "delivery_id": "deliv-pin",
            "workspace_id": "ws-1",
            "event_type": "document.created",
            "payload": {},
        }
    ).encode("utf-8")
    assert worker.handle_delivery(msg) is True
    assert resolve_calls == 1
    assert len(captured) == 1
    assert captured[0].url.host == "93.184.216.34"
    assert captured[0].headers["host"] == "hooks.example.com"
    assert captured[0].extensions["sni_hostname"] == b"hooks.example.com"


def test_url_recapture_pins_dns_and_aborts_when_body_exceeds_max_bytes() -> None:
    resolve_calls = 0

    def counting_resolver(host: str) -> list[str]:
        nonlocal resolve_calls
        resolve_calls += 1
        return _stub_resolver(host)

    captured: list[httpx.Request] = []

    class _ChunkedStream(httpx.SyncByteStream):
        def __init__(self, chunks: list[bytes]) -> None:
            self._chunks = chunks

        def __iter__(self) -> Iterator[bytes]:
            yield from self._chunks

    def oversized_stream_handler(request: httpx.Request) -> httpx.Response:
        captured.append(request)
        # Sem Content-Length para exercitar o corte incremental por chunks
        return httpx.Response(
            200,
            headers={"content-type": "text/plain"},
            stream=_ChunkedStream([b"A" * 60, b"B" * 60]),
        )

    validator = SSRFValidator(resolver=counting_resolver)
    repo = _MemoryRecaptureRepo(
        [
            DueURLSchedule(
                schedule_id="sch-big",
                workspace_id="ws-1",
                workspace_status="active",
                document_id="doc-big",
                notebook_id="nb-1",
                title="Grande",
                source_url="https://docs.example.com/huge",
                interval_unit="daily",
                last_content_hash="",
                current_version=1,
                author_user_id="user-1",
            )
        ]
    )
    sched = URLRecaptureScheduler(
        repository=repo,
        ssrf_validator=validator,
        http_client=create_ssrf_safe_client(
            validator, inner_transport=httpx.MockTransport(oversized_stream_handler)
        ),
        max_recapture_bytes=100,
    )
    assert sched.run_once(datetime.now(UTC)) == 1
    assert resolve_calls == 1
    assert len(captured) == 1
    assert captured[0].url.host == "93.184.216.34"
    assert captured[0].headers["host"] == "docs.example.com"
    assert captured[0].extensions["sni_hostname"] == b"docs.example.com"
    assert repo.created_versions == []
    assert repo.updates[0]["last_status"] == "error"
    assert "100 bytes" in repo.updates[0]["last_error"]

    # Também aborta antecipadamente quando Content-Length já declara tamanho excessivo
    repo_cl = _MemoryRecaptureRepo(repo._schedules)
    sched_cl = URLRecaptureScheduler(
        repository=repo_cl,
        ssrf_validator=SSRFValidator(resolver=_stub_resolver),
        http_client=httpx.Client(
            transport=httpx.MockTransport(
                lambda _req: httpx.Response(
                    200,
                    headers={"content-type": "text/plain", "content-length": "999999"},
                    content=b"pequeno",
                )
            )
        ),
        max_recapture_bytes=100,
    )
    assert sched_cl.run_once(datetime.now(UTC)) == 1
    assert repo_cl.created_versions == []
    assert repo_cl.updates[0]["last_status"] == "error"
    assert "100 bytes" in repo_cl.updates[0]["last_error"]
