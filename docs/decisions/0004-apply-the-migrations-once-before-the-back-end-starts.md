# 0004 – Apply the migrations once, before the back end starts

- **Status:** Accepted
- **Date:** 2026-12-02
- **Defended by:** Noah
- **Linear:** ARE-145

## Context

Every feature that stores something adds tables, so the schema must be created and updated the same way under Docker Compose, in the CI and under Kubernetes (`SYS-K8S`). `docs/technology/persistence.md` chose PostgreSQL, GORM and Atlas; it left open who runs Atlas and when.

Three facts force the answer:

- **Compose starts everything at once.** The database is not ready when the API starts.
- **The API has several replicas under Kubernetes** (`SYS-K8S`), and the worker can be scaled (`docker compose up -d --scale worker=3`): none of them may depend on being the only one to start.
- **The subject asks for a product "reproducibly buildable and runnable with Docker Compose"**: after `docker compose up`, no manual step.

A server that serves on a half-migrated schema fails in ways nobody can trace, so a failed migration must stop the start-up.

## Why this deserved a record

It decides when the schema changes and which process may change it, for every feature that stores data, under Compose, in the CI and under Kubernetes. A wrong answer leaves a server running on a half-migrated schema, and reversing it changes how every back-end process starts. Every member who adds a table follows it.

## Options considered

### Option A – A one-shot `migrate` service, and a check at start-up

A container runs `atlas migrate apply` and exits; the API and the worker start only when it succeeded. Each of them also checks, when it starts, that the database holds every migration it was built for, and refuses to start otherwise. It never migrates.

- Pros: one migration run whatever the number of replicas; a failed migration stops the start-up (observed, see below); no migration tool in the images that serve requests.
- Cons: `go run ./cmd/api` alone does not migrate (outside Compose, the migrations are applied by hand, see `HOWTOCONTRIBUTE.md`); one more image to build.

### Option B – Every back-end process migrates when it starts

- Using the Atlas Go packages: in `ariga.io/atlas` v1.4.0, `sql/migrate/migrate.go` never calls `Lock`, and no non-test Go file of the module mentions the table `atlas_schema_revisions`, which the `Executor` needs a `RevisionReadWriter` to read and write: the lock and that writer would be our own code, on the most dangerous path of the product (read in the source of the tag with `grep`, not run).
- Calling the Atlas command from each process: possible, since two commands started together run the migration once (observed, see below), but every image that serves requests then carries the migration tool, and every replica runs it.

### Option C – A command run by hand

Fails the subject's "no manual step after `docker compose up`".

## Decision

Option A. `docker compose up` runs `migrate` once; `api` and `worker` wait for it (`depends_on` with `service_completed_successfully`) and, once started, check the database with `database.OpenMigrated`. Atlas is built from its source at the tag v1.4.0 inside `back/Dockerfile`, because the official download links only offer "latest" (`docs/technology/persistence.md`).

## Consequences

- **Easier:** a new feature adds a `.sql` file and refreshes `atlas.sum`; nothing else changes (`HOWTOCONTRIBUTE.md`, "Adding a database migration").
- **Harder:** the code that serves requests never creates or changes a table. A migration is applied only by the `migrate` service, so an environment without Compose needs an equivalent (a Kubernetes Job, not yet written, planned with `SYS-K8S`).
- **A database that is ahead is accepted.** During a rolling update, replicas still on the previous build keep working on a schema the new build already migrated. A migration must therefore stay compatible with the previous build's code for one release: add a column before the code uses it, never drop one the previous build still reads.
- **The check runs once, at start-up.** It does not notice a schema changed while the server runs. The `scheduler` opens the database with the same check as the worker (`database.OpenMigrated`) since it queues the polls.
- **Must be respected:** no `AutoMigrate` (`docs/technology/persistence.md`); a migration file that was merged is never edited (a database that applied it does not run it again; Atlas only refuses a file edited without refreshing `atlas.sum`); two branches that add a migration each conflict on `atlas.sum`, and the merge refreshes it with `atlas migrate hash`.

## How to observe it

Run on 2026-12-02 on this branch. Setup: `cp .env.example .env`, set `TOKEN_ENCRYPTION_KEY` in it (since [ADR 0010](0010-encrypt-the-tokens-of-the-connected-services.md)), then `docker compose up --build -d --wait` (the commands below are run from the root of the repository, with the stack of that command).

| Claim | Command | Expected result |
|---|---|---|
| `migrate` runs once and exits, the back end starts after it | `docker compose ps -a` | `migrate` `Exited (0)`; `api` `Up … (healthy)`; `worker` `Up` |
| With no migration file, only Atlas's bookkeeping is created | `docker compose exec db psql -U area -d area -c '\dt atlas_schema_revisions.*'` | one table, `atlas_schema_revisions.atlas_schema_revisions` |
| A migration is applied by `docker compose up --build` | add a file as in `HOWTOCONTRIBUTE.md`, then `docker compose up -d --build --wait` | `migrate` logs `-- ok`, and `select version, applied, total from atlas_schema_revisions.atlas_schema_revisions` shows `applied = total` |
| Run again, nothing is applied twice | `docker compose up -d --build --wait`, then `docker compose logs migrate` | `No migration files to execute` |
| A failed migration stops the start-up | put `CREATE TABLE half_done (id int);` then `INSERT INTO nope VALUES (1);` in a migration, refresh `atlas.sum`, `docker compose up -d --build` | exit status 1; `migrate` `Exited (1)`; `api` and `worker` stay `Created`; `half_done` does not exist |
| A new `.sql` file whose `atlas.sum` was not refreshed is refused | add the file without `atlas migrate hash`, `docker compose up -d --build` | `migrate` `Exited (1)` with `Error: checksum mismatch`; `api` and `worker` stay `Created` |
| The back end refuses a database that was never migrated | `docker compose up -d --wait db`, then `docker compose run --rm --no-deps api` | `ERROR database err="the database has no migration history: apply the migrations first (docker compose up migrate)"`, exit status 1 |
| Two migrations started together run once | two `docker run --rm --network <net> -e DATABASE_URL=… area-migrate` at the same time, with a migration that sleeps 5 s | both exit 0; one logs `-- ok (5.0…s)`, the other `No migration files to execute`; the table holds one row |
| The check refuses a missing or half-applied migration, and accepts a database that is ahead | `TEST_DATABASE_URL=postgres://… go test ./internal/database/` from `back/` | `TestCheckSchemaNamesOnlyTheMissingMigrations`, `TestCheckSchemaRefusesAMigrationThatStoppedHalfway` and `TestCheckSchemaAcceptsADatabaseThatIsAhead` pass |
| The API and the worker start only on a migrated database | `TEST_DATABASE_URL=postgres://… go test ./cmd/...` from `back/` | `TestAPIRefusesADatabaseThatWasNeverMigrated` and `TestWorkerRefusesADatabaseThatWasNeverMigrated` pass |

The tests that need a database create one of their own next to the one named by `TEST_DATABASE_URL` (the user needs the `CREATEDB` right) and drop it afterwards; without the variable they are skipped. The CI sets it, with a PostgreSQL service.

## Revisions

- 2026-12-02 – First version.
- 2026-12-09 – Added why it deserved a record, and its Linear issue; no change to the decision.
