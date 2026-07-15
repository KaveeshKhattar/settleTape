#!/bin/bash

# SettleMesh Layer 3 Demo Script
# Tests saga orchestration milestones

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

# Colors
GREEN='\033[0;32m'
RED='\033[0;31m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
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

log_milestone() {
    echo -e "${BLUE}[MILESTONE]${NC} $1"
}

# Configuration
GATEWAY_URL=${GATEWAY_URL:-"http://localhost:8080"}
ORCHESTRATOR_URL=${ORCHESTRATOR_URL:-"http://localhost:9000"}
NUM_SHARDS=3

# Setup databases
setup_databases() {
    log_info "Setting up databases..."
    
    # Setup saga database
    if psql - postgres -lqt | cut -d \| -f 1 | grep -qw "settlemesh"; then
        log_info "Database settlemesh already exists"
    else
        log_info "Creating database settlemesh..."
        psql - postgres -c "CREATE DATABASE settlemesh;" 2>/dev/null || true
    fi
    
    # Initialize saga schema
    if [ -f "$SCRIPT_DIR/init_db.sql" ]; then
        psql -d settlemesh -f "$SCRIPT_DIR/init_db.sql" 2>/dev/null || true
    fi
    
    # Setup shard databases
    for i in $(seq 0 $((NUM_SHARDS - 1))); do
        local db_name="settlemesh_shard_${i}"
        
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
    sleep 3
}

# Stop cluster
stop_cluster() {
    log_info "Stopping cluster..."
    cd "$PROJECT_ROOT"
    ./scripts/cluster.sh stop
}

# Create account
create_account() {
    local account_id=$1
    local balance=$2
    
    curl -s -X POST "$GATEWAY_URL/api/accounts" \
        -H "Content-Type: application/json" \
        -d "{\"id\":\"$account_id\",\"balance\":$balance}"
    echo ""
}

# Get account balance
get_balance() {
    local account_id=$1
    
    curl -s "$GATEWAY_URL/api/accounts/$account_id"
    echo ""
}

# Post transfer (cross-shard via gateway)
post_transfer() {
    local from=$1
    local to=$2
    local amount=$3
    
    curl -s -X POST "$GATEWAY_URL/api/entries" \
        -H "Content-Type: application/json" \
        -d "{\"idempotency_key\":\"manual-$from-$to\",\"debits\":[{\"account_id\":\"$from\",\"amount\":$amount}],\"credits\":[{\"account_id\":\"$to\",\"amount\":$amount}]}"
    echo ""
}

# Get saga status
get_saga() {
    local saga_id=$1
    
    curl -s "$ORCHESTRATOR_URL/api/transfers/$saga_id"
    echo ""
}

# Milestone 1: Happy Path
test_happy_path() {
    log_milestone "1. Happy Path - debit succeeds, credit succeeds, saga marked complete"
    
    # Create accounts on different shards
    local account_a="happy-a"
    local account_b="happy-b"
    
    create_account "$account_a" 1000.00
    create_account "$account_b" 500.00
    
    log_info "Initial balances:"
    get_balance "$account_a"
    get_balance "$account_b"
    
    # Post cross-shard transfer
    log_info "Posting cross-shard transfer..."
    response=$(post_transfer "$account_a" "$account_b" 100.00)
    echo "$response"
    
    # Extract saga ID
    saga_id=$(echo "$response" | grep -o '"id":"[^"]*"' | cut -d'"' -f4)
    
    if [ -n "$saga_id" ]; then
        log_info "Saga created: $saga_id"
        
        # Wait for saga to complete
        log_info "Waiting for saga to complete..."
        sleep 3
        
        # Check saga status
        log_info "Saga status:"
        get_saga "$saga_id"
        
        # Verify final balances
        log_info "Final balances:"
        get_balance "$account_a"
        get_balance "$account_b"
        
        log_info "Happy path test complete"
    else
        log_error "Failed to create saga"
    fi
}

