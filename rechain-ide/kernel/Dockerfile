# Build stage
FROM golang:1.21-alpine AS builder

WORKDIR /app

# Copy go mod files
COPY go.mod ./
RUN go mod download

# Copy source code
COPY . .

# Build the application
RUN CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -o kernel ./cmd/kernel

# Runtime stage
FROM alpine:latest

RUN apk --no-cache add ca-certificates

WORKDIR /root/

# Copy binary from builder
COPY --from=builder /app/kernel .

# Create non-root user
RUN addgroup -g 1001 -S kernel && \
    adduser -u 1001 -S kernel -G kernel

USER kernel

# Create sandbox directory
RUN mkdir -p /tmp/rechain-sandbox && chmod 755 /tmp/rechain-sandbox

# Expose port
EXPOSE 8082

# Health check
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD wget --no-verbose --tries=1 --spider http://localhost:8082/health || exit 1

# Run the application
CMD ["./kernel"]