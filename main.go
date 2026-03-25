// Package main demonstrates sending OpenTelemetry data (traces, metrics, logs)
// to Apache SkyWalking via gRPC every 60 seconds.
package main

import (
	"context"
	"fmt"
	"log"
	"math/rand"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	otellog "go.opentelemetry.io/otel/log"
	"go.opentelemetry.io/otel/log/global"
	"go.opentelemetry.io/otel/metric"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// Config holds application configuration
type Config struct {
	Endpoint        string
	ServiceName     string
	ServiceInstance string
	ServiceVersion  string
	Environment     string
	SendInterval    time.Duration
}

// LoadConfig loads configuration from environment variables
func LoadConfig() *Config {
	endpoint := os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")
	if endpoint == "" {
		endpoint = "localhost:11800"
	}

	serviceName := os.Getenv("OTEL_SERVICE_NAME")
	if serviceName == "" {
		serviceName = "go-otel-demo"
	}

	serviceInstance := os.Getenv("OTEL_SERVICE_INSTANCE")
	if serviceInstance == "" {
		serviceInstance = "go-instance-1"
	}

	serviceVersion := os.Getenv("OTEL_SERVICE_VERSION")
	if serviceVersion == "" {
		serviceVersion = "1.0.0"
	}

	environment := os.Getenv("OTEL_ENVIRONMENT")
	if environment == "" {
		environment = "demo"
	}

	intervalStr := os.Getenv("SEND_INTERVAL_SECONDS")
	interval := 60
	if intervalStr != "" {
		if v, err := strconv.Atoi(intervalStr); err == nil {
			interval = v
		}
	}

	return &Config{
		Endpoint:        endpoint,
		ServiceName:     serviceName,
		ServiceInstance: serviceInstance,
		ServiceVersion:  serviceVersion,
		Environment:     environment,
		SendInterval:    time.Duration(interval) * time.Second,
	}
}

// TelemetryProviders holds all OTEL providers
type TelemetryProviders struct {
	TracerProvider *sdktrace.TracerProvider
	MeterProvider  *sdkmetric.MeterProvider
	LoggerProvider *sdklog.LoggerProvider
	Tracer         trace.Tracer
	Meter          metric.Meter
	Logger         otellog.Logger
}

// Shutdown gracefully shuts down all providers
func (tp *TelemetryProviders) Shutdown(ctx context.Context) {
	if tp.TracerProvider != nil {
		_ = tp.TracerProvider.Shutdown(ctx)
	}
	if tp.MeterProvider != nil {
		_ = tp.MeterProvider.Shutdown(ctx)
	}
	if tp.LoggerProvider != nil {
		_ = tp.LoggerProvider.Shutdown(ctx)
	}
}

// createResource creates the OTEL resource with service attributes
func createResource(ctx context.Context, cfg *Config) (*resource.Resource, error) {
	return resource.New(ctx,
		resource.WithAttributes(
			semconv.ServiceName(cfg.ServiceName),
			semconv.ServiceInstanceID(cfg.ServiceInstance),
			semconv.ServiceVersion(cfg.ServiceVersion),
			attribute.String("service.layer", "GENERAL"), // Required by SkyWalking
			attribute.String("deployment.environment", cfg.Environment),
		),
	)
}

// createGRPCConn creates a gRPC connection to the OTLP endpoint
func createGRPCConn(endpoint string) (*grpc.ClientConn, error) {
	return grpc.NewClient(endpoint,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
}

// SetupTelemetry initializes all telemetry providers
func SetupTelemetry(ctx context.Context, cfg *Config) (*TelemetryProviders, error) {
	res, err := createResource(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to create resource: %w", err)
	}

	// Create gRPC connection
	conn, err := createGRPCConn(cfg.Endpoint)
	if err != nil {
		return nil, fmt.Errorf("failed to create gRPC connection: %w", err)
	}

	// Setup Tracing
	traceExporter, err := otlptracegrpc.New(ctx, otlptracegrpc.WithGRPCConn(conn))
	if err != nil {
		return nil, fmt.Errorf("failed to create trace exporter: %w", err)
	}

	tracerProvider := sdktrace.NewTracerProvider(
		sdktrace.WithResource(res),
		sdktrace.WithBatcher(traceExporter),
	)
	otel.SetTracerProvider(tracerProvider)

	// Setup Metrics
	metricExporter, err := otlpmetricgrpc.New(ctx, otlpmetricgrpc.WithGRPCConn(conn))
	if err != nil {
		return nil, fmt.Errorf("failed to create metric exporter: %w", err)
	}

	meterProvider := sdkmetric.NewMeterProvider(
		sdkmetric.WithResource(res),
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metricExporter,
			sdkmetric.WithInterval(30*time.Second))),
	)
	otel.SetMeterProvider(meterProvider)

	// Setup Logging
	logExporter, err := otlploggrpc.New(ctx, otlploggrpc.WithGRPCConn(conn))
	if err != nil {
		return nil, fmt.Errorf("failed to create log exporter: %w", err)
	}

	loggerProvider := sdklog.NewLoggerProvider(
		sdklog.WithResource(res),
		sdklog.WithProcessor(sdklog.NewBatchProcessor(logExporter)),
	)
	global.SetLoggerProvider(loggerProvider)

	return &TelemetryProviders{
		TracerProvider: tracerProvider,
		MeterProvider:  meterProvider,
		LoggerProvider: loggerProvider,
		Tracer:         tracerProvider.Tracer("demo"),
		Meter:          meterProvider.Meter("demo"),
		Logger:         loggerProvider.Logger("demo"),
	}, nil
}

