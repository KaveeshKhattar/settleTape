#!/bin/bash

# Failure Injection Harness for SettleMesh Layer 4
# Randomly kills shard processes and orchestrator during load testing

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

# Colors
GREEN='\033[0;32m'
RED='\033[0;31m'
YELLOW='\033[1;33m'
NC='\033[0m'

log_info() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

# Configuration
CHAOS_DURATION=${CHAOS_DURATION:-60}  # seconds
KILL_INTERVAL=${KILL_INTERVAL:-10}   # seconds
TARGETS=${TARGETS:-"shards,orchestrator"}  # what to kill

# Kill a random shard
kill_random_shard() {
    local shard_count=$(ls "$PROJECT_ROOT/.pids"/ledger-*.pid 2>/dev/null | wc -l)
    if [ $shard_count -eq 0 ]; then
        log_warn "No shards running to kill"
        return
    fi
    
    local shard_files=("$PROJECT_ROOT/.pids"/ledger-*.pid)
    local random_index=$((RANDOM % shard_count))
    local shard_file="${shard_files[$random_index]}"
    local shard_pid=$(cat "$shard_file")
    local shard_name=$(basename "$shard_file" .pid)
    
    log_info "Killing shard $shard_name (PID: $shard_pid)"
    kill -9 $shard_pid 2>/dev/null || true
    rm -f "$shard_file"
    
    # Wait a moment then restart it
    sleep 2
    log_info "Restarting shard $shard_name"
    cd "$PROJECT_ROOT"
    ./scripts/cluster.sh start
}

# Kill orchestrator
kill_orchestrator() {
    if [ ! -f "$PROJECT_ROOT/.pids/orchestrator.pid" ]; then
        log_warn "Orchestrator not running"
        return
    fi
    
    local orchestrator_pid=$(cat "$PROJECT_ROOT/.pids/orchestrator.pid")
    log_info "Killing orchestrator (PID: $orchestrator_pid)"
    kill -9 $orchestrator_pid 2>/dev/null || true
    rm -f "$PROJECT_ROOT/.pids/orchestrator.pid"
    
    # Wait a moment then restart it
    sleep 2
    log_info "Restarting orchestrator"
    cd "$PROJECT_ROOT"
    ./scripts/cluster.sh start
}

# Kill gateway
kill_gateway() {
    if [ ! -f "$PROJECT_ROOT/.pids/gateway.pid" ]; then
        log_warn "Gateway not running"
        return
    fi
    
    local gateway_pid=$(cat "$PROJECT_ROOT/.pids/gateway.pid")
    log_info "Killing gateway (PID: $gateway_pid)"
    kill -9 $gateway_pid 2>/dev/null || true
    rm -f "$PROJECT_ROOT/.pids/gateway.pid"
    
    # Wait a moment then restart it
    sleep 2
    log_info "Restarting gateway"
    cd "$PROJECT_ROOT"
    ./scripts/cluster.sh start
}

# Main chaos loop
run_chaos() {
    log_info "Starting chaos injection for ${CHAOS_DURATION}s"
    log_info "Kill interval: ${KILL_INTERVAL}s"
    log_info "Targets: $TARGETS"
    
    local end_time=$(($(date +%s) + CHAOS_DURATION))
    
    while [ $(date +%s) -lt $end_time ]; do
        sleep $KILL_INTERVAL
        
        # Randomly choose what to kill based on TARGETS
        if [[ $TARGETS == *"shards"* ]] && [[ $TARGETS == *"orchestrator"* ]]; then
            if [ $((RANDOM % 2)) -eq 0 ]; then
                kill_random_shard
            else
                kill_orchestrator
            fi
        elif [[ $TARGETS == *"shards"* ]]; then
            kill_random_shard
        elif [[ $TARGETS == *"orchestrator"* ]]; then
            kill_orchestrator
        fi
        
        if [[ $TARGETS == *"gateway"* ]] && [ $((RANDOM % 3)) -eq 0 ]; then
            kill_gateway
        fi
    done
    
    log_info "Chaos injection complete"
}

# Stop all chaos
stop_chaos() {
    log_info "Stopping chaos injection"
    # Just let the loop naturally end
}

# Main
main() {
    case "${1:-run}" in
        run)
            run_chaos
            ;;
        stop)
            stop_chaos
            ;;
        *)
            echo "Usage: $0 {run|stop}"
            echo "Environment variables:"
            echo "  CHAOS_DURATION - Duration of chaos in seconds (default: 60)"
            echo "  KILL_INTERVAL - Interval between kills in seconds (default: 10)"
            echo "  TARGETS - What to kill: shards,orchestrator,gateway (default: shards,orchestrator)"
            exit 1
            ;;
    esac
}

main "$@"
