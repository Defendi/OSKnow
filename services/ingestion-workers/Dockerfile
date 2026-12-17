FROM python:3.12-slim AS builder

ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1

WORKDIR /build

COPY services/ingestion-workers/pyproject.toml ./
COPY services/ingestion-workers/src ./src

RUN python -m venv /opt/venv \
    && /opt/venv/bin/pip install --no-cache-dir --upgrade pip \
    && /opt/venv/bin/pip install --no-cache-dir .

FROM python:3.12-slim AS runtime

ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    PATH="/opt/venv/bin:$PATH"

RUN groupadd --gid 101 appgroup \
    && useradd --uid 100 --gid 101 --create-home --home-dir /home/appuser --shell /usr/sbin/nologin appuser \
    && mkdir -p /var/lib/osknow/library \
    && chown -R appuser:appgroup /var/lib/osknow/library

WORKDIR /app

COPY --from=builder /opt/venv /opt/venv
COPY --from=builder /build/src ./src

RUN chown -R appuser:appgroup /app

USER appuser

EXPOSE 8084

CMD ["python", "-m", "src.main"]