// MetricInstruments holds all metric instruments
type MetricInstruments struct {
	RequestsCounter   metric.Int64Counter
	ActiveConnections metric.Int64UpDownCounter
	RequestDuration   metric.Float64Histogram
}

// CreateMetricInstruments creates all metric instruments
func CreateMetricInstruments(meter metric.Meter) (*MetricInstruments, error) {
	requestsCounter, err := meter.Int64Counter(
		"demo_requests_total",
		metric.WithDescription("Total number of demo requests"),
		metric.WithUnit("1"),
	)
	if err != nil {
		return nil, err
	}

	activeConnections, err := meter.Int64UpDownCounter(
		"demo_active_connections",
		metric.WithDescription("Number of active connections"),
		metric.WithUnit("1"),
	)
	if err != nil {
		return nil, err
	}

	requestDuration, err := meter.Float64Histogram(
		"demo_request_duration_ms",
		metric.WithDescription("Request duration in milliseconds"),
		metric.WithUnit("ms"),
	)
	if err != nil {
		return nil, err
	}

	return &MetricInstruments{
		RequestsCounter:   requestsCounter,
		ActiveConnections: activeConnections,
		RequestDuration:   requestDuration,
	}, nil
}

// Operation types for trace simulation
var operationTypes = []string{"http_request", "database_query", "cache_lookup", "api_call"}
var apiEndpoints = []string{"/api/users", "/api/orders", "/api/products"}
var httpMethods = []string{"GET", "POST", "PUT", "DELETE"}
var httpStatusCodes = []int{200, 201, 400, 404, 500}

// SimulateTraceOperation creates sample trace data
func SimulateTraceOperation(ctx context.Context, tracer trace.Tracer) {
	operation := operationTypes[rand.Intn(len(operationTypes))]

	// Create parent span
	ctx, parentSpan := tracer.Start(ctx, fmt.Sprintf("demo_%s", operation),
		trace.WithAttributes(
			attribute.String("operation.type", operation),
			attribute.String("demo.timestamp", time.Now().UTC().Format(time.RFC3339)),
		),
	)
	defer parentSpan.End()

	// Simulate work
	time.Sleep(time.Duration(rand.Intn(40)+10) * time.Millisecond)

	// Create child span
	_, childSpan := tracer.Start(ctx, fmt.Sprintf("demo_%s_processing", operation),
		trace.WithAttributes(
			attribute.String("processing.stage", "main"),
		),
	)

	time.Sleep(time.Duration(rand.Intn(15)+5) * time.Millisecond)

	// Sometimes add events
	if rand.Float64() > 0.5 {
		childSpan.AddEvent("processing_checkpoint",
			trace.WithAttributes(attribute.String("checkpoint", "validation_complete")),
		)
	}

	// Simulate occasional errors (10% chance)
	if rand.Float64() > 0.9 {
		childSpan.SetStatus(codes.Error, "Simulated error")
		childSpan.RecordError(fmt.Errorf("simulated error in %s", operation))
	} else {
		childSpan.SetStatus(codes.Ok, "")
	}

	childSpan.End()

	parentSpan.SetAttributes(
		attribute.Bool("operation.success", rand.Float64() > 0.1),
		attribute.Float64("operation.duration_ms", float64(rand.Intn(900)+100)),
	)

	log.Printf("Completed trace: %s", operation)
}

