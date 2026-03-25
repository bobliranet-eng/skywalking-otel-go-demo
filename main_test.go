package main

import (
	"context"
	"os"
	"testing"
	"time"

	"go.opentelemetry.io/otel/attribute"
	otellog "go.opentelemetry.io/otel/log"
	"go.opentelemetry.io/otel/log/noop"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestLoadConfig_Defaults(t *testing.T) {
	// Clear environment
	os.Unsetenv("OTEL_EXPORTER_OTLP_ENDPOINT")
	os.Unsetenv("OTEL_SERVICE_NAME")
	os.Unsetenv("OTEL_SERVICE_INSTANCE")
	os.Unsetenv("OTEL_SERVICE_VERSION")
	os.Unsetenv("OTEL_ENVIRONMENT")
	os.Unsetenv("SEND_INTERVAL_SECONDS")

	cfg := LoadConfig()

	if cfg.Endpoint != "localhost:11800" {
		t.Errorf("Expected endpoint localhost:11800, got %s", cfg.Endpoint)
	}
	if cfg.ServiceName != "go-otel-demo" {
		t.Errorf("Expected service name go-otel-demo, got %s", cfg.ServiceName)
	}
	if cfg.ServiceInstance != "go-instance-1" {
		t.Errorf("Expected service instance go-instance-1, got %s", cfg.ServiceInstance)
	}
	if cfg.ServiceVersion != "1.0.0" {
		t.Errorf("Expected service version 1.0.0, got %s", cfg.ServiceVersion)
	}
	if cfg.Environment != "demo" {
		t.Errorf("Expected environment demo, got %s", cfg.Environment)
	}
	if cfg.SendInterval != 60*time.Second {
		t.Errorf("Expected send interval 60s, got %v", cfg.SendInterval)
	}
}

func TestLoadConfig_FromEnvironment(t *testing.T) {
	os.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "skywalking:11800")
	os.Setenv("OTEL_SERVICE_NAME", "test-service")
	os.Setenv("OTEL_SERVICE_INSTANCE", "test-instance")
	os.Setenv("OTEL_SERVICE_VERSION", "2.0.0")
	os.Setenv("OTEL_ENVIRONMENT", "production")
	os.Setenv("SEND_INTERVAL_SECONDS", "30")

	defer func() {
		os.Unsetenv("OTEL_EXPORTER_OTLP_ENDPOINT")
		os.Unsetenv("OTEL_SERVICE_NAME")
		os.Unsetenv("OTEL_SERVICE_INSTANCE")
		os.Unsetenv("OTEL_SERVICE_VERSION")
		os.Unsetenv("OTEL_ENVIRONMENT")
		os.Unsetenv("SEND_INTERVAL_SECONDS")
	}()

	cfg := LoadConfig()

	if cfg.Endpoint != "skywalking:11800" {
		t.Errorf("Expected endpoint skywalking:11800, got %s", cfg.Endpoint)
	}
	if cfg.ServiceName != "test-service" {
		t.Errorf("Expected service name test-service, got %s", cfg.ServiceName)
	}
	if cfg.ServiceInstance != "test-instance" {
		t.Errorf("Expected service instance test-instance, got %s", cfg.ServiceInstance)
	}
	if cfg.ServiceVersion != "2.0.0" {
		t.Errorf("Expected service version 2.0.0, got %s", cfg.ServiceVersion)
	}
	if cfg.Environment != "production" {
		t.Errorf("Expected environment production, got %s", cfg.Environment)
	}
	if cfg.SendInterval != 30*time.Second {
		t.Errorf("Expected send interval 30s, got %v", cfg.SendInterval)
	}
}

