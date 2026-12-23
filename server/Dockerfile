# syntax=docker/dockerfile:1

# ==============================================================================
# Stage 1: Build the production web dashboard
# ==============================================================================
FROM node:22-alpine AS web-builder

WORKDIR /web

COPY system/package.json system/package-lock.json ./
RUN npm ci

COPY system/ ./
RUN npm run build

# ==============================================================================
# Stage 2: Build the Go server binary
# ==============================================================================
FROM golang:1.26-alpine AS server-builder

WORKDIR /src

COPY server/go.mod server/go.sum* ./server/
COPY shared/go.mod shared/go.sum* ./shared/
COPY agent/go.mod agent/go.sum* ./agent/
RUN cd server && go mod download && cd ../agent && go mod download

COPY server/ ./server/
COPY shared/ ./shared/
COPY agent/ ./agent/
RUN cd server && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
    -ldflags="-s -w" \
    -o /out/ozyserver ./cmd/ozyserver
RUN mkdir -p /out/artifacts \
    && cd agent \
    && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o /out/artifacts/ozyagent-linux-amd64 ./cmd/ozyagent \
    && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o /out/artifacts/ozy-exec-linux-amd64 ./cmd/ozy-exec \
    && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags="-s -w" -o /out/artifacts/ozyagent-linux-arm64 ./cmd/ozyagent \
    && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags="-s -w" -o /out/artifacts/ozy-exec-linux-arm64 ./cmd/ozy-exec \
    && cd /out/artifacts \
    && sha256sum ozyagent-linux-amd64 ozyagent-linux-arm64 ozy-exec-linux-amd64 ozy-exec-linux-arm64 > SHA256SUMS

# ==============================================================================
# Stage 3: Final minimal runtime image
# ==============================================================================
FROM alpine:3.19

RUN apk --no-cache add ca-certificates tzdata

WORKDIR /app

COPY --from=server-builder /out/ozyserver /app/ozyserver
COPY --from=server-builder /out/artifacts /app/artifacts
COPY --from=web-builder /web/dist /app/web
COPY docs/runbooks /app/runbooks
COPY install.sh /app/install.sh
COPY install.sh /app/artifacts/install.sh
COPY deploy/vm100/allowlist.yaml /app/artifacts/allowlist-docker.yaml
COPY deploy/pve/allowlist.yaml /app/artifacts/allowlist-pve.yaml
COPY deploy/vm100/docker-socket-proxy.yml /app/artifacts/docker-socket-proxy.yml

ENV OZY_WEB_DIR=/app/web
ENV OZY_ARTIFACT_DIR=/app/artifacts
ENV OZY_PORT=8080
EXPOSE 8080

CMD ["/app/ozyserver"]
