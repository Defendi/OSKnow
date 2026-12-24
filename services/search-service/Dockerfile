FROM python:3.12-slim AS builder

ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    UV_PROJECT_ENVIRONMENT=/opt/venv \
    UV_COMPILE_BYTECODE=1 \
    UV_LINK_MODE=copy

COPY --from=ghcr.io/astral-sh/uv:0.8.8 /uv /uvx /usr/local/bin/

WORKDIR /build

COPY services/search-service/pyproject.toml services/search-service/uv.lock ./
RUN uv sync --frozen --no-dev --no-install-project

COPY services/search-service/src ./src
RUN uv sync --frozen --no-dev --no-editable

FROM python:3.12-slim AS runtime

ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    PATH="/opt/venv/bin:$PATH"

RUN groupadd --gid 101 appgroup \
    && useradd --uid 100 --gid 101 --create-home --home-dir /home/appuser --shell /usr/sbin/nologin appuser

WORKDIR /app

COPY --from=builder /opt/venv /opt/venv
COPY --from=builder /build/src ./src

RUN chown -R appuser:appgroup /app

USER appuser

EXPOSE 8085

CMD ["python", "-m", "src.main"]
