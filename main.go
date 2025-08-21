package main

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.28.0"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/protobuf/proto"

	logscollectorpb "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	tracecollectorpb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	logspb "go.opentelemetry.io/proto/otlp/logs/v1"
	resourcepb "go.opentelemetry.io/proto/otlp/resource/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
)

const (
	serviceName    = "sample-logging-app"
	serviceVersion = "1.0.0"
)

var (
	tracer       trace.Tracer
	otlpEndpoint string
)

func main() {
	// Initialize OpenTelemetry
	ctx := context.Background()

	// Set up OTLP trace exporter
	traceProvider, err := initOTLP(ctx)
	if err != nil {
		slog.Error("Failed to initialize OTLP", "error", err)
		os.Exit(1)
	}
	defer func() {
		if err := traceProvider.Shutdown(ctx); err != nil {
			slog.Error("Failed to shutdown tracer", "error", err)
		}
	}()

	// Get tracer instance
	tracer = otel.Tracer(serviceName)

	// Set up HTTP server with OTEL instrumentation
	mux := http.NewServeMux()
	mux.HandleFunc("/health", healthHandler)
	mux.HandleFunc("/simulate", simulateHandler)

	// Wrap the handler with OpenTelemetry HTTP instrumentation
	handler := otelhttp.NewHandler(mux, "sample-logging-app")

	server := &http.Server{
		Addr:    ":8080",
		Handler: handler,
	}

	slog.Info("Starting server", "port", 8080)

	// Start background log and trace generation
	go generatePeriodicActivity(ctx)

	// Start the HTTP server
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("Server failed to start", "error", err)
		os.Exit(1)
	}
}

// CustomTraceExporter implements sdktrace.SpanExporter interface
type CustomTraceExporter struct {
	endpoint string
}

// NewCustomTraceExporter creates a new custom trace exporter
func NewCustomTraceExporter(endpoint string) *CustomTraceExporter {
	return &CustomTraceExporter{
		endpoint: endpoint,
	}
}

