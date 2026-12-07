# Persistence – technology selection

- **Status:** Decided
- **Date:** 2026-11-25
- **Authors / defended by:** Ewan
- **Linear:** ARE-XX

## Need

The persistence layer is shared by every back-end process (API, worker, scheduler, and — if `0001-choose-the-back-end-architecture.md` lands on option B — per-service microservices), each of which may run on its own node under Docker Compose or Kubernetes. It must hold:

- **Workflows**: a node graph (trigger → reactions → optional condition) with per-node keys and key-path references, read and written by both the API (editing) and the worker (execution).
- **Delegated OAuth2 credentials**: per-user, per-service tokens the worker reads when a hook fires, refreshed on expiry.
- **Users and local auth**, plus the mapping from OIDC identities to local accounts.
- **Job/run state and dedup markers**: so a hook that fires twice, or a worker that crashes mid-job, does not repeat a reaction's effect (`ENG-ASYNC`).

Because every reader/writer is a separate process, often on a separate node, the database is always accessed **remotely over the network**, never through a local socket — unlike a single-process desktop app. `SYS-K8S` additionally requires the API to keep no state in memory, so correctness depends on the database, not on process memory.

## Options considered

All three were pulled as Docker images and driven from a throwaway Go client over a dedicated bridge network, with the client itself running in a separate container (not on `localhost`) so every measurement below crossed a real TCP connection the way a worker on another node would.

| Option | Version tried | Why it is a candidate |
|---|---|---|
| PostgreSQL | `postgres:16-alpine` | Default relational choice; JSONB covers the variable per-node-type config without a separate schema per node type; mature Go driver (`pgx`). |
| MySQL / MariaDB | `mysql:8.4` | Common relational alternative; different default durability/locking story worth measuring against Postgres rather than assuming. |
| MongoDB | `mongo:7` | Document model matches the workflow's own shape (a node graph is naturally a nested document) without a JSON-in-a-column workaround. |

## Criteria

| Criterion | Why it matters here | How it was measured |
|---|---|---|
| Security | Every connection is remote; delegated OAuth2 tokens must never leak | attempted connection with a wrong password/role against each container from a separate "node" container |
| Remote access by default | API, worker, scheduler (and any per-service microservice) never share a socket with the database | ran the client from a container that only has the Docker bridge network in common with the database, no shared localhost |
| Speed (single-connection latency) | Workflow edits and single hook lookups are point operations, not batch | 300 sequential insert+update+select cycles, one connection, mean/p50/p95/p99 |
| Concurrency | Many workers and API replicas write at once; a hot row (e.g. a run counter) must not lose updates | 50 concurrent connections × 100 cycles each, plus a shared counter row every cycle, checked for lost updates |
| Fit with the requirements | Workflow node graph is variable-shaped; job/dedup state needs transactional guarantees | schema design attempted for each (relational tables + JSON column vs. native document) |
| Team knowledge and ecosystem | Five members, a few weeks, must be debugged live at the defense | Go driver maturity, documentation, how much had to be learned to write the PoC client |

## Comparison

Client ran in its own container on `area-db-bench_bench-net`, talking to each database by its container DNS name only (`postgres`, `mysql`, `mongo`) — the same topology as a worker on a different node. Source: `scratchpad/db-bench/main.go` (throwaway, not part of the repo), command logs below.

| Criterion | PostgreSQL | MySQL | MongoDB |
|---|---|---|---|
| Remote auth enforced by default image | ✅ wrong password → `28P01 password authentication failed` | ✅ wrong password → `1045 Access denied` | ✅ wrong password → `AuthenticationFailed` (SCRAM-SHA-256) |
| Sequential latency (insert+update+select cycle, n=300) | mean 3.18 ms, p95 3.93 ms, p99 4.40 ms | mean 4.88 ms, p95 6.77 ms, p99 10.57 ms | mean 0.59 ms, p95 1.19 ms, p99 1.64 ms |
| Concurrent throughput (50 workers × 100 cycles, 20 000 ops) | 2 041 ops/sec, 0 errors | 714 ops/sec, 0 errors | 44 078 ops/sec, 0 errors |
| Hot-row integrity under concurrency | 5000/5000, 0 lost updates | 5000/5000, 0 lost updates | 5000/5000, 0 lost updates |
| Schema fit for the workflow node graph | JSONB column; querying inside it needs `->>`/GIN indexes | TEXT/JSON column, weaker JSON query operators than Postgres | native nested document, no serialization step |
| Multi-node by construction | single node scales by adding read replicas or an external pooler | same | built-in replica sets, but a replica set changes the connection string/topology |

All three passed the hot-row integrity check: none of them silently lost a concurrent increment, so none is disqualified on correctness.

## Trade-offs

What the numbers above mean for each candidate, beyond the raw measurement:

- **PostgreSQL** — Pros: fastest relational candidate measured, with every criterion passed with no caveat; `pgx`/`database/sql` is the Go ecosystem the team already meets elsewhere; most documented, most widely known option. Cons: single writer — one instance is a scaling ceiling and a single point of failure until it is replicated or pooled, which this PoC does not exercise; horizontal multi-node scaling is bolted on (read replicas, an external pooler/sharding layer), not native.
- **MySQL / MariaDB** — Pros: same remote-auth safety baseline as Postgres, 0 lost updates, very common and easy to find help for. Cons: clearly the slowest relational candidate on defaults — about a third of Postgres's throughput, likely the untuned `innodb_flush_log_at_trx_commit`/`sync_binlog` defaults; weaker JSON query operators than Postgres for the node-graph-in-a-column approach both would need; no advantage surfaced in this PoC to offset the throughput gap.
- **MongoDB** — Pros: by far the fastest numbers measured, document model matches the workflow's own nested shape with no JSON-in-a-column workaround, built-in replica sets. Cons: the speed numbers are not comparable to the relational engines as measured (default write concern `w:1`, no journal wait, vs. their synchronous commit); delegated OAuth2 credentials and job/dedup state want transactional, schema-checked guarantees a document store gives up by design; a replica set (needed for the multi-node pro) changes the connection string/topology the client talks to, unlike the relational options.

## Practical evidence

- **PostgreSQL**: `postgres:16-alpine`, default config. `[postgres] sequential latency … mean=3.178867ms … / concurrency: … throughput=2041 ops/sec errors=0 / hot-row integrity: expected=5000 got=5000`. Wrong-password probe: `FATAL: password authentication failed for user "area" (SQLSTATE 28P01)`.
- **MySQL**: `mysql:8.4`, default config (`innodb_flush_log_at_trx_commit=1`, `sync_binlog=1` — i.e. durable-by-default). `[mysql] sequential latency … mean=4.879716ms … / concurrency: … throughput=714 ops/sec errors=0`. The ~3× lower throughput than Postgres under the same workload and hardware is consistent with per-commit fsync being on by default on both engines but costing more under MySQL's default InnoDB settings; this PoC did not isolate the exact cause, so take it as an observed difference under defaults, not a verdict on MySQL's ceiling — tuning `innodb_flush_log_at_trx_commit`/`sync_binlog` would very likely close part of the gap. Wrong-password probe: `Error 1045 (28000): Access denied for user 'area'@'172.19.0.6'`.
- **MongoDB**: `mongo:7`, default config, default write concern (`w:1`, no explicit journal wait). `[mongo] sequential latency … mean=587.455µs … / concurrency: … throughput=44078 ops/sec errors=0`. The large speed lead over the two relational engines is almost certainly this default write concern (acknowledges once applied to the in-memory/journal buffer, not once fsynced) rather than a fundamentally faster engine — it is not a fair comparison against the relational defaults' synchronous commit. A durability-matched rerun (`w:"majority", j:true`) would be needed before using these numbers to justify Mongo on raw speed. Wrong-password probe: `auth error: unable to authenticate using mechanism "SCRAM-SHA-256"`.

## Choice

**PostgreSQL will be chosen.** It is the only candidate that passed every criterion without a caveat attached — remote auth enforced out of the box, durable by default, enough throughput for a student-project workload (2 041 ops/sec on unmodified defaults, no tuning attempted), JSONB is enough to store the node graph without a second data model to maintain, and `pgx` plus `database/sql` is the Go ecosystem every member will meet again. MongoDB's numbers are not comparable until its write concern is matched to Postgres's durability.

**Consequences:**
It helps remote access and performance for the workload measured here. It will be difficult to scale if the product faces high traffic, since a single Postgres instance is a single point of failure and a scaling ceiling the `SYS-K8S` requirement will eventually push against (replicas can read, but there is one writer).
**What we give up:** we will live with the scaling ceiling by keeping the schema simple enough to lift into a managed/replicated Postgres later without an application rewrite.

## Database access from Go

- **Status:** Decided
- **Date:** 2026-12-02
- **Defended by:** Noah

The Go application server stores users, connected services, delegated OAuth2 credentials, workflows and runs in PostgreSQL. The team keeps an ORM so that:

- nobody writes raw SQL by hand for ordinary queries;
- the tables and their relations are readable in Go code (structs), not only in the database;
- queries are built through ORM functions with bound parameters, which closes the SQL injection door by default;
- the team goes faster than with raw SQL, at a comparable performance for its load (a workflow engine polling hooks, not a high-throughput system).

The main criterion is **readability by every member of the team**, including those who do not own the back end.

### Options considered