// UpdateMetrics records metric values
func UpdateMetrics(ctx context.Context, instruments *MetricInstruments) {
	// Increment request counter
	requestCount := rand.Intn(10) + 1
	instruments.RequestsCounter.Add(ctx, int64(requestCount),
		metric.WithAttributes(
			attribute.String("endpoint", apiEndpoints[rand.Intn(len(apiEndpoints))]),
			attribute.String("method", httpMethods[rand.Intn(len(httpMethods))]),
			attribute.Int("status_code", httpStatusCodes[rand.Intn(len(httpStatusCodes))]),
		),
	)

	// Update active connections
	connectionChange := rand.Intn(11) - 5
	instruments.ActiveConnections.Add(ctx, int64(connectionChange),
		metric.WithAttributes(attribute.String("pool", "main")),
	)

	// Record request durations
	durationCount := rand.Intn(5) + 3
	for i := 0; i < durationCount; i++ {
		instruments.RequestDuration.Record(ctx, rand.Float64()*490+10,
			metric.WithAttributes(
				attribute.String("endpoint", apiEndpoints[rand.Intn(len(apiEndpoints))]),
			),
		)
	}

	log.Printf("Updated metrics: requests=%d, connection_change=%d, durations=%d",
		requestCount, connectionChange, durationCount)
}

// LogScenario represents a log scenario
type LogScenario struct {
	Severity otellog.Severity
	Message  string
	Attrs    func() []attribute.KeyValue
}

var logScenarios = []LogScenario{
	{otellog.SeverityInfo, "Processing batch job", func() []attribute.KeyValue {
		return []attribute.KeyValue{attribute.Int("batch_id", rand.Intn(9000)+1000)}
	}},
	{otellog.SeverityInfo, "Cache hit for user data", func() []attribute.KeyValue {
		return []attribute.KeyValue{attribute.String("cache_key", fmt.Sprintf("user_%d", rand.Intn(100)+1))}
	}},
	{otellog.SeverityWarn, "High memory usage detected", func() []attribute.KeyValue {
		return []attribute.KeyValue{attribute.Float64("usage_percent", rand.Float64()*25+70)}
	}},
	{otellog.SeverityInfo, "Database connection pool status", func() []attribute.KeyValue {
		return []attribute.KeyValue{
			attribute.Int("active", rand.Intn(15)+5),
			attribute.Int("idle", rand.Intn(10)),
		}
	}},
	{otellog.SeverityError, "Failed to process message", func() []attribute.KeyValue {
		return []attribute.KeyValue{
			attribute.String("queue", "orders"),
			attribute.String("error", "timeout"),
		}
	}},
	{otellog.SeverityInfo, "Scheduled task executed", func() []attribute.KeyValue {
		return []attribute.KeyValue{
			attribute.String("task", "cleanup"),
			attribute.Int("records_processed", rand.Intn(90)+10),
		}
	}},
}

// GenerateDemoLogs generates log records
func GenerateDemoLogs(logger otellog.Logger) int {
	count := rand.Intn(3) + 3
	for i := 0; i < count; i++ {
		scenario := logScenarios[rand.Intn(len(logScenarios))]
		attrs := scenario.Attrs()

		var record otellog.Record
		record.SetTimestamp(time.Now())
		record.SetSeverity(scenario.Severity)
		record.SetBody(otellog.StringValue(scenario.Message))
		record.AddAttributes(convertToLogKV(attrs)...)

		logger.Emit(context.Background(), record)
		log.Printf("Emitted log: %s - %s", scenario.Severity, scenario.Message)
	}
	return count
}