// ExportSpans exports spans to OTLP endpoint with hex string trace/span IDs
func (e *CustomTraceExporter) ExportSpans(ctx context.Context, spans []sdktrace.ReadOnlySpan) error {
	if len(spans) == 0 {
		return nil
	}

	// Convert spans to OTLP format with hex string trace/span IDs
	otlpSpans := make([]*tracepb.Span, 0, len(spans))

	for _, span := range spans {
		// Convert attributes
		attrs := make([]*commonpb.KeyValue, 0, len(span.Attributes()))
		for _, attr := range span.Attributes() {
			var value *commonpb.AnyValue
			switch attr.Value.Type() {
			case attribute.STRING:
				value = &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: attr.Value.AsString()}}
			case attribute.INT64:
				value = &commonpb.AnyValue{Value: &commonpb.AnyValue_IntValue{IntValue: attr.Value.AsInt64()}}
			case attribute.BOOL:
				value = &commonpb.AnyValue{Value: &commonpb.AnyValue_BoolValue{BoolValue: attr.Value.AsBool()}}
			case attribute.FLOAT64:
				value = &commonpb.AnyValue{Value: &commonpb.AnyValue_DoubleValue{DoubleValue: attr.Value.AsFloat64()}}
			default:
				value = &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: attr.Value.AsString()}}
			}

			attrs = append(attrs, &commonpb.KeyValue{
				Key:   string(attr.Key),
				Value: value,
			})
		}

		// Convert events
		events := make([]*tracepb.Span_Event, 0, len(span.Events()))
		for _, event := range span.Events() {
			eventAttrs := make([]*commonpb.KeyValue, 0, len(event.Attributes))
			for _, attr := range event.Attributes {
				var value *commonpb.AnyValue
				switch attr.Value.Type() {
				case attribute.STRING:
					value = &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: attr.Value.AsString()}}
				case attribute.INT64:
					value = &commonpb.AnyValue{Value: &commonpb.AnyValue_IntValue{IntValue: attr.Value.AsInt64()}}
				case attribute.BOOL:
					value = &commonpb.AnyValue{Value: &commonpb.AnyValue_BoolValue{BoolValue: attr.Value.AsBool()}}
				case attribute.FLOAT64:
					value = &commonpb.AnyValue{Value: &commonpb.AnyValue_DoubleValue{DoubleValue: attr.Value.AsFloat64()}}
				default:
					value = &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: attr.Value.AsString()}}
				}

				eventAttrs = append(eventAttrs, &commonpb.KeyValue{
					Key:   string(attr.Key),
					Value: value,
				})
			}

			events = append(events, &tracepb.Span_Event{
				TimeUnixNano: uint64(event.Time.UnixNano()),
				Name:         event.Name,
				Attributes:   eventAttrs,
			})
		}

		// Convert span status
		var status *tracepb.Status
		if span.Status().Code != codes.Unset {
			statusCode := tracepb.Status_STATUS_CODE_UNSET
			switch span.Status().Code {
			case codes.Ok:
				statusCode = tracepb.Status_STATUS_CODE_OK
			case codes.Error:
				statusCode = tracepb.Status_STATUS_CODE_ERROR
			}

			status = &tracepb.Status{
				Code:    statusCode,
				Message: span.Status().Description,
			}
		}

		// Convert span kind
		var kind tracepb.Span_SpanKind
		switch span.SpanKind() {
		case trace.SpanKindInternal:
			kind = tracepb.Span_SPAN_KIND_INTERNAL
		case trace.SpanKindServer:
			kind = tracepb.Span_SPAN_KIND_SERVER
		case trace.SpanKindClient:
			kind = tracepb.Span_SPAN_KIND_CLIENT
		case trace.SpanKindProducer:
			kind = tracepb.Span_SPAN_KIND_PRODUCER
		case trace.SpanKindConsumer:
			kind = tracepb.Span_SPAN_KIND_CONSUMER
		default:
			kind = tracepb.Span_SPAN_KIND_UNSPECIFIED
		}

		// Convert trace ID and span ID to hex strings for OTLP
		traceIDHex := span.SpanContext().TraceID().String()
		spanIDHex := span.SpanContext().SpanID().String()
		parentSpanIDHex := ""
		if span.Parent().IsValid() {
			parentSpanIDHex = span.Parent().SpanID().String()
		}

		// Create OTLP span with hex string IDs
		otlpSpan := &tracepb.Span{
			TraceId:                []byte(traceIDHex),
			SpanId:                 []byte(spanIDHex),
			TraceState:             span.SpanContext().TraceState().String(),
			ParentSpanId:           []byte(parentSpanIDHex),
			Name:                   span.Name(),
			Kind:                   kind,
			StartTimeUnixNano:      uint64(span.StartTime().UnixNano()),
			EndTimeUnixNano:        uint64(span.EndTime().UnixNano()),
			Attributes:             attrs,
			DroppedAttributesCount: uint32(span.DroppedAttributes()),
			Events:                 events,
			DroppedEventsCount:     uint32(span.DroppedEvents()),
			Status:                 status,
		}

		otlpSpans = append(otlpSpans, otlpSpan)

		slog.Debug("Converting span to OTLP with hex string IDs",
			"name", span.Name(),
			"trace_id", traceIDHex,
			"span_id", spanIDHex,
		)
	}

	// Create resource attributes
	resourceAttrs := []*commonpb.KeyValue{
		{
			Key:   "service.name",
			Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: serviceName}},
		},
		{
			Key:   "service.version",
			Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: serviceVersion}},
		},
		{
			Key:   "microsoft.applicationId",
			Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: "b4102367-b11f-4b23-bc66-f2b32f7a846a"}},
		},
	}

	// Create the OTLP traces request
	request := &tracecollectorpb.ExportTraceServiceRequest{
		ResourceSpans: []*tracepb.ResourceSpans{
			{
				Resource: &resourcepb.Resource{
					Attributes: resourceAttrs,
				},
				ScopeSpans: []*tracepb.ScopeSpans{
					{
						Scope: &commonpb.InstrumentationScope{
							Name:    serviceName,
							Version: serviceVersion,
						},
						Spans: otlpSpans,
					},
				},
			},
		},
	}

	// Serialize to protobuf
	data, err := proto.Marshal(request)
	if err != nil {
		return fmt.Errorf("failed to marshal trace protobuf: %w", err)
	}

	// Send HTTP request
	url := "http://" + e.endpoint + "/v1/traces"
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("failed to create trace request: %w", err)
	}

	req.Header.Set("Content-Type", "application/x-protobuf")
	req.Header.Set("User-Agent", "otlp-go-sample/1.0.0")

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send traces: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("trace export failed with status: %d", resp.StatusCode)
	}

	slog.Debug("Successfully exported traces with hex string trace/span IDs", "count", len(spans))
	return nil
}

