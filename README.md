# OpenTelemetry Go Demo for Apache SkyWalking

This demo shows how to send **traces**, **metrics**, and **logs** from a Go application to **Apache SkyWalking** using **OpenTelemetry (OTLP) over gRPC**.

## Architecture

```
┌─────────────────────┐      gRPC (OTLP)      ┌─────────────────────┐
│                     │  ──────────────────►  │                     │
│   Go OTEL Demo      │      Port 11800       │  SkyWalking OAP     │
│   (Traces/Metrics/  │                       │  Server             │
│    Logs)            │                       │                     │
└─────────────────────┘                       └──────────┬──────────┘
                                                         │
                                              ┌──────────▼──────────┐
                                              │    BanyanDB         │
                                              │    (Storage)        │
                                              └─────────────────────┘
                                                         │
                                              ┌──────────▼──────────┐
                                              │  SkyWalking UI      │
                                              │  http://localhost:8080
                                              └─────────────────────┘
```

## Quick Start

### Using Docker Compose

```bash
# Start everything
docker-compose up -d

# Check services are healthy
docker-compose ps

# View Go demo logs
docker-compose logs -f otel-go-demo

# Open SkyWalking UI
open http://localhost:8080
```

### Running Locally

```bash
# Install dependencies
go mod tidy

# Run the demo (requires SkyWalking running)
go run .
```

## Configuration

| Environment Variable | Default | Description |
|---------------------|---------|-------------|
| `OTEL_EXPORTER_OTLP_ENDPOINT` | `localhost:11800` | SkyWalking OAP gRPC endpoint |
| `OTEL_SERVICE_NAME` | `go-otel-demo` | Service name |
| `OTEL_SERVICE_INSTANCE` | `go-instance-1` | Instance ID |
| `OTEL_SERVICE_VERSION` | `1.0.0` | Service version |
| `OTEL_ENVIRONMENT` | `demo` | Deployment environment |
| `SEND_INTERVAL_SECONDS` | `60` | Interval between telemetry generation (1 minute) |

## What Gets Sent (Every 60 seconds)

### Traces
- Parent-child spans simulating operations:
  - `http_request`
  - `database_query`
  - `cache_lookup`
  - `api_call`
- Span attributes, events, and status codes

### Metrics
- `demo_requests_total` (Counter) - Total requests
- `demo_active_connections` (UpDownCounter) - Active connections
- `demo_request_duration_ms` (Histogram) - Request durations

### Logs
- Various log severities (INFO, WARN, ERROR)
- Structured attributes with each log

## Code Structure

```
skywalking-otel-go-demo/
├── main.go           # Main application with OTEL setup
├── main_test.go      # Unit tests (30+ tests)
├── go.mod            # Go module file
├── Dockerfile        # Multi-stage Docker build
├── docker-compose.yml # Full stack setup
└── README.md
```

## Running Tests

```bash
# Run all tests
go test -v ./...

# Run with coverage
go test -v -cover ./...

# Run benchmarks
go test -bench=. ./...
```

## Key Go Packages Used

```go
import (
    "go.opentelemetry.io/otel"
    "go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
    "go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
    "go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc"
    "go.opentelemetry.io/otel/sdk/trace"
    "go.opentelemetry.io/otel/sdk/metric"
    "go.opentelemetry.io/otel/sdk/log"
)
```

## Important: SkyWalking Resource Attributes

SkyWalking requires `service.layer` attribute:

```go
resource.NewWithAttributes(
    semconv.SchemaURL,
    semconv.ServiceName("my-service"),
    attribute.String("service.layer", "GENERAL"), // Required!
)
```

## Ports

| Service | Port | Description |
|---------|------|-------------|
| SkyWalking UI | 8080 | Web dashboard |
| SkyWalking OAP (gRPC) | 11800 | OTLP gRPC receiver |
| SkyWalking OAP (HTTP) | 12800 | REST API |
| BanyanDB | 17912 | Storage gRPC |

## License

MIT
