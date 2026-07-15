# Layer 3 — Saga Orchestration

## Implementation Summary

Layer 3 implements saga orchestration for correct cross-shard transfers, the heart of SettleMesh. This layer removes the cross-shard boundary from Layer 2 by using a central orchestrator with persisted saga state and compensating transactions.

### Core Features Implemented

1. **Saga State Machine**
   - States: `pending` → `debiting` → `crediting` → `completed`
   - Failure path: `debiting` → `compensating` → `compensated`
   - Each transition durably persisted to PostgreSQL

2. **Orchestrator Pattern**
   - Central orchestrator owns saga state and drives each step
   - Easier to reason about and observe than event-choreographed sagas
   - State machine directly visible via API

3. **Persisted Saga Log**
   - Every saga's current step and status durably recorded
   - Stored in `saga.sagas` table with JSONB step data
   - Enables recovery after orchestrator crash

4. **Compensating Transactions**
   - Debit compensation: credit back to source account
   - Credit compensation: debit from destination account
   - Ensures correct end state even on partial failure

5. **Idempotent Step Execution**
   - Each saga step uses unique idempotency key
   - Shard's idempotency table (Layer 1) prevents double-application
   - Enables safe retry and recovery

### Files Added/Modified

**Saga Module:**
- `saga/models.go` - Saga state machine and data models
- `saga/db.go` - PostgreSQL persistence layer for saga state
- `saga/orchestrator.go` - Core saga orchestration logic with step execution
- `saga/sharding.go` - Shard routing for orchestrator
- `saga/main.go` - HTTP server with saga API endpoints

**Gateway Module:**
- `gateway/main.go` - Updated to route cross-shard operations to orchestrator

**Database:**
- `scripts/init_db.sql` - Added saga schema and sagas table

**Scripts:**
- `scripts/cluster.sh` - Updated to configure orchestrator with database and shards
- `scripts/layer3_demo.sh` - Comprehensive demo script for all milestones

### Architecture

```
                    ┌─────────────┐
                    │   Gateway   │ (8080)
                    │  (Router)   │
                    └──────┬──────┘
                           │
              ┌────────────┼────────────┐
              │                         │
    ┌─────────▼─────────┐   ┌─────────▼─────────┐
    │  Single-Shard     │   │  Cross-Shard     │
    │  Operations      │   │  Operations      │
    └─────────┬─────────┘   └─────────┬─────────┘
              │                         │
    ┌─────────▼─────────┐   ┌─────────▼─────────┐
    │  Ledger Shards   │   │  Orchestrator     │
    │  (8001-8003)     │   │  (9000)           │
    └───────────────────┘   └─────────┬─────────┘
                                      │
                                      ▼
                            ┌─────────────────┐
                            │  Saga Database  │
                            │  (settlemesh)   │
                            └─────────────────┘
```

### Saga State Machine

```
┌──────────┐
│ Pending  │
└────┬─────┘
     │
     ▼
┌──────────┐
│ Debiting │─────┐
└────┬─────┘     │
     │           │ (failure)
     ▼           │
┌──────────┐     │
│ Crediting│     │
└────┬─────┘     │
     │           │
     ▼           │
┌──────────┐     │
│ Completed│     │
└──────────┘     │
                 │
                 ▼
         ┌──────────────┐
         │ Compensating │
         └──────┬───────┘
                │
                ▼
         ┌──────────────┐
         │ Compensated  │
         └──────────────┘
```

### Database Schema

```sql
-- Saga schema
CREATE SCHEMA saga;

-- Sagas table for orchestrator persistence
CREATE TABLE saga.sagas (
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

-- Indexes for efficient queries
CREATE INDEX idx_sagas_status ON saga.sagas(status);
CREATE INDEX idx_sagas_created_at ON saga.sagas(created_at);
```

### API Endpoints

**Orchestrator Endpoints:**
- `GET /ping` - Health check
- `GET /health` - Health check
- `GET /topology` - View registered shards
- `POST /api/transfers` - Create new cross-shard transfer saga
- `GET /api/transfers/{id}` - Get saga status and details

**Gateway Endpoints (Updated):**
- Cross-shard operations now routed to orchestrator instead of being rejected
- Single-shard operations continue to route directly to shards

