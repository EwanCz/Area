# 0003 – Store each event once, then run each reaction once

- **Status:** Accepted
- **Date:** 2026-12-01
- **Defended by:** Esteban
- **Linear:** ARE-68

## Context

Every workflow starts from an event: a webhook a service sends (GitHub: a pull request is opened), or a poll that finds something new (Gmail: a new email matches a search). ADR 0001 fixed who handles it: the API verifies a webhook, stores the event, puts a job in the queue and answers; the worker runs the workflows. It left open how an event becomes runs, and how a reaction is protected against running twice.

The same occurrence can reach us more than once, and the product must not treat it as a new event each time:

- **A webhook can be delivered again.** GitHub "does not automatically redeliver failed deliveries", but a member or a script can redeliver one, and then "the `X-GitHub-Delivery` header will be the same as in the original delivery" ([GitHub, best practices](https://docs.github.com/en/webhooks/using-webhooks/best-practices-for-using-webhooks), [failed deliveries](https://docs.github.com/en/webhooks/using-webhooks/handling-failed-webhook-deliveries)).
- **A push notification can be duplicated or lost.** Gmail notifications go through Pub/Sub, where "a subscription might receive multiple copies of the same message" ([Pub/Sub, exactly-once delivery](https://docs.cloud.google.com/pubsub/docs/exactly-once-delivery)), and Gmail says "in rare situations, notifications might be delayed or dropped", so a poll of `history.list` must back them up ([Gmail, push notifications](https://developers.google.com/workspace/gmail/api/guides/push)). A push and a poll can then report the same email, and two polls can overlap.
- **A job can run twice.** A worker that crashes after a reaction ran but before the job was marked done gives the job back to the queue. Even a queue that inserts a unique job only once "can't guarantee that it will be worked exactly once" ([River, unique jobs](https://riverqueue.com/docs/unique-jobs)). Asynq, a Redis queue, promises "at least one execution" of a task, and calls its own unique-task option "best-effort uniqueness": "it's possible to enqueue a duplicate task if the lock has expired before the task gets processed" ([Asynq](https://github.com/hibiken/asynq), [unique tasks](https://github.com/hibiken/asynq/wiki/Unique-Tasks)).

The webhook handler must also stay short: GitHub asks for "a 2XX response within 10 seconds".

The job queue is not chosen yet (its own record). The candidates are River, a Go queue that keeps its jobs in PostgreSQL, and a queue on Redis such as Asynq. This record holds with either; the Decision says what changes between them.

## Why this deserved a record

The answer shapes three tables, two job types and what every connector must do for its reactions, and it is hard to change once events and runs exist in production. Every member meets it: the API member writes the webhook routes, the worker member the jobs, each connector owner the reactions. And a duplicate reaction is what the user sees first: two Discord messages for one email.

## Options considered

Three questions, each with its options.

### Question 1 – Who turns an event into runs

**Option 1A – The API enqueues one job per matching workflow.** The webhook handler finds every enabled workflow whose trigger matches, and enqueues one run job for each.

- Pros: one job type; a run starts with no intermediate step.
- Cons: the handler reads workflows and evaluates triggers inside the request, the part GitHub limits to 10 seconds; with many matching workflows, the request grows with them. The same matching code must also run in the worker for polls, so it lives in two processes.

**Option 1B – The API stores the event and enqueues one job; the worker fans it out.** The handler stores the event and enqueues one `process-event` job. The worker finds the matching workflows, creates one run per workflow, and enqueues one `run-workflow` job per run.

- Pros: the handler does a fixed amount of work whatever the number of workflows; webhooks and polls end in the same `process-event` job, so matching lives in one place, the engine.
- Cons: one more job type and one more hop before a run starts.

### Question 2 – How a duplicate event is recognized

**Option 2A – The provider's id for the occurrence, under a unique constraint.** Each event carries an identity: the service subscription it came from and the provider's id (`pull_request.id` read in the signed body for a GitHub pull request, since the `X-GitHub-Delivery` header is not signed; the message id for a Gmail email). The events table refuses a second row with the same identity; the insert of a duplicate does nothing and no job is queued.

- Pros: the database enforces it, even with several API replicas receiving the same delivery at once; a redelivery carries the same body, so it is recognized.
- Cons: every trigger must name the provider id it uses, and a provider that gives none needs a rule of its own.

**Option 2B – A hash of the payload.** The identity is a hash of the event's body.

- Pros: works for any provider without knowing its ids.
- Cons: two real occurrences with the same content (the same email sent twice) collapse into one; a duplicate whose body differs by a field such as a timestamp or a delivery counter passes as new. For this project's services, the providers give ids, so the hash solves a problem we do not have and adds one.

**Option 2C – Nothing at the event level; idempotency keys on each reaction only.** Every event creates runs; only reactions refuse to repeat.

- Pros: one mechanism instead of two.
- Cons: a duplicate event still creates a run, evaluates the condition and appears twice in the run history the clients show; and it relies entirely on reactions, the layer with the weakest guarantee (question 3).

### Question 3 – How a reaction is not repeated when its job runs twice

**Option 3A – Retry the job and accept a repeated effect.** Simple, and wrong for this product: a crash after a Discord message was posted posts it again.

**Option 3B – One record per step, checked before the reaction and completed after.** Each run has one step row per node, unique on (run, node). The worker skips a step already marked done, and marks it done in the same transaction that records its output. Where a provider offers its own idempotency key, the connector passes one derived from the run and the node: Discord's create message takes a `nonce` with `enforce_nonce`, and then "if another message was created by the same author with the same nonce, that message will be returned and no new message will be created", checked "in the past few minutes" ([Discord, create message](https://docs.discord.com/developers/resources/message)). Stripe-style idempotency keys are the industry reference for this ([Stripe, idempotent requests](https://docs.stripe.com/api/idempotent_requests)).

- Pros: a step that finished is never repeated; for providers with a key, a step that ran but was not recorded is not repeated either, within the provider's window.
- Cons: one exact case stays open, see Consequences.

### Question 4 – How long events are kept

An event must be kept at least as long as a duplicate of it can arrive, and no longer than needed: its body can hold personal data (an email subject). The options are to keep events forever (simple, grows without limit, keeps personal data with no reason), or to delete them after a fixed period with a scheduled job.

## Evidence

The facts above come from the provider documentation read on 2026-12-01, linked where quoted. No code exists yet. The trial is the test planned for the hooks: deliver the same webhook twice, run two overlapping polls, and check that each occurrence starts each matching workflow once; then kill the worker during a run and check that no finished step runs again. A result that contradicts this record reopens it.

GitHub allows the redelivery of a delivery of the past 3 days ([redelivering webhooks](https://docs.github.com/en/webhooks/testing-and-troubleshooting-webhooks/redelivering-webhooks)). What the documentation read does not settle, to check when each connector is written: whether Gmail's send and GitHub's comment endpoints accept an idempotency key (none found).

## Decision

**1B, 2A, 3B**, and events kept **30 days** (**provisional**), deleted by a scheduled job.

- The API stores the event and enqueues one `process-event` job; the worker fans it out into runs. The webhook handler stays short and the matching lives only in the engine.
- An event is identified by its service, its subscription and the provider's occurrence id, under a unique constraint (for GitHub, the subscription is the App installation); a run is unique on (event, workflow), so a `process-event` job that runs twice creates no second run.
- A reaction runs only if its step is not marked done, and its connector passes the provider's idempotency key when one exists.
- The event and its `process-event` job must never be written apart: an event without its job is never processed, a job without its event fails. How depends on the queue:
  - **River** (jobs in PostgreSQL): the event and the job are inserted in one transaction. River allows it: "you can do so in a transaction with any other changes you're making" ([River, transactional enqueueing](https://riverqueue.com/docs/transactional-enqueueing)).
  - **A Redis queue** (Asynq or another): Redis cannot join a PostgreSQL transaction, so the job is first written to an `outbox` table in the same transaction as the event, and a relay moves it to Redis, then marks it sent (transactional outbox). A relay that crashes between the two sends the job again; this is harmless, since a `process-event` that runs twice creates no second run.
- Uniqueness lives in PostgreSQL, never in the queue: a queue's own unique-job option (Asynq's is best-effort, see Context) may be used to save work, never relied on.

30 days is longer than GitHub's 3-day redelivery window, and short enough for an event's personal data.

## Consequences

Easier:

- A duplicate delivery, a duplicate push or two overlapping polls end at the unique constraint: one row, one job, nothing for the engine to handle.
- The run history shows one run per occurrence and per workflow.
- Webhooks and polls share one path from the event onward.

Harder:

- One exact case stays open: a reaction whose provider has no idempotency key, if the worker crashes after the provider acted and before the step is marked done, runs again on retry. Exactly-once is not reachable with a third party that offers no key; this record narrows the window to that crash, it does not close it. It is stated as such in the docs and at the defense.
- Two job types and three tables (`events`, `runs`, `run_steps`) instead of one job; with a Redis queue, a fourth table (`outbox`) and its relay.
- Every trigger must declare which provider id identifies its occurrences.

What the team must now respect:

- The events table has a unique constraint on (service, subscription, provider occurrence id); a duplicate insert is not an error, and enqueues nothing.
- A webhook handler verifies, stores the event and enqueues `process-event`, then answers; it never matches workflows nor runs a reaction.
- A run is unique on (event, workflow); a step is unique on (run, node).
- A poll advances its cursor only in the transaction that stores the events it found. The cursor is a date ([decision 0011](0011-poll-with-a-scheduler-process-and-a-date-cursor.md)).
- A connector whose provider offers an idempotency key passes one derived from the run and the node; a connector whose provider offers none says so in its documentation.
- A scheduled job deletes events older than the retention period; a run keeps the trigger output it used, so the history stays readable after its event is gone.

## Revisions

- 2026-12-01 – First draft: questions 1 to 4, from the documentation of GitHub, Gmail, Pub/Sub, Discord, River and Stripe; proposed to the team.
- 2026-12-01 – Accepted by the team. The queue candidates are now River or a Redis queue: the Decision says how the event and its job are written together with each (one transaction, or an outbox), and that uniqueness never relies on the queue.
- 2026-12-07 – Written for the webhook route: the unique constraint also holds the service; the GitHub subscription is the App installation; the redelivery window is checked (3 days).
- 2026-12-13 – The table `run_steps` exists, its primary key on (run, node). `runs.Store.Finish` writes the steps when the run ends and keeps a step already recorded; marking each step done as it ends, and skipping it when a job runs again, waits for the worker. `TEST_DATABASE_URL=… go test -run TestFinishKeepsAStepAlreadyRecorded ./internal/runs/` (from `back/`) passes.
- 2026-12-14 – Built: the worker records each step in `run_steps` as soon as it ends, in a transaction of its own, and a job run again skips the steps recorded (a succeeded one publishes its keys again, so the condition keeps its branch). A recorded failed step is not called again: the run ends failed with its error, since the node may have acted before failing. A step whose record does not commit (database down after the node acted) is called again on retry, which widens the open case to "the provider acted, the record did not commit". No reaction on `main` has a provider idempotency key (GitHub comments, Gmail send). `TEST_DATABASE_URL=… go test -run Killed ./cmd/worker/` (from `back/`) passes.
- 2026-12-14 – Built: the retention. A periodic `purge-events` job of the worker deletes, in batches of 1000, the events received before `now - EVENT_RETENTION` (720 h, still **provisional**); the worker refuses a value under 72 h, longer than the 3 days GitHub redelivers. The runs stay with no event. The trial planned in the Context for two overlapping polls is covered for the event path by `TestOccurrencesReportedTwiceStartEachWorkflowOnce`; the two polls are two concurrent `SaveAll` calls, which a Gmail poll makes.
- 2026-12-15 – The GitHub trigger of an opened issue is added: its provider id is `issue:` followed by `issue.id`, read in the signed body. The identity holds no event type and GitHub numbers issues and pull requests apart, so an issue and a pull request of the same id would have been one event. `TEST_DATABASE_URL=… go test -run TestAPullRequestAndAnIssueOfTheSameIDAreTwoEvents ./cmd/api/internal/routes/webhooks/` (from `back/`) passes.
