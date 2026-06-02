#!/bin/bash

# Kubernetes deployment script for REChain IDE
# This script deploys the full stack using Helm

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
cd "$PROJECT_ROOT"

echo "🚀 Starting REChain IDE Kubernetes deployment..."
echo "📁 Project root: $PROJECT_ROOT"

# Default values
NAMESPACE="rechain-ide"
RELEASE_NAME="rechain-ide"
HELM_CHART="./charts/rechain-ide"
VALUES_FILE="./charts/rechain-ide/values.yaml"

# Parse command line arguments
while [[ $# -gt 0 ]]; do
    case $1 in
        -n|--namespace)
            NAMESPACE="$2"
            shift 2
            ;;
        -r|--release)
            RELEASE_NAME="$2"
            shift 2
            ;;
        -c|--chart)
            HELM_CHART="$2"
            shift 2
            ;;
        -f|--values)
            VALUES_FILE="$2"
            shift 2
            ;;
        -e|--environment)
            ENVIRONMENT="$2"
            shift 2
            ;;
        *)
            echo "Unknown option: $1"
            exit 1
            ;;
    esac
done

# Set environment-specific values
case "$ENVIRONMENT" in
    "staging")
        VALUES_FILE="./charts/rechain-ide/values-staging.yaml"
        ;;
    "production")
        VALUES_FILE="./charts/rechain-ide/values-production.yaml"
        ;;
    *)
        # Use default values file
        ;;
esac

# Check if kubectl is available
if ! command -v kubectl &> /dev/null; then
    echo "❌ kubectl is not installed. Please install kubectl."
    exit 1
fi

# Check if helm is available
if ! command -v helm &> /dev/null; then
    echo "❌ helm is not installed. Please install helm."
    exit 1
fi

# Check if we're connected to a Kubernetes cluster
if ! kubectl cluster-info &> /dev/null; then
    echo "❌ Not connected to a Kubernetes cluster. Please configure kubectl."
    exit 1
fi

echo "📋 Deployment configuration:"
echo "   Namespace:      $NAMESPACE"
echo "   Release name:   $RELEASE_NAME"
echo "   Helm chart:     $HELM_CHART"
echo "   Values file:    $VALUES_FILE"
echo "   Environment:    ${ENVIRONMENT:-default}"

# Create namespace if it doesn't exist
if ! kubectl get namespace "$NAMESPACE" &> /dev/null; then
    echo "📁 Creating namespace $NAMESPACE..."
    kubectl create namespace "$NAMESPACE"
    echo "✅ Namespace created"
else
    echo "📁 Namespace $NAMESPACE already exists"
fi

# Add required Helm repositories
echo "📦 Adding Helm repositories..."
helm repo add bitnami https://charts.bitnami.com/bitnami
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts
helm repo add grafana https://grafana.github.io/helm-charts
helm repo update

# Install or upgrade the chart
echo "🔄 Deploying REChain IDE with Helm..."
if helm list -n "$NAMESPACE" | grep -q "$RELEASE_NAME"; then
    echo "📈 Upgrading existing release..."
    helm upgrade "$RELEASE_NAME" "$HELM_CHART" \
        --namespace "$NAMESPACE" \
        --values "$VALUES_FILE" \
        --wait \
        --timeout 10m
else
    echo "🆕 Installing new release..."
    helm install "$RELEASE_NAME" "$HELM_CHART" \
        --namespace "$NAMESPACE" \
        --values "$VALUES_FILE" \
        --wait \
        --timeout 10m \
        --create-namespace
fi

# Wait for pods to be ready
echo "⏳ Waiting for pods to be ready..."
kubectl wait --for=condition=ready pods \
    --namespace "$NAMESPACE" \
    --selector "app.kubernetes.io/instance=$RELEASE_NAME" \
    --timeout=300s

# Display deployment status
echo ""
echo "📊 Deployment status:"
echo "---------------------"
kubectl get pods -n "$NAMESPACE" -l "app.kubernetes.io/instance=$RELEASE_NAME"

echo ""
echo "🌐 Service endpoints:"
echo "---------------------"
kubectl get svc -n "$NAMESPACE" -l "app.kubernetes.io/instance=$RELEASE_NAME"

# Get ingress information if available
if kubectl get ingress -n "$NAMESPACE" &> /dev/null; then
    echo ""
    echo "🔗 Ingress endpoints:"
    echo "---------------------"
    kubectl get ingress -n "$NAMESPACE"
fi

echo ""
echo "📈 Monitoring:"
echo "--------------"
echo "To access Prometheus: kubectl port-forward svc/$RELEASE_NAME-prometheus-server 9090:80 -n $NAMESPACE"
echo "To access Grafana: kubectl port-forward svc/$RELEASE_NAME-grafana 3000:80 -n $NAMESPACE"
echo ""
echo "📋 Useful commands:"
echo "-------------------"
echo "View all resources: kubectl get all -n $NAMESPACE -l app.kubernetes.io/instance=$RELEASE_NAME"
echo "View logs: kubectl logs -f deployment/$RELEASE_NAME-orchestrator -n $NAMESPACE"
echo "Delete deployment: helm uninstall $RELEASE_NAME -n $NAMESPACE"
echo ""
echo "✅ Kubernetes deployment completed!"