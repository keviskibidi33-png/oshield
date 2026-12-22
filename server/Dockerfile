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
RUN cd server && go mod download

COPY server/ ./server/
COPY shared/ ./shared/
RUN cd server && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
    -ldflags="-s -w" \
    -o /out/ozyserver ./cmd/ozyserver

# ==============================================================================
# Stage 3: Final minimal runtime image
# ==============================================================================
FROM alpine:3.19

RUN apk --no-cache add ca-certificates tzdata

WORKDIR /app

COPY --from=server-builder /out/ozyserver /app/ozyserver
COPY --from=web-builder /web/dist /app/web
COPY install.sh /app/install.sh

ENV OZY_WEB_DIR=/app/web
ENV OZY_PORT=8080
EXPOSE 8080

CMD ["/app/ozyserver"]
