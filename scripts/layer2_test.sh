#!/bin/bash

# SettleMesh Layer 2 Test Script
# Tests sharding, routing, and cross-shard rejection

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
GATEWAY_URL=${GATEWAY_URL:-"http://localhost:8080"}
NUM_SHARDS=3

# Setup shard databases
setup_databases() {
    log_info "Setting up shard databases..."
    
    for i in $(seq 0 $((NUM_SHARDS - 1))); do
        local db_name="settlemesh_shard_${i}"
        
        # Check if database exists
        if psql - postgres -lqt | cut -d \| -f 1 | grep -qw "$db_name"; then
            log_info "Database $db_name already exists"
        else
            log_info "Creating database $db_name..."
            psql - postgres -c "CREATE DATABASE $db_name;" 2>/dev/null || true
        fi
        
        # Initialize schema
        if [ -f "$SCRIPT_DIR/init_db.sql" ]; then
            psql -d "$db_name" -f "$SCRIPT_DIR/init_db.sql" 2>/dev/null || true
        fi
    done
    
    log_info "Databases setup complete"
}

# Start cluster
start_cluster() {
    log_info "Starting cluster..."
    cd "$PROJECT_ROOT"
    ./scripts/cluster.sh start
    sleep 2
}

# Stop cluster
stop_cluster() {
    log_info "Stopping cluster..."
    cd "$PROJECT_ROOT"
    ./scripts/cluster.sh stop
}

# Test gateway topology
test_topology() {
    log_info "Testing gateway topology..."
    
    response=$(curl -s "$GATEWAY_URL/topology")
    echo "$response"
    
    if echo "$response" | grep -q "shard"; then
        log_info "Topology endpoint working"
    else
        log_error "Topology endpoint not working"
        return 1
    fi
}

# Create account through gateway
create_account() {
    local account_id=$1
    local balance=$2
    
    curl -s -X POST "$GATEWAY_URL/api/accounts" \
        -H "Content-Type: application/json" \
        -d "{\"id\":\"$account_id\",\"balance\":$balance}"
    echo ""
}

# Get account balance through gateway
get_balance() {
    local account_id=$1
    
    curl -s "$GATEWAY_URL/api/accounts/$account_id"
    echo ""
}

# Post transfer through gateway
post_transfer() {
    local from=$1
    local to=$2
    local amount=$3
    local idempotency_key=$4
    
    curl -s -X POST "$GATEWAY_URL/api/entries" \
        -H "Content-Type: application/json" \
        -d "{\"idempotency_key\":\"$idempotency_key\",\"debits\":[{\"account_id\":\"$from\",\"amount\":$amount}],\"credits\":[{\"account_id\":\"$to\",\"amount\":$amount}]}"
    echo ""
}

# Test single-shard transfer
test_single_shard_transfer() {
    log_info "Testing single-shard transfer..."
    
    # Create two accounts that should hash to the same shard
    # Using account IDs that will likely hash to same shard
    local account_a="account-same-a"
    local account_b="account-same-b"
    
    create_account "$account_a" 1000.00
    create_account "$account_b" 500.00
    
    # Check which shard they're on
    log_info "Account A balance:"
    get_balance "$account_a"
    log_info "Account B balance:"
    get_balance "$account_b"
    
    # Try transfer
    log_info "Attempting transfer..."
    response=$(post_transfer "$account_a" "$account_b" 100.00 "single-shard-test")
    echo "$response"
    
    if echo "$response" | grep -q '"success":true'; then
        log_info "Single-shard transfer succeeded"
        
        # Verify balances
        log_info "Final balances:"
        get_balance "$account_a"
        get_balance "$account_b"
    else
        log_error "Single-shard transfer failed"
        return 1
    fi
}

# Test cross-shard transfer rejection
test_cross_shard_rejection() {
    log_info "Testing cross-shard transfer rejection..."
    
    # Create accounts that should hash to different shards
    # Using different account IDs to ensure different hashes
    local account_a="account-diff-a"
    local account_b="account-diff-b"
    
    create_account "$account_a" 1000.00
    create_account "$account_b" 500.00
    
    # Try transfer
    log_info "Attempting cross-shard transfer..."
    response=$(post_transfer "$account_a" "$account_b" 100.00 "cross-shard-test")
    echo "$response"
    
    if echo "$response" | grep -q "cross-shard operation not supported"; then
        log_info "Cross-shard transfer correctly rejected"
    else
        log_error "Cross-shard transfer was not rejected"
        return 1
    fi
}

# Test routing consistency
test_routing_consistency() {
    log_info "Testing routing consistency..."
    
    local account_id="routing-test-account"
    create_account "$account_id" 100.00
    
    # Get balance multiple times - should always route to same shard
    for i in $(seq 1 5); do
        get_balance "$account_id"
    done
    
    log_info "Routing consistency test complete"
}

# Main test flow
main() {
    log_info "SettleMesh Layer 2 Test"
    echo ""
    
    # Setup databases
    setup_databases
    
    # Start cluster
    start_cluster
    
    # Wait for services to be ready
    sleep 3
    
    # Run tests
    echo ""
    test_topology
    echo ""
    
    test_single_shard_transfer
    echo ""
    
    test_cross_shard_rejection
    echo ""
    
    test_routing_consistency
    echo ""
    
    log_info "All tests complete!"
    
    # Stop cluster
    stop_cluster
}

main
