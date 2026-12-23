"""Métricas Prometheus/OpenMetrics e propagação W3C traceparent/X-Correlation-ID."""

from __future__ import annotations

import re
import secrets
import threading
from collections import defaultdict
from contextvars import ContextVar

_TRACEPARENT_RE = re.compile(r"^00-([0-9a-f]{32})-([0-9a-f]{16})-([0-9a-f]{2})$")
_UUID_SEGMENT_RE = re.compile(
    r"[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}",
    re.IGNORECASE,
)
_HISTOGRAM_BUCKETS = (0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1.0, 2.5, 5.0)

_traceparent_var: ContextVar[str] = ContextVar("traceparent", default="")


def build_or_advance_traceparent(incoming: str | None) -> str:
    """Preserva o trace_id W3C recebido ou gera um novo traceparent válido."""
    new_span_id = secrets.token_hex(8)
    if incoming:
        match = _TRACEPARENT_RE.match(incoming.strip().lower())
        if match and match.group(1) != "0" * 32:
            return f"00-{match.group(1)}-{new_span_id}-01"
    new_trace_id = secrets.token_hex(16)
    return f"00-{new_trace_id}-{new_span_id}-01"


def set_traceparent(traceparent: str) -> None:
    _traceparent_var.set(traceparent)


def get_traceparent() -> str:
    return _traceparent_var.get()


def clear_traceparent() -> None:
    _traceparent_var.set("")


def normalize_http_path(path: str) -> str:
    """Normaliza paths removendo UUIDs para evitar alta cardinalidade e PII."""
    clean = path.split("?", 1)[0].rstrip("/") or "/"
    if clean.startswith("/mcp"):
        return "/mcp"
    return _UUID_SEGMENT_RE.sub(":id", clean)


def _escape_label(value: str) -> str:
    return value.replace("\\", "\\\\").replace('"', '\\"').replace("\n", "")


def _format_labels(labels: tuple[tuple[str, str], ...]) -> str:
    if not labels:
        return ""
    joined = ",".join(f'{k}="{_escape_label(v)}"' for k, v in labels)
    return f"{{{joined}}}"


class MetricsRegistry:
    """Registro thread-safe de contadores e histogramas no formato Prometheus."""

    def __init__(self) -> None:
        self._lock = threading.Lock()
        self._counters: dict[str, dict[tuple[tuple[str, str], ...], float]] = defaultdict(dict)
        self._counter_help: dict[str, str] = {}
        self._hist_counts: dict[str, dict[tuple[tuple[str, str], ...], int]] = defaultdict(dict)
        self._hist_sums: dict[str, dict[tuple[tuple[str, str], ...], float]] = defaultdict(dict)
        self._hist_buckets: dict[str, dict[tuple[tuple[str, str], ...], list[int]]] = defaultdict(
            dict
        )
        self._hist_help: dict[str, str] = {}

    def inc_counter(
        self, name: str, help_text: str, labels: dict[str, str], value: float = 1.0
    ) -> None:
        key = tuple(sorted(labels.items()))
        with self._lock:
            self._counter_help.setdefault(name, help_text)
            current = self._counters[name].get(key, 0.0)
            self._counters[name][key] = current + value

    def observe_histogram(
        self, name: str, help_text: str, labels: dict[str, str], value: float
    ) -> None:
        key = tuple(sorted(labels.items()))
        with self._lock:
            self._hist_help.setdefault(name, help_text)
            self._hist_counts[name][key] = self._hist_counts[name].get(key, 0) + 1
            self._hist_sums[name][key] = self._hist_sums[name].get(key, 0.0) + value
            buckets = self._hist_buckets[name].get(key)
            if buckets is None:
                buckets = [0] * len(_HISTOGRAM_BUCKETS)
                self._hist_buckets[name][key] = buckets
            for idx, bound in enumerate(_HISTOGRAM_BUCKETS):
                if value <= bound:
                    buckets[idx] += 1

    def render(self) -> str:
        lines: list[str] = []
        with self._lock:
            for name in sorted(self._counters):
                lines.append(f"# HELP {name} {self._counter_help[name]}")
                lines.append(f"# TYPE {name} counter")
                for key, val in sorted(self._counters[name].items()):
                    lines.append(f"{name}{_format_labels(key)} {val}")

            for name in sorted(self._hist_counts):
                lines.append(f"# HELP {name} {self._hist_help[name]}")
                lines.append(f"# TYPE {name} histogram")
                for key, total_count in sorted(self._hist_counts[name].items()):
                    buckets = self._hist_buckets[name][key]
                    for idx, bound in enumerate(_HISTOGRAM_BUCKETS):
                        b_labels = (*key, ("le", str(bound)))
                        lines.append(f"{name}_bucket{_format_labels(b_labels)} {buckets[idx]}")
                    inf_labels = (*key, ("le", "+Inf"))
                    lines.append(f"{name}_bucket{_format_labels(inf_labels)} {total_count}")
                    lines.append(
                        f"{name}_sum{_format_labels(key)} {self._hist_sums[name][key]:.6f}"
                    )
                    lines.append(f"{name}_count{_format_labels(key)} {total_count}")

        return "\n".join(lines) + ("\n" if lines else "")


METRICS = MetricsRegistry()
