"""Validador anti-SSRF com resolução DNS, bloqueio de faixas privadas/metadata e allowlist."""

from __future__ import annotations

import ipaddress
import os
import socket
from collections.abc import Callable
from dataclasses import dataclass
from typing import Any
from urllib.parse import urlparse, urlsplit, urlunsplit

import httpx

IPNetwork = ipaddress.IPv4Network | ipaddress.IPv6Network
IPAddress = ipaddress.IPv4Address | ipaddress.IPv6Address

BLOCKED_NETWORKS: tuple[IPNetwork, ...] = (
    ipaddress.ip_network("0.0.0.0/8"),
    ipaddress.ip_network("10.0.0.0/8"),
    ipaddress.ip_network("100.64.0.0/10"),
    ipaddress.ip_network("127.0.0.0/8"),
    ipaddress.ip_network("169.254.0.0/16"),
    ipaddress.ip_network("172.16.0.0/12"),
    ipaddress.ip_network("192.0.0.0/24"),
    ipaddress.ip_network("192.0.2.0/24"),
    ipaddress.ip_network("192.168.0.0/16"),
    ipaddress.ip_network("198.18.0.0/15"),
    ipaddress.ip_network("198.51.100.0/24"),
    ipaddress.ip_network("203.0.113.0/24"),
    ipaddress.ip_network("224.0.0.0/4"),
    ipaddress.ip_network("240.0.0.0/4"),
    ipaddress.ip_network("::/128"),
    ipaddress.ip_network("::1/128"),
    ipaddress.ip_network("fc00::/7"),
    ipaddress.ip_network("fe80::/10"),
    ipaddress.ip_network("ff00::/8"),
)


class SSRFBlockedError(PermissionError):
    """Erro levantado quando o destino viola a política anti-SSRF."""


ResolverFn = Callable[[str], list[str]]


def _default_resolver(host: str) -> list[str]:
    infos = socket.getaddrinfo(host, None, type=socket.SOCK_STREAM)
    ips: list[str] = []
    for info in infos:
        sockaddr = info[4]
        ip_str = str(sockaddr[0])
        if ip_str not in ips:
            ips.append(ip_str)
    return ips


@dataclass(frozen=True)
class SSRFValidationResult:
    """Resultado validado com host original e primeiro IP público fixado (DNS pinning)."""

    url: str
    host: str
    pinned_ip: str | None


class SSRFValidator:
    """Validador anti-SSRF para chamadas de saída de webhooks e recaptura de URLs."""

    def __init__(
        self,
        allowlist_csv: str = "",
        resolver: ResolverFn | None = None,
    ) -> None:
        self._allow_hosts: set[str] = set()
        self._allow_networks: list[IPNetwork] = []
        self._resolver: ResolverFn = resolver or _default_resolver

        for raw in allowlist_csv.split(","):
            entry = raw.strip().lower()
            if not entry:
                continue
            try:
                if "/" in entry:
                    self._allow_networks.append(ipaddress.ip_network(entry, strict=False))
                else:
                    addr = ipaddress.ip_address(entry)
                    self._allow_networks.append(ipaddress.ip_network(addr))
                continue
            except ValueError:
                self._allow_hosts.add(entry)

    @classmethod
    def from_env(cls) -> SSRFValidator:
        parts = [
            os.environ.get("SSRF_ALLOWLIST", "").strip(),
            os.environ.get("WEBHOOK_ALLOWED_INTERNAL_HOSTS", "").strip(),
        ]
        combined = ",".join(p for p in parts if p)
        return cls(allowlist_csv=combined)

    def validate_url(self, raw_url: str) -> SSRFValidationResult:
        trimmed = raw_url.strip()
        if not trimmed:
            raise SSRFBlockedError("URL vazia")

        parsed = urlparse(trimmed)
        scheme = parsed.scheme.lower()
        if scheme not in ("http", "https"):
            raise SSRFBlockedError(f"Esquema não permitido: {scheme}")

        host = (parsed.hostname or "").strip().lower()
        if not host:
            raise SSRFBlockedError("Host ausente na URL")

        if host in self._allow_hosts:
            return SSRFValidationResult(url=trimmed, host=host, pinned_ip=None)

        if (
            host == "localhost"
            or host.endswith(".localhost")
            or host.endswith(".local")
            or host.endswith(".internal")
        ):
            raise SSRFBlockedError(f"Host interno bloqueado: {host}")

        try:
            literal_ip = ipaddress.ip_address(host)
        except ValueError:
            literal_ip = None

        if literal_ip is not None:
            if self._is_ip_blocked(literal_ip):
                raise SSRFBlockedError(f"Endereço IP bloqueado: {literal_ip}")
            return SSRFValidationResult(url=trimmed, host=host, pinned_ip=str(literal_ip))

        try:
            resolved = self._resolver(host)
        except OSError as exc:
            raise SSRFBlockedError(f"Falha ao resolver DNS para {host}: {exc}") from exc

        if not resolved:
            raise SSRFBlockedError(f"Nenhum IP resolvido para {host}")

        pinned: str | None = None
        for ip_str in resolved:
            addr = ipaddress.ip_address(ip_str)
            if self._is_ip_blocked(addr):
                raise SSRFBlockedError(f"Host {host} resolve para IP bloqueado: {addr}")
            if pinned is None:
                pinned = str(addr)

        return SSRFValidationResult(url=trimmed, host=host, pinned_ip=pinned)

    def _is_ip_blocked(self, addr: IPAddress) -> bool:
        if isinstance(addr, ipaddress.IPv6Address) and addr.ipv4_mapped is not None:
            addr = addr.ipv4_mapped

        for net in self._allow_networks:
            if addr.version == net.version and addr in net:
                return False

        if (
            addr.is_loopback
            or addr.is_private
            or addr.is_link_local
            or addr.is_multicast
            or addr.is_unspecified
            or addr.is_reserved
        ):
            return True

        return any(addr.version == net.version and addr in net for net in BLOCKED_NETWORKS)


