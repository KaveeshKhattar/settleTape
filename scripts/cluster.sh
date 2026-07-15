#!/bin/bash

# SettleMesh Cluster Management Script
# This script launches N ledger shards, 1 saga orchestrator, and 1 gateway locally

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

# Configuration
NUM_SHARDS=${NUM_SHARDS:-3}
LEDGER_PORT_BASE=${LEDGER_PORT_BASE:-8001}
ORCHESTRATOR_PORT=${ORCHESTRATOR_PORT:-9000}
GATEWAY_PORT=${GATEWAY_PORT:-8080}

# PID file directory
PID_DIR="$PROJECT_ROOT/.pids"
mkdir -p "$PID_DIR"

# Log directory
LOG_DIR="$PROJECT_ROOT/.logs"
mkdir -p "$LOG_DIR"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

log_info() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

# Build all components
build_components() {
    log_info "Building all components..."
    cd "$PROJECT_ROOT/ledger" && go build -o ledger .
    cd "$PROJECT_ROOT/saga" && go build -o orchestrator .
    cd "$PROJECT_ROOT/gateway" && go build -o gateway .
    cd "$PROJECT_ROOT/cli" && go build -o cli .
    log_info "Build complete"
}

# Start a single ledger shard
start_shard() {
    local shard_id=$1
    local port=$2
    local shard_index=$3
    
    log_info "Starting ledger shard $shard_id on port $port..."
    
    # Use separate database for each shard
    local db_name="settlemesh_shard_${shard_index}"
    
    cd "$PROJECT_ROOT/ledger"
    SHARD_ID="$shard_id" PORT="$port" POSTGRES_DB="$db_name" ./ledger > "$LOG_DIR/ledger-$shard_id.log" 2>&1 &
    local pid=$!
    echo $pid > "$PID_DIR/ledger-$shard_id.pid"
    
    # Wait for the shard to start
    sleep 1
    
    # Check if the process is still running
    if kill -0 $pid 2>/dev/null; then
        log_info "Ledger shard $shard_id started (PID: $pid) with database $db_name"
    else
        log_error "Ledger shard $shard_id failed to start. Check $LOG_DIR/ledger-$shard_id.log"
        return 1
    fi
}

# Start the saga orchestrator
start_orchestrator() {
    log_info "Starting saga orchestrator on port $ORCHESTRATOR_PORT..."
    
    # Build SHARDS environment variable for orchestrator
    local shards_env=""
    for i in $(seq 0 $((NUM_SHARDS - 1))); do
        local port=$((LEDGER_PORT_BASE + i))
        if [ -n "$shards_env" ]; then
            shards_env="$shards_env,"
        fi
        shards_env="${shards_env}ledger-$i:localhost:$port"
    done
    
    cd "$PROJECT_ROOT/saga"
    PORT="$ORCHESTRATOR_PORT" POSTGRES_DB=settlemesh SHARDS="$shards_env" ./orchestrator > "$LOG_DIR/orchestrator.log" 2>&1 &
    local pid=$!
    echo $pid > "$PID_DIR/orchestrator.pid"
    
    sleep 1
    
    if kill -0 $pid 2>/dev/null; then
        log_info "Saga orchestrator started (PID: $pid)"
    else
        log_error "Saga orchestrator failed to start. Check $LOG_DIR/orchestrator.log"
        return 1
    fi
}

# Start the gateway
start_gateway() {
    log_info "Starting gateway on port $GATEWAY_PORT..."
    
    # Build SHARDS environment variable
    local shards_env=""
    for i in $(seq 0 $((NUM_SHARDS - 1))); do
        local port=$((LEDGER_PORT_BASE + i))
        if [ -n "$shards_env" ]; then
            shards_env="$shards_env,"
        fi
        shards_env="${shards_env}ledger-$i:localhost:$port"
    done
    
    cd "$PROJECT_ROOT/gateway"
    PORT="$GATEWAY_PORT" SHARDS="$shards_env" ORCHESTRATOR_URL="http://localhost:$ORCHESTRATOR_PORT" ./gateway > "$LOG_DIR/gateway.log" 2>&1 &
    local pid=$!
    echo $pid > "$PID_DIR/gateway.pid"
    
    sleep 1
    
    if kill -0 $pid 2>/dev/null; then
        log_info "Gateway started (PID: $pid)"
    else
        log_error "Gateway failed to start. Check $LOG_DIR/gateway.log"
        return 1
    fi
}

