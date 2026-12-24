"""Worker assíncrono de despacho de Webhooks com HMAC-SHA256, anti-SSRF e retries exponenciais."""

from __future__ import annotations

import base64
import ctypes
import ctypes.util
import hashlib
import hmac
import json
import logging
import time
from collections.abc import Callable
from dataclasses import dataclass
from datetime import UTC, datetime
from typing import Any, Protocol

import httpx
import psycopg

from src.ssrf import (
    SSRFBlockedError,
    SSRFValidator,
    build_pinned_request_target,
    create_ssrf_safe_client,
)

logger = logging.getLogger(__name__)

DEFAULT_RETRY_BACKOFFS: tuple[float, ...] = (5.0, 30.0, 120.0, 600.0)
CIPHER_PREFIX = "enc:v1:"


@dataclass(frozen=True)
class WebhookRecord:
    """Representação de um webhook ativo carregado do banco."""

    id: str
    workspace_id: str
    name: str
    target_url: str
    secret_ciphertext: str
    events: list[str]
    custom_headers: dict[str, str]


@dataclass(frozen=True)
class DeliveryAttemptResult:
    """Resultado de uma tentativa individual de entrega."""

    webhook_id: str
    workspace_id: str
    event_type: str
    status_code: int
    attempt: int
    duration_ms: int
    error_message: str
    delivered_at: datetime


class WebhookRepositoryProtocol(Protocol):
    """Contrato mínimo de persistência consumido pelo WebhooksWorker."""

    def list_active_webhooks_for_event(
        self, workspace_id: str, event_type: str
    ) -> list[WebhookRecord]: ...

    def record_delivery(self, attempt: DeliveryAttemptResult) -> None: ...


class PostgresWebhookRepository:
    """Repositório PostgreSQL para consulta de webhooks ativos e gravação de entregas."""

    def __init__(self, database_url: str) -> None:
        self._database_url = database_url

    def list_active_webhooks_for_event(
        self, workspace_id: str, event_type: str
    ) -> list[WebhookRecord]:
        with psycopg.connect(self._database_url) as conn, conn.cursor() as cur:
            cur.execute(
                """
                SELECT w.id::text, w.workspace_id::text, w.name, w.target_url,
                       w.secret_ciphertext_or_value, w.events, w.custom_headers
                FROM webhooks w
                INNER JOIN workspaces ws ON ws.id = w.workspace_id
                WHERE w.workspace_id = %s::uuid
                  AND w.is_active = true
                  AND ws.status = 'active'
                  AND %s = ANY(w.events)
                """,
                (workspace_id, event_type),
            )
            rows = cur.fetchall()

        out: list[WebhookRecord] = []
        for row in rows:
            headers = row[6] if isinstance(row[6], dict) else {}
            out.append(
                WebhookRecord(
                    id=str(row[0]),
                    workspace_id=str(row[1]),
                    name=str(row[2]),
                    target_url=str(row[3]),
                    secret_ciphertext=str(row[4]),
                    events=list(row[5] or []),
                    custom_headers={str(k): str(v) for k, v in headers.items()},
                )
            )
        return out

    def record_delivery(self, attempt: DeliveryAttemptResult) -> None:
        with psycopg.connect(self._database_url) as conn, conn.cursor() as cur:
            cur.execute(
                """
                INSERT INTO webhook_deliveries (
                    webhook_id, workspace_id, event_type, status_code,
                    attempt, duration_ms, error_message, delivered_at
                )
                VALUES (%s::uuid, %s::uuid, %s, %s, %s, %s, %s, %s)
                """,
                (
                    attempt.webhook_id,
                    attempt.workspace_id,
                    attempt.event_type,
                    attempt.status_code,
                    attempt.attempt,
                    attempt.duration_ms,
                    attempt.error_message[:500],
                    attempt.delivered_at,
                ),
            )
            conn.commit()


def derive_aes_key(raw_key: str) -> bytes:
    """Deriva chave AES-256 (32 bytes) compatível com services/core/secret_cipher.go."""
    trimmed = raw_key.strip()
    try:
        raw_hex = bytes.fromhex(trimmed)
        if len(raw_hex) == 32:
            return raw_hex
    except ValueError:
        pass
    try:
        raw_b64 = base64.b64decode(trimmed, validate=True)
        if len(raw_b64) == 32:
            return raw_b64
    except Exception:
        pass
    return hashlib.sha256(trimmed.encode("utf-8")).digest()


def _aes256_gcm_decrypt_libcrypto(key: bytes, nonce: bytes, ciphertext_and_tag: bytes) -> bytes:
    """Decifra AES-256-GCM usando libcrypto (OpenSSL) via ctypes sem dependências Python extras."""
    if len(ciphertext_and_tag) < 16:
        raise ValueError("ciphertext truncado")
    ciphertext = ciphertext_and_tag[:-16]
    tag = ciphertext_and_tag[-16:]

    lib_name = ctypes.util.find_library("crypto") or "libcrypto.so.3"
    lib = ctypes.CDLL(lib_name)

    lib.EVP_CIPHER_CTX_new.restype = ctypes.c_void_p
    lib.EVP_CIPHER_CTX_free.argtypes = [ctypes.c_void_p]
    lib.EVP_aes_256_gcm.restype = ctypes.c_void_p
    lib.EVP_DecryptInit_ex.argtypes = [
        ctypes.c_void_p,
        ctypes.c_void_p,
        ctypes.c_void_p,
        ctypes.c_char_p,
        ctypes.c_char_p,
    ]
    lib.EVP_CIPHER_CTX_ctrl.argtypes = [
        ctypes.c_void_p,
        ctypes.c_int,
        ctypes.c_int,
        ctypes.c_void_p,
    ]
    lib.EVP_DecryptUpdate.argtypes = [
        ctypes.c_void_p,
        ctypes.c_char_p,
        ctypes.POINTER(ctypes.c_int),
        ctypes.c_char_p,
        ctypes.c_int,
    ]
    lib.EVP_DecryptFinal_ex.argtypes = [
        ctypes.c_void_p,
        ctypes.c_char_p,
        ctypes.POINTER(ctypes.c_int),
    ]

    evp_ctrl_gcm_set_ivlen = 0x9
    evp_ctrl_gcm_set_tag = 0x11

    ctx = lib.EVP_CIPHER_CTX_new()
    if not ctx:
        raise RuntimeError("falha ao alocar EVP_CIPHER_CTX")
    try:
        if lib.EVP_DecryptInit_ex(ctx, lib.EVP_aes_256_gcm(), None, None, None) != 1:
            raise RuntimeError("EVP_DecryptInit_ex falhou")
        if lib.EVP_CIPHER_CTX_ctrl(ctx, evp_ctrl_gcm_set_ivlen, len(nonce), None) != 1:
            raise RuntimeError("EVP_CTRL_GCM_SET_IVLEN falhou")
        if lib.EVP_DecryptInit_ex(ctx, None, None, key, nonce) != 1:
            raise RuntimeError("EVP_DecryptInit_ex key/iv falhou")

        out_buf = ctypes.create_string_buffer(len(ciphertext) + 16)
        out_len = ctypes.c_int(0)
        if (
            lib.EVP_DecryptUpdate(
                ctx, out_buf, ctypes.byref(out_len), ciphertext, len(ciphertext)
            )
            != 1
        ):
            raise RuntimeError("EVP_DecryptUpdate falhou")

        tag_buf = ctypes.create_string_buffer(tag, len(tag))
        if lib.EVP_CIPHER_CTX_ctrl(ctx, evp_ctrl_gcm_set_tag, len(tag), tag_buf) != 1:
            raise RuntimeError("EVP_CTRL_GCM_SET_TAG falhou")

        final_buf = ctypes.create_string_buffer(16)
        final_len = ctypes.c_int(0)
        if lib.EVP_DecryptFinal_ex(ctx, final_buf, ctypes.byref(final_len)) != 1:
            raise ValueError("falha na autenticação da tag GCM")

        return out_buf.raw[: out_len.value] + final_buf.raw[: final_len.value]
    finally:
        lib.EVP_CIPHER_CTX_free(ctx)


def decrypt_webhook_secret(encoded: str, encryption_key: str) -> str:
    """Decifra segredo de webhook prefixado com enc:v1: (AES-256-GCM)."""
    trimmed = encoded.strip()
    if not trimmed.startswith(CIPHER_PREFIX):
        return trimmed
    raw = base64.b64decode(trimmed[len(CIPHER_PREFIX) :])
    if len(raw) < 12 + 16:
        raise ValueError("segredo cifrado inválido ou truncado")
    nonce, payload = raw[:12], raw[12:]
    key = derive_aes_key(encryption_key)
    plain = _aes256_gcm_decrypt_libcrypto(key, nonce, payload)
    return plain.decode("utf-8")


def compute_webhook_signature(secret: str, body: bytes) -> str:
    """Calcula X-OSKnow-Signature-256: sha256=<hmac-sha256-hex>."""
    digest = hmac.new(secret.encode("utf-8"), body, hashlib.sha256).hexdigest()
    return f"sha256={digest}"


def _is_retryable_status(status_code: int) -> bool:
    return status_code == 0 or status_code == 429 or status_code >= 500


def _is_reserved_header(name: str) -> bool:
    lower = name.strip().lower()
    return lower in ("host", "content-length") or lower.startswith("x-osknow-")