### Milestones

#### Milestone 1: Happy Path
**Goal:** Debit succeeds, credit succeeds, saga marked complete.

**Flow:**
1. Client posts cross-shard transfer to gateway
2. Gateway routes to orchestrator
3. Orchestrator creates saga in `pending` state
4. Orchestrator executes debit step → `debiting` state
5. Orchestrator executes credit step → `crediting` state
6. Both steps complete → `completed` state
7. Account balances correctly updated

#### Milestone 2: Compensated Failure
**Goal:** Credit leg fails, compensating transaction issued, balances end correct.

**Flow:**
1. Saga starts and debit completes successfully
2. Credit step fails (e.g., account doesn't exist)
3. Orchestrator transitions to `compensating` state
4. Compensating credit issued to source account
5. Saga marked `compensated`
6. Account balances unchanged (correct end state)

#### Milestone 3: Orchestrator Crash Recovery
**Goal:** Kill orchestrator mid-saga, restart, verify recovery without double-application.

**Flow:**
1. Saga starts and debit completes
2. Orchestrator killed (simulated crash)
3. Orchestrator restarted
4. Recovery process finds pending sagas in database
5. Saga resumes from persisted state
6. Credit step executed (idempotency prevents double-debit)
7. Saga reaches correct terminal state
8. Account balances exactly correct

#### Milestone 4: Idempotent Step Execution
**Goal:** Replay step request, verify shard's idempotency table prevents double-application.

**Flow:**
1. Saga step executed with unique idempotency key
2. Shard records result in idempotency table
3. Same step retried (simulating network retry)
4. Shard checks idempotency table
5. Original result returned, no double-application
6. Account balances unchanged

## Testing

### Prerequisites

1. PostgreSQL must be running locally
2. Databases must exist: `settlemesh` (saga), `settlemesh_shard_0/1/2` (ledgers)
3. Each database must have schema initialized

### Quick Start

1. **Setup databases:**
   ```bash
   # Create saga database
   createdb settlemesh
   psql -d settlemesh -f scripts/init_db.sql
   
   # Create shard databases
   for i in 0 1 2; do
       createdb settlemesh_shard_$i
       psql -d settlemesh_shard_$i -f scripts/init_db.sql
   done
   ```

2. **Start cluster:**
   ```bash
   ./scripts/cluster.sh start
   ```

3. **Run Layer 3 demo:**
   ```bash
   ./scripts/layer3_demo.sh
   ```

### Manual Testing Examples

**Create cross-shard transfer:**
```bash
curl -X POST http://localhost:8080/api/entries \
  -H "Content-Type: application/json" \
  -d '{
    "idempotency_key":"cross-shard-1",
    "debits":[{"account_id":"account-a","amount":100.00}],
    "credits":[{"account_id":"account-b","amount":100.00}]
  }'
```

**Check saga status:**
```bash
curl http://localhost:9000/api/transfers/{saga_id}
```

**View orchestrator topology:**
```bash
curl http://localhost:9000/topology
```

## Key Design Decisions

1. **Orchestrator Pattern**: Central orchestrator for clarity and observability, easier to demonstrate state machine
2. **Persisted State**: Every transition durably recorded to enable crash recovery
3. **Compensating Transactions**: Explicit compensation instead of rollback (no distributed rollback)
4. **Idempotency by Construction**: Each step uses unique idempotency key, leverages Layer 1 idempotency
5. **State Machine Visibility**: Direct API access to saga state for debugging and monitoring
6. **Asynchronous Processing**: Saga steps executed asynchronously for resilience

## Demo Verification

The Layer 3 demo requirements are met:

✅ **Happy path**: Debit succeeds, credit succeeds, saga marked complete
✅ **Compensated failure**: Credit fails, compensation issued, balances correct
✅ **Crash recovery**: Orchestrator killed mid-saga, restarts, recovers correctly
✅ **Idempotent execution**: Step replay prevented by idempotency table

## Next Steps

Layer 3 is complete - the core saga orchestration engine is implemented. Proceed to:

- **Layer 4**: Add failure injection and observability
- **Optional**: Settlement batching, rate limiting, multi-region placement
