# SettleMesh

**A horizontally-sharded, saga-orchestrated ledger and settlement engine — built incrementally, in Go, targeting exactly-once payment processing under concurrent, distributed execution.**

SettleMesh is not a payments API clone. It's a distributed-systems project that happens to use payments as its correctness workload — in the same way CacheMesh uses LLM KV caches as its flagship workload while staying domain-agnostic underneath. The hard problem here isn't "call Stripe's API"; it's **maintaining strict financial correctness (no double-spends, no lost writes, no partial commits) across a ledger that's sharded for scale, under node failure, network partition, and concurrent writers.**

Where a single-node double-entry ledger is a solved, well-trodden problem, SettleMesh's differentiation is doing that correctly **across shards**: a saga orchestrator coordinates multi-step, multi-shard money movement (debit shard A, credit shard B) without two-phase-commit, using compensating transactions and idempotent step execution — the same pattern real payment platforms (Stripe, adyen-scale systems) use once a single Postgres instance can no longer hold the whole ledger.

---

## Architecture Philosophy

Most portfolio payment projects stop at "one Postgres instance, one ledger table, ACID transactions." That's necessary but not sufficient once volume forces you to shard — and sharding is exactly where the interesting distributed-systems problems appear, because you lose the single-instance ACID guarantee that made the ledger easy to reason about in the first place.

SettleMesh treats the ledger as a **partitioned, eventually-orchestrated system**, not a single consistent database:

- Each shard is internally strictly consistent (serializable transactions, invariant checks).
- Cross-shard operations are **never** assumed atomic — they're modeled explicitly as sagas with defined compensations.
- Every operation is idempotent by construction, not by best-effort deduplication.
- Failure is a first-class input: a saga step, a shard, or the orchestrator itself can crash mid-operation, and the system must recover into a correct state, not just "not crash."

This makes SettleMesh applicable beyond payments specifically:

| Concern | Payments instance | Generalizes to |
|---|---|---|
| Cross-partition atomicity | Debit A, credit B | Any sharded-database saga |
| Idempotent retries | Duplicate charge prevention | Any at-least-once message system |
| Compensating transactions | Refund on failed credit leg | Any multi-step distributed workflow |
| Exactly-once effects | One charge, one ledger entry | Any exactly-once delivery problem |

---

## Why Sharded Ledger + Saga Orchestration Is the Flagship Workload

Payments are a good stress-test for distributed correctness because the cost of getting it wrong is legible and unforgiving — a duplicate charge or a lost credit isn't a stale cache read, it's money that's provably wrong. That makes it a workload where you can't hand-wave "eventually consistent" and call it done.

Sharding the ledger specifically forces you to confront:

- **No cross-shard transactions** — you don't get to `BEGIN; UPDATE shard_a; UPDATE shard_b; COMMIT;`
- **Partial failure mid-transfer** — the debit succeeds, the credit fails; the system must reach a correct end state either way
- **Concurrent access to the same account** — races between two sagas touching the same shard
- **Retry safety** — a network timeout doesn't tell you whether the operation actually applied

These are the same problems that show up in any sharded, coordinated system — the payments framing just makes the correctness bar impossible to fudge.

---

## Relationship to Other Projects

