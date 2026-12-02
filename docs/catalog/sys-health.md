# SYS-HEALTH – Health checks

- **Owner:** Ewan
- **Domain:** systems
- **Points:** 1
- **Milestone:** FINAL

> "Tell me which dependency is failing."

## Why we chose it

The product depends on a database, a job queue, identity providers and separate processes that run the hooks; when it misbehaves, finding which one failed should take one call, not a search through logs. It pairs with SYS-K8S, owned by the same member, without depending on it.

What we want to learn: how to check dependencies in parallel within a fixed time budget so a hanging one cannot hang the check, how to report which part failed without leaking connection strings or stack traces, and how separate processes such as the worker prove they are alive.

## Acceptance criteria

None is implemented yet. "How to observe it" is the planned demonstration.

| Acceptance criterion | How to observe it | Proof |
|---|---|---|
| A machine readable HTTP health endpoint reports each dependency separately: at least the database, the third party authentication providers and whatever runs the hooks. | Not yet implemented. Planned: `GET /api/health` answers JSON with one entry per dependency. | Not yet |
| A required dependency failure turns the answer into a failing status. | Not yet implemented. Planned: overall status `fail` with HTTP `503`. | Not yet |
| The evaluator stops the database container and sees it identified. | Not yet implemented. Planned: `docker compose stop` on the database, then `GET /api/health` names the database as failing. | Not yet |
| Checks are bounded, so the endpoint answers within one second even when a dependency is unreachable. | Not yet implemented. Planned: a test with a dependency that never answers, and `curl -w '%{time_total}'` under one second. | Not yet |
| No secret, connection string or stack trace is exposed. | Not yet implemented. Planned: a test makes each check fail with a secret in its error, and checks the body never contains it. | Not yet |
