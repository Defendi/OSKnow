"""Cliente de validação de Token MCP junto ao serviço auth (fail-closed)."""

from __future__ import annotations

import httpx
from pydantic import ValidationError

from src.audit_publisher import mask_credential_prefix
from src.models import MCPTokenContext
from src.observability import get_traceparent

_REST_API_KEY_PREFIXES = ("osk_live_", "osk_api_")


class MCPAuthError(Exception):
    """Erro de autenticação ou segregação de canal no servidor MCP."""

    def __init__(self, status_code: int, detail: str) -> None:
        super().__init__(detail)
        self.status_code = status_code
        self.detail = detail


def extract_bearer_token(authorization_header: str | None) -> str:
    """Extrai o Bearer token e rejeita explicitamente API Keys REST no canal MCP."""
    if not authorization_header:
        raise MCPAuthError(401, "token MCP ausente")

    parts = authorization_header.strip().split(None, 1)
    if len(parts) != 2 or parts[0].lower() != "bearer":
        raise MCPAuthError(401, "cabeçalho Authorization Bearer obrigatório")

    token = parts[1].strip()
    if not token:
        raise MCPAuthError(401, "token MCP vazio")

    if token.startswith(_REST_API_KEY_PREFIXES):
        raise MCPAuthError(403, "API Key REST não é permitida no canal MCP")

    return token


class AuthClient:
    """Valida Tokens MCP via POST /internal/mcp-tokens/validate no serviço auth."""

    def __init__(
        self,
        auth_service_url: str,
        timeout_seconds: float = 5.0,
        transport: httpx.AsyncBaseTransport | None = None,
    ) -> None:
        self._base_url = auth_service_url.rstrip("/")
        self._timeout = timeout_seconds
        self._transport = transport

    async def validate_mcp_token(
        self,
        token: str,
        correlation_id: str = "",
    ) -> MCPTokenContext:
        """Valida o Token MCP em modo fail-closed e retorna seu contexto efetivo."""
        if token.startswith(_REST_API_KEY_PREFIXES):
            raise MCPAuthError(403, "API Key REST não é permitida no canal MCP")

        headers: dict[str, str] = {"Content-Type": "application/json"}
        if correlation_id:
            headers["X-Correlation-ID"] = correlation_id
        traceparent = get_traceparent()
        if traceparent:
            headers["traceparent"] = traceparent

        try:
            async with httpx.AsyncClient(
                base_url=self._base_url,
                timeout=self._timeout,
                transport=self._transport,
            ) as client:
                response = await client.post(
                    "/internal/mcp-tokens/validate",
                    headers=headers,
                    json={"token": token},
                )
        except (httpx.TimeoutException, httpx.TransportError) as exc:
            raise MCPAuthError(503, "serviço de autenticação indisponível") from exc

        if response.status_code == 401:
            raise MCPAuthError(401, "token MCP inválido, revogado ou expirado")
        if response.status_code == 403:
            raise MCPAuthError(403, "credencial rejeitada no canal MCP")
        if response.status_code != 200:
            raise MCPAuthError(503, "falha ao validar token MCP")

        try:
            payload = response.json()
            payload["correlation_id"] = correlation_id
            payload["credential_prefix"] = mask_credential_prefix(token)
            context = MCPTokenContext.model_validate(payload)
        except (ValueError, ValidationError) as exc:
            raise MCPAuthError(503, "resposta inválida do serviço de autenticação") from exc

        if not context.valid:
            raise MCPAuthError(401, "token MCP inválido")
        return context

    async def check_health(self) -> bool:
        """Verifica conectividade com /health do serviço auth."""
        try:
            async with httpx.AsyncClient(
                base_url=self._base_url,
                timeout=min(self._timeout, 2.0),
                transport=self._transport,
            ) as client:
                response = await client.get("/health")
                return response.status_code == 200
        except httpx.HTTPError:
            return False
