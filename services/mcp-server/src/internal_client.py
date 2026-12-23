"""Cliente HTTP interno autenticado para comunicação com core e search-service."""

from __future__ import annotations

from typing import Any

import httpx

from src.models import MCPTokenContext
from src.observability import get_traceparent


class InternalServiceError(Exception):
    """Erro ao consultar serviços internos core ou search-service."""

    def __init__(self, service: str, status_code: int, detail: str) -> None:
        super().__init__(detail)
        self.service = service
        self.status_code = status_code
        self.detail = detail


class InternalServiceClient:
    """Encapsula chamadas HTTP internas com injeção de X-User-ID, X-Tenant-ID e Correlation-ID."""

    def __init__(
        self,
        core_service_url: str,
        search_service_url: str,
        timeout_seconds: float = 10.0,
        core_transport: httpx.AsyncBaseTransport | None = None,
        search_transport: httpx.AsyncBaseTransport | None = None,
    ) -> None:
        self._core_url = core_service_url.rstrip("/")
        self._search_url = search_service_url.rstrip("/")
        self._timeout = timeout_seconds
        self._core_transport = core_transport
        self._search_transport = search_transport

    @staticmethod
    def build_identity_headers(context: MCPTokenContext) -> dict[str, str]:
        """Monta headers internos confiáveis a partir do contexto validado do Token MCP."""
        headers = {
            "X-User-ID": context.user_id,
            "X-Tenant-ID": context.workspace_id,
        }
        if context.correlation_id:
            headers["X-Correlation-ID"] = context.correlation_id
        traceparent = get_traceparent()
        if traceparent:
            headers["traceparent"] = traceparent
        return headers

    async def get_core(
        self,
        context: MCPTokenContext,
        path: str,
        params: dict[str, Any] | None = None,
    ) -> Any:
        """Executa GET autenticado no serviço core."""
        return await self._request(
            service="core",
            base_url=self._core_url,
            transport=self._core_transport,
            method="GET",
            path=path,
            context=context,
            params=params,
        )

    async def post_core(
        self,
        context: MCPTokenContext,
        path: str,
        json_body: dict[str, Any] | None = None,
    ) -> Any:
        """Executa POST autenticado no serviço core."""
        return await self._request(
            service="core",
            base_url=self._core_url,
            transport=self._core_transport,
            method="POST",
            path=path,
            context=context,
            json_body=json_body,
        )

    async def post_search(
        self,
        context: MCPTokenContext,
        path: str,
        json_body: dict[str, Any],
    ) -> Any:
        """Executa POST autenticado no search-service."""
        return await self._request(
            service="search-service",
            base_url=self._search_url,
            transport=self._search_transport,
            method="POST",
            path=path,
            context=context,
            json_body=json_body,
        )

    async def check_core_health(self) -> bool:
        """Verifica /health do serviço core."""
        return await self._ping(self._core_url, self._core_transport)

    async def check_search_health(self) -> bool:
        """Verifica /health do search-service."""
        return await self._ping(self._search_url, self._search_transport)

    async def _ping(
        self,
        base_url: str,
        transport: httpx.AsyncBaseTransport | None,
    ) -> bool:
        try:
            async with httpx.AsyncClient(
                base_url=base_url,
                timeout=min(self._timeout, 2.0),
                transport=transport,
            ) as client:
                resp = await client.get("/health")
                return resp.status_code == 200
        except httpx.HTTPError:
            return False

    async def _request(
        self,
        service: str,
        base_url: str,
        transport: httpx.AsyncBaseTransport | None,
        method: str,
        path: str,
        context: MCPTokenContext,
        params: dict[str, Any] | None = None,
        json_body: dict[str, Any] | None = None,
    ) -> Any:
        headers = self.build_identity_headers(context)
        try:
            async with httpx.AsyncClient(
                base_url=base_url,
                timeout=self._timeout,
                transport=transport,
            ) as client:
                resp = await client.request(
                    method=method,
                    url=path,
                    headers=headers,
                    params=params,
                    json=json_body,
                )
        except (httpx.TimeoutException, httpx.TransportError) as exc:
            raise InternalServiceError(service, 503, f"{service} indisponível") from exc

        if resp.status_code >= 400:
            raise InternalServiceError(
                service,
                resp.status_code,
                f"erro ao consultar {service} (HTTP {resp.status_code})",
            )

        return resp.json()
