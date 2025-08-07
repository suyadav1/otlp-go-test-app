#!/bin/bash

# Deploy sample-logging-app to AKS
# This script builds the Docker image and deploys to Kubernetes

set -e

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# Configuration
IMAGE_NAME="sample-logging-app"
IMAGE_TAG="${IMAGE_TAG:-latest}"
REGISTRY="${REGISTRY:-}"
NAMESPACE="${NAMESPACE:-default}"

echo -e "${GREEN}Starting deployment of sample-logging-app to AKS${NC}"

# Function to print status
print_status() {
    echo -e "${YELLOW}[INFO]${NC} $1"
}

print_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

print_success() {
    echo -e "${GREEN}[SUCCESS]${NC} $1"
}

# Check if Docker is running
if ! docker info > /dev/null 2>&1; then
    print_error "Docker is not running. Please start Docker and try again."
    exit 1
fi

# Check if kubectl is available
if ! command -v kubectl &> /dev/null; then
    print_error "kubectl is not installed or not in PATH."
    exit 1
fi

# Check if connected to AKS cluster
if ! kubectl cluster-info &> /dev/null; then
    print_error "Not connected to a Kubernetes cluster. Please connect to your AKS cluster first."
    echo "Example: az aks get-credentials --resource-group myResourceGroup --name myAKSCluster"
    exit 1
fi

print_status "Building Docker image..."

# Build Docker image
if [ -n "$REGISTRY" ]; then
    FULL_IMAGE_NAME="$REGISTRY/$IMAGE_NAME:$IMAGE_TAG"
else
    FULL_IMAGE_NAME="$IMAGE_NAME:$IMAGE_TAG"
fi

docker build -t "$FULL_IMAGE_NAME" .

if [ $? -eq 0 ]; then
    print_success "Docker image built successfully: $FULL_IMAGE_NAME"
else
    print_error "Failed to build Docker image"
    exit 1
fi

# Push to registry if specified
if [ -n "$REGISTRY" ]; then
    print_status "Pushing image to registry: $REGISTRY"
    docker push "$FULL_IMAGE_NAME"
    
    if [ $? -eq 0 ]; then
        print_success "Image pushed successfully"
    else
        print_error "Failed to push image to registry"
        exit 1
    fi
    
    # Update deployment.yaml with the registry image
    sed -i.bak "s|image: sample-logging-app:latest|image: $FULL_IMAGE_NAME|g" k8s/deployment.yaml
    print_status "Updated deployment.yaml with registry image"
fi

# Create namespace if it doesn't exist
if [ "$NAMESPACE" != "default" ]; then
    kubectl create namespace "$NAMESPACE" --dry-run=client -o yaml | kubectl apply -f -
    print_status "Namespace '$NAMESPACE' is ready"
fi

# Deploy OpenTelemetry Collector first
print_status "Deploying OpenTelemetry Collector..."
kubectl apply -f k8s/otel-collector.yaml -n "$NAMESPACE"

# Wait for collector DaemonSet to be ready
print_status "Waiting for OpenTelemetry Collector DaemonSet to be ready..."
kubectl rollout status daemonset/otel-collector -n "$NAMESPACE" --timeout=120s

# Deploy the application
print_status "Deploying sample-logging-app..."
kubectl apply -f k8s/deployment.yaml -n "$NAMESPACE"
kubectl apply -f k8s/service.yaml -n "$NAMESPACE"

# Wait for DaemonSet to be ready
print_status "Waiting for sample-logging-app DaemonSet to be ready..."
kubectl rollout status daemonset/sample-logging-app -n "$NAMESPACE" --timeout=120s

# Get service information
print_success "Deployment completed successfully!"

echo ""
echo "=== Deployment Summary ==="
echo "Namespace: $NAMESPACE"
echo "Image: $FULL_IMAGE_NAME"

echo ""
echo "=== Service Information ==="
kubectl get services -n "$NAMESPACE" | grep sample-logging-app

echo ""
echo "=== Pod Status ==="
kubectl get pods -n "$NAMESPACE" -l app=sample-logging-app

echo ""
echo "=== Useful Commands ==="
echo "View app logs: kubectl logs -f daemonset/sample-logging-app -n $NAMESPACE"
echo "View collector logs: kubectl logs -f daemonset/otel-collector -n $NAMESPACE"
echo "Port forward (local testing): kubectl port-forward service/sample-logging-app 8080:80 -n $NAMESPACE"
echo "Access via NodePort: http://<NODE-IP>:30080/health"
echo "Get DaemonSet status: kubectl get daemonsets -n $NAMESPACE"

# Restore original deployment.yaml if we modified it
if [ -f "k8s/deployment.yaml.bak" ]; then
    mv k8s/deployment.yaml.bak k8s/deployment.yaml
    print_status "Restored original deployment.yaml"
fi

print_success "sample-logging-app is now running on AKS!"
