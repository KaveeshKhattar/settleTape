-- SettleMesh Database Initialization Script
-- This script sets up the base database schema for the ledger shards
-- 
-- Usage:
--   psql -U settlemesh -d settlemesh -f scripts/init_db.sql
--
-- For separate shard databases:
--   psql -U settlemesh -d settlemesh_shard_0 -f scripts/init_db.sql
--   psql -U settlemesh -d settlemesh_shard_1 -f scripts/init_db.sql
--   psql -U settlemesh -d settlemesh_shard_2 -f scripts/init_db.sql

-- Create schema if it doesn't exist
CREATE SCHEMA IF NOT EXISTS ledger;

-- Accounts table (to be implemented in Layer 1)
CREATE TABLE IF NOT EXISTS ledger.accounts (
    id VARCHAR(255) PRIMARY KEY,
    balance DECIMAL(19, 4) NOT NULL DEFAULT 0.00,
    version BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

-- Ledger entries table (to be implemented in Layer 1)
CREATE TABLE IF NOT EXISTS ledger.entries (
    id BIGSERIAL PRIMARY KEY,
    account_id VARCHAR(255) NOT NULL REFERENCES ledger.accounts(id),
    amount DECIMAL(19, 4) NOT NULL,
    entry_type VARCHAR(50) NOT NULL, -- 'debit' or 'credit'
    reference_id VARCHAR(255), -- Transaction or saga reference
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

-- Idempotency table (to be implemented in Layer 1)
CREATE TABLE IF NOT EXISTS ledger.idempotency (
    idempotency_key VARCHAR(255) PRIMARY KEY,
    result JSONB NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

-- Create indexes for performance
CREATE INDEX IF NOT EXISTS idx_entries_account_id ON ledger.entries(account_id);
CREATE INDEX IF NOT EXISTS idx_entries_reference_id ON ledger.entries(reference_id);
CREATE INDEX IF NOT EXISTS idx_entries_created_at ON ledger.entries(created_at);

-- Grant permissions (adjust as needed for your setup)
-- GRANT ALL PRIVILEGES ON SCHEMA ledger TO settlemesh;
-- GRANT ALL PRIVILEGES ON ALL TABLES IN SCHEMA ledger TO settlemesh;
-- GRANT ALL PRIVILEGES ON ALL SEQUENCES IN SCHEMA ledger TO settlemesh;

-- Saga schema (Layer 3)
CREATE SCHEMA IF NOT EXISTS saga;

-- Sagas table for orchestrator persistence
CREATE TABLE IF NOT EXISTS saga.sagas (
    id VARCHAR(255) PRIMARY KEY,
    status VARCHAR(50) NOT NULL,
    from_account VARCHAR(255) NOT NULL,
    to_account VARCHAR(255) NOT NULL,
    amount DECIMAL(19, 4) NOT NULL,
    debit_step JSONB,
    credit_step JSONB,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMP WITH TIME ZONE
);

-- Create indexes for saga queries
CREATE INDEX IF NOT EXISTS idx_sagas_status ON saga.sagas(status);
CREATE INDEX IF NOT EXISTS idx_sagas_created_at ON saga.sagas(created_at);

-- Grant permissions for saga schema
-- GRANT ALL PRIVILEGES ON SCHEMA saga TO settlemesh;
-- GRANT ALL PRIVILEGES ON ALL TABLES IN SCHEMA saga TO settlemesh;