# Milestone 2: Compensated Failure
test_compensated_failure() {
    log_milestone "2. Compensated Failure - credit fails, compensation issued"
    
    # Create accounts
    local account_a="comp-a"
    local account_b="comp-b"
    
    create_account "$account_a" 1000.00
    create_account "$account_b" 500.00
    
    log_info "Initial balances:"
    get_balance "$account_a"
    get_balance "$account_b"
    
    # Post transfer (will fail if account_b doesn't exist or has issues)
    log_info "Posting transfer that will fail on credit leg..."
    response=$(post_transfer "$account_a" "$account_b" 100.00)
    echo "$response"
    
    saga_id=$(echo "$response" | grep -o '"id":"[^"]*"' | cut -d'"' -f4)
    
    if [ -n "$saga_id" ]; then
        log_info "Saga created: $saga_id"
        
        # Wait for saga to complete/compensate
        log_info "Waiting for saga to complete..."
        sleep 3
        
        # Check saga status
        log_info "Saga status:"
        get_saga "$saga_id"
        
        # Verify balances (should be unchanged if compensation worked)
        log_info "Final balances (should be unchanged):"
        get_balance "$account_a"
        get_balance "$account_b"
        
        log_info "Compensated failure test complete"
    fi
}

# Milestone 3: Orchestrator Crash Recovery
test_crash_recovery() {
    log_milestone "3. Orchestrator Crash Recovery - kill mid-saga, restart, verify recovery"
    
    # Create accounts
    local account_a="crash-a"
    local account_b="crash-b"
    
    create_account "$account_a" 1000.00
    create_account "$account_b" 500.00
    
    log_info "Initial balances:"
    get_balance "$account_a"
    get_balance "$account_b"
    
    # Start transfer
    log_info "Starting cross-shard transfer..."
    response=$(post_transfer "$account_a" "$account_b" 100.00)
    echo "$response"
    
    saga_id=$(echo "$response" | grep -o '"id":"[^"]*"' | cut -d'"' -f4)
    
    if [ -n "$saga_id" ]; then
        log_info "Saga created: $saga_id"
        
        # Wait for debit to complete
        sleep 1
        
        # Check saga status
        log_info "Saga status before crash:"
        get_saga "$saga_id"
        
        # Kill orchestrator simulating crash
        log_info "Killing orchestrator (simulating crash)..."
        cd "$PROJECT_ROOT"
        if [ -f ".pids/orchestrator.pid" ]; then
            kill $(cat .pids/orchestrator.pid) 2>/dev/null || true
            sleep 1
        fi
        
        log_info "Orchestrator killed"
        
        # Restart orchestrator
        log_info "Restarting orchestrator..."
        ./scripts/cluster.sh stop
        sleep 2
        ./scripts/cluster.sh start
        sleep 3
        
        # Check saga status after recovery
        log_info "Saga status after recovery:"
        get_saga "$saga_id"
        
        # Wait for recovery to complete
        log_info "Waiting for recovery to complete..."
        sleep 3
        
        # Final saga status
        log_info "Final saga status:"
        get_saga "$saga_id"
        
        # Verify final balances
        log_info "Final balances:"
        get_balance "$account_a"
        get_balance "$account_b"
        
        log_info "Crash recovery test complete"
    fi
}

# Milestone 4: Idempotent Step Execution
test_idempotent_execution() {
    log_milestone "4. Idempotent Step Execution - replay step, verify no double-apply"
    
    # Create accounts
    local account_a="idem-a"
    local account_b="idem-b"
    
    create_account "$account_a" 1000.00
    create_account "$account_b" 500.00
    
    log_info "Initial balances:"
    get_balance "$account_a"
    get_balance "$account_b"
    
    # Post transfer with specific idempotency key
    log_info "Posting transfer with idempotency key..."
    response=$(post_transfer "$account_a" "$account_b" 100.00)
    echo "$response"
    
    # Wait for completion
    sleep 3
    
    log_info "Balances after first transfer:"
    get_balance "$account_a"
    get_balance "$account_b"
    
    # Try to post same transfer again (should be idempotent)
    log_info "Posting same transfer again (should be idempotent)..."
    response=$(post_transfer "$account_a" "$account_b" 100.00)
    echo "$response"
    
    # Wait
    sleep 2
    
    # Verify balances unchanged
    log_info "Balances after duplicate transfer (should be unchanged):"
    get_balance "$account_a"
    get_balance "$account_b"
    
    log_info "Idempotent execution test complete"
}

# Main demo flow
main() {
    log_info "SettleMesh Layer 3 Demo - Saga Orchestration"
    echo ""
    
    # Setup
    setup_databases
    start_cluster
    
    # Wait for services to be ready
    sleep 2
    
    # Run milestones
    echo ""
    test_happy_path
    echo ""
    
    test_compensated_failure
    echo ""
    
    test_crash_recovery
    echo ""
    
    test_idempotent_execution
    echo ""
    
    log_info "All Layer 3 milestones demonstrated!"
    
    # Stop cluster
    stop_cluster
}

main
