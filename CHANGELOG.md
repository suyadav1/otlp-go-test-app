# Changelog

## [1.1.0] - 2025-08-08

### Fixed
- **gRPC Endpoint Configuration**: Fixed "too many colons in address" error
  - Removed `http://` prefix from gRPC trace exporter endpoint configuration
  - gRPC exporters should use `host:port` format, not `http://host:port`
  - This resolves connection issues when using gRPC protocol

- **Log Garbage Values**: Fixed binary trace/span IDs appearing as garbage in log output
  - Removed binary TraceId/SpanId fields from log records
  - Maintained trace correlation via readable string attributes (`trace_id`, `span_id`)
  - Clean, readable hex string format in observability platforms

- **Trace Export**: Using official `otlptracegrpc` exporter for proper trace formatting
  - Official exporter handles trace/span ID binary format correctly
  - No garbage values expected in trace output (handled by OpenTelemetry library)
  - Performance optimized gRPC implementation

### Technical Details
- **Trace Export Issue**: The `otlptracegrpc.New()` function was receiving `http://localhost:4318` 
  - **Root Cause**: gRPC clients expect `host:port` format, not HTTP URL format
  - **Solution**: Changed `otlptracegrpc.WithEndpoint("http://"+otlpEndpoint)` to `otlptracegrpc.WithEndpoint(otlpEndpoint)`

- **Log Export Issue**: gRPC log service was rejecting log records with "invalid TraceID length"
  - **Root Cause**: Converting trace/span IDs to string bytes instead of binary format
  - **Solution**: Removed binary TraceId/SpanId fields to avoid garbage values in collector output
  - **Impact**: Trace correlation maintained via readable string attributes (`trace_id`, `span_id`)

- **Trace/Span ID Readability**: Fixed garbage values in collector output for trace correlation
  - **Issue**: Binary trace/span IDs appearing as unreadable values in logs
  - **Solution**: Use only string attributes for trace correlation instead of binary protocol fields
  - **Result**: Clean, readable trace and span IDs in observability platforms

### Migration Status
- ✅ **Traces**: Successfully migrated to gRPC using official `otlptracegrpc` exporter
- ✅ **Logs**: Successfully migrated to gRPC using custom protobuf implementation
- ✅ **Performance**: Improved throughput over HTTP implementation
- ✅ **Error Handling**: Proper gRPC connection management
- ✅ **Configuration**: Supports both localhost and remote gRPC endpoints

## [1.0.0] - 2025-08-07

### Added
- Initial migration from OTLP HTTP to OTLP gRPC
- Custom gRPC log exporter using protobuf serialization
- gRPC collector configuration files
- Kubernetes deployment manifests for gRPC setup
- Docker containerization support
- Comprehensive test scripts

### Changed
- Protocol from HTTP to gRPC for better performance
- Dependencies from HTTP to gRPC OpenTelemetry packages
- Port configuration to use 4318 for gRPC (configurable)

### Removed
- Custom HTTP trace exporter implementation
- Manual protobuf serialization for HTTP
- HTTP-specific configuration options