class WebhooksWorker:
    """Consumidor de mensagens da fila osknow.webhooks.dispatch."""

    def __init__(
        self,
        repository: WebhookRepositoryProtocol,
        ssrf_validator: SSRFValidator,
        encryption_key: str,
        http_client: httpx.Client | None = None,
        retry_backoffs: tuple[float, ...] = DEFAULT_RETRY_BACKOFFS,
        sleep_fn: Callable[[float], None] = time.sleep,
    ) -> None:
        self._repo = repository
        self._ssrf = ssrf_validator
        self._encryption_key = encryption_key
        self._client = http_client or create_ssrf_safe_client(ssrf_validator, timeout=10.0)
        self._backoffs = retry_backoffs
        self._sleep = sleep_fn

    def handle_delivery(
        self,
        body: bytes,
        headers: dict[str, Any] | None = None,
        *,
        channel: Any = None,
        delivery_tag: int = 0,
        header_correlation_id: str = "",
    ) -> bool:
        """Processa um evento da fila osknow.webhooks.dispatch; retorna True para ACK."""
        _ = (headers, header_correlation_id)
        try:
            return self._process_message(body)
        finally:
            if channel is not None:
                channel.basic_ack(delivery_tag=delivery_tag)

    def _process_message(self, body: bytes) -> bool:
        try:
            event = json.loads(body.decode("utf-8"))
        except Exception:
            logger.error("webhook_event_invalid_json")
            return True

        workspace_id = str(event.get("workspace_id", "")).strip()
        event_type = str(event.get("event_type", "")).strip()
        delivery_id = str(event.get("delivery_id", "")).strip() or f"evt-{int(time.time() * 1000)}"
        if not workspace_id or not event_type:
            logger.warning("webhook_event_missing_fields")
            return True

        webhooks = self._repo.list_active_webhooks_for_event(workspace_id, event_type)
        if not webhooks:
            return True

        outbound_payload = {
            "event": event_type,
            "delivery_id": delivery_id,
            "workspace_id": workspace_id,
            "occurred_at": event.get("occurred_at") or datetime.now(UTC).isoformat(),
            "data": event.get("payload") or {},
        }
        raw_body = json.dumps(outbound_payload, separators=(",", ":"), ensure_ascii=False).encode(
            "utf-8"
        )

        for wh in webhooks:
            self._deliver_with_retries(wh, event_type, delivery_id, raw_body)

        return True

    def _deliver_with_retries(
        self,
        wh: WebhookRecord,
        event_type: str,
        delivery_id: str,
        raw_body: bytes,
    ) -> None:
        max_attempts = max(1, len(self._backoffs))
        try:
            secret = decrypt_webhook_secret(wh.secret_ciphertext, self._encryption_key)
        except Exception as exc:
            self._repo.record_delivery(
                DeliveryAttemptResult(
                    webhook_id=wh.id,
                    workspace_id=wh.workspace_id,
                    event_type=event_type,
                    status_code=0,
                    attempt=1,
                    duration_ms=0,
                    error_message=f"erro ao decifrar segredo: {exc}",
                    delivered_at=datetime.now(UTC),
                )
            )
            return

        signature = compute_webhook_signature(secret, raw_body)
        headers: dict[str, str] = {
            "Content-Type": "application/json; charset=utf-8",
            "User-Agent": "OSKnow-Webhooks/1.2",
            "X-OSKnow-Event": event_type,
            "X-OSKnow-Delivery": delivery_id,
            "X-OSKnow-Delivery-ID": delivery_id,
            "X-OSKnow-Signature-256": signature,
        }
        for k, v in wh.custom_headers.items():
            if not _is_reserved_header(k):
                headers[k] = v

        for attempt in range(1, max_attempts + 1):
            started = time.monotonic()
            status_code = 0
            error_msg = ""

            try:
                validation = self._ssrf.validate_url(wh.target_url)
                pinned_url, pinned_headers, extensions = build_pinned_request_target(validation)
                request_headers = {**headers, **pinned_headers}
                resp = self._client.post(
                    pinned_url,
                    content=raw_body,
                    headers=request_headers,
                    extensions=extensions,
                )
                status_code = int(resp.status_code)
                if status_code < 200 or status_code >= 300:
                    error_msg = f"HTTP {status_code}"
            except SSRFBlockedError as exc:
                error_msg = f"SSRF bloqueado: {exc}"
                duration_ms = int((time.monotonic() - started) * 1000)
                self._repo.record_delivery(
                    DeliveryAttemptResult(
                        webhook_id=wh.id,
                        workspace_id=wh.workspace_id,
                        event_type=event_type,
                        status_code=0,
                        attempt=attempt,
                        duration_ms=max(0, duration_ms),
                        error_message=error_msg,
                        delivered_at=datetime.now(UTC),
                    )
                )
                return
            except Exception as exc:
                error_msg = str(exc)

            duration_ms = int((time.monotonic() - started) * 1000)
            self._repo.record_delivery(
                DeliveryAttemptResult(
                    webhook_id=wh.id,
                    workspace_id=wh.workspace_id,
                    event_type=event_type,
                    status_code=status_code,
                    attempt=attempt,
                    duration_ms=max(0, duration_ms),
                    error_message=error_msg,
                    delivered_at=datetime.now(UTC),
                )
            )

            if 200 <= status_code < 300:
                return
            if not _is_retryable_status(status_code) or attempt >= max_attempts:
                return

            delay = self._backoffs[attempt - 1]
            if delay > 0:
                self._sleep(delay)
