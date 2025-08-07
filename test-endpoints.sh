#!/bin/bash

echo "Testing OTLP Go Sample Application Endpoints"
echo "============================================="

# Check if the server is running
if ! curl -s http://localhost:8080/health > /dev/null; then
    echo "Error: Server is not running on port 8080"
    echo "Please start the server with: go run main.go"
    exit 1
fi

echo ""
echo "1. Testing Health Endpoint:"
echo "curl http://localhost:8080/health"
curl -s http://localhost:8080/health | jq . 2>/dev/null || curl -s http://localhost:8080/health
echo ""

echo ""
echo "2. Testing Default Simulation:"
echo "curl http://localhost:8080/simulate"
curl -s http://localhost:8080/simulate | jq . 2>/dev/null || curl -s http://localhost:8080/simulate
echo ""

echo ""
echo "3. Testing Fast Simulation:"
echo "curl http://localhost:8080/simulate?type=fast"
curl -s http://localhost:8080/simulate?type=fast | jq . 2>/dev/null || curl -s http://localhost:8080/simulate?type=fast
echo ""

echo ""
echo "4. Testing Slow Simulation:"
echo "curl http://localhost:8080/simulate?type=slow"
curl -s http://localhost:8080/simulate?type=slow | jq . 2>/dev/null || curl -s http://localhost:8080/simulate?type=slow
echo ""

echo ""
echo "Testing completed! Check the server logs to see the OpenTelemetry traces and logs."
echo "Note: If you have an OTLP collector running, traces will be exported to it."
