#!/bin/bash

# SettleMesh PostgreSQL Setup Script
# This script helps set up a local PostgreSQL instance for development

set -e

# Colors for output
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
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

# Check if PostgreSQL is installed
check_postgres() {
    if command -v psql &> /dev/null; then
        log_info "PostgreSQL is installed"
        psql --version
        return 0
    else
        log_error "PostgreSQL is not installed"
        log_info "Please install PostgreSQL:"
        log_info "  macOS: brew install postgresql@16"
        log_info "  Ubuntu: sudo apt-get install postgresql postgresql-contrib"
        return 1
    fi
}

# Check if PostgreSQL is running
check_postgres_running() {
    if pg_isready &> /dev/null; then
        log_info "PostgreSQL is running"
        return 0
    else
        log_warn "PostgreSQL is not running"
        log_info "Start PostgreSQL with:"
        log_info "  macOS (brew): brew services start postgresql@16"
        log_info "  Linux: sudo systemctl start postgresql"
        return 1
    fi
}

# Create database and user
setup_database() {
    local db_name=${1:-settlemesh}
    local db_user=${2:-settlemesh}
    local db_password=${3:-settlemesh}

    log_info "Setting up database '$db_name' with user '$db_user'..."

    # Check if user exists
    if psql - postgres -c "\du" | grep -q "^ $db_user "; then
        log_warn "User '$db_user' already exists"
    else
        log_info "Creating user '$db_user'..."
        psql - postgres -c "CREATE USER $db_user WITH PASSWORD '$db_password';"
    fi

    # Check if database exists
    if psql - postgres -lqt | cut -d \| -f 1 | grep -qw "$db_name"; then
        log_warn "Database '$db_name' already exists"
    else
        log_info "Creating database '$db_name'..."
        psql - postgres -c "CREATE DATABASE $db_name OWNER $db_user;"
    fi

    # Grant privileges
    psql - postgres -c "GRANT ALL PRIVILEGES ON DATABASE $db_name TO $db_user;"

    log_info "Database setup complete"
}

# Create shard databases
setup_shard_databases() {
    local num_shards=${1:-3}
    local db_user=${2:-settlemesh}
    local db_password=${3:-settlemesh}

    log_info "Setting up $num_shards shard databases..."

    for i in $(seq 0 $((num_shards - 1))); do
        local shard_db="settlemesh_shard_$i"
        setup_database "$shard_db" "$db_user" "$db_password"
    done
}

# Initialize schema
init_schema() {
    local db_name=${1:-settlemesh}
    local script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

    log_info "Initializing schema for database '$db_name'..."

    if [ -f "$script_dir/init_db.sql" ]; then
        psql -U settlemesh -d "$db_name" -f "$script_dir/init_db.sql"
        log_info "Schema initialized"
    else
        log_error "init_db.sql not found in $script_dir"
        return 1
    fi
}

# Main setup flow
main() {
    log_info "SettleMesh PostgreSQL Setup"
    echo ""

    check_postgres || exit 1
    check_postgres_running || exit 1

    echo ""
    log_info "Choose setup option:"
    echo "  1) Single database (for development)"
    echo "  2) Separate shard databases (for production-like setup)"
    echo "  3) Initialize schema only"
    read -p "Enter choice [1-3]: " choice

    case $choice in
        1)
            setup_database "settlemesh" "settlemesh" "settlemesh"
            init_schema "settlemesh"
            ;;
        2)
            read -p "Number of shards [3]: " num_shards
            num_shards=${num_shards:-3}
            setup_shard_databases "$num_shards" "settlemesh" "settlemesh"
            for i in $(seq 0 $((num_shards - 1))); do
                init_schema "settlemesh_shard_$i"
            done
            ;;
        3)
            read -p "Database name [settlemesh]: " db_name
            db_name=${db_name:-settlemesh}
            init_schema "$db_name"
            ;;
        *)
            log_error "Invalid choice"
            exit 1
            ;;
    esac

    echo ""
    log_info "Setup complete!"
    log_info "Update your .env file with the database configuration"
}

# Run main function
main
