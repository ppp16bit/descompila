FROM --platform=$BUILDPLATFORM golang:1.27.4-alpine3.24 AS build
WORKDIR /src/backend
ENV GOTOOLCHAIN=local

COPY backend/go.mod backend/go.sum ./
COPY caminho/go.mod caminho/go.sum /src/caminho/
RUN go mod download

COPY backend/cmd/api/ ./cmd/api/
COPY backend/internal/ ./internal/
COPY caminho/*.go /src/caminho/
COPY caminho/internal/ /src/caminho/internal/

ARG TARGETOS
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS="$TARGETOS" GOARCH="$TARGETARCH" \
    go build -trimpath -ldflags="-s -w" -o /out/caminho-api ./cmd/api \
    && install -d -m 0700 /image/data /image/run/caminho

FROM alpine:3.24
COPY --from=build /out/caminho-api /usr/local/bin/caminho-api
COPY --from=build --chown=65532:65532 /image/ /

USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/caminho-api"]
CMD ["-addr", "0.0.0.0:8080", "-db", "/data/caminho.db"]
