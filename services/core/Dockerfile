FROM golang:1.23-alpine AS builder

WORKDIR /src
COPY services/go.mod services/go.sum ./
COPY services/shared ./shared
COPY services/core ./core

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/core ./core/cmd

FROM alpine:3.20

RUN apk add --no-cache ca-certificates \
    && addgroup -S appgroup \
    && adduser -S appuser -G appgroup \
    && mkdir -p /var/lib/osknow/library \
    && chown -R appuser:appgroup /var/lib/osknow/library

USER appuser
WORKDIR /app

COPY --from=builder /out/core /app/core
COPY migrations /app/migrations

EXPOSE 8082

HEALTHCHECK --interval=10s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -qO- http://127.0.0.1:${PORT:-8082}/health >/dev/null || exit 1

ENTRYPOINT ["/app/core"]