// Shutdown shuts down the exporter
func (e *CustomTraceExporter) Shutdown(ctx context.Context) error {
	return nil
}

// initOTLP initializes OpenTelemetry tracer provider with custom trace exporter
func initOTLP(ctx context.Context) (*sdktrace.TracerProvider, error) {
	// Create resource with service information
	res, err := resource.New(ctx,
		resource.WithAttributes(
			semconv.ServiceName(serviceName),
			semconv.ServiceVersion(serviceVersion),
			attribute.String("microsoft.applicationId", "b4102367-b11f-4b23-bc66-f2b32f7a846a"),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create resource: %w", err)
	}

	// Set up OTLP HTTP endpoint
	otlpEndpoint = os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")
	if otlpEndpoint == "" {
		otlpEndpoint = "http://localhost:4318"
	}

	// remove http:// prefix if present
	if len(otlpEndpoint) > 7 && otlpEndpoint[:7] == "http://" {
		otlpEndpoint = otlpEndpoint[7:]
	}
	if len(otlpEndpoint) > 8 && otlpEndpoint[:8] == "https://" {
		otlpEndpoint = otlpEndpoint[8:]
	}

	slog.Info("Configuring OTLP exporter", "endpoint", otlpEndpoint, "logs_endpoint", "http://"+otlpEndpoint+"/v1/logs")

	// Create custom trace exporter that sends hex string trace/span IDs
	traceExporter := NewCustomTraceExporter(otlpEndpoint)

	// Create tracer provider
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(traceExporter),
		sdktrace.WithResource(res),
		sdktrace.WithSampler(sdktrace.AlwaysSample()),
	)

	// Register as global provider
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.TraceContext{})

	return tp, nil
}