| Option | What it is | Why it is a candidate |
|---|---|---|
| GORM | Reflection-based ORM, models as tagged structs | Largest Go ORM community; no SQL for ordinary queries |
| Bun | Query builder close to SQL, with its own migration package | Lighter than GORM, less hidden behavior |
| `pgx` with hand-written SQL | The PostgreSQL driver, queries written as SQL strings | Native PostgreSQL features with nothing in between; the driver River uses |

### Choice

**GORM.**

- **Why:**
  - Models are plain Go structs with tags; relations (`HasMany`, `BelongsTo`) are declared on them, so the schema is readable in one place.
  - Queries are chained methods (`db.Where("owner_id = ?", id).Find(&workflows)`); values are always bound parameters.
  - Largest community of the Go ORMs: most examples, answers and tutorials, which helps members new to Go.
- **Why not the others:**
  - **Bun**: smaller community, and a query builder readable only to someone who already thinks in SQL, which goes against the main criterion.
  - **`pgx` alone**: considered and dropped on 2026-12-02; every member would have to write and read SQL strings, and rows would be scanned by hand.
- **Rules that come with it** (GORM's weak points are handled by rules, not by a heavier tool):
  - `AutoMigrate` is never called by the server: the schema comes only from the migrations of the next section, which keep a history.
  - A query is never built with string concatenation (`Where("… " + input)` reopens injection); code review refuses it.
  - `Updates` with a struct ignores zero values: use a map or `Select` when a field must be set to `0`, `""` or `false`.
  - `Debug()` is used in development to read the SQL of every non-trivial query.
- **Easier:** models in plain Go structs; no SQL for ordinary queries.
- **Harder:** the generated SQL must be checked on every non-trivial query; reflection makes it slower than hand-written SQL (not measured on our queries yet).
- **Not yet demonstrated:** that the event and its job (`docs/decisions/0003-store-each-event-once-and-run-each-reaction-once.md`) can be written in one transaction when GORM and the queue share a connection. A proof of concept is needed before the queue is chosen.

## Migration tool

- **Status:** Decided
- **Date:** 2026-12-02
- **Defended by:** Noah

Every feature adds its own migration (users, workflows, runs, events), and the schema must be the same under Docker Compose, in the CI and under Kubernetes (`SYS-K8S`).

### Options considered

| Option | What it is |
|---|---|
| golang-migrate | Numbered `up`/`down` SQL files, a CLI and a Go library |
| goose | Numbered SQL or Go migrations, a CLI and a Go library |
| Atlas | Versioned SQL migration files with a checksum file, plus a declarative mode that compares the database to a desired schema |

### Choice

**Atlas, in its versioned workflow**: migrations are SQL files written and reviewed by a human, kept in the repository.

- **Why:**
  - **The directory is checked as a whole.** Atlas keeps a checksum file (`atlas.sum`) of the migration directory: two members who each add a migration on their own branch produce a conflict on that file at merge, instead of two files with the same number that both apply. With five members adding tables in parallel, this is the case that breaks the other tools silently.
  - **A migration can be linted before it runs** against a throwaway PostgreSQL (`--dev-url`), which catches a destructive or locking change in the pull request, not in production.
  - **It stays plain SQL.** The first migration creates nothing but Atlas's own bookkeeping table (`atlas_schema_revisions`, created by the first `atlas migrate apply`); each later one is a `.sql` file nobody has to learn a DSL for.
  - **A failed migration stops everything**: Atlas applies a migration file in a transaction where PostgreSQL allows it and stops at the failing statement (see "Demonstrated"), so the start-up refuses to serve on a half-migrated schema: under Compose the back end does not start after a failed `migrate` ([ADR 0004](../decisions/0004-apply-the-migrations-once-before-the-back-end-starts.md)).
- **Why not the others:** `golang-migrate` and `goose` are simpler and also valid; neither has a checksum file that makes two parallel migrations collide at merge (not measured here, from their documentation only), which is the situation this team creates. They stay the fallback if Atlas's licence below blocks us.
- **Limits to check before relying on it:**
  - **Licence.** The default Atlas binaries and its Docker image `arigaio/atlas` are distributed under the Atlas MSA; only the Community Edition is Apache 2.0 ([Atlas, installation](https://atlasgo.io/docs), read on 2026-12-02). Nothing in the project may depend on a Pro-only feature.
  - **How the Community build is obtained.** The official download links only offer "latest" (`https://atlasbinaries.com/atlas/atlas-linux-amd64-latest`, with a `.sha256`), a build that changes without notice; the first binary tried on 2026-12-02 announced itself as `v1.3.1-ed994a7-canary`. No pinned download link is published on the pages read ([Getting started](https://atlasgo.io/getting-started), [Atlas v1.4](https://atlasgo.io/blog/2026/11/17/atlas-v1-4), 2026-12-02). So `back/Dockerfile` builds the command from the source at the release tag `v1.4.0` (published 2026-11-17, `prerelease=false`), and fails the build when the tag no longer points to commit `e933d0b70620e67e8e0972e47f2c03a1dc38d333`. The source file `cmd/atlas/main.go` carries an Apache 2.0 header; the `LICENSE` file of `cmd/atlas` was not found when read (404), so the licence of that folder rests on the headers of its files. The build prints `atlas community version - development`: the version number is not set by a plain `go build`. To change the version, change `ATLAS_VERSION` and `ATLAS_COMMIT` together.
  - **Where it runs.** Atlas is a command, not a library of the API: `go run ./cmd/api` does not apply migrations by itself. Decided: a one-shot `migrate` service that the API and the worker wait for, and a check at their start-up ([ADR 0004](../decisions/0004-apply-the-migrations-once-before-the-back-end-starts.md)). Under Kubernetes it must become a Job (`SYS-K8S`), not yet written.
  - **The start-up refusals** (database missing, schema not migrated) are demonstrated in [ADR 0004](../decisions/0004-apply-the-migrations-once-before-the-back-end-starts.md), "How to observe it".

### Demonstrated

Run on 2026-12-02 in a scratch directory, with `atlas migrate hash|apply|lint --dir file://migrations`, a `postgres:16-alpine` as `--url` and a second one as `--dev-url`:

| Case | Command result |
|---|---|
| Empty migration directory | `apply` prints `No migration files to execute`, exit 0, and creates only the schema `atlas_schema_revisions` with its table `atlas_schema_revisions` |
| One `CREATE TABLE t1` file | `apply` applies 1 migration; the revision table holds `20261202000001 \| 1 \| 1` |
| A file whose 2nd statement fails (`INSERT INTO nope`) | `apply` prints `relation "nope" does not exist (42P01)` and exits 1; the table created by its 1st statement does not exist afterwards; the version is not recorded |
| Database unreachable | `apply` prints `connection refused` and exits 1 |
| `ALTER TABLE t1 DROP COLUMN id` | `lint` reports `destructive changes detected … DS103` |
| Two branches each add a migration (different files) and are merged with git | `CONFLICT (content): Merge conflict in migrations/atlas.sum`; the resolution is `atlas migrate hash` again, then commit |
| A migration file edited after `migrate hash` | `apply` refuses: `checksum error … 20261202000001_t1.sql was edited` |

Reproduce: download the Community binary, start two PostgreSQL containers, put the files above in `migrations/`, run `atlas migrate hash --dir file://migrations`, then the commands of the table. These first runs used the `atlas-community-linux-amd64-latest` download (`v1.3.1-…-canary`).

Rerun on 2026-12-02 with the command built from the tag `v1.4.0` (`atlas community version - development`), built both on the host and in `golang:1.26-alpine` (Go 1.26.11) with `CGO_ENABLED=0`:

| Case | Command result |
|---|---|
| Empty directory | `atlas migrate hash` writes an `atlas.sum` of one line, `h1:47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU=`; `apply` exits 0 and creates only `atlas_schema_revisions.atlas_schema_revisions` |
| A file whose 2nd statement fails | `apply` exits 1 with `relation "nope" does not exist (42P01)`; the table created by the 1st statement does not exist |
| Database unreachable | `apply` exits 1 with `connection refused` |
| Two `apply` started together, the first migration sleeping 5 s | both exit 0; one applies in 5.0 s, the other prints `No migration files to execute`; the table has one row, and the revision table one line per version |
| Same, with two `area-migrate` containers of this repository (`docs/decisions/0004-…`, "How to observe it") | both exit 0; one applies (`-- ok (5.018…s)`), the other prints `No migration files to execute`; `20261202140000 3/3`, one row in the table |

`migrate lint` was run only with the downloaded binary, not with the one built from the tag.

## Revisions

- 2026-11-25 – First draft: three candidates benchmarked for speed, concurrency, and remote-access security over Docker; recommendation written.
- 2026-11-25 – Decision made (PostgreSQL) and fused with `docs/decisions/0005-choose-persistence.md`, which is removed; this document is now the single source for the persistence choice.
- 2026-12-01 – Database access from Go (GORM proposed, against Bun) moved here from `docs/decisions/0003-orm-decision.md`, which is removed: technology choices live in this folder, without a decision record.
- 2026-12-02 – Database access decided: GORM kept (the `pgx` option studied the same day is dropped). Migration tool decided: Atlas, versioned workflow; Community Edition verified (`apply`, `lint`, checksum); where it runs is still to decide.
- 2026-12-02 – Where Atlas runs decided: a one-shot `migrate` service and a check at start-up ([ADR 0004](../decisions/0004-apply-the-migrations-once-before-the-back-end-starts.md)). The Community command is built from the source at the tag `v1.4.0` instead of downloaded, because the official links only offer "latest". Concurrent `apply` and the failure cases rerun with that build.
