"""Abstração EmbeddingProvider com provedor determinístico local e provedor HTTP externo."""

from __future__ import annotations

import hashlib
import math
import re
from abc import ABC, abstractmethod

import httpx

from src.config import Settings

_TOKEN_RE = re.compile(r"\w+", re.UNICODE)


class EmbeddingTransientError(Exception):
    """Erro transitório de provedor externo de embeddings que aciona retry."""


class EmbeddingConfigError(ValueError):
    """Erro de configuração inválida do provedor de embeddings."""


class EmbeddingProvider(ABC):
    """Interface abstrata para geração de vetores de embedding."""

    @property
    @abstractmethod
    def model_id(self) -> str:
        """Identificador do modelo de embedding utilizado."""

    @property
    @abstractmethod
    def dimensions(self) -> int:
        """Quantidade de dimensões dos vetores gerados."""

    @abstractmethod
    def embed(self, texts: list[str]) -> list[list[float]]:
        """Gera vetores normalizados para a lista de textos informada."""


class DeterministicHashEmbeddingProvider(EmbeddingProvider):
    """Provedor local determinístico baseado em projeção por hash com normalização L2."""

    def __init__(self, model_id: str = "osknow-hash-v1", dimensions: int = 384) -> None:
        if dimensions <= 0:
            raise EmbeddingConfigError("dimensions deve ser maior que zero")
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
    """Provedor HTTP compatível com API /v1/embeddings (OpenAI-compatible)."""

    def __init__(
        self,
        api_url: str,
        model_id: str,
        dimensions: int = 384,
        api_key: str = "",
        timeout_seconds: float = 15.0,
    ) -> None:
        cleaned_url = api_url.strip()
        if not cleaned_url:
            raise EmbeddingConfigError("OSKNOW_EMBEDDING_API_URL obrigatório para provedor externo")
        if dimensions <= 0:
            raise EmbeddingConfigError("dimensions deve ser maior que zero")
        self._api_url = cleaned_url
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

        payload: dict[str, object] = {
            "model": self._model_id,
            "input": texts,
            "dimensions": self._dimensions,
        }

        try:
            response = httpx.post(
                self._api_url,
                headers=headers,
                json=payload,
                timeout=self._timeout_seconds,
            )
        except (httpx.TimeoutException, httpx.TransportError) as exc:
            raise EmbeddingTransientError(
                f"Falha de rede ao consultar provedor de embeddings: {type(exc).__name__}"
            ) from exc

        if response.status_code == 429 or response.status_code >= 500:
            raise EmbeddingTransientError(
                f"Provedor de embeddings indisponível (HTTP {response.status_code})"
            )

        if response.status_code >= 400:
            raise ValueError(
                f"Erro permanente no provedor de embeddings (HTTP {response.status_code})"
            )

        body = response.json()
        data = body.get("data")
        if not isinstance(data, list) or len(data) != len(texts):
            raise ValueError("Resposta de embeddings inválida: contagem divergente")

        sorted_items = sorted(data, key=lambda item: int(item.get("index", 0)))
        vectors: list[list[float]] = []
        for item in sorted_items:
            raw_vec = item.get("embedding")
            if not isinstance(raw_vec, list) or len(raw_vec) != self._dimensions:
                raise ValueError(f"Dimensão de embedding divergente: esperado {self._dimensions}")
            vectors.append([float(val) for val in raw_vec])
        return vectors


def build_embedding_provider(settings: Settings) -> EmbeddingProvider:
    """Constrói o provedor de embeddings configurado em Settings."""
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
    raise EmbeddingConfigError(f"Provedor de embeddings desconhecido: {provider_name}")
