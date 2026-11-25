# 0002 – Choose the persistence layer

- **Status:** Proposed
- **Date:** 2026-11-25
- **Defended by:** Ewan
- **Linear:** ARE-XX

## Context

Workflows, delegated OAuth2 credentials, users/local auth and job/dedup state (`ENG-ASYNC`) are read and written by every back-end process — API, worker, scheduler, and per-service microservices if `0001-choose-the-back-end-architecture.md` lands on option B. Each of these may run on its own node (Docker Compose today, Kubernetes for `SYS-K8S`), so the database is always reached over the network, never through a shared local socket, and `SYS-K8S` requires the API to keep no state in memory — correctness depends entirely on the database.

## Options considered

### Option A – PostgreSQL (`postgres:16-alpine`)

Pros:

- Remote auth enforced by default (wrong password → `28P01`, no code needed to turn this on).
- Fastest relational candidate measured: 3.18 ms mean latency, 2 041 ops/sec under 50 concurrent workers, 0 lost updates on a hot row, all on unmodified defaults.
- JSONB stores the workflow's variable node graph without a second data model, and still gets real query operators (`->>`, GIN indexes) on it.
- `pgx`/`database/sql` is the Go ecosystem the team already meets elsewhere; most documented and most widely known option.

Cons:

- Single writer: one Postgres instance is a scaling ceiling and a single point of failure until it is replicated or pooled — nothing in this PoC exercises that path.
- Horizontal multi-node scaling is not built in; it is bolted on (read replicas, an external pooler/sharding layer) rather than native.

### Option B – MySQL / MariaDB (`mysql:8.4`)

Pros:

- Remote auth enforced by default (wrong password → `1045 Access denied`), same safety baseline as Postgres.
- 0 lost updates on the hot-row concurrency check — correctness is equal to the other three.
- Very common, well documented, easy to find help for.

Cons:

- Clearly the slowest relational candidate measured on defaults: 4.88 ms mean latency, only 714 ops/sec under the same 50-worker load that gave Postgres 2 041 — about a third of Postgres's throughput. This PoC did not isolate why (durability settings `innodb_flush_log_at_trx_commit`/`sync_binlog` are the likely cause, untuned); the gap is real on defaults, whatever its cause.
- Weaker JSON query operators than Postgres for the node-graph-in-a-column approach both would need.
- No clear advantage over Postgres surfaced in this PoC to offset the throughput gap.

### Option C – MongoDB (`mongo:7`)

Pros:

- Remote auth enforced by default (wrong password → SCRAM `AuthenticationFailed`).
- By far the fastest numbers measured: 0.59 ms mean latency, 44 078 ops/sec, 0 lost updates.
- Document model matches the workflow's own shape (a node graph is naturally nested) with no JSON-in-a-column workaround.
- Built-in replica sets for multi-node operation.

Cons:

- **The speed numbers above are not comparable to the other two as measured**: they were taken at MongoDB's default write concern (`w:1`, no journal wait), which acknowledges a write before it is fsynced, unlike the relational engines' default synchronous commit. A durability-matched rerun (`w:"majority", j:true`) is needed before this candidate can be judged on speed at all.
- Delegated OAuth2 credentials and job/dedup state want transactional, schema-checked guarantees that a document store gives up by design; multi-document transactions exist in Mongo but are not its default mode of use.
- A replica set (needed for the multi-node pro above) changes the connection string/topology the client talks to, unlike the other three.

## Decision

PostgreSQL will be chosen.

## Consequences

It will help the remote access and performance. Will be difficult to scale we face high trafic