func TestCreateResource(t *testing.T) {
	cfg := &Config{
		ServiceName:     "test-service",
		ServiceInstance: "test-instance",
		ServiceVersion:  "1.0.0",
		Environment:     "test",
	}

	ctx := context.Background()
	res, err := createResource(ctx, cfg)
	if err != nil {
		t.Fatalf("Failed to create resource: %v", err)
	}

	if res == nil {
		t.Fatal("Resource is nil")
	}

	// Check attributes
	attrs := res.Attributes()
	found := make(map[string]bool)
	for _, attr := range attrs {
		switch string(attr.Key) {
		case "service.name":
			if attr.Value.AsString() != "test-service" {
				t.Errorf("Expected service.name=test-service, got %s", attr.Value.AsString())
			}
			found["service.name"] = true
		case "service.instance.id":
			if attr.Value.AsString() != "test-instance" {
				t.Errorf("Expected service.instance.id=test-instance, got %s", attr.Value.AsString())
			}
			found["service.instance.id"] = true
		case "service.layer":
			if attr.Value.AsString() != "GENERAL" {
				t.Errorf("Expected service.layer=GENERAL, got %s", attr.Value.AsString())
			}
			found["service.layer"] = true
		}
	}

	if !found["service.name"] {
		t.Error("Missing service.name attribute")
	}
	if !found["service.layer"] {
		t.Error("Missing service.layer attribute (required by SkyWalking)")
	}
}

func TestCreateMetricInstruments(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	meter := provider.Meter("test")

	instruments, err := CreateMetricInstruments(meter)
	if err != nil {
		t.Fatalf("Failed to create metric instruments: %v", err)
	}

	if instruments.RequestsCounter == nil {
		t.Error("RequestsCounter is nil")
	}
	if instruments.ActiveConnections == nil {
		t.Error("ActiveConnections is nil")
	}
	if instruments.RequestDuration == nil {
		t.Error("RequestDuration is nil")
	}
}

func TestUpdateMetrics(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	meter := provider.Meter("test")

	instruments, err := CreateMetricInstruments(meter)
	if err != nil {
		t.Fatalf("Failed to create metric instruments: %v", err)
	}

	ctx := context.Background()

	// Update metrics multiple times
	for i := 0; i < 3; i++ {
		UpdateMetrics(ctx, instruments)
	}

	// Collect and verify metrics were recorded
	var rm metricdata.ResourceMetrics
	err = reader.Collect(ctx, &rm)
	if err != nil {
		t.Fatalf("Failed to collect metrics: %v", err)
	}

	// Should have some scope metrics
	if len(rm.ScopeMetrics) == 0 {
		t.Error("No scope metrics collected")
	}
}

func TestSimulateTraceOperation(t *testing.T) {
	// Create in-memory span exporter
	exporter := tracetest.NewInMemoryExporter()
	provider := sdktrace.NewTracerProvider(
		sdktrace.WithSyncer(exporter),
	)
	tracer := provider.Tracer("test")

	ctx := context.Background()

	// Simulate a trace operation
	SimulateTraceOperation(ctx, tracer)

	// Force flush
	_ = provider.ForceFlush(ctx)

	// Verify spans were created
	spans := exporter.GetSpans()
	if len(spans) < 2 {
		t.Errorf("Expected at least 2 spans (parent + child), got %d", len(spans))
	}

	// Check parent span exists
	hasParent := false
	hasChild := false
	for _, span := range spans {
		if span.Name == "demo_http_request" || span.Name == "demo_database_query" ||
			span.Name == "demo_cache_lookup" || span.Name == "demo_api_call" {
			hasParent = true
		}
		if span.Name == "demo_http_request_processing" || span.Name == "demo_database_query_processing" ||
			span.Name == "demo_cache_lookup_processing" || span.Name == "demo_api_call_processing" {
			hasChild = true
		}
	}

	if !hasParent {
		t.Error("No parent span found")
	}
	if !hasChild {
		t.Error("No child span found")
	}
}

func TestGenerateDemoLogs(t *testing.T) {
	logger := noop.NewLoggerProvider().Logger("test")

	// Should generate 3-5 logs
	for i := 0; i < 10; i++ {
		count := GenerateDemoLogs(logger)
		if count < 3 || count > 5 {
			t.Errorf("Expected 3-5 logs, got %d", count)
		}
	}
}

