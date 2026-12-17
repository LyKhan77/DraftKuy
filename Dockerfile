# syntax=docker/dockerfile:1

FROM node:24-alpine AS web-builder
RUN corepack enable
WORKDIR /src/web
COPY web/package.json web/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile --config.minimum-release-age=0
COPY web/ ./
RUN pnpm run build

FROM golang:alpine AS go-builder
ENV GOTOOLCHAIN=auto \
    CGO_ENABLED=0
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY web/embed.go ./web/embed.go
COPY --from=web-builder /src/web/dist ./web/dist
RUN go build -trimpath -ldflags="-s -w" -o /out/draftkuy ./cmd/server

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata wget \
 && addgroup -S draftkuy \
 && adduser -S -G draftkuy draftkuy \
 && mkdir -p /data \
 && chown -R draftkuy:draftkuy /data

COPY --from=go-builder /out/draftkuy /usr/local/bin/draftkuy

USER draftkuy
WORKDIR /data
EXPOSE 8080

HEALTHCHECK --interval=10s --timeout=3s --start-period=10s --retries=5 \
  CMD wget -qO- http://127.0.0.1:8080/healthz >/dev/null || exit 1

ENTRYPOINT ["/usr/local/bin/draftkuy"]