// sendOTLPLogs creates protobuf log data and sends it to OTLP endpoint
func sendOTLPLogs(ctx context.Context, level string, message string, attributes map[string]interface{}) error {
	span := trace.SpanFromContext(ctx)
	spanCtx := span.SpanContext()

	// Convert severity level
	var severityNumber logspb.SeverityNumber
	switch level {
	case "DEBUG":
		severityNumber = logspb.SeverityNumber_SEVERITY_NUMBER_DEBUG
	case "INFO":
		severityNumber = logspb.SeverityNumber_SEVERITY_NUMBER_INFO
	case "WARN":
		severityNumber = logspb.SeverityNumber_SEVERITY_NUMBER_WARN
	case "ERROR":
		severityNumber = logspb.SeverityNumber_SEVERITY_NUMBER_ERROR
	default:
		severityNumber = logspb.SeverityNumber_SEVERITY_NUMBER_INFO
	}

	// Create attributes
	attrs := make([]*commonpb.KeyValue, 0, len(attributes))
	for key, value := range attributes {
		var av *commonpb.AnyValue
		switch v := value.(type) {
		case string:
			av = &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: v}}
		case int:
			av = &commonpb.AnyValue{Value: &commonpb.AnyValue_IntValue{IntValue: int64(v)}}
		case int64:
			av = &commonpb.AnyValue{Value: &commonpb.AnyValue_IntValue{IntValue: v}}
		case bool:
			av = &commonpb.AnyValue{Value: &commonpb.AnyValue_BoolValue{BoolValue: v}}
		default:
			av = &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: fmt.Sprintf("%v", v)}}
		}
		attrs = append(attrs, &commonpb.KeyValue{
			Key:   key,
			Value: av,
		})
	}

	// Add trace context to attributes if available
	if spanCtx.IsValid() {
		// Add trace ID and span ID as string attributes for easier reading
		attrs = append(attrs,
			&commonpb.KeyValue{
				Key:   "trace_id",
				Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: spanCtx.TraceID().String()}},
			},
			&commonpb.KeyValue{
				Key:   "span_id",
				Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: spanCtx.SpanID().String()}},
			},
		)
	}

	// Create log record
	logRecord := &logspb.LogRecord{
		TimeUnixNano:   uint64(time.Now().UnixNano()),
		SeverityNumber: severityNumber,
		SeverityText:   level,
		Body:           &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: message}},
		Attributes:     attrs,
	}

	// Add trace context as hex strings if available
	if spanCtx.IsValid() {
		// Convert trace ID and span ID to hex string format for OTLP
		traceIDHex := spanCtx.TraceID().String()
		spanIDHex := spanCtx.SpanID().String()
		logRecord.TraceId = []byte(traceIDHex)
		logRecord.SpanId = []byte(spanIDHex)
	}

	// Create resource attributes
	resourceAttrs := []*commonpb.KeyValue{
		{
			Key:   "service.name",
			Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: serviceName}},
		},
		{
			Key:   "service.version",
			Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: serviceVersion}},
		},
		{
			Key:   "microsoft.applicationId",
			Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: "b4102367-b11f-4b23-bc66-f2b32f7a846a"}},
		},
	}

	// Create the OTLP logs request
	request := &logscollectorpb.ExportLogsServiceRequest{
		ResourceLogs: []*logspb.ResourceLogs{
			{
				Resource: &resourcepb.Resource{
					Attributes: resourceAttrs,
				},
				ScopeLogs: []*logspb.ScopeLogs{
					{
						Scope: &commonpb.InstrumentationScope{
							Name:    serviceName,
							Version: serviceVersion,
						},
						LogRecords: []*logspb.LogRecord{logRecord},
					},
				},
			},
		},
	}

	// Serialize to protobuf
	data, err := proto.Marshal(request)
	if err != nil {
		return fmt.Errorf("failed to marshal protobuf: %w", err)
	}

	// Send HTTP request
	url := "http://" + otlpEndpoint + "/v1/logs"
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/x-protobuf")
	req.Header.Set("User-Agent", "otlp-go-sample/1.0.0")

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send logs: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("logs export failed with status: %d", resp.StatusCode)
	}

	return nil
}

// logWithOTLP creates a log record and sends it to OTLP endpoint in protobuf format
func logWithOTLP(ctx context.Context, level string, message string, attributes map[string]interface{}) {
	if err := sendOTLPLogs(ctx, level, message, attributes); err != nil {
		slog.Error("Failed to send logs to OTLP", "error", err)
	}
}

