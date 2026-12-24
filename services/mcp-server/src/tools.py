"""Implementação das 6 ferramentas MCP com escopo granular, proveniência e Zero Leakage."""

from __future__ import annotations

import uuid
from typing import Any

from src.audit_publisher import AuditEmitter, AuditEvent
from src.internal_client import InternalServiceClient, InternalServiceError
from src.models import MCPTokenContext
from src.observability import METRICS


def _validate_uuid(value: str, field_name: str) -> str:
    """Valida e normaliza um identificador UUID antes de interpolá-lo em URLs internas."""
    if not isinstance(value, str):
        raise ValueError(f"{field_name} inválido: deve ser um UUID válido")
    cleaned = value.strip()
    try:
        return str(uuid.UUID(cleaned))
    except (ValueError, AttributeError, TypeError) as exc:
        raise ValueError(f"{field_name} inválido: deve ser um UUID válido") from exc


def _validate_version(version: int) -> int:
    """Valida que o número de versão de documento é um inteiro >= 1."""
    if isinstance(version, bool) or not isinstance(version, int) or version < 1:
        raise ValueError("version inválido: deve ser um número inteiro maior ou igual a 1")
    return version


class MCPToolAccessError(PermissionError):
    """Erro estruturado de permissão, escopo ou validação em ferramentas MCP."""

    def __init__(self, code: str, message: str) -> None:
        super().__init__(message)
        self.code = code
        self.message = message

    def to_dict(self) -> dict[str, str]:
        return {"error": self.code, "message": self.message}


def ensure_write_allowed(context: MCPTokenContext) -> None:
    """Bloqueia operações de mutação quando o Token MCP está em modo somente leitura."""
    if context.read_only:
        raise MCPToolAccessError(
            "forbidden",
            "token MCP em modo somente leitura não permite operações de escrita",
        )


def _paginate(items: list[Any], limit: int, offset: int) -> tuple[list[Any], int, bool]:
    total = len(items)
    sliced = items[offset : offset + limit]
    has_more = (offset + len(sliced)) < total
    return sliced, total, has_more


def _is_scoped(context: MCPTokenContext) -> bool:
    return bool(
        context.declared_scopes.collection_ids
        or context.declared_scopes.notebook_ids
        or context.effective_scopes.collection_ids
        or context.effective_scopes.notebook_ids
    )


def _is_collection_allowed(
    context: MCPTokenContext,
    collection_id: str,
    notebooks_in_ws: list[dict[str, Any]] | None = None,
) -> bool:
    if not _is_scoped(context):
        return True
    if collection_id in context.effective_scopes.collection_ids:
        return True
    if notebooks_in_ws and context.effective_scopes.notebook_ids:
        allowed_nbs = set(context.effective_scopes.notebook_ids)
        return any(
            str(nb.get("collection_id", "")) == collection_id
            and str(nb.get("id", "")) in allowed_nbs
            for nb in notebooks_in_ws
        )
    return False


def _is_notebook_allowed(
    context: MCPTokenContext,
    notebook_id: str,
    collection_id: str | None = None,
) -> bool:
    if not _is_scoped(context):
        return True
    if notebook_id in context.effective_scopes.notebook_ids:
        return True
    return bool(collection_id and collection_id in context.effective_scopes.collection_ids)