func TestConvertToLogKV(t *testing.T) {
	attrs := []attribute.KeyValue{
		attribute.String("key1", "value1"),
		attribute.Int("key2", 42),
		attribute.Float64("key3", 3.14),
		attribute.Bool("key4", true),
	}

	result := convertToLogKV(attrs)

	if len(result) != 4 {
		t.Errorf("Expected 4 attributes, got %d", len(result))
	}

	// Check first attribute
	if result[0].Key != "key1" {
		t.Errorf("Expected key key1, got %s", result[0].Key)
	}
}

func TestConvertValue(t *testing.T) {
	tests := []struct {
		name     string
		input    attribute.Value
		expected otellog.Value
	}{
		{
			name:     "string",
			input:    attribute.StringValue("test"),
			expected: otellog.StringValue("test"),
		},
		{
			name:     "int64",
			input:    attribute.Int64Value(42),
			expected: otellog.Int64Value(42),
		},
		{
			name:     "float64",
			input:    attribute.Float64Value(3.14),
			expected: otellog.Float64Value(3.14),
		},
		{
			name:     "bool",
			input:    attribute.BoolValue(true),
			expected: otellog.BoolValue(true),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := convertValue(tt.input)
			// Compare string representations since Value doesn't have Equals
			if result.AsAny() != tt.expected.AsAny() {
				t.Errorf("Expected %v, got %v", tt.expected.AsAny(), result.AsAny())
			}
		})
	}
}

func TestTelemetryProviders_Shutdown(t *testing.T) {
	// Test that shutdown doesn't panic with nil providers
	tp := &TelemetryProviders{}
	ctx := context.Background()

	// Should not panic
	tp.Shutdown(ctx)
}

func TestOperationTypes(t *testing.T) {
	if len(operationTypes) == 0 {
		t.Error("operationTypes is empty")
	}

	for _, op := range operationTypes {
		if op == "" {
			t.Error("Found empty operation type")
		}
	}
}

func TestApiEndpoints(t *testing.T) {
	if len(apiEndpoints) == 0 {
		t.Error("apiEndpoints is empty")
	}

	for _, ep := range apiEndpoints {
		if ep == "" {
			t.Error("Found empty endpoint")
		}
		if ep[0] != '/' {
			t.Errorf("Endpoint %s should start with /", ep)
		}
	}
}

func TestHttpStatusCodes(t *testing.T) {
	if len(httpStatusCodes) == 0 {
		t.Error("httpStatusCodes is empty")
	}

	for _, code := range httpStatusCodes {
		if code < 100 || code > 599 {
			t.Errorf("Invalid HTTP status code: %d", code)
		}
	}
}

func TestLogScenarios(t *testing.T) {
	if len(logScenarios) == 0 {
		t.Error("logScenarios is empty")
	}

	for i, scenario := range logScenarios {
		if scenario.Message == "" {
			t.Errorf("Log scenario %d has empty message", i)
		}
		if scenario.Attrs == nil {
			t.Errorf("Log scenario %d has nil Attrs function", i)
		}
		// Test that Attrs function works
		attrs := scenario.Attrs()
		if attrs == nil {
			t.Errorf("Log scenario %d Attrs() returned nil", i)
		}
	}
}

// Benchmark tests
func BenchmarkSimulateTraceOperation(b *testing.B) {
	exporter := tracetest.NewInMemoryExporter()
	provider := sdktrace.NewTracerProvider(
		sdktrace.WithSyncer(exporter),
	)
	tracer := provider.Tracer("test")
	ctx := context.Background()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		SimulateTraceOperation(ctx, tracer)
	}
}

func BenchmarkUpdateMetrics(b *testing.B) {
	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	meter := provider.Meter("test")

	instruments, _ := CreateMetricInstruments(meter)
	ctx := context.Background()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		UpdateMetrics(ctx, instruments)
	}
}

func BenchmarkGenerateDemoLogs(b *testing.B) {
	logger := noop.NewLoggerProvider().Logger("test")

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		GenerateDemoLogs(logger)
	}
}