# Start the entire cluster
start_cluster() {
    log_info "Starting SettleMesh cluster with $NUM_SHARDS shards..."
    
    build_components
    
    # Start ledger shards
    for i in $(seq 0 $((NUM_SHARDS - 1))); do
        local port=$((LEDGER_PORT_BASE + i))
        if ! start_shard "ledger-$i" $port $i; then
            log_error "Failed to start shard $i"
            stop_cluster
            exit 1
        fi
    done
    
    # Start orchestrator
    if ! start_orchestrator; then
        log_error "Failed to start orchestrator"
        stop_cluster
        exit 1
    fi
    
    # Start gateway
    if ! start_gateway; then
        log_error "Failed to start gateway"
        stop_cluster
        exit 1
    fi
    
    log_info "Cluster started successfully!"
    echo ""
    log_info "Cluster topology:"
    echo "  Gateway:     http://localhost:$GATEWAY_PORT"
    echo "  Orchestrator: http://localhost:$ORCHESTRATOR_PORT"
    echo "  Shards:"
    for i in $(seq 0 $((NUM_SHARDS - 1))); do
        local port=$((LEDGER_PORT_BASE + i))
        echo "    - ledger-$i: http://localhost:$port"
    done
    echo ""
    log_info "Use './cli topology' to view cluster status"
    log_info "Use './cli ping' to ping the orchestrator"
}

# Stop a single component
stop_component() {
    local name=$1
    local pid_file="$PID_DIR/$name.pid"
    
    if [ -f "$pid_file" ]; then
        local pid=$(cat "$pid_file")
        if kill -0 $pid 2>/dev/null; then
            log_info "Stopping $name (PID: $pid)..."
            kill $pid
            wait $pid 2>/dev/null || true
            log_info "$name stopped"
        else
            log_warn "$name (PID: $pid) is not running"
        fi
        rm -f "$pid_file"
    else
        log_warn "$name is not running (no PID file)"
    fi
}

# Stop the entire cluster
stop_cluster() {
    log_info "Stopping SettleMesh cluster..."
    
    stop_component "gateway"
    stop_component "orchestrator"
    
    for i in $(seq 0 $((NUM_SHARDS - 1))); do
        stop_component "ledger-$i"
    done
    
    log_info "Cluster stopped"
}

# Show cluster status
status_cluster() {
    log_info "Cluster status:"
    echo ""
    
    # Check orchestrator
    if [ -f "$PID_DIR/orchestrator.pid" ]; then
        local pid=$(cat "$PID_DIR/orchestrator.pid")
        if kill -0 $pid 2>/dev/null; then
            echo -e "${GREEN}✓${NC} Orchestrator running (PID: $pid)"
        else
            echo -e "${RED}✗${NC} Orchestrator not running"
        fi
    else
        echo -e "${RED}✗${NC} Orchestrator not running"
    fi
    
    # Check gateway
    if [ -f "$PID_DIR/gateway.pid" ]; then
        local pid=$(cat "$PID_DIR/gateway.pid")
        if kill -0 $pid 2>/dev/null; then
            echo -e "${GREEN}✓${NC} Gateway running (PID: $pid)"
        else
            echo -e "${RED}✗${NC} Gateway not running"
        fi
    else
        echo -e "${RED}✗${NC} Gateway not running"
    fi
    
    # Check shards
    echo ""
    echo "Shards:"
    for i in $(seq 0 $((NUM_SHARDS - 1))); do
        if [ -f "$PID_DIR/ledger-$i.pid" ]; then
            local pid=$(cat "$PID_DIR/ledger-$i.pid")
            if kill -0 $pid 2>/dev/null; then
                echo -e "  ${GREEN}✓${NC} ledger-$i running (PID: $pid)"
            else
                echo -e "  ${RED}✗${NC} ledger-$i not running"
            fi
        else
            echo -e "  ${RED}✗${NC} ledger-$i not running"
        fi
    done
}

# Show logs
show_logs() {
    local component=$1
    
    if [ -z "$component" ]; then
        log_error "Please specify a component (orchestrator, gateway, or ledger-N)"
        exit 1
    fi
    
    local log_file="$LOG_DIR/$component.log"
    
    if [ -f "$log_file" ]; then
        log_info "Showing logs for $component:"
        tail -f "$log_file"
    else
        log_error "No log file found for $component"
        exit 1
    fi
}

# Main command handling
case "${1:-start}" in
    start)
        start_cluster
        ;;
    stop)
        stop_cluster
        ;;
    restart)
        stop_cluster
        sleep 2
        start_cluster
        ;;
    status)
        status_cluster
        ;;
    logs)
        show_logs "$2"
        ;;
    *)
        echo "Usage: $0 {start|stop|restart|status|logs [component]}"
        echo ""
        echo "Commands:"
        echo "  start    - Start the cluster"
        echo "  stop     - Stop the cluster"
        echo "  restart  - Restart the cluster"
        echo "  status   - Show cluster status"
        echo "  logs     - Show logs for a component (orchestrator, gateway, or ledger-N)"
        echo ""
        echo "Environment variables:"
        echo "  NUM_SHARDS           - Number of ledger shards (default: 3)"
        echo "  LEDGER_PORT_BASE     - Base port for ledger shards (default: 8001)"
        echo "  ORCHESTRATOR_PORT    - Port for orchestrator (default: 9000)"
        echo "  GATEWAY_PORT         - Port for gateway (default: 8080)"
        exit 1
        ;;
esac
