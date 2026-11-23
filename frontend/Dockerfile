FROM --platform=$BUILDPLATFORM oven/bun:1.4.4 AS build
WORKDIR /app/frontend

COPY frontend/package.json frontend/bun.lock ./
RUN bun install --frozen-lockfile

COPY frontend/index.html frontend/tsconfig.json frontend/vite.config.ts ./
COPY frontend/src/ ./src/
RUN bun --bun run build

FROM --platform=$BUILDPLATFORM golang:1.27.4-alpine3.24 AS caddy-build
WORKDIR /src/caddy
ENV GOTOOLCHAIN=local
ARG CADDY_VERSION=v2.11.9
# Build the pinned release with the Go and dependency security fixes.
RUN go mod download "github.com/caddyserver/caddy/v2@${CADDY_VERSION}" \
    && cp -R "$(go env GOMODCACHE)/github.com/caddyserver/caddy/v2@${CADDY_VERSION}/." . \
    && chmod u+w go.mod go.sum \
    && go get github.com/klauspost/compress@v1.20.2 golang.org/x/net@v0.62.0 golang.org/x/crypto@v0.59.0

ARG TARGETOS
ARG TARGETARCH
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS="$TARGETOS" GOARCH="$TARGETARCH" \
    go build -p 4 -trimpath -ldflags="-s -w -X github.com/caddyserver/caddy/v2.CustomVersion=${CADDY_VERSION}" \
      -o /out/caddy ./cmd/caddy

FROM alpine:3.24
ENV XDG_CONFIG_HOME=/tmp XDG_DATA_HOME=/tmp
COPY --from=caddy-build /out/caddy /usr/bin/caddy
COPY frontend/Caddyfile /etc/caddy/Caddyfile
COPY --from=build /app/frontend/dist/ /srv/
USER 65532:65532
CMD ["caddy", "run", "--config", "/etc/caddy/Caddyfile", "--adapter", "caddyfile"]