// healthHandler handles health check requests
func healthHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	span := trace.SpanFromContext(ctx)

	// Add event when request starts
	span.AddEvent("health_check_started", trace.WithAttributes(
		attribute.String("user_agent", r.UserAgent()),
		attribute.String("remote_addr", r.RemoteAddr),
		attribute.String("request_id", fmt.Sprintf("req_%d", time.Now().UnixNano())),
	))

	// Log using both slog and OTLP
	slog.InfoContext(ctx, "Health check requested",
		"method", r.Method,
		"path", r.URL.Path,
		"trace_id", span.SpanContext().TraceID().String(),
		"span_id", span.SpanContext().SpanID().String(),
	)

	logWithOTLP(ctx, "INFO", "Health check requested", map[string]interface{}{
		"method": r.Method,
		"path":   r.URL.Path,
	})

	span.SetAttributes(
		attribute.String("http.method", r.Method),
		attribute.String("http.route", "/health"),
		attribute.String("response.status", "healthy"),
	)

	// Add event for validation step
	span.AddEvent("performing_health_checks", trace.WithAttributes(
		attribute.String("check_type", "basic"),
		attribute.Bool("memory_check", true),
		attribute.Bool("disk_check", true),
	))

	// Simulate some health checks
	time.Sleep(5 * time.Millisecond)

	// Add event for successful validation
	span.AddEvent("health_checks_completed", trace.WithAttributes(
		attribute.String("status", "healthy"),
		attribute.Int("checks_performed", 3),
		attribute.Float64("response_time_ms", 5.0),
	))

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	// Add event when response is sent
	span.AddEvent("response_sent", trace.WithAttributes(
		attribute.Int("status_code", http.StatusOK),
		attribute.String("content_type", "application/json"),
	))

	fmt.Fprintf(w, `{"status":"healthy","timestamp":"%s"}`, time.Now().Format(time.RFC3339))
}

// simulateHandler simulates some work with traces and logs
func simulateHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	ctx, span := tracer.Start(ctx, "simulate_work")
	defer span.End()

	workType := r.URL.Query().Get("type")
	if workType == "" {
		workType = "default"
	}

	// Add event when simulation starts
	span.AddEvent("simulation_initiated", trace.WithAttributes(
		attribute.String("work_type", workType),
		attribute.String("user_agent", r.UserAgent()),
		attribute.String("remote_addr", r.RemoteAddr),
		attribute.String("request_id", fmt.Sprintf("sim_%d", time.Now().UnixNano())),
	))

	slog.InfoContext(ctx, "Starting simulation",
		"work_type", workType,
		"trace_id", span.SpanContext().TraceID().String(),
	)

	logWithOTLP(ctx, "INFO", "Starting simulation", map[string]interface{}{
		"work_type": workType,
	})

	span.SetAttributes(
		attribute.String("work.type", workType),
		attribute.String("http.method", r.Method),
		attribute.String("http.route", "/simulate"),
	)

	// Add event for parameter validation
	span.AddEvent("validating_parameters", trace.WithAttributes(
		attribute.String("work_type", workType),
		attribute.Bool("valid", true),
	))

	// Simulate some work
	startTime := time.Now()
	err := doSimulatedWork(ctx, workType)
	duration := time.Since(startTime)

	if err != nil {
		// Add error event
		span.AddEvent("simulation_failed", trace.WithAttributes(
			attribute.String("error", err.Error()),
			attribute.Float64("duration_ms", float64(duration.Milliseconds())),
		))

		span.SetAttributes(attribute.String("error", err.Error()))
		slog.ErrorContext(ctx, "Simulation failed", "error", err)
		logWithOTLP(ctx, "ERROR", "Simulation failed", map[string]interface{}{
			"error": err.Error(),
		})
		http.Error(w, "Simulation failed", http.StatusInternalServerError)
		return
	}

	// Add success event
	span.AddEvent("simulation_completed", trace.WithAttributes(
		attribute.String("status", "success"),
		attribute.Float64("duration_ms", float64(duration.Milliseconds())),
		attribute.String("work_type", workType),
	))

	slog.InfoContext(ctx, "Simulation completed successfully", "work_type", workType)
	logWithOTLP(ctx, "INFO", "Simulation completed successfully", map[string]interface{}{
		"work_type": workType,
	})

	// Add event for response preparation
	span.AddEvent("preparing_response", trace.WithAttributes(
		attribute.Int("status_code", http.StatusOK),
		attribute.String("content_type", "application/json"),
	))

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	// Add event when response is sent
	span.AddEvent("response_sent", trace.WithAttributes(
		attribute.Int("status_code", http.StatusOK),
		attribute.String("work_type", workType),
	))

	fmt.Fprintf(w, `{"status":"completed","work_type":"%s","timestamp":"%s"}`, workType, time.Now().Format(time.RFC3339))
}

