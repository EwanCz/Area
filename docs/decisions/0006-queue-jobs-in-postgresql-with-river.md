# 0006 – Queue the jobs in PostgreSQL with River

- **Status:** Proposed
- **Date:** 2026-12-07
- **Defended by:** Noah
- **Linear:** ARE-14

## Context

ENG-ASYNC asks that pending workflow runs live in an existing, durable job queue, not in the memory of the server, and that the choice be justified. ADR 0001 put a queue between the API and the worker and left its choice open. ADR 0003 adds one constraint: an event and its `process-event` job are never written apart, and uniqueness lives in PostgreSQL, never in the queue.

The criteria: a queued job survives a restart of the queue server, a job is not lost when a worker dies while running it, the operational cost, the support in Go, the visibility of the queue, and a queue that is authenticated and not exposed outside the Compose network.

## Options considered

The three were run on the same scenarios. The results are in [Job queue](../technology/backend.md#job-queue) and are not copied here.

### Option A – River, jobs in PostgreSQL

- Pros: the event and its job are committed in one transaction; no new service; the jobs are rows that SQL can count.
- Cons: the jobs share the resources of the application's database (effect under load not measured); with the default settings, a job whose worker was killed waits 1 hour before it runs again.

### Option B – Asynq, jobs in Redis

- Pros: little code to start; a killed job ran again without any setting.
- Cons: ADR 0003 then requires an `outbox` table and a relay; one more service to secure, persist and monitor; the default configuration lost every queued job when Redis was killed.

### Option C – RabbitMQ

- Pros: a killed job ran again about 1 s after the restart of the worker.
- Cons: the same outbox and relay; one more service; timeouts and retries are ours to write; the default image accepted `guest`/`guest` from another container.

## Decision

**River.** It is the only option of the three that writes the event and its job together without an outbox, and it adds no service to run.

- **Enqueueing:** the API inserts the event and the job in one GORM transaction, with the `riverdatabasesql` driver. The worker consumes with `riverpgxv5`.
- **Docker Compose:** the queue is the existing `db` service. It gets no service, volume or credential of its own.
- **Tables:** River's SQL (`river migrate-get`, v0.51.2) is in `back/migrations/` and applied by the `migrate` service, as every other table (ADR 0004). River's own migrator is not run, so the schema keeps one history, and its version 001, which creates that migrator's table, is left out. The SQL is split in two files before River's version 005: PostgreSQL refuses to use the enum value `pending` in the transaction that added it, and Atlas runs each file in one.
- **A killed job:** the worker sets the job timeout (`JobTimeout`) to 5 min and `RescueStuckJobsAfter` to 6 min, read from `WORKER_JOB_TIMEOUT` and `WORKER_RESCUE_AFTER`; it refuses to start when the second is not longer than the first, so a job is never taken back while its attempt can still run. 5 min bounds a whole run, each third-party call being bounded by the shared HTTP client (5 s to connect and 15 s for the whole call by default, `HTTP_CONNECT_TIMEOUT` and `HTTP_REQUEST_TIMEOUT`); 6 min is the next round value. A run killed in the middle resumes after its recorded steps ([ADR 0003](0003-store-each-event-once-and-run-each-reaction-once.md)).

## Consequences

Easier:

- No relay to write, and no event left without its job.
- Backing up the database also backs up the pending jobs.
- The length of the queue is a query on `river_job`.
- A queue that cannot be reached is a database that cannot be reached: a run and its `run-workflow` job are written in one transaction, like an event and its `process-event` job, so a failure writes neither. No run is left `queued` without its job, so none needs queueing again at start-up (`TestCreateWritesNeitherTheRunNorTheJobAlone`).

Harder:

- Upgrading River can bring new migrations, which we must add to `back/migrations/` ourselves, one file per River version when it adds an enum value.
- A load on the queue is a load on the database of the API: each worker opens up to `max(WORKER_CONCURRENCY, 10) + 11` connections, so `WORKER_CONCURRENCY` is bounded at 32 ([in the worker](../architecture/workflow-model.md#in-the-worker)).
- River keeps its periodic schedule in memory and starts it over when the leader changes, so the list of due polls must be read from the database.

Still open:

- ADR 0001 says the queue choice decides whether the scheduler stays its own process or runs inside the worker. River elects one leader for periodic jobs, which allows the second; this record does not decide it yet.

## How to observe it

| Claim | How | Expected result |
|---|---|---|
| The database that will hold the jobs publishes no port and keeps its data in a volume | `TOKEN_ENCRYPTION_KEY=x docker compose --env-file .env.example config --format json \| jq -c '.services.db \| {ports, volumes: [.volumes[].source]}'` | `{"ports":null,"volumes":["db-data"]}` |
| `migrate` creates River's tables | `cp .env.example .env`, set `TOKEN_ENCRYPTION_KEY` in it, `docker compose up -d --build --wait`, then `docker compose exec db psql -U area -d area -c '\dt river*'` | `river_job`, `river_leader`, `river_notification`, `river_queue` |
| Run again, nothing is applied twice | `docker compose up migrate` | `No migration files to execute` |
| A job whose consumer is killed during it is run again by the next consumer, on our migrations | from `back/`, `TEST_DATABASE_URL=postgres://… go test -count=1 -v ./internal/queue/` (a PostgreSQL user with the `CREATEDB` right) | `TestAJobWhoseConsumerWasKilledIsRunByTheNextOne` passes, in about 20 s |
| The worker killed after the first reaction of a run: the run resumes and ends `succeeded`, the first reaction called once | from `back/`, `TEST_DATABASE_URL=postgres://… go test -count=1 -v -run Killed ./cmd/worker/` | `TestARunKilledAfterItsFirstReactionResumesWithoutCallingItAgain` passes, in about 20 s (short rescue values in the test) |
| A rescue delay not longer than the job timeout is refused | `WORKER_RESCUE_AFTER=5m go run ./cmd/worker` (from `back/`) | exit status 1, `WORKER_RESCUE_AFTER (5m0s) must be longer than WORKER_JOB_TIMEOUT (5m0s)` |

The CI runs it against a PostgreSQL service. The API queues a `process-event` job for each new event (`TestSaveStoresTheEventAndQueuesItsJob`); the worker takes the `process-event` jobs (`TestTheWorkerTurnsAStoredEventIntoASucceededRun`) and the `run-workflow` jobs (`TestTheWorkerExecutesAQueuedRunUntilItSucceeds`, `back/cmd/worker/`), and leaves the kinds it does not handle `available` (`TestAJobOfAnotherKindWaitsForItsWorker`).

## Revisions

- 2026-12-07 – First version.
- 2026-12-10 – A run and its job are written in one transaction: a queue that cannot be reached leaves no run behind, so nothing is queued again at start-up.
- 2026-12-14 – The worker consumes with `riverpgxv5`, fetches only the kinds it handles (`FetchOnlyKnownKinds`) and gives the jobs in flight 10 s on stop (`SoftStopTimeout`). `RescueStuckJobsAfter` and the job timeout are still not chosen.
- 2026-12-14 – Chosen: `JobTimeout` 5 min, `RescueStuckJobsAfter` 6 min, both from the environment. A job cut by the stop is left to River's retry instead of being recorded failed.
- 2026-12-14 – Every third-party call is bounded by one shared HTTP client, 5 s to connect and 15 s per call by default, from the environment, instead of 30 s for the nodes and a limit per node ([calls to third parties](../architecture/overview.md#calls-to-third-parties)).
