# Multi-stage build for Polymarket Arbitrage Bot

# Stage 1: Build
FROM golang:1.24-alpine AS builder

WORKDIR /build

# Install build dependencies
RUN apk add --no-cache git make

# Copy go.mod and go.sum first for better caching
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY . .

# Generate code and build
RUN make generate
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
    -ldflags="-s -w" \
    -o arbitrage-bot \
    ./cmd/main.go

# Stage 2: Runtime
FROM gcr.io/distroless/static-debian12

WORKDIR /app

# Copy binary from builder
COPY --from=builder /build/arbitrage-bot .

# Copy configuration
COPY envs/config.yaml ./config.yaml

# Set default config path
ENV CONFIG_PATH=/app/config.yaml

# Expose metrics port
EXPOSE 8080

# Run as non-root (distroless uses user 65532 by default)
USER 65532:65532

# Command to run
ENTRYPOINT ["./arbitrage-bot"]