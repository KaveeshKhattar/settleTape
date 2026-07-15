# SettleMesh

A horizontally-sharded, saga-orchestrated ledger and settlement engine built in Go.

## Layer 0 Implementation

Layer 0 provides the project skeleton with a local multi-shard topology that can be launched in one command.

### Components

- **ledger**: Shard-local double-entry engine (Layer 0: basic HTTP server with ping endpoint)
- **saga**: Saga orchestrator (Layer 0: basic HTTP server with ping and topology endpoints)
- **gateway**: API entrypoint (Layer 0: basic HTTP server with ping endpoint)
- **cli**: Command-line tool for cluster management

### Quick Start

1. **Start the cluster:**
   ```bash
   ./scripts/cluster.sh start
   ```

2. **Check cluster status:**
   ```bash
   ./scripts/cluster.sh status
   ```

3. **Ping the orchestrator:**
   ```bash
   cd cli
   ./cli ping
   ```

4. **View cluster topology:**
   ```bash
   cd cli
   ./cli topology
   ```

5. **Stop the cluster:**
   ```bash
   ./scripts/cluster.sh stop
   ```

### Configuration

Environment variables (optional):
- `NUM_SHARDS`: Number of ledger shards (default: 3)
- `LEDGER_PORT_BASE`: Base port for ledger shards (default: 8001)
- `ORCHESTRATOR_PORT`: Port for orchestrator (default: 9000)
- `GATEWAY_PORT`: Port for gateway (default: 8080)

Example:
```bash
NUM_SHARDS=5 ./scripts/cluster.sh start
```

### PostgreSQL Setup

For Layer 1 and beyond, you'll need PostgreSQL. Use the setup script:

```bash
./scripts/setup_postgres.sh
```

Or manually:
```bash
# Create database and user
createdb settlemesh
psql - postgres -c "CREATE USER settlemesh WITH PASSWORD 'settlemesh';"
psql - postgres -c "GRANT ALL PRIVILEGES ON DATABASE settlemesh TO settlemesh;"

# Initialize schema
psql -U settlemesh -d settlemesh -f scripts/init_db.sql
```

### Architecture

```
┌─────────────┐
│   Gateway   │ (8080)
└──────┬──────┘
       │
┌──────▼──────────┐
│  Orchestrator   │ (9000)
└──────┬──────────┘
       │
┌──────▼──────┬───────────┬───────────┐
│  ledger-0   │  ledger-1 │  ledger-2 │
│   (8001)    │   (8002)  │   (8003)  │
└─────────────┴───────────┴───────────┘
```

### Next Steps

- **Layer 1**: Implement single-shard double-entry ledger with idempotency
- **Layer 2**: Add sharding and routing
- **Layer 3**: Implement saga orchestration for cross-shard transfers
- **Layer 4**: Add failure injection and observability

See [SettleMesh-README.md](./SettleMesh-README.md) for the full project roadmap.
