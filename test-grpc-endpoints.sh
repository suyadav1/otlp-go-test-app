#!/bin/bash

# Test script for OTLP gRPC endpoints
echo "Testing OTLP gRPC endpoints..."

# Start the collector in the background using the gRPC config
echo "Starting OTLP Collector with gRPC configuration..."
./otelcol --config=collector-config-grpc.yaml &
COLLECTOR_PID=$!

# Wait a moment for the collector to start
sleep 3

# Set environment variable for gRPC endpoint
export OTEL_EXPORTER_OTLP_ENDPOINT="localhost:4318"

# Start the Go application in the background
echo "Starting Go application..."
go run main.go &
APP_PID=$!

# Wait a moment for the app to start
sleep 3

echo "Testing health endpoint..."
curl -v http://localhost:8080/health

echo -e "\n\nTesting simulate endpoint with default work..."
curl -v http://localhost:8080/simulate

echo -e "\n\nTesting simulate endpoint with fast work..."
curl -v "http://localhost:8080/simulate?type=fast"

echo -e "\n\nTesting simulate endpoint with slow work..."
curl -v "http://localhost:8080/simulate?type=slow"

echo -e "\n\nWaiting 15 seconds to see periodic logs..."
sleep 15

# Cleanup
echo -e "\n\nCleaning up..."
kill $APP_PID 2>/dev/null
kill $COLLECTOR_PID 2>/dev/null

echo "Test completed!"
