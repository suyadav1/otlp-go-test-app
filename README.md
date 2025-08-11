# OTLP Go Sample Application

This is a Go application that demonstrates OpenTelemetry (OTEL) instrumentation with HTTP middleware. The app generates logs and traces at regular intervals and exposes HTTP endpoints for manual testing.

## Features

- **OpenTelemetry HTTP Instrumentation**: All HTTP requests are automatically traced
- **Periodic Background Activity**: Generates logs and traces every 10 seconds
- **Multiple Work Types**: Simulates different types of work (fast, slow, default)
- **Structured Logging**: Uses `slog` with context-aware logging
- **Nested Spans**: Demonstrates hierarchical tracing with database and API calls
- **OTLP gRPC Export**: Sends traces and logs to an OTLP collector via gRPC

## Prerequisites

- Go 1.23 or later
- An OpenTelemetry collector running on `http://localhost:4318` (optional for testing)

## Running the Application

1. Install dependencies:
```bash
go mod tidy
```

2. Run the application:
```bash
go run main.go
```

The server will start on port 8080 and begin generating periodic logs and traces.

## API Endpoints

### Health Check
```bash
curl http://localhost:8080/health
```
Returns a simple health status with timestamp.

### Simulate Work
```bash
# Default work simulation
curl http://localhost:8080/simulate

# Fast work simulation
curl http://localhost:8080/simulate?type=fast

# Slow work simulation
curl http://localhost:8080/simulate?type=slow
```

## What the Application Does

### Periodic Activity
- Generates background activity every 10 seconds
- Creates traces with spans for each activity
- Logs different severity levels (Info, Warn, Error)
- Simulates periodic maintenance tasks and occasional errors

### HTTP Request Tracing
- Every HTTP request is automatically instrumented with OpenTelemetry
- Generates spans with HTTP metadata (method, route, status)
- Includes trace and span IDs in structured logs

### Simulated Work Types
- **Fast**: 100ms duration with simple span
- **Slow**: 2-second duration with timing attributes
- **Default**: 500ms with nested database and API call spans

### Nested Spans
The application demonstrates hierarchical tracing with:
- Database operations (simulated PostgreSQL queries)
- External API calls (simulated HTTP requests)
- Multiple levels of span nesting

## OpenTelemetry Configuration

The application is configured to:
- Export traces via OTLP gRPC to `localhost:4318`
- Export logs via OTLP gRPC to `localhost:4318` (custom implementation)
- Use always-sample strategy (samples 100% of traces)
- Include service name and version in resource attributes
- Use trace context propagation

### gRPC vs HTTP Implementation

This application has been migrated from OTLP HTTP to OTLP gRPC:
- **Traces**: Uses official `otlptracegrpc` exporter for better performance
- **Logs**: Uses custom gRPC client with protobuf serialization (logs gRPC exporter not available in v1.37.0)
- **Protocol**: gRPC provides better performance and streaming capabilities
- **Port**: Configured to use port 4318 with gRPC protocol (non-standard but configurable)

## Setting up an OTLP Collector (Optional)

To see the traces, you can run an OpenTelemetry collector:

1. Create a `collector-config.yaml`:
```yaml
receivers:
  otlp:
    protocols:
      grpc:
        endpoint: 0.0.0.0:4317
      http:
        endpoint: 0.0.0.0:4318

processors:
  batch:

exporters:
  logging:
    loglevel: debug

service:
  pipelines:
    traces:
      receivers: [otlp]
      processors: [batch]
      exporters: [logging]
```

2. Run the collector with Docker:
```bash
docker run -p 4317:4317 -p 4318:4318 -v $(pwd)/collector-config.yaml:/etc/config.yaml otel/opentelemetry-collector:latest --config=/etc/config.yaml
```

## Sample Output

The application will generate structured logs like:
```
2024-08-05T10:22:19-07:00 INFO Starting server port=8080
2024-08-05T10:22:29-07:00 INFO Generated periodic activity counter=1 activity_type=background_task trace_id=7f8a9b2c...
2024-08-05T10:22:39-07:00 INFO Generated periodic activity counter=2 activity_type=background_task trace_id=8e9b0c3d...
```