// doSimulatedWork performs simulated work with nested spans
func doSimulatedWork(ctx context.Context, workType string) error {
	ctx, span := tracer.Start(ctx, "do_simulated_work")
	defer span.End()

	span.SetAttributes(attribute.String("work.type", workType))

	switch workType {
	case "fast":
		return doFastWork(ctx)
	case "slow":
		return doSlowWork(ctx)
	default:
		return doDefaultWork(ctx)
	}
}

// doFastWork simulates fast work
func doFastWork(ctx context.Context) error {
	ctx, span := tracer.Start(ctx, "fast_work")
	defer span.End()

	slog.InfoContext(ctx, "Performing fast work")
	logWithOTLP(ctx, "INFO", "Performing fast work", map[string]interface{}{
		"duration_ms": 100,
	})
	time.Sleep(100 * time.Millisecond)

	span.SetAttributes(
		attribute.Int("work.duration_ms", 100),
		attribute.String("work.result", "success"),
	)

	return nil
}

// doSlowWork simulates slow work
func doSlowWork(ctx context.Context) error {
	ctx, span := tracer.Start(ctx, "slow_work")
	defer span.End()

	slog.InfoContext(ctx, "Performing slow work")
	logWithOTLP(ctx, "INFO", "Performing slow work", map[string]interface{}{
		"duration_ms": 2000,
	})
	time.Sleep(2 * time.Second)

	span.SetAttributes(
		attribute.Int("work.duration_ms", 2000),
		attribute.String("work.result", "success"),
	)

	return nil
}

// doDefaultWork simulates default work
func doDefaultWork(ctx context.Context) error {
	ctx, span := tracer.Start(ctx, "default_work")
	defer span.End()

	slog.InfoContext(ctx, "Performing default work")
	logWithOTLP(ctx, "INFO", "Performing default work", map[string]interface{}{
		"duration_ms": 500,
	})
	time.Sleep(500 * time.Millisecond)

	// Simulate some nested operations
	if err := performDatabaseOperation(ctx); err != nil {
		return err
	}

	if err := performExternalAPICall(ctx); err != nil {
		return err
	}

	span.SetAttributes(
		attribute.Int("work.duration_ms", 500),
		attribute.String("work.result", "success"),
	)

	return nil
}

// performDatabaseOperation simulates a database operation
func performDatabaseOperation(ctx context.Context) error {
	ctx, span := tracer.Start(ctx, "database_operation")
	defer span.End()

	// Add event for connection establishment
	span.AddEvent("db_connection_acquired", trace.WithAttributes(
		attribute.String("db.connection_string", "postgresql://localhost:5432/mydb"),
		attribute.String("db.user", "app_user"),
		attribute.String("connection_pool", "primary"),
	))

	// Add event for query preparation
	span.AddEvent("db_query_prepared", trace.WithAttributes(
		attribute.String("db.statement", "SELECT id, name, email FROM users WHERE active = $1"),
		attribute.String("db.operation", "select"),
		attribute.Int("db.parameters", 1),
	))

	slog.InfoContext(ctx, "Executing database query")
	logWithOTLP(ctx, "INFO", "Executing database query", map[string]interface{}{
		"db.system":        "postgresql",
		"db.operation":     "select",
		"db.table":         "users",
		"db.rows_affected": 42,
	})

	// Add event for query execution start
	span.AddEvent("db_query_started", trace.WithAttributes(
		attribute.String("db.table", "users"),
		attribute.String("query_type", "select"),
	))

	time.Sleep(150 * time.Millisecond)

	// Add event for query completion
	span.AddEvent("db_query_completed", trace.WithAttributes(
		attribute.Int("db.rows_affected", 42),
		attribute.Float64("db.duration_ms", 150.0),
		attribute.String("db.result", "success"),
	))

	// Add event for connection release
	span.AddEvent("db_connection_released", trace.WithAttributes(
		attribute.String("connection_pool", "primary"),
		attribute.Bool("connection_reused", true),
	))

	span.SetAttributes(
		attribute.String("db.system", "postgresql"),
		attribute.String("db.operation", "select"),
		attribute.String("db.table", "users"),
		attribute.Int("db.rows_affected", 42),
	)

	return nil
}

