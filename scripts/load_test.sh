#!/bin/bash

# SettleMesh Layer 1 Load Test
# This script tests the single-shard ledger with concurrent and duplicated requests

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
LEDGER_URL=${LEDGER_URL:-"http://localhost:8001"}
ACCOUNT_A="account-a"
ACCOUNT_B="account-b"
INITIAL_BALANCE_A=1000.00
INITIAL_BALANCE_B=500.00
TRANSFER_AMOUNT=10.00
NUM_TRANSFERS=50

# Check if ledger is running
check_ledger() {
    if curl -s "$LEDGER_URL/ping" > /dev/null 2>&1; then
        log_info "Ledger is running at $LEDGER_URL"
        return 0
    else
        log_error "Ledger is not running at $LEDGER_URL"
        log_info "Start it with: POSTGRES_DB=settlemesh SHARD_ID=ledger-0 PORT=8001 ./ledger/ledger"
        return 1
    fi
}

# Create account
create_account() {
    local account_id=$1
    local balance=$2
    
    log_info "Creating account $account_id with balance $balance"
    
    curl -s -X POST "$LEDGER_URL/api/accounts" \
        -H "Content-Type: application/json" \
        -d "{\"id\":\"$account_id\",\"balance\":$balance}"
    
    echo ""
}

# Get account balance
get_balance() {
    local account_id=$1
    
    curl -s "$LEDGER_URL/api/accounts/$account_id"
    echo ""
}

# Post transfer
post_transfer() {
    local from=$1
    local to=$2
    local amount=$3
    local idempotency_key=$4
    
    curl -s -X POST "$LEDGER_URL/api/entries" \
        -H "Content-Type: application/json" \
        -d "{\"idempotency_key\":\"$idempotency_key\",\"debits\":[{\"account_id\":\"$from\",\"amount\":$amount}],\"credits\":[{\"account_id\":\"$to\",\"amount\":$amount}]}"
    echo ""
}

# Run concurrent transfers
run_concurrent_transfers() {
    log_info "Running $NUM_TRANSFERS concurrent transfers..."
    
    for i in $(seq 1 $NUM_TRANSFERS); do
        post_transfer "$ACCOUNT_A" "$ACCOUNT_B" "$TRANSFER_AMOUNT" "transfer-$i" &
    done
    
    wait
    log_info "All transfers completed"
}

# Test idempotency
test_idempotency() {
    log_info "Testing idempotency with 5 duplicate requests..."
    
    for i in $(seq 1 5); do
        post_transfer "$ACCOUNT_A" "$ACCOUNT_B" "25.00" "idempotent-test"
        sleep 0.1
    done
    
    log_info "Idempotency test completed"
}

# Test double-entry invariant
test_double_entry() {
    log_info "Testing double-entry invariant (unbalanced entry)..."
    
    response=$(curl -s -X POST "$LEDGER_URL/api/entries" \
        -H "Content-Type: application/json" \
        -d "{\"idempotency_key\":\"unbalanced\",\"debits\":[{\"account_id\":\"$ACCOUNT_A\",\"amount\":100}],\"credits\":[{\"account_id\":\"$ACCOUNT_B\",\"amount\":50}]}")
    
    echo "$response"
    
    if echo "$response" | grep -q '"success":false'; then
        log_info "Double-entry invariant correctly enforced"
    else
        log_error "Double-entry invariant not enforced"
    fi
}

# Verify final balances
verify_balances() {
    log_info "Verifying final balances..."
    
    balance_a=$(get_balance "$ACCOUNT_A" | grep -o '"balance":[0-9.]*' | cut -d':' -f2)
    balance_b=$(get_balance "$ACCOUNT_B" | grep -o '"balance":[0-9.]*' | cut -d':' -f2)
    
    expected_a=$(echo "$INITIAL_BALANCE_A - ($TRANSFER_AMOUNT * $NUM_TRANSFERS) - 25.00" | bc)
    expected_b=$(echo "$INITIAL_BALANCE_B + ($TRANSFER_AMOUNT * $NUM_TRANSFERS) + 25.00" | bc)
    
    log_info "Account A - Balance: $balance_a, Expected: $expected_a"
    log_info "Account B - Balance: $balance_b, Expected: $expected_b"
    
    # Check if balances match (with floating point tolerance)
    diff_a=$(echo "$balance_a - $expected_a" | bc)
    diff_b=$(echo "$balance_b - $expected_b" | bc)
    
    if (( $(echo "$diff_a < 0.01 && $diff_a > -0.01" | bc -l) )); then
        log_info "Account A balance is correct"
    else
        log_error "Account A balance mismatch"
    fi
    
    if (( $(echo "$diff_b < 0.01 && $diff_b > -0.01" | bc -l) )); then
        log_info "Account B balance is correct"
    else
        log_error "Account B balance mismatch"
    fi
}

# Main test flow
main() {
    log_info "SettleMesh Layer 1 Load Test"
    echo ""
    
    check_ledger || exit 1
    
    # Setup accounts
    log_info "Setting up test accounts..."
    create_account "$ACCOUNT_A" "$INITIAL_BALANCE_A"
    create_account "$ACCOUNT_B" "$INITIAL_BALANCE_B"
    
    echo ""
    log_info "Initial balances:"
    get_balance "$ACCOUNT_A"
    get_balance "$ACCOUNT_B"
    
    echo ""
    # Run concurrent transfers
    run_concurrent_transfers
    
    echo ""
    # Test idempotency
    test_idempotency
    
    echo ""
    # Test double-entry invariant
    test_double_entry
    
    echo ""
    # Verify final balances
    verify_balances
    
    echo ""
    log_info "Load test complete!"
    log_info "Check ledger entries:"
    curl -s "$LEDGER_URL/api/ledger/$ACCOUNT_A" | head -c 500
    echo "..."
}

main
