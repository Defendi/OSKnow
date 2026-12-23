"""Provedor de embeddings compatível com ingestion-workers (384 dimensões)."""

from __future__ import annotations

import hashlib
import math
import re
from abc import ABC, abstractmethod

import httpx

from src.config import Settings

_TOKEN_RE = re.compile(r"\w+", re.UNICODE)


class EmbeddingProviderError(Exception):
    """Erro ao gerar embedding de consulta."""


class EmbeddingProvider(ABC):
    """Interface abstrata para geração de embeddings de consulta."""

    @property
    @abstractmethod
    def model_id(self) -> str: ...

    @property
    @abstractmethod
    def dimensions(self) -> int: ...

    @abstractmethod
    def embed(self, texts: list[str]) -> list[list[float]]: ...


class DeterministicHashEmbeddingProvider(EmbeddingProvider):
    """Provedor determinístico local compatível com os vetores indexados pelos workers."""

    def __init__(self, model_id: str = "osknow-hash-v1", dimensions: int = 384) -> None:
        self._model_id = model_id.strip() or "osknow-hash-v1"
        self._dimensions = dimensions

    @property
    def model_id(self) -> str:
        return self._model_id

    @property
    def dimensions(self) -> int:
        return self._dimensions

    def embed(self, texts: list[str]) -> list[list[float]]:
        return [self._embed_one(text) for text in texts]

    def _embed_one(self, text: str) -> list[float]:
        vec = [0.0] * self._dimensions
        tokens = [tok.lower() for tok in _TOKEN_RE.findall(text)]
        features = list(tokens)
        if len(tokens) > 1:
            features.extend(f"{tokens[i]}_{tokens[i + 1]}" for i in range(len(tokens) - 1))

        for feature in features:
            digest = hashlib.blake2b(feature.encode("utf-8"), digest_size=8).digest()
            idx = int.from_bytes(digest[:4], "big") % self._dimensions
            sign = 1.0 if (digest[4] & 1) == 0 else -1.0
            vec[idx] += sign

        norm = math.sqrt(sum(val * val for val in vec))
        if norm == 0.0:
            vec[0] = 1.0
            return vec
        return [val / norm for val in vec]


class HttpEmbeddingProvider(EmbeddingProvider):
    """Provedor HTTP compatível com API /v1/embeddings."""

    def __init__(
        self,
        api_url: str,
        model_id: str,
        dimensions: int = 384,
        api_key: str = "",
        timeout_seconds: float = 5.0,
    ) -> None:
        if not api_url.strip():
            raise ValueError("OSKNOW_EMBEDDING_API_URL obrigatório para provedor externo")
        self._api_url = api_url.strip()
        self._model_id = model_id.strip() or "text-embedding-3-small"
        self._dimensions = dimensions
        self._api_key = api_key.strip()
        self._timeout_seconds = timeout_seconds

    @property
    def model_id(self) -> str:
        return self._model_id

    @property
    def dimensions(self) -> int:
        return self._dimensions

    def embed(self, texts: list[str]) -> list[list[float]]:
        if not texts:
            return []
        headers: dict[str, str] = {"Content-Type": "application/json"}
        if self._api_key:
            headers["Authorization"] = f"Bearer {self._api_key}"

        try:
            response = httpx.post(
                self._api_url,
                headers=headers,
                json={
                    "model": self._model_id,
                    "input": texts,
                    "dimensions": self._dimensions,
                },
                timeout=self._timeout_seconds,
            )
        except (httpx.TimeoutException, httpx.TransportError) as exc:
            raise EmbeddingProviderError(f"Erro de rede: {type(exc).__name__}") from exc

        if response.status_code >= 400:
            raise EmbeddingProviderError(f"Provedor retornou HTTP {response.status_code}")

        data = response.json().get("data")
        if not isinstance(data, list) or len(data) != len(texts):
            raise EmbeddingProviderError("Resposta inválida do provedor de embeddings")

        sorted_items = sorted(data, key=lambda item: int(item.get("index", 0)))
        vectors: list[list[float]] = []
        for item in sorted_items:
            raw_vec = item.get("embedding")
            if not isinstance(raw_vec, list) or len(raw_vec) != self._dimensions:
                raise EmbeddingProviderError("Dimensão divergente no vetor de consulta")
            vectors.append([float(val) for val in raw_vec])
        return vectors


def build_embedding_provider(settings: Settings) -> EmbeddingProvider:
    provider_name = settings.embedding_provider.strip().lower()
    if provider_name in ("deterministic", "local", "hash"):
        return DeterministicHashEmbeddingProvider(
            model_id=settings.embedding_model_id,
            dimensions=settings.embedding_dimensions,
        )
    if provider_name in ("http", "openai", "external"):
        return HttpEmbeddingProvider(
            api_url=settings.embedding_api_url,
            model_id=settings.embedding_model_id,
            dimensions=settings.embedding_dimensions,
            api_key=settings.embedding_api_key,
            timeout_seconds=settings.embedding_timeout_seconds,
        )
    raise ValueError(f"Provedor de embeddings desconhecido: {provider_name}")
