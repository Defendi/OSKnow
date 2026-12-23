"""Modelos de contexto autenticado e escopos do Token MCP."""

from __future__ import annotations

from contextvars import ContextVar

from pydantic import BaseModel, Field


class MCPTokenScopes(BaseModel):
    """Escopos declarados ou efetivos de um Token MCP."""

    model_config = {"frozen": True}

    collection_ids: list[str] = Field(default_factory=list)
    notebook_ids: list[str] = Field(default_factory=list)


class MCPTokenContext(BaseModel):
    """Contexto autenticado propagado para chamadas internas após validação no auth."""

    model_config = {"frozen": True}

    valid: bool
    token_id: str = Field(min_length=1)
    workspace_id: str = Field(min_length=1)
    user_id: str = Field(min_length=1)
    role: str = Field(default="")
    read_only: bool = True
    declared_scopes: MCPTokenScopes = Field(default_factory=MCPTokenScopes)
    effective_scopes: MCPTokenScopes = Field(default_factory=MCPTokenScopes)
    credential_prefix: str = Field(default="")
    correlation_id: str = Field(default="")


_mcp_context_var: ContextVar[MCPTokenContext | None] = ContextVar("mcp_token_context", default=None)


def set_mcp_context(context: MCPTokenContext) -> None:
    """Define o contexto do Token MCP ativo para a requisição corrente."""
    _mcp_context_var.set(context)


def get_mcp_context() -> MCPTokenContext | None:
    """Obtém o contexto do Token MCP ativo, se autenticado."""
    return _mcp_context_var.get()


def clear_mcp_context() -> None:
    """Limpa o contexto do Token MCP ao final da requisição."""
    _mcp_context_var.set(None)