// convertToLogKV converts attribute.KeyValue to otellog.KeyValue
func convertToLogKV(attrs []attribute.KeyValue) []otellog.KeyValue {
	result := make([]otellog.KeyValue, len(attrs))
	for i, attr := range attrs {
		result[i] = otellog.KeyValue{
			Key:   string(attr.Key),
			Value: convertValue(attr.Value),
		}
	}
	return result
}

// convertValue converts attribute.Value to otellog.Value
func convertValue(v attribute.Value) otellog.Value {
	switch v.Type() {
	case attribute.STRING:
		return otellog.StringValue(v.AsString())
	case attribute.INT64:
		return otellog.Int64Value(v.AsInt64())
	case attribute.FLOAT64:
		return otellog.Float64Value(v.AsFloat64())
	case attribute.BOOL:
		return otellog.BoolValue(v.AsBool())
	default:
		return otellog.StringValue(v.Emit())
	}
}

// RunIteration runs a single telemetry generation iteration
func RunIteration(ctx context.Context, iteration int, providers *TelemetryProviders, instruments *MetricInstruments) {
	timestamp := time.Now().UTC().Format(time.RFC3339)

	log.Printf("\n============================================================")
	log.Printf("📊 Iteration %d at %s", iteration, timestamp)
	log.Printf("============================================================")

	// Generate traces (2-5 operations)
	log.Println("\n📍 Generating traces...")
	traceCount := rand.Intn(3) + 2
	var wg sync.WaitGroup
	for i := 0; i < traceCount; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			SimulateTraceOperation(ctx, providers.Tracer)
		}()
	}
	wg.Wait()

	// Update metrics
	log.Println("\n📈 Updating metrics...")
	UpdateMetrics(ctx, instruments)

	// Generate logs
	log.Println("\n📝 Generating logs...")
	logCount := GenerateDemoLogs(providers.Logger)

	log.Printf("\n✅ Completed iteration %d", iteration)
	log.Printf("   - Traces: %d", traceCount)
	log.Printf("   - Logs: %d", logCount)
}

func main() {
	cfg := LoadConfig()

	fmt.Printf(`
╔══════════════════════════════════════════════════════════════════╗
║     Go OpenTelemetry Demo for Apache SkyWalking                  ║
║                                                                  ║
║  Endpoint: %-52s ║
║  Service:  %-52s ║
║  Instance: %-52s ║
║  Interval: %d seconds                                             ║
╚══════════════════════════════════════════════════════════════════╝
`, cfg.Endpoint, cfg.ServiceName, cfg.ServiceInstance, int(cfg.SendInterval.Seconds()))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Setup signal handling
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	// Initialize telemetry
	log.Println("Initializing telemetry...")
	providers, err := SetupTelemetry(ctx, cfg)
	if err != nil {
		log.Fatalf("Failed to setup telemetry: %v", err)
	}
	defer providers.Shutdown(ctx)

	log.Println("✓ Tracing configured with gRPC exporter")
	log.Println("✓ Metrics configured with gRPC exporter")
	log.Println("✓ Logging configured with gRPC exporter")

	// Create metric instruments
	instruments, err := CreateMetricInstruments(providers.Meter)
	if err != nil {
		log.Fatalf("Failed to create metric instruments: %v", err)
	}
	log.Println("✓ Metric instruments created")

	log.Printf("\n🚀 Starting telemetry generation loop (every %v)...\n", cfg.SendInterval)
	log.Println("   Press Ctrl+C to stop")

	ticker := time.NewTicker(cfg.SendInterval)
	defer ticker.Stop()

	iteration := 0

	// Run first iteration immediately
	iteration++
	RunIteration(ctx, iteration, providers, instruments)

	for {
		select {
		case <-sigChan:
			log.Println("\n👋 Shutting down gracefully...")
			return
		case <-ticker.C:
			iteration++
			RunIteration(ctx, iteration, providers, instruments)
		}
	}
}