And when you make HTTP requests:
```bash
curl http://localhost:8080/health
# Logs: Health check requested method=GET path=/health trace_id=... span_id=...
```

## Docker Deployment

### Building the Docker Image

```bash
# Build the image
docker build -t sample-logging-app:latest .

# Run the container
docker run -p 8080:8080 sample-logging-app:latest
```

### Docker Compose (with OpenTelemetry Collector)

```yaml
version: '3.8'
services:
  sample-logging-app:
    build: .
    ports:
      - "8080:8080"
    environment:
      - OTEL_EXPORTER_OTLP_ENDPOINT=http://otel-collector:4318
    depends_on:
      - otel-collector

  otel-collector:
    image: otel/opentelemetry-collector:latest
    command: ["--config=/etc/config.yaml"]
    volumes:
      - ./collector-config.yaml:/etc/config.yaml
    ports:
      - "4317:4317"   # OTLP gRPC receiver
      - "4318:4318"   # OTLP HTTP receiver
```

## Kubernetes Deployment on AKS

### Prerequisites

- Azure CLI installed and logged in
- kubectl configured to connect to your AKS cluster
- Docker installed for building images
- Container registry (Azure Container Registry recommended)

### Quick Deployment

1. **Connect to your AKS cluster:**
```bash
az aks get-credentials --resource-group myResourceGroup --name myAKSCluster
```

2. **Deploy using the provided script:**
```bash
# For local deployment (without registry)
chmod +x deploy-to-aks.sh
./deploy-to-aks.sh

# For deployment with Azure Container Registry
export REGISTRY="myregistry.azurecr.io"
export IMAGE_TAG="v1.0.0"
export NAMESPACE="sample-app"
./deploy-to-aks.sh
```

### Manual Deployment Steps

1. **Build and push to Azure Container Registry:**
```bash
# Login to ACR
az acr login --name myregistry

# Build and tag image
docker build -t myregistry.azurecr.io/sample-logging-app:latest .

# Push to registry
docker push myregistry.azurecr.io/sample-logging-app:latest
```

2. **Update the image in deployment.yaml:**
```bash
# Edit k8s/deployment.yaml and change the image line to:
# image: myregistry.azurecr.io/sample-logging-app:latest
```

3. **Deploy to Kubernetes:**
```bash
# Deploy OpenTelemetry Collector
kubectl apply -f k8s/otel-collector.yaml

# Deploy the application
kubectl apply -f k8s/deployment.yaml
kubectl apply -f k8s/service.yaml
```

4. **Verify deployment:**
```bash
# Check DaemonSet status
kubectl get daemonsets -l app=sample-logging-app

# Check pod status (running on all nodes)
kubectl get pods -l app=sample-logging-app -o wide

# Check services
kubectl get services

# View app logs
kubectl logs -f daemonset/sample-logging-app
```

### Accessing the Application

**Internal access (from within cluster):**
```bash
curl http://sample-logging-app/health
```

**External access via NodePort:**
```bash
# Get node IP
kubectl get nodes -o wide

# Access the application on any node
curl http://<NODE-IP>:30080/health
```

**Port forwarding for testing:**
```bash
kubectl port-forward service/sample-logging-app 8080:80
curl http://localhost:8080/health
```

### Monitoring and Observability

The DaemonSet deployment includes:
- **Health checks** at `/health` endpoint on every node
- **Prometheus annotations** for scraping metrics
- **OpenTelemetry traces** sent to local collector on each node
- **Structured logs** with trace correlation
- **Security contexts** with non-root user
- **Node-local collector** for efficient trace collection

View logs from DaemonSets:
```bash
# View app logs from all nodes
kubectl logs -f daemonset/sample-logging-app

# View collector logs from all nodes
kubectl logs -f daemonset/otel-collector

# View logs from specific node
kubectl logs -l app=sample-logging-app --field-selector spec.nodeName=<NODE-NAME>
```

## Configuration

### Environment Variables

The application supports the following environment variables:

- `OTEL_EXPORTER_OTLP_ENDPOINT` - OTLP collector endpoint (default: http://localhost:4318)
- `OTEL_SERVICE_NAME` - Service name for traces (default: sample-logging-app)
- `OTEL_SERVICE_VERSION` - Service version (default: 1.0.0)
- `OTEL_RESOURCE_ATTRIBUTES` - Additional resource attributes

### Kubernetes Configuration

The DaemonSet deployment includes:
- **DaemonSet deployment** for both app and collector (runs on every node)
- **Resource limits and requests** for optimal scheduling
- **Liveness and readiness probes** for health monitoring
- **Security contexts** following best practices
- **Service account** for RBAC compliance
- **ConfigMap** for OpenTelemetry Collector configuration
- **NodePort service** for external access on port 30080
- **Host networking** for collector to receive traffic from all nodes

## OTEL Events

The application includes comprehensive OTEL event generation throughout all operations:

### HTTP Request Events
- `health_check_started` - When health check requests begin with user agent and request metadata
- `performing_health_checks` - Health validation steps with check types
- `health_checks_completed` - Successful validation with performance metrics
- `simulation_initiated` - When simulation requests start with work type
- `validating_parameters` - Parameter validation phase
- `simulation_completed/failed` - Work completion or failure with timing
- `response_sent` - When HTTP responses are sent with status codes

### Database Operation Events
- `db_connection_acquired` - Database connection establishment with pool info
- `db_query_prepared` - Query preparation phase with SQL statements
- `db_query_started` - Query execution start
- `db_query_completed` - Query completion with results and performance
- `db_connection_released` - Connection return to pool

### External API Call Events
- `http_request_prepared` - HTTP request preparation with headers
- `dns_resolution_started/completed` - DNS lookup phases with timing
- `tcp_connection_started/established` - TCP connection phases with server details
- `tls_handshake_started/completed` - TLS handshake phases with cipher info
- `http_request_sent` - Request transmission with content length
- `http_response_received` - Response reception with status and content info
- `http_connection_closed` - Connection cleanup with keep-alive status

### Background Activity Events
- `periodic_activity_started/completed` - Background task lifecycle with counters
- `background_work_started/completed` - Work phase tracking with duration
- `maintenance_warning_triggered` - Warning event generation with severity
- `error_simulation_triggered` - Error event simulation with context
- `cleanup_started/completed` - Cleanup phase tracking with performance

Each event includes relevant attributes providing detailed context about the operation state, timing, metadata, and performance characteristics. Events are correlated with traces using hex string trace IDs and span IDs for optimal observability platform integration.

## Dependencies

- `go.opentelemetry.io/otel` - Core OpenTelemetry SDK
- `go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp` - HTTP middleware
- `go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc` - OTLP gRPC trace exporter
- `go.opentelemetry.io/otel/sdk` - OpenTelemetry SDK components
- `go.opentelemetry.io/proto/otlp` - OTLP protobuf definitions for custom log exporter
- `google.golang.org/grpc` - gRPC client libraries
- `google.golang.org/protobuf` - Protocol Buffers for Go

## Testing gRPC Implementation

Use the provided test script to verify the gRPC functionality:

```bash
# Make the script executable
chmod +x test-grpc-endpoints.sh

# Run the gRPC test
./test-grpc-endpoints.sh
```

This script will:
1. Start the OpenTelemetry collector with gRPC configuration
2. Start the Go application
3. Test all endpoints with HTTP requests
4. Generate logs and traces via gRPC
5. Clean up processes

For manual testing with a gRPC collector:

```bash
# Use the gRPC collector configuration
./otelcol --config=collector-config-grpc.yaml

# In another terminal, run the app
export OTEL_EXPORTER_OTLP_ENDPOINT="localhost:4318"
go run main.go

# Test endpoints
curl http://localhost:8080/health
curl http://localhost:8080/simulate?type=fast
```
