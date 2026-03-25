FROM golang:1.22-alpine AS builder

WORKDIR /app

# Install git for go mod download
RUN apk add --no-cache git

# Copy go mod files
COPY go.mod go.sum* ./

# Download dependencies
RUN go mod download

# Copy source code
COPY *.go ./

# Build the binary
RUN CGO_ENABLED=0 GOOS=linux go build -o /otel-demo

# Runtime stage
FROM alpine:3.19

WORKDIR /app

# Copy the binary
COPY --from=builder /otel-demo /app/otel-demo

# Run the demo
CMD ["/app/otel-demo"]