// performExternalAPICall simulates an external API call
func performExternalAPICall(ctx context.Context) error {
	ctx, span := tracer.Start(ctx, "external_api_call")
	defer span.End()

	// Add event for request preparation
	span.AddEvent("http_request_prepared", trace.WithAttributes(
		attribute.String("http.method", "GET"),
		attribute.String("http.url", "https://api.example.com/data"),
		attribute.String("http.user_agent", "sample-app/1.0.0"),
	))

	// Add event for DNS resolution (simulated)
	span.AddEvent("dns_resolution_started", trace.WithAttributes(
		attribute.String("dns.hostname", "api.example.com"),
	))

	time.Sleep(10 * time.Millisecond) // Simulate DNS lookup
	span.AddEvent("dns_resolution_completed", trace.WithAttributes(
		attribute.String("dns.resolved_ip", "203.0.113.42"),
		attribute.Float64("dns.duration_ms", 10.0),
	))

	// Add event for connection establishment
	span.AddEvent("tcp_connection_started", trace.WithAttributes(
		attribute.String("server.address", "203.0.113.42"),
		attribute.Int("server.port", 443),
	))

	time.Sleep(30 * time.Millisecond) // Simulate connection
	span.AddEvent("tcp_connection_established", trace.WithAttributes(
		attribute.Float64("connection.duration_ms", 30.0),
		attribute.Bool("connection.reused", false),
	))

	// Add event for TLS handshake
	span.AddEvent("tls_handshake_started", trace.WithAttributes(
		attribute.String("tls.protocol_version", "1.3"),
	))

	time.Sleep(20 * time.Millisecond) // Simulate TLS handshake
	span.AddEvent("tls_handshake_completed", trace.WithAttributes(
		attribute.String("tls.cipher_suite", "TLS_AES_256_GCM_SHA384"),
		attribute.Float64("tls.duration_ms", 20.0),
	))

	slog.InfoContext(ctx, "Making external API call")
	logWithOTLP(ctx, "INFO", "Making external API call", map[string]interface{}{
		"http.method":      "GET",
		"http.url":         "https://api.example.com/data",
		"http.status_code": 200,
	})

	// Add event for request sent
	span.AddEvent("http_request_sent", trace.WithAttributes(
		attribute.String("http.method", "GET"),
		attribute.Int("http.request_content_length", 0),
	))

	time.Sleep(140 * time.Millisecond) // Remaining time for actual request

	// Add event for response received
	span.AddEvent("http_response_received", trace.WithAttributes(
		attribute.Int("http.status_code", 200),
		attribute.Int("http.response_content_length", 1024),
		attribute.String("http.response_content_type", "application/json"),
	))

	// Add event for connection close
	span.AddEvent("http_connection_closed", trace.WithAttributes(
		attribute.Bool("connection.keep_alive", false),
		attribute.Float64("total_duration_ms", 200.0),
	))

	span.SetAttributes(
		attribute.String("http.method", "GET"),
		attribute.String("http.url", "https://api.example.com/data"),
		attribute.Int("http.status_code", 200),
	)

	return nil
}

