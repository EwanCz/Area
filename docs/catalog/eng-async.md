# ENG-ASYNC – Asynchronous execution

- **Owner:** Noah
- **Domain:** software engineering
- **Points:** 3
- **Milestone:** MVP

> "A slow partner must not hold the whole product hostage or lose work."

## Why we chose it

Every workflow starts from a third party (a webhook from GitHub, a poll of Gmail) and ends calling another one, so a slow or broken partner would block the server if runs happened inside the request. The architecture already depends on it: ADR 0001 splits the back end into an API, a worker and a scheduler around a job queue.

What we want to learn: how a durable job queue hands work between processes without losing it, why a job can run twice and what that means for reactions, how to bound every wait on a third party, and how to stop a worker cleanly. Nobody in the team had shipped Go before this project, and the worker is where its concurrency matters most.

## Acceptance criteria

Only the first is met. For a row not yet implemented, "How to observe it" is the planned demonstration.

| Acceptance criterion | How to observe it | Proof |
|---|---|---|
| Workflow execution continues outside the request that triggered it, which answers before the work is finished. | Met: a webhook is answered `200` once its event and job are stored, and nothing else runs in the request. A run is recorded `queued` with its `run-workflow` job, which holds the run id only, and nothing of it is executed in the request; clients follow its status, and once it ends the steps it executed, with `GET /api/workflows/{id}/runs` and `GET /api/runs/{id}`, and see the newest run of each workflow as its `lastRun` (`TestAnEndedRunShowsTheStepsItExecuted`, `TestEveryRouteShowsTheNewestRunOfAWorkflow`). The `worker` service takes each `run-workflow` job and executes its run until it ends `succeeded` or `failed` (`TestTheWorkerExecutesAQueuedRunUntilItSucceeds`; [in the worker](../architecture/workflow-model.md#in-the-worker)). The worker turns each stored event into a queued run of every enabled workflow that watches it and whose owner still sees it ([in the worker](../architecture/workflow-model.md#in-the-worker)) (`TestTheWorkerTurnsAStoredEventIntoASucceededRun`). With the stack running, a signed delivery of the GitHub fixture to a watched repository answers `200`, and the worker takes its `process-event` job afterwards: `docker compose exec db psql -U area -d area -c 'select kind, state from river_job'` shows it, `retryable` while the owner has no GitHub connection to check their access with (steps in [GitHub webhooks](../architecture/github-webhooks.md#the-trigger-of-an-opened-pull-request)). A run from a pull request on a real GitHub App is not tried yet. No route lets a client start a run by hand. | `TestADeliveryReceivedTwiceIsStoredAndQueuedOnce`, `TestCreateRecordsAQueuedRunAndQueuesItsJobWithoutExecutingIt`, `TestTheWorkerTurnsAStoredEventIntoASucceededRun`, `TestTheWorkerExecutesAQueuedRunUntilItSucceeds`, [overview](../architecture/overview.md#receiving-a-webhook), [`runs`](../architecture/persistence-model.md#runs) |
| An existing broker or job queue carries pending work, and the choice is justified. | Partly: River keeps the jobs in the `db` service, and `docker compose exec db psql -U area -d area -c 'select kind, state from river_job'` shows them. A job is written in the transaction of the row it is about, so a queue that cannot be reached leaves no run behind and no run needs queueing again at start-up (`TestCreateWritesNeitherTheRunNorTheJobAlone`). The record is still proposed. | [ADR 0006](../decisions/0006-queue-jobs-in-postgresql-with-river.md) |
| A worker separate from the application server can be stopped, work queued, then restarted without losing that work. | Not yet implemented. The worker is its own Compose service and takes the queued runs ([in the worker](../architecture/workflow-model.md#in-the-worker)), but the demonstration is not written yet. Planned: `docker compose stop worker`, trigger runs, see them queued, `docker compose start worker`, see every run finish. | Not yet |
| Third party waits are bounded by documented timeouts. | Not yet implemented. Planned: a timeout table in the docs, and a test against a fake API that never answers. | Not yet |
| Worker capacity can be changed through configuration rather than source modification. | Not yet implemented. Planned: change the worker concurrency variable, or `docker compose up --scale worker=3`, with no code change. | Not yet |
