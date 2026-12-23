FROM golang:1.26-alpine AS builder

WORKDIR /src
COPY services/go.mod services/go.sum ./
COPY services/shared ./shared
COPY services/auth ./auth

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/auth ./auth/cmd

FROM alpine:3.20

RUN apk add --no-cache ca-certificates \
    && addgroup -S appgroup \
    && adduser -S appuser -G appgroup

USER appuser
WORKDIR /app

COPY --from=builder /out/auth /app/auth

EXPOSE 8081

HEALTHCHECK --interval=10s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -qO- http://127.0.0.1:${PORT:-8081}/health >/dev/null || exit 1

ENTRYPOINT ["/app/auth"]
