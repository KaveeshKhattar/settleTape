# Layer 1 — Single-Shard Double-Entry Ledger

## Implementation Summary

Layer 1 implements a correct, durable single-shard ledger with the following features:

### Core Features Implemented

1. **Double-Entry Accounting Model**
   - Every operation writes a balanced pair of entries (debit + credit)
   - Invariant check enforced inside the transaction
   - Rejects unbalanced entries with clear error messages

2. **Serializable Postgres Transactions**
   - Uses `sql.LevelSerializable` isolation level
   - Optimistic locking via version column to prevent lost updates
   - Version incremented on each account update

3. **Idempotency Table**
   - `(idempotency_key) -> result` mapping
   - Checked-and-inserted atomically with ledger write
   - Retried requests return original result instead of double-applying

4. **API Endpoints**
   - `POST /api/accounts` - Create account
   - `GET /api/accounts/{id}` - Get account balance
   - `POST /api/entries` - Post entry (transfer)
   - `GET /api/ledger/{id}` - Get ledger history for account

### Files Added/Modified

**Ledger Module:**
- `ledger/db.go` - Database connection and configuration
- `ledger/models.go` - Data models (Account, Entry, Request/Response types)
- `ledger/ledger.go` - Core ledger business logic
- `ledger/main.go` - HTTP server with API handlers
- `ledger/concurrency_test.go` - Go tests for concurrency and idempotency

**Scripts:**
- `scripts/start_ledger.sh` - Start single ledger shard for testing
- `scripts/load_test.sh` - Load test with concurrent and duplicated requests
- `scripts/init_db.sql` - Database schema (updated for Layer 1)

### Database Schema

```sql
-- Accounts table with optimistic locking
CREATE TABLE ledger.accounts (
    id VARCHAR(255) PRIMARY KEY,
    balance DECIMAL(19, 4) NOT NULL DEFAULT 0.00,
    version BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

-- Ledger entries
CREATE TABLE ledger.entries (
    id BIGSERIAL PRIMARY KEY,
    account_id VARCHAR(255) NOT NULL REFERENCES ledger.accounts(id),
    amount DECIMAL(19, 4) NOT NULL,
    entry_type VARCHAR(50) NOT NULL, -- 'debit' or 'credit'
    reference_id VARCHAR(255), -- Transaction or saga reference
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

-- Idempotency table
CREATE TABLE ledger.idempotency (
    idempotency_key VARCHAR(255) PRIMARY KEY,
    result JSONB NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);
```

## Testing

### Prerequisites

1. PostgreSQL must be running locally
2. Database `settlemesh` must exist with schema initialized

### Quick Start

1. **Start the ledger:**
   ```bash
   ./scripts/start_ledger.sh
   ```

2. **Run load test:**
   ```bash
   ./scripts/load_test.sh
   ```

### Manual Testing Examples

**Create accounts:**
```bash
curl -X POST http://localhost:8001/api/accounts \
  -H "Content-Type: application/json" \
  -d '{"id":"account-a","balance":1000.00}'

curl -X POST http://localhost:8001/api/accounts \
  -H "Content-Type: application/json" \
  -d '{"id":"account-b","balance":500.00}'
```

**Post a transfer:**
```bash
curl -X POST http://localhost:8001/api/entries \
  -H "Content-Type: application/json" \
  -d '{
    "idempotency_key":"transfer-1",
    "debits":[{"account_id":"account-a","amount":100.00}],
    "credits":[{"account_id":"account-b","amount":100.00}]
  }'
```

**Check balances:**
```bash
curl http://localhost:8001/api/accounts/account-a
curl http://localhost:8001/api/accounts/account-b
```

**Get ledger history:**
```bash
curl http://localhost:8001/api/ledger/account-a
```

**Test idempotency (same request twice):**
```bash
# First request - succeeds
curl -X POST http://localhost:8001/api/entries \
  -H "Content-Type: application/json" \
  -d '{
    "idempotency_key":"idempotent-test",
    "debits":[{"account_id":"account-a","amount":50.00}],
    "credits":[{"account_id":"account-b","amount":50.00}]
  }'

# Second request with same key - returns cached result
curl -X POST http://localhost:8001/api/entries \
  -H "Content-Type: application/json" \
  -d '{
    "idempotency_key":"idempotent-test",
    "debits":[{"account_id":"account-a","amount":50.00}],
    "credits":[{"account_id":"account-b","amount":50.00}]
  }'
```

**Test double-entry invariant (unbalanced entry):**
```bash
curl -X POST http://localhost:8001/api/entries \
  -H "Content-Type: application/json" \
  -d '{
    "idempotency_key":"unbalanced",
    "debits":[{"account_id":"account-a","amount":100.00}],
    "credits":[{"account_id":"account-b","amount":50.00}]
  }'
# Returns: {"success":false,"message":"double-entry invariant violated: debits (100.00) != credits (50.00)"}
```

### Load Test

The load test script (`scripts/load_test.sh`) performs:

1. Creates two test accounts with initial balances
2. Executes 50 concurrent transfers
3. Tests idempotency with 5 duplicate requests
4. Tests double-entry invariant enforcement
5. Verifies final balances are exactly correct

Expected results:
- Zero double-applies (idempotency working)
- Zero lost updates (optimistic locking working)
- Exact balance correctness (double-entry invariant working)

## Key Design Decisions

1. **Serializable Transactions**: Used PostgreSQL's serializable isolation level to prevent concurrent anomalies
2. **Optimistic Locking**: Version column prevents lost updates without blocking reads
3. **Atomic Idempotency Check**: Idempotency check happens in the same transaction as the ledger write
4. **JSONB for Idempotency Results**: Stores the complete response for exact replay
5. **Reference ID**: Links entries to their transaction/saga for traceability

## Next Steps

Layer 1 is complete and ready for testing. Once validated, proceed to:

- **Layer 2**: Add sharding and routing
- **Layer 3**: Implement saga orchestration for cross-shard transfers
- **Layer 4**: Add failure injection and observability
