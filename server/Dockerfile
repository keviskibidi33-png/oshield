# ==============================================================================
# Stage 1: Build the Go application binary
# ==============================================================================
FROM golang:1.26-alpine AS builder

WORKDIR /build

COPY go.mod go.sum* ./
RUN go mod download

COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY migrations/ ./migrations/

RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
    -ldflags="-s -w" \
    -o ozyserver cmd/ozyserver/main.go

# ==============================================================================
# Stage 2: Final minimal execution environment
# ==============================================================================
FROM alpine:3.19

RUN apk --no-cache add ca-certificates tzdata

WORKDIR /app

COPY --from=builder /build/ozyserver /app/ozyserver

EXPOSE 8080

CMD ["/app/ozyserver"]
