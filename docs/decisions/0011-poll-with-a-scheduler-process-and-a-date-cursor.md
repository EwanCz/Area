# 0011 – Poll the services that send no webhook from a scheduler process, with a date cursor

- **Status:** Proposed
- **Date:** 2026-12-15
- **Defended by:** Noah
- **Linear:** ARE-96

## Context

A service that sends no webhook to a server of ours (Gmail, whose push needs Google Cloud Pub/Sub) has to be asked at a regular interval what is new. [ADR 0003](0003-store-each-event-once-and-run-each-reaction-once.md) already says an event is stored once under the unique key (service, subscription, provider id) and that a poll advances its cursor only in the transaction that stores the events it found. It leaves open three things: who queues the polls, what one poll is the poll *of* and where its cursor lives, and what the cursor is.

Facts read in the code of `main` on 2026-12-15:

- `back/cmd/scheduler` existed and did nothing: [ADR 0001](0001-run-the-back-end-as-a-modular-monolith.md) plans it and `compose.yaml` already starts it.
- The queue is River on PostgreSQL ([ADR 0006](0006-queue-jobs-in-postgresql-with-river.md)). A River client that is never started only inserts jobs, which is what `queue.Inserter` is in the API.
- `workflow_watches` records, for an enabled workflow, `(service, subscription, resource)` as the connector reported them when the workflow was enabled ([persistence model](../architecture/persistence-model.md#workflow_watches)).

## Why this deserved a record

It gives the empty scheduler its first job, adds a table, and fixes the identity of what is polled: a wrong key would deduplicate the events of two workflows into one, or poll twice what one poll serves. It touches the scheduler, the worker, the workflow store and every connector that polls.

## Options considered

### Question 1 – Who puts the polls in the queue?

**Option 1A – The `scheduler` process, one instance.** A loop reads the keys to poll in the database and inserts one unique `poll` job per key; the worker takes the job.

- Pros: ADR 0001 already plans this process and Compose already starts it; no change to ADR 0001 or ADR 0006.
- Cons: while it is down, no poll is queued, and restarting it brings polling back.

**Option 1B – A periodic job of the worker's River client.** The elected leader enqueues periodic jobs.

- Pros: no single process whose loss stops polling.
- Cons: River keeps the periodic schedule in memory and starts it over at each change of leader, so the keys due must be read from the database anyway; `back/cmd/scheduler` goes away and ADR 0001 and ADR 0006 are revised for one feature.

### Question 2 – What does one poll watch, and where does its cursor live?

**Option 2A – One poll per key, the cursor in a table of its own.** The key is the `(service, subscription)` that `workflow_watches` records. Workflows that record the same key share one poll and one event. The cursor lives in `poll_cursors`, written in the transaction that stores the events.

- Pros: one call to the service serves every workflow with the same key; the table exists only for the polls.
- Cons: a table to add; the cursor and the workflows that justify it live in two tables, so a row must be created and deleted with the watches (see *Decision*).

**Option 2B – One poll per workflow, the cursor in `workflow_watches`.**

- Pros: no new table.
- Cons: two workflows with the same key call the service twice and store one occurrence as two events; the cursor shares a row that exists for another purpose.

### Question 3 – What is the cursor?

**Option 3A – A date**, the moment from which the next poll reads. The connector decides what it compares it with.

- Pros: every service can be asked "after this date"; no token that expires and needs a full synchronisation when it does.
- Cons: a date is not an exact position, so what stands near it can be read twice or missed unless the cursor is kept behind.

**Option 3B – An opaque position the service gives** (a history id, a page token).

- Pros: exact when the service offers it.
- Cons: not every service offers one, and one that expires needs its own recovery path. A connector that needs one can keep it in its own table; none does.

## Decision

**1A, 2A and 3A.**

- **The scheduler queues the polls.** It runs as its own process, one instance, and every `POLL_PERIOD` inserts one `poll` job per row of `poll_cursors`. A job still waiting, running or about to be retried for a key is not queued twice (`polls.Args.InsertOpts`), and a poll is tried once: when it fails, the next period queues it again, since a job the queue retried would block that one.
- **One poll per key.** Enabling a workflow whose trigger is a `node.Poller` records its key in `workflow_watches` and creates the row of `poll_cursors`, set to that moment, unless another workflow already watches the key: no occurrence older than the enabling starts the workflow. Disabling or deleting the last workflow that watches the key deletes the row. `polls.Track` and `polls.Release` do both under an advisory lock of the key.
- **The cursor is a date and only moves forward.** A poll reads what is newer than it. It moves, to the start of the poll less a margin (5 minutes, **provisional**), only when the poll read everything it found (`PollResult.Complete`), and in the transaction that stores the events and the jobs of `process-event`. A poll that fails, is cut by its budget or stops at a bound stores nothing it could not finish and moves nothing, so the next one reads the same window; the unique key of the events stores nothing twice.
- **The poll uses the token of the oldest enabled workflow of the key** whose owner can still be served. An owner whose connection is broken, or whose token now reaches another account (`node.ErrWatchChanged`), is passed over for the next (20 at most); when none can poll, nothing is stored and the cursor stays.
- **Provisional values:** `POLL_PERIOD` 60 seconds, at least 10 seconds (a key polled every 10 s costs a service whose quota is 6,000 units a minute per user 30 units a minute, Gmail's figure), the margin of 5 minutes, and the reading budget of one poll, 4 minutes (`pollBudget`).
- **What a poll found is a third party's text** and is never logged.

## Consequences

- A new occurrence is seen after at most `POLL_PERIOD` plus the wait in the queue plus the time of the poll. The scheduler is a single point: while it is down nothing is polled, and a restart is all it takes.
- The poll is a job like any other: its timeout, its capacity and its resume after a stop are those of ENG-ASYNC. The reading is bounded by 4 minutes (`pollBudget`), which is not derived from `WORKER_JOB_TIMEOUT` (5 minutes by default): under 4 minutes the job ends before the budget and nothing is saved. Keep `WORKER_JOB_TIMEOUT` above it.
- The margin makes one occurrence be read several times (5 minutes behind, one poll a minute); only the storing is deduplicated, not the call to the service, so a service that bills each reading pays for each.
- A poll that cannot complete never moves the cursor, so the window only grows: a key whose matches since the cursor exceed what one poll can read does not recover when the burst ends. The way out is to disable the last workflow that watches the key and enable it again, which starts a new cursor.
- Two users whose workflows record the same key share one poll, which runs with the token of the oldest owner that works; if another loses access and leaves the workflow enabled, the poll still stores the events that start it, unless the connector checks the owner again (`node.Rechecker`).
- **A cursor can outlive its last watcher (accepted).** `workflows.Store.Delete` reads the watches of a workflow without locking its row, then deletes it and releases the keys it read; an `Enable` or a `Replace` of the same workflow, which lock the row, can commit in between. The cascade then removes the new watch, only the old key is released, and the cursor of the new key stays: the scheduler queues a poll for it each period and the worker logs `no owner could poll`. Read in the code, not reproduced.
- **The events a poll stores are deleted after `EVENT_RETENTION`** (720 h, 30 days, **provisional**) by the `purge-events` job of the worker, as ADR 0003 decides ([retention of events](../architecture/workflow-model.md#retention-of-events)); the texts of a third party do not stay as long as the database does.

## How to observe it

From `back/`, with a database (`TEST_DATABASE_URL=…`): the claims, the commands and the tests are in [how a poll is queued and stored](../architecture/polling.md#observe-it).

## Revisions

- 2026-12-15 – Written with the code: the table `poll_cursors`, the `poll` job in the worker, the scheduler, and a minimum of 10 seconds for `POLL_PERIOD`. It carries the choices of the Gmail poll that are not about Gmail; what is about Gmail is in the decision of that connector.