class MCPKnowledgeTools:
    """Camada de aplicação das 6 ferramentas MCP apoiada no InternalServiceClient."""

    def __init__(
        self,
        internal_client: InternalServiceClient,
        audit_emitter: AuditEmitter | None = None,
    ) -> None:
        self._client = internal_client
        self._audit = audit_emitter

    def _emit_audit(
        self,
        context: MCPTokenContext,
        *,
        action: str,
        outcome: str,
        resource_type: str = "mcp_tool",
        resource_id: str = "",
        metadata: dict[str, Any] | None = None,
    ) -> None:
        METRICS.inc_counter(
            "mcp_tool_calls_total",
            "Total de chamadas de ferramentas MCP",
            {"tool": action, "outcome": outcome},
        )
        if self._audit is None:
            return
        self._audit.emit(
            AuditEvent.create(
                workspace_id=context.workspace_id,
                actor_id=context.user_id,
                credential_prefix=context.credential_prefix,
                resource_type=resource_type,
                resource_id=resource_id,
                action=action,
                outcome=outcome,
                correlation_id=context.correlation_id,
                metadata=metadata,
            )
        )

    async def list_collections(
        self,
        context: MCPTokenContext,
        limit: int = 20,
        offset: int = 0,
    ) -> dict[str, Any]:
        """Lista coleções e cadernos visíveis dentro dos escopos efetivos do Token MCP."""
        limit = max(1, min(limit, 100))
        offset = max(0, offset)

        cols_resp = await self._client.get_core(
            context,
            f"/api/v1/workspaces/{context.workspace_id}/collections",
        )
        nbs_resp = await self._client.get_core(
            context,
            f"/api/v1/workspaces/{context.workspace_id}/notebooks",
        )

        collections = list(cols_resp.get("collections") or [])
        notebooks = list(nbs_resp.get("notebooks") or [])

        allowed_notebooks_by_col: dict[str, list[dict[str, Any]]] = {}
        for nb in notebooks:
            nb_id = str(nb.get("id", ""))
            col_id = str(nb.get("collection_id", ""))
            if _is_notebook_allowed(context, nb_id, col_id):
                allowed_notebooks_by_col.setdefault(col_id, []).append(
                    {
                        "id": nb_id,
                        "collection_id": col_id,
                        "name": nb.get("name", ""),
                        "description": nb.get("description", ""),
                    }
                )

        filtered_collections: list[dict[str, Any]] = []
        for col in collections:
            col_id = str(col.get("id", ""))
            if _is_collection_allowed(context, col_id, notebooks):
                filtered_collections.append(
                    {
                        "id": col_id,
                        "workspace_id": context.workspace_id,
                        "name": col.get("name", ""),
                        "description": col.get("description", ""),
                        "notebooks": allowed_notebooks_by_col.get(col_id, []),
                    }
                )

        page, total, has_more = _paginate(filtered_collections, limit, offset)
        self._emit_audit(
            context,
            action="list_collections",
            outcome="sucesso",
            resource_type="collection",
            metadata={"total": total},
        )
        return {
            "items": page,
            "total": total,
            "limit": limit,
            "offset": offset,
            "has_more": has_more,
        }

    async def search_knowledge(
        self,
        context: MCPTokenContext,
        query: str,
        mode: str = "hybrid",
        notebook_id: str | None = None,
        tag: str | None = None,
        origin: str | None = None,
        limit: int = 10,
        offset: int = 0,
    ) -> dict[str, Any]:
        """Executa busca autorizada no workspace respeitando escopos efetivos do Token MCP."""
        limit = max(1, min(limit, 50))
        offset = max(0, offset)

        if notebook_id is not None:
            notebook_id = _validate_uuid(notebook_id, "notebook_id")

        notebooks_map = await self._load_notebooks_map(context)
        if notebook_id:
            nb_info = notebooks_map.get(notebook_id)
            col_id = str(nb_info.get("collection_id", "")) if nb_info else None
            if not _is_notebook_allowed(context, notebook_id, col_id):
                self._emit_audit(
                    context,
                    action="search_knowledge",
                    outcome="negado",
                    resource_type="notebook",
                    resource_id=notebook_id,
                )
                raise MCPToolAccessError("forbidden", "caderno fora do escopo do token MCP")

        search_payload: dict[str, Any] = {
            "query": query,
            "mode": mode,
            "limit": limit if not _is_scoped(context) else 100,
            "offset": 0 if _is_scoped(context) else offset,
        }
        if notebook_id:
            search_payload["notebook_id"] = notebook_id
        if tag:
            search_payload["tag"] = tag
        if origin:
            search_payload["origin"] = origin

        resp = await self._client.post_search(
            context,
            f"/api/v1/workspaces/{context.workspace_id}/search",
            search_payload,
        )
        raw_items = list(resp.get("items") or [])

        if _is_scoped(context):
            scoped_items = [
                self._format_search_hit(item)
                for item in raw_items
                if _is_notebook_allowed(
                    context,
                    str(item.get("notebook_id", "")),
                    str(
                        (notebooks_map.get(str(item.get("notebook_id", ""))) or {}).get(
                            "collection_id", ""
                        )
                    ),
                )
            ]
            page, total, has_more = _paginate(scoped_items, limit, offset)
        else:
            page = [self._format_search_hit(item) for item in raw_items]
            total = int(resp.get("total", len(page)))
            has_more = (offset + len(page)) < total

        self._emit_audit(
            context,
            action="search_knowledge",
            outcome="sucesso",
            resource_type="mcp_tool",
            resource_id=notebook_id or "",
            metadata={"mode": mode, "total": total},
        )
        return {
            "mode": resp.get("mode", mode),
            "query": query,
            "items": page,
            "total": total,
            "limit": limit,
            "offset": offset,
            "has_more": has_more,
        }

    async def search_by_collection(
        self,
        context: MCPTokenContext,
        collection_id: str,
        query: str,
        mode: str = "hybrid",
        limit: int = 10,
        offset: int = 0,
    ) -> dict[str, Any]:
        """Executa busca restrita a uma coleção validando escopo do Token MCP."""
        collection_id = _validate_uuid(collection_id, "collection_id")
        limit = max(1, min(limit, 50))
        offset = max(0, offset)

        notebooks_map = await self._load_notebooks_map(context)
        if not _is_collection_allowed(context, collection_id, list(notebooks_map.values())):
            self._emit_audit(
                context,
                action="search_by_collection",
                outcome="negado",
                resource_type="collection",
                resource_id=collection_id,
            )
            raise MCPToolAccessError("forbidden", "coleção fora do escopo do token MCP")

        search_payload: dict[str, Any] = {
            "query": query,
            "mode": mode,
            "collection_id": collection_id,
            "limit": limit if not _is_scoped(context) else 100,
            "offset": 0 if _is_scoped(context) else offset,
        }
        resp = await self._client.post_search(
            context,
            f"/api/v1/workspaces/{context.workspace_id}/search",
            search_payload,
        )
        raw_items = list(resp.get("items") or [])
        if _is_scoped(context):
            scoped_items = [
                self._format_search_hit(item)
                for item in raw_items
                if _is_notebook_allowed(
                    context,
                    str(item.get("notebook_id", "")),
                    collection_id,
                )
            ]
            page, total, has_more = _paginate(scoped_items, limit, offset)
        else:
            page = [self._format_search_hit(item) for item in raw_items]
            total = int(resp.get("total", len(page)))
            has_more = (offset + len(page)) < total

        self._emit_audit(
            context,
            action="search_by_collection",
            outcome="sucesso",
            resource_type="collection",
            resource_id=collection_id,
            metadata={"mode": mode, "total": total},
        )
        return {
            "collection_id": collection_id,
            "mode": resp.get("mode", mode),
            "query": query,
            "items": page,
            "total": total,
            "limit": limit,
            "offset": offset,
            "has_more": has_more,
        }

    async def get_document(
        self,
        context: MCPTokenContext,
        document_id: str,
    ) -> dict[str, Any]:
        """Obtém metadados do documento com proveniência validando escopo do Token MCP."""
        document_id = _validate_uuid(document_id, "document_id")
        try:
            doc, collection_id = await self._fetch_authorized_document(context, document_id)
        except MCPToolAccessError:
            self._emit_audit(
                context,
                action="get_document",
                outcome="negado",
                resource_type="document",
                resource_id=document_id,
            )
            raise
        self._emit_audit(
            context,
            action="get_document",
            outcome="sucesso",
            resource_type="document",
            resource_id=document_id,
        )
        return {
            "document_id": str(doc.get("id", document_id)),
            "workspace_id": str(doc.get("workspace_id", context.workspace_id)),
            "collection_id": collection_id,
            "notebook_id": str(doc.get("notebook_id", "")),
            "title": doc.get("title", ""),
            "version": int(doc.get("current_version", 1)),
            "origin": doc.get("origin", ""),
            "categories": list(doc.get("categories") or []),
            "tags": list(doc.get("tags") or []),
            "created_at": doc.get("created_at"),
            "updated_at": doc.get("updated_at"),
        }

    async def get_document_content(
        self,
        context: MCPTokenContext,
        document_id: str,
        version: int | None = None,
        max_chars: int = 20000,
        offset: int = 0,
    ) -> dict[str, Any]:
        """Obtém conteúdo processado paginado/fatiado com proveniência e versão."""
        document_id = _validate_uuid(document_id, "document_id")
        if version is not None:
            version = _validate_version(version)
        max_chars = max(1, min(max_chars, 100000))
        offset = max(0, offset)

        try:
            doc, collection_id = await self._fetch_authorized_document(context, document_id)
        except MCPToolAccessError:
            self._emit_audit(
                context,
                action="get_document_content",
                outcome="negado",
                resource_type="document",
                resource_id=document_id,
            )
            raise
        if version is not None:
            ver_resp = await self._client.get_core(
                context,
                f"/api/v1/workspaces/{context.workspace_id}/documents/{document_id}/versions/{version}",
            )
            ver_data = ver_resp.get("version") or {}
            full_content = str(ver_data.get("content", ""))
            resolved_version = int(ver_data.get("version_number", version))
            resolved_title = str(ver_data.get("title", doc.get("title", "")))
            resolved_origin = str(ver_data.get("origin", doc.get("origin", "")))
            resolved_format = str(ver_data.get("content_format", "markdown"))
        else:
            full_content = str(doc.get("content", ""))
            resolved_version = int(doc.get("current_version", 1))
            resolved_title = str(doc.get("title", ""))
            resolved_origin = str(doc.get("origin", ""))
            resolved_format = str(doc.get("content_format", "markdown"))

        total_chars = len(full_content)
        sliced = full_content[offset : offset + max_chars]
        has_more = (offset + len(sliced)) < total_chars
        self._emit_audit(
            context,
            action="get_document_content",
            outcome="sucesso",
            resource_type="document",
            resource_id=document_id,
            metadata={"version": resolved_version, "total_chars": total_chars},
        )

        return {
            "document_id": str(doc.get("id", document_id)),
            "collection_id": collection_id,
            "notebook_id": str(doc.get("notebook_id", "")),
            "title": resolved_title,
            "version": resolved_version,
            "origin": resolved_origin,
            "content_format": resolved_format,
            "content": sliced,
            "total_chars": total_chars,
            "offset": offset,
            "max_chars": max_chars,
            "has_more": has_more,
        }

    async def get_related_documents(
        self,
        context: MCPTokenContext,
        document_id: str,
        limit: int = 20,
        offset: int = 0,
    ) -> dict[str, Any]:
        """Lista relacionamentos omitindo documentos fora do escopo do Token MCP."""
        document_id = _validate_uuid(document_id, "document_id")
        limit = max(1, min(limit, 100))
        offset = max(0, offset)

        try:
            await self._fetch_authorized_document(context, document_id)
        except MCPToolAccessError:
            self._emit_audit(
                context,
                action="get_related_documents",
                outcome="negado",
                resource_type="document",
                resource_id=document_id,
            )
            raise
        rels_resp = await self._client.get_core(
            context,
            f"/api/v1/workspaces/{context.workspace_id}/documents/{document_id}/relations",
        )
        relations = list(rels_resp.get("relations") or [])
        notebooks_map = await self._load_notebooks_map(context)

        visible_items: list[dict[str, Any]] = []
        for rel in relations:
            source_id = str(rel.get("source_document_id", ""))
            target_id = str(rel.get("target_document_id", ""))
            raw_related_id = target_id if source_id == document_id else source_id
            if not raw_related_id:
                continue
            try:
                related_id = _validate_uuid(raw_related_id, "related_id")
            except ValueError:
                continue

            try:
                rel_doc_resp = await self._client.get_core(
                    context,
                    f"/api/v1/workspaces/{context.workspace_id}/documents/{related_id}",
                )
            except InternalServiceError:
                continue

            rel_doc = rel_doc_resp.get("document") or {}
            rel_nb_id = str(rel_doc.get("notebook_id", ""))
            rel_col_id = str((notebooks_map.get(rel_nb_id) or {}).get("collection_id", ""))
            if not _is_notebook_allowed(context, rel_nb_id, rel_col_id):
                continue

            visible_items.append(
                {
                    "relation_id": str(rel.get("id", "")),
                    "relation_type": str(rel.get("relation_type", "related")),
                    "document_id": str(rel_doc.get("id", related_id)),
                    "title": rel_doc.get("title", ""),
                    "version": int(rel_doc.get("current_version", 1)),
                    "origin": rel_doc.get("origin", ""),
                    "notebook_id": rel_nb_id,
                    "collection_id": rel_col_id,
                }
            )

        page, total, has_more = _paginate(visible_items, limit, offset)
        self._emit_audit(
            context,
            action="get_related_documents",
            outcome="sucesso",
            resource_type="document",
            resource_id=document_id,
            metadata={"total": total},
        )
        return {
            "document_id": document_id,
            "items": page,
            "total": total,
            "limit": limit,
            "offset": offset,
            "has_more": has_more,
        }

    async def _load_notebooks_map(self, context: MCPTokenContext) -> dict[str, dict[str, Any]]:
        nbs_resp = await self._client.get_core(
            context,
            f"/api/v1/workspaces/{context.workspace_id}/notebooks",
        )
        return {
            str(nb.get("id", "")): nb for nb in (nbs_resp.get("notebooks") or []) if nb.get("id")
        }

    async def _fetch_authorized_document(
        self,
        context: MCPTokenContext,
        document_id: str,
    ) -> tuple[dict[str, Any], str]:
        document_id = _validate_uuid(document_id, "document_id")
        try:
            doc_resp = await self._client.get_core(
                context,
                f"/api/v1/workspaces/{context.workspace_id}/documents/{document_id}",
            )
        except InternalServiceError as exc:
            if exc.status_code in (403, 404):
                raise MCPToolAccessError(
                    "forbidden",
                    "documento inacessível ou fora do escopo do token MCP",
                ) from exc
            raise

        doc = dict(doc_resp.get("document") or {})
        notebook_id = str(doc.get("notebook_id", ""))
        notebooks_map = await self._load_notebooks_map(context)
        collection_id = str((notebooks_map.get(notebook_id) or {}).get("collection_id", ""))

        if not _is_notebook_allowed(context, notebook_id, collection_id):
            raise MCPToolAccessError("forbidden", "documento fora do escopo do token MCP")

        return doc, collection_id

    @staticmethod
    def _format_search_hit(item: dict[str, Any]) -> dict[str, Any]:
        return {
            "document_id": str(item.get("document_id", "")),
            "version": int(item.get("current_version", 1)),
            "origin": str(item.get("origin", "")),
            "title": str(item.get("title", "")),
            "notebook_id": str(item.get("notebook_id", "")),
            "score": float(item.get("score", 0.0)),
            "snippet": str(item.get("snippet", "")),
            "tags": list(item.get("tags") or []),
            "updated_at": item.get("updated_at"),
        }