SettleMesh is deliberately scoped as a peer project to **[PrefixRoute](#)** (cache-aware LLM inference router) and **[CacheMesh](#)** (distributed content-addressed block store), not a continuation of either:

| Project | Domain | Core distributed-systems problem |
|---|---|---|
| PrefixRoute | LLM inference | Load-aware routing under real-time queue state |
| CacheMesh | AI-native memory | Replicated placement & migration of mutable state |
| SettleMesh | Payments/fintech | Cross-shard atomicity & exactly-once semantics via sagas |

All three share a methodology — Raft/consensus-adjacent correctness thinking, failure injection as a first-class benchmark, Prometheus/Grafana observability — applied to a different failure domain each time. That consistency is the point: it reads as one engineer's approach to distributed correctness, not three unrelated repos.

---

## Design Principles

- **Shard-local ACID, cross-shard saga** — never pretend a distributed transaction is atomic when it isn't
- **Idempotency by construction** — every mutating operation carries a caller-supplied idempotency key, checked before any side effect
- **Compensation, not rollback** — cross-shard failures are undone via explicit compensating actions, because there is no distributed rollback
- **Exactly-once effects, at-least-once delivery** — assume the network will duplicate or drop messages; make correctness independent of that
- **Observable state machines** — every saga's state transitions are logged and exported as metrics, not just its final outcome
- **Failure-first design** — the benchmark that matters is "what happens when a shard dies mid-saga," not steady-state throughput alone

---

## Layered Build Order

Rough rule, same as CacheMesh: **get correctness on one shard before you get correctness across shards, and get correctness across shards before you get performance.**

### Layer 0 — Project Skeleton (Day 1–2)

Goal: a Go workspace and local multi-shard topology you can stand up in one command.

- Modules: `ledger` (shard-local double-entry engine), `saga` (orchestrator), `gateway` (API entrypoint), `cli`.
- `scripts/cluster.sh` to launch N shard processes + 1 orchestrator locally, each its own Postgres schema (or separate local Postgres instances if you want harder isolation).
- Local Postgres via a lightweight setup — avoid Docker-heavy footprints for the same reasons as CacheMesh if you're resource-constrained.

**Demo:** all shard processes boot, orchestrator can `ping` each one, CLI reports cluster topology.

### Layer 1 — Single-Shard Double-Entry Ledger (Week 1)

Goal: one shard is a correct, durable ledger on its own — this is your vertical slice.

- Double-entry accounting model: every operation writes a balanced pair of entries (debit + credit), enforced by an invariant check inside the transaction.
- Serializable Postgres transactions with optimistic locking (version column) to prevent lost updates under concurrent writers to the same account.
- Idempotency table: `(idempotency_key) -> result`, checked-and-inserted atomically with the ledger write so a retried request returns the original result instead of double-applying.
- API: `create_account`, `post_entry(idempotency_key, debits, credits)`, `get_balance`, `get_ledger(account_id)`.
- Concurrency test: fire N concurrent transfers against the same two accounts, verify final balances are exactly correct with no lost updates and no torn reads.

**Demo:** a load test hammering one shard with concurrent, sometimes-duplicated requests, showing zero double-applies and zero lost updates.

**Checkpoint:** a correct single-shard ledger is already a legitimate, demoable project. Everything past this point is what makes it distributed.

### Layer 2 — Sharding & Routing (Week 2)

Goal: multiple ledger shards, with accounts deterministically routed to a shard.

- Consistent hashing (or simple modulo, documented as a simplification) on `account_id` to pick a shard.
- Gateway service that routes single-shard operations directly to the owning shard — this proves the topology works before saga complexity is added.
- Explicitly **reject** cross-shard operations at this layer with a clear error — this boundary is what Layer 3 exists to remove.

**Demo:** accounts on different shards, single-shard transfers work transparently through the gateway; a cross-shard transfer attempt is cleanly rejected with an explicit "needs orchestration" error.

### Layer 3 — Saga Orchestration (Weeks 3–5, the core of the project)

Goal: correct cross-shard transfers via an explicit saga state machine — this is the heart of "SettleMesh."

- **Saga definition:** a transfer is `[debit(shard_a), credit(shard_b)]` with a compensation for each step (`credit` compensates a `debit`, and vice versa).
- **Orchestrator, not choreography:** a central orchestrator owns saga state and drives each step — easier to reason about and observe than event-choreographed sagas, and the more defensible choice for a portfolio project since you can show the state machine directly.
- **Persisted saga log:** every saga's current step and status is durably recorded (its own Postgres table or embedded store) so the orchestrator can resume in-flight sagas after a crash — this is your "exactly-once effects despite at-least-once delivery" guarantee.
- Milestones, each independently demoable:
  1. **Happy path** — debit succeeds, credit succeeds, saga marked complete.
  2. **Compensated failure** — credit leg fails (simulate a rejected account), orchestrator issues a compensating credit-back on shard A, saga marked compensated, balances end correct.
  3. **Orchestrator crash mid-saga** — kill the orchestrator between steps, restart it, verify it resumes from the persisted saga log and reaches a correct terminal state without double-applying the already-completed step.
  4. **Idempotent step execution** — replay a step's request (simulating a retried RPC) and verify the shard's own idempotency table (Layer 1) prevents it from applying twice.

**Demo:** a script that kills the orchestrator mid-transfer and shows the saga resuming to a correct terminal state — with a measured "recovery time" and confirmation that account balances are exactly right, not approximately right.

### Layer 4 — Failure Injection & Observability (Week 6)

Goal: make correctness-under-failure legible, not just true.

- Prometheus metrics: saga completion rate, compensation rate, saga duration, per-shard latency, idempotency hit rate (retries caught before double-applying).
- Failure-injection harness: randomly kill shard processes and the orchestrator during a concurrent-transfer load test.
- **Reconciliation job:** an independent process that recomputes every account's balance from its full entry history and diffs against the stored balance — this is your ground-truth correctness check, run after every failure-injection run.

**Demo:** a benchmark report — steady state vs. rolling failures — showing saga completion/compensation rates and, critically, a reconciliation pass showing **zero discrepancies** after chaos.

### Layer 5 — Optional Stretch Goals

Pick based on target roles:

- **Settlement batching:** periodic batch settlement runs (grouping entries into a settlement file/report), closer to how real payment processors reconcile with external rails.
- **Rate limiting & backpressure at the gateway**, mirroring PrefixRoute's admission-control work — ties this project back to your inference router's methodology.
- **Multi-region shard placement**, drawing on your AT&T PostgreSQL DR experience (RTO/RPO framing) — explicitly bridges professional experience into the portfolio project.
- **Dispute/refund as a second saga type**, to show the saga pattern generalizes beyond simple transfers rather than being a one-off.

---

## What "Done" Looks Like for a Portfolio Writeup

By the end of Layer 4, you should have a summary in the same style as your other projects:

> *Built a horizontally-sharded ledger and saga orchestration engine in Go, achieving exactly-once payment semantics via idempotent step execution and persisted saga state — validated via failure-injection benchmarks and continuous balance reconciliation showing zero discrepancies under orchestrator and shard failure.*

Fill in throughput/latency/recovery-time numbers once you have Layer 4's benchmark data — don't estimate them in advance, same rule as CacheMesh.