def _format_host_for_netloc(host: str) -> str:
    if ":" in host and not host.startswith("["):
        return f"[{host}]"
    return host


def build_pinned_request_target(
    validation: SSRFValidationResult,
) -> tuple[str, dict[str, str], dict[str, Any]]:
    """Constrói URL com IP fixado (DNS pinning), header Host original e SNI para HTTPS."""
    if not validation.pinned_ip:
        return validation.url, {}, {}

    parsed = urlsplit(validation.url)
    original_host = validation.host
    pinned_ip = validation.pinned_ip
    port = parsed.port

    host_header = _format_host_for_netloc(original_host)
    if port is not None:
        host_header = f"{host_header}:{port}"

    pinned_netloc = _format_host_for_netloc(pinned_ip)
    if port is not None:
        pinned_netloc = f"{pinned_netloc}:{port}"

    if parsed.username is not None:
        userinfo = parsed.username
        if parsed.password is not None:
            userinfo = f"{userinfo}:{parsed.password}"
        pinned_netloc = f"{userinfo}@{pinned_netloc}"

    pinned_url = urlunsplit((parsed.scheme, pinned_netloc, parsed.path, parsed.query, ""))
    extensions: dict[str, Any] = {}
    if parsed.scheme.lower() == "https":
        extensions["sni_hostname"] = original_host.encode("idna")

    return pinned_url, {"Host": host_header}, extensions


class SSRFPinnedTransport(httpx.BaseTransport):
    """Transporte httpx com validação anti-SSRF e DNS pinning sem segunda resolução DNS."""

    def __init__(
        self,
        validator: SSRFValidator,
        inner_transport: httpx.BaseTransport | None = None,
    ) -> None:
        self._validator = validator
        self._inner = inner_transport or httpx.HTTPTransport()

    def handle_request(self, request: httpx.Request) -> httpx.Response:
        validation = self._validator.validate_url(str(request.url))
        if not validation.pinned_ip or request.url.host == validation.pinned_ip:
            return self._inner.handle_request(request)

        pinned_url, extra_headers, extra_extensions = build_pinned_request_target(validation)
        merged_headers = httpx.Headers(request.headers)
        for key, value in extra_headers.items():
            merged_headers[key] = value
        merged_extensions = dict(request.extensions)
        merged_extensions.update(extra_extensions)

        pinned_request = httpx.Request(
            method=request.method,
            url=pinned_url,
            headers=merged_headers,
            stream=request.stream,
            extensions=merged_extensions,
        )
        return self._inner.handle_request(pinned_request)

    def close(self) -> None:
        self._inner.close()


def create_ssrf_safe_client(
    validator: SSRFValidator,
    *,
    timeout: float = 10.0,
    headers: dict[str, str] | None = None,
    inner_transport: httpx.BaseTransport | None = None,
) -> httpx.Client:
    """Cria cliente httpx com DNS pinning anti-SSRF e follow_redirects=False."""
    return httpx.Client(
        transport=SSRFPinnedTransport(validator, inner_transport=inner_transport),
        timeout=timeout,
        follow_redirects=False,
        headers=headers,
    )
