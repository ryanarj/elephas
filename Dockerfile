# syntax=docker/dockerfile:1

# -------------------------------------------------------------
# Stage 1: Build static executable
# -------------------------------------------------------------
FROM golang:1.23-alpine AS builder

WORKDIR /src

# Install build prerequisites
RUN apk add --no-cache git ca-certificates tzdata

# Cache Go modules layer
COPY go.mod go.sum ./
RUN go mod download

# Copy source code and migrations
COPY cmd/ cmd/
COPY internal/ internal/
COPY migrations/ migrations/

# Compile static, stripped Go binary without CGO
RUN CGO_ENABLED=0 GOOS=linux go build \
    -ldflags="-s -w -X main.version=1.0.0" \
    -o /bin/elephas \
    ./cmd/api

# -------------------------------------------------------------
# Stage 2: Minimal, secure runtime
# -------------------------------------------------------------
FROM alpine:3.20

# Install runtime certificates, timezones, and wget for health checks
RUN apk --no-cache add ca-certificates tzdata wget \
    && addgroup -g 10001 -S appgroup \
    && adduser -D -u 10001 -S -G appgroup appuser

WORKDIR /app

# Copy binary and migrations from builder
COPY --from=builder /bin/elephas /app/elephas
COPY --from=builder /src/migrations /app/migrations

# Assign ownership to unprivileged user
RUN chown -R appuser:appgroup /app

# Run as non-root user
USER 10001:10001

# Default environment configuration
ENV PORT=8080 \
    LOG_LEVEL=info \
    LOG_FORMAT=json

EXPOSE 8080

# Native Docker healthcheck against /health
HEALTHCHECK --interval=15s --timeout=3s --start-period=5s --retries=3 \
    CMD wget --no-verbose --tries=1 --spider http://localhost:8080/health || exit 1

ENTRYPOINT ["/app/elephas"]
