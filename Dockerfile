# syntax=docker/dockerfile:1

FROM golang:1.27-alpine AS build
WORKDIR /src
COPY api/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/chaintax-api ./cmd/chaintax-api

FROM alpine:3.22
RUN apk add --no-cache ca-certificates \
    && addgroup -S chaintax \
    && adduser -S -G chaintax -h /app chaintax \
    && mkdir -p /var/lib/chaintax/raw \
    && chown -R chaintax:chaintax /var/lib/chaintax

WORKDIR /app
COPY --from=build /out/chaintax-api /usr/local/bin/chaintax-api

USER chaintax
EXPOSE 8080
ENV PORT=8080 \
    CHAINTAX_RAW_STORE_DIR=/var/lib/chaintax/raw

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -qO- "http://127.0.0.1:${PORT}/healthz" || exit 1

ENTRYPOINT ["/usr/local/bin/chaintax-api"]