// generatePeriodicActivity generates logs and traces at regular intervals
func generatePeriodicActivity(ctx context.Context) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	counter := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			counter++
			generateActivity(ctx, counter)
		}
	}
}

// generateActivity creates a background activity with traces and logs
func generateActivity(ctx context.Context, counter int) {
	ctx, span := tracer.Start(ctx, "periodic_activity")
	defer span.End()

	activityType := "background_task"
	if counter%3 == 0 {
		activityType = "maintenance_task"
	}

	// Add event when activity starts
	span.AddEvent("periodic_activity_started", trace.WithAttributes(
		attribute.Int("counter", counter),
		attribute.String("activity_type", activityType),
		attribute.String("trigger", "timer"),
	))

	span.SetAttributes(
		attribute.String("activity.type", activityType),
		attribute.Int("activity.counter", counter),
		attribute.String("activity.source", "periodic_generator"),
	)

	slog.InfoContext(ctx, "Generated periodic activity",
		"counter", counter,
		"activity_type", activityType,
		"trace_id", span.SpanContext().TraceID().String(),
	)

	logWithOTLP(ctx, "INFO", "Generated periodic activity", map[string]interface{}{
		"counter":       counter,
		"activity_type": activityType,
	})

	// Add event for work phase start
	span.AddEvent("background_work_started", trace.WithAttributes(
		attribute.String("work_type", "cpu_intensive"),
		attribute.Int("estimated_duration_ms", 100),
	))

	// Simulate some background work
	time.Sleep(100 * time.Millisecond)

	// Add event for work phase completion
	span.AddEvent("background_work_completed", trace.WithAttributes(
		attribute.String("status", "success"),
		attribute.Float64("actual_duration_ms", 100.0),
	))

	if counter%5 == 0 {
		// Add event for maintenance warning
		span.AddEvent("maintenance_warning_triggered", trace.WithAttributes(
			attribute.Int("counter", counter),
			attribute.String("warning_type", "periodic_maintenance"),
			attribute.String("severity", "warning"),
		))

		slog.WarnContext(ctx, "Periodic maintenance warning",
			"counter", counter,
			"message", "This is a periodic warning message for demonstration",
		)
		logWithOTLP(ctx, "WARN", "Periodic maintenance warning", map[string]interface{}{
			"counter": counter,
			"message": "This is a periodic warning message for demonstration",
		})
	}

	if counter%20 == 0 {
		// Add event for error simulation
		span.AddEvent("error_simulation_triggered", trace.WithAttributes(
			attribute.Int("counter", counter),
			attribute.String("error_type", "simulated_error"),
			attribute.String("error_reason", "demonstration_purposes"),
		))

		// Simulate an error occasionally
		span.SetAttributes(attribute.String("error.type", "simulated_error"))
		slog.ErrorContext(ctx, "Simulated error for demonstration",
			"counter", counter,
			"error", "This is a simulated error for testing purposes",
		)
		logWithOTLP(ctx, "ERROR", "Simulated error for demonstration", map[string]interface{}{
			"counter": counter,
			"error":   "This is a simulated error for testing purposes",
		})
	}

	// Add event for cleanup phase
	span.AddEvent("cleanup_started", trace.WithAttributes(
		attribute.String("cleanup_type", "memory_cleanup"),
	))

	// Simulate cleanup work
	time.Sleep(10 * time.Millisecond)

	span.AddEvent("cleanup_completed", trace.WithAttributes(
		attribute.String("status", "success"),
		attribute.Float64("cleanup_duration_ms", 10.0),
	))

	// Add event when activity completes
	span.AddEvent("periodic_activity_completed", trace.WithAttributes(
		attribute.Int("counter", counter),
		attribute.String("status", "success"),
		attribute.Float64("total_duration_ms", 110.0),
	))

	slog.InfoContext(ctx, "Completed periodic activity", "counter", counter)
	logWithOTLP(ctx, "INFO", "Completed periodic activity", map[string]interface{}{
		"counter": counter,
	})
}
