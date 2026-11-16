# ==============================================================================
# Multi-Stage Production Dockerfile for Core Go Backend Services
# ==============================================================================

# Build Stage
FROM golang:1.22-alpine AS builder

WORKDIR /app

RUN apk add --no-cache git make

COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Compile Gateway service binary
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o /app/bin/gateway ./cmd/gateway

# Production Runner Stage
FROM alpine:3.19

WORKDIR /app

RUN apk --no-cache add ca-certificates tzdata

COPY --from=builder /app/bin/gateway /app/gateway
COPY migrations /app/migrations

EXPOSE 8080

ENTRYPOINT ["/app/gateway"]
