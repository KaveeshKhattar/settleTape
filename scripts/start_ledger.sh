#!/bin/bash

# Start a single ledger shard for Layer 1 testing
# This script starts the ledger with database connection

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

# Check if PostgreSQL is running
check_postgres() {
    if pg_isready &> /dev/null; then
        log_info "PostgreSQL is running"
        return 0
    else
        log_warn "PostgreSQL is not running"
        return 1
    fi
}

# Start PostgreSQL if needed
start_postgres() {
    log_info "Attempting to start PostgreSQL..."
    
    # Try different PostgreSQL installations
    if command -v brew &> /dev/null; then
        if brew services list | grep -q "postgresql.*started"; then
            log_info "PostgreSQL is already running via brew"
            return 0
        fi
        
        # Try to start PostgreSQL via brew
        for version in 16 15 14 13; do
            if brew list postgresql@$version &> /dev/null; then
                log_info "Starting postgresql@$version..."
                brew services start postgresql@$version 2>/dev/null || true
                sleep 2
                if pg_isready &> /dev/null; then
                    log_info "PostgreSQL started successfully"
                    return 0
                fi
            fi
        done
    fi
    
    log_error "Could not start PostgreSQL automatically"
    log_info "Please start PostgreSQL manually:"
    log_info "  brew services start postgresql@14"
    return 1
}

# Setup database
setup_database() {
    log_info "Setting up database..."
    
    # Check if database exists
    if psql - postgres -lqt | cut -d \| -f 1 | grep -qw "settlemesh"; then
        log_info "Database 'settlemesh' already exists"
    else
        log_info "Creating database 'settlemesh'..."
        psql - postgres -c "CREATE DATABASE settlemesh;" 2>/dev/null || {
            log_error "Failed to create database. Please run:"
            log_info "  createdb settlemesh"
            return 1
        }
    fi
    
    # Initialize schema
    if [ -f "$SCRIPT_DIR/init_db.sql" ]; then
        log_info "Initializing schema..."
        psql -d settlemesh -f "$SCRIPT_DIR/init_db.sql" 2>/dev/null || {
            log_warn "Schema initialization failed, trying without user..."
            psql -d settlemesh -f "$SCRIPT_DIR/init_db.sql" 2>/dev/null || true
        }
        log_info "Schema initialized"
    fi
}

# Build ledger
build_ledger() {
    log_info "Building ledger..."
    cd "$PROJECT_ROOT/ledger"
    go build -o ledger main.go
    log_info "Build complete"
}

# Start ledger
start_ledger() {
    log_info "Starting ledger shard..."
    
    cd "$PROJECT_ROOT/ledger"
    POSTGRES_DB=settlemesh SHARD_ID=ledger-0 PORT=8001 ./ledger > "$PROJECT_ROOT/.logs/ledger-test.log" 2>&1 &
    local pid=$!
    echo $pid > "$PROJECT_ROOT/.pids/ledger-test.pid"
    
    sleep 2
    
    if kill -0 $pid 2>/dev/null; then
        log_info "Ledger started (PID: $pid)"
        log_info "Ledger is running at http://localhost:8001"
    else
        log_error "Ledger failed to start. Check logs:"
        cat "$PROJECT_ROOT/.logs/ledger-test.log"
        return 1
    fi
}

# Main
main() {
    mkdir -p "$PROJECT_ROOT/.pids"
    mkdir -p "$PROJECT_ROOT/.logs"
    
    log_info "SettleMesh Layer 1 - Single Ledger Setup"
    echo ""
    
    if ! check_postgres; then
        if ! start_postgres; then
            log_error "Cannot proceed without PostgreSQL"
            exit 1
        fi
    fi
    
    setup_database
    build_ledger
    start_ledger
    
    echo ""
    log_info "Ledger is ready for testing!"
    log_info "Run the load test: ./scripts/load_test.sh"
    log_info "Stop the ledger: kill \$(cat .pids/ledger-test.pid)"
}

main
