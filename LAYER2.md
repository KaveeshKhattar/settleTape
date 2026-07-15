# Layer 2 — Sharding & Routing

## Implementation Summary

Layer 2 implements sharding and routing for multiple ledger shards with deterministic account routing and explicit cross-shard operation rejection.

### Core Features Implemented

1. **Deterministic Sharding**
   - Modulo-based hashing on `account_id` using FNV hash
   - Consistent routing of accounts to specific shards
   - Simplification of consistent hashing for Layer 2 (documented as such)

2. **Gateway Routing**
   - Gateway service routes single-shard operations directly to owning shard
   - Transparent proxying of requests to appropriate shard
   - Full API compatibility with Layer 1 ledger endpoints

3. **Cross-Shard Detection**
   - Explicit detection of cross-shard operations
   - Clear error rejection for cross-shard transfers
   - Error message: "cross-shard operation not supported in Layer 2 - use saga orchestrator for cross-shard transfers"

4. **Shard Discovery**
   - Environment-based shard configuration (SHARDS env var)
   - Format: `id:host:port,id:host:port,...`
   - Gateway topology endpoint to view registered shards

### Files Added/Modified

**Gateway Module:**
- `gateway/sharding.go` - Shard routing logic with FNV hashing
- `gateway/main.go` - Updated with routing, cross-shard detection, and API proxying

**Scripts:**
- `scripts/cluster.sh` - Updated to configure multiple shards with separate databases
- `scripts/layer2_test.sh` - Test script for Layer 2 functionality

### Architecture

```
                    ┌─────────────┐
                    │   Gateway   │ (8080)
                    │  (Router)   │
                    └──────┬──────┘
                           │
           ┌───────────────┼───────────────┐
           │               │               │
    ┌──────▼──────┐ ┌──────▼──────┐ ┌──────▼──────┐
    │  ledger-0   │ │  ledger-1   │ │  ledger-2   │
    │   (8001)    │ │   (8002)    │ │   (8003)    │
    │ shard_0 DB  │ │ shard_1 DB  │ │ shard_2 DB  │
    └─────────────┘ └─────────────┘ └─────────────┘
```

### Sharding Logic

```go
// FNV hash for deterministic distribution
hash := fnv.New32a()
hash.Write([]byte(accountID))
hashValue := hash.Sum32()

// Modulo to determine shard index
shardIndex := int(hashValue) % numShards
```

### Gateway Configuration

The gateway is configured via the `SHARDS` environment variable:

```bash
SHARDS="ledger-0:localhost:8001,ledger-1:localhost:8002,ledger-2:localhost:8003"
```

### Database Setup

Each shard uses a separate PostgreSQL database:
- `settlemesh_shard_0` for ledger-0
- `settlemesh_shard_1` for ledger-1
- `settlemesh_shard_2` for ledger-2

This provides hard isolation between shards.

## API Endpoints

### Gateway Endpoints

- `GET /ping` - Gateway health check
- `GET /health` - Health check
- `GET /topology` - View registered shards
- `POST /api/accounts` - Create account (routed to appropriate shard)
- `GET /api/accounts/{id}` - Get account balance (routed to appropriate shard)
- `POST /api/entries` - Post entry (routed or rejected based on shard location)
- `GET /api/ledger/{id}` - Get ledger history (routed to appropriate shard)

### Cross-Shard Rejection

When a transfer involves accounts on different shards:

```json
{
  "error": "cross-shard operation not supported in Layer 2 - use saga orchestrator for cross-shard transfers"
}
```

## Testing

### Prerequisites

1. PostgreSQL must be running locally
2. Shard databases must exist: `settlemesh_shard_0`, `settlemesh_shard_1`, `settlemesh_shard_2`
3. Each database must have the schema initialized

### Quick Start

1. **Setup databases:**
   ```bash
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

3. **Run Layer 2 tests:**
   ```bash
   ./scripts/layer2_test.sh
   ```

### Manual Testing Examples

**View topology:**
```bash
curl http://localhost:8080/topology
```

**Create account (routed by gateway):**
```bash
curl -X POST http://localhost:8080/api/accounts \
  -H "Content-Type: application/json" \
  -d '{"id":"account-a","balance":1000.00}'
```

**Get balance (routed by gateway):**
```bash
curl http://localhost:8080/api/accounts/account-a
```

**Single-shard transfer (should succeed):**
```bash
curl -X POST http://localhost:8080/api/entries \
  -H "Content-Type: application/json" \
  -d '{
    "idempotency_key":"transfer-1",
    "debits":[{"account_id":"account-a","amount":100.00}],
    "credits":[{"account_id":"account-b","amount":100.00}]
  }'
```

**Cross-shard transfer (should be rejected):**
```bash
# Use account IDs that hash to different shards
curl -X POST http://localhost:8080/api/entries \
  -H "Content-Type: application/json" \
  -d '{
    "idempotency_key":"cross-shard",
    "debits":[{"account_id":"account-x","amount":100.00}],
    "credits":[{"account_id":"account-y","amount":100.00}]
  }'
```

## Key Design Decisions

1. **Modulo Hashing**: Simplified from consistent hashing for Layer 2, documented as a simplification
2. **Separate Databases**: Each shard has its own PostgreSQL database for hard isolation
3. **Explicit Rejection**: Cross-shard operations are rejected with clear error messages
4. **Transparent Proxying**: Gateway acts as a transparent proxy, preserving all request/response semantics
5. **Environment Configuration**: Shard topology configured via environment variable for flexibility

## Demo Verification

The Layer 2 demo requirements are met:

✅ **Accounts on different shards**: Accounts are deterministically routed to shards based on account ID hash

✅ **Single-shard transfers work transparently**: Gateway routes single-shard operations to the correct shard without client awareness

✅ **Cross-shard transfer cleanly rejected**: Cross-shard operations return explicit error: "cross-shard operation not supported in Layer 2 - use saga orchestrator for cross-shard transfers"

## Next Steps

Layer 2 is complete. The boundary for cross-shard operations is now explicitly defined and enforced. Proceed to:

- **Layer 3**: Implement saga orchestration to remove the cross-shard boundary
- **Layer 4**: Add failure injection and observability
