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

None is implemented yet. "How to observe it" is the planned demonstration.

| Criterion (from the subject) | How to observe it | Proof |
|---|---|---|
| Workflow execution continues outside the request that triggered it, which answers before the work is finished. | Not yet implemented. Planned: triggering a run answers `202` with a run id at once; the run then moves from queued to running to done. | Not yet |
| An existing broker or job queue carries pending work, and the choice is justified. | Not yet implemented. Planned: the queue service in Docker Compose, and the record that compares the options. | Not yet |
| A worker separate from the application server can be stopped, work queued, then restarted without losing that work. | Not yet implemented. Planned: `docker compose stop worker`, trigger runs, see them queued, `docker compose start worker`, see every run finish. | Not yet |
| Third party waits are bounded by documented timeouts. | Not yet implemented. Planned: a timeout table in the docs, and a test against a fake API that never answers. | Not yet |
| Worker capacity can be changed through configuration rather than source modification. | Not yet implemented. Planned: change the worker concurrency variable, or `docker compose up --scale worker=3`, with no code change. | Not yet |
