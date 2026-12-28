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

The first, the fourth and the last are met, the second and the third partly. For a row not yet implemented, "How to observe it" is the planned demonstration.

| Acceptance criterion | How to observe it | Proof |
|---|---|---|
| Workflow execution continues outside the request that triggered it, which answers before the work is finished. | Met: a webhook is answered `200` once its event and job are stored, and nothing else runs in the request. A run is recorded `queued` with its `run-workflow` job, which holds the run id only, and nothing of it is executed in the request; clients follow its status, and once it ends the steps it executed, with `GET /api/workflows/{id}/runs` and `GET /api/runs/{id}`, and see the newest run of each workflow as its `lastRun` (`TestAnEndedRunShowsTheStepsItExecuted`, `TestEveryRouteShowsTheNewestRunOfAWorkflow`). The `worker` service takes each `run-workflow` job and executes its run until it ends `succeeded` or `failed` (`TestTheWorkerExecutesAQueuedRunUntilItSucceeds`; [in the worker](../architecture/workflow-model.md#in-the-worker)). The worker turns each stored event into a queued run of every enabled workflow that watches it and whose owner still sees it ([in the worker](../architecture/workflow-model.md#in-the-worker)) (`TestTheWorkerTurnsAStoredEventIntoASucceededRun`). With the stack running, a signed delivery of the GitHub fixture to a watched repository answers `200`, and the worker takes its `process-event` job afterwards: `docker compose exec db psql -U area -d area -c 'select kind, state from river_job'` shows it, `retryable` while the owner has no GitHub connection to check their access with (steps in [GitHub webhooks](../architecture/github-webhooks.md#the-trigger-of-an-opened-pull-request)). A run from a pull request on a real GitHub App is not tried yet. No route lets a client start a run by hand. | `TestADeliveryReceivedTwiceIsStoredAndQueuedOnce`, `TestCreateRecordsAQueuedRunAndQueuesItsJobWithoutExecutingIt`, `TestTheWorkerTurnsAStoredEventIntoASucceededRun`, `TestTheWorkerExecutesAQueuedRunUntilItSucceeds`, [overview](../architecture/overview.md#receiving-a-webhook), [`runs`](../architecture/persistence-model.md#runs) |
| An existing broker or job queue carries pending work, and the choice is justified. | Partly: River keeps the jobs in the `db` service, and `docker compose exec db psql -U area -d area -c 'select kind, state from river_job'` shows them. A job is written in the transaction of the row it is about, so a queue that cannot be reached leaves no run behind and no run needs queueing again at start-up (`TestCreateWritesNeitherTheRunNorTheJobAlone`). The record is still proposed. | [ADR 0006](../decisions/0006-queue-jobs-in-postgresql-with-river.md) |
| A worker separate from the application server can be stopped, work queued, then restarted without losing that work. | Partly. Jobs wait in `river_job`, in the `db-data` volume, while the worker is stopped, and survive a restart of the database; on start the worker takes every waiting `run-workflow` job (`TestEveryRunQueuedWhileTheWorkerWasStoppedRunsOnceItStarts`). A worker stopped with `SIGTERM` leaves a run it could not finish in 10 s for the next attempt, and a worker killed in the middle of a run has its job taken back after 6 min: in both cases the run resumes without calling again a step already recorded ([in the worker](../architecture/workflow-model.md#in-the-worker)). Not yet tried: the end of the scripted demo, which needs a connected GitHub account so that the `process-event` jobs can turn the queued events into runs; without one the worker takes the jobs and each stays `retryable` ([Stopping the worker](#stopping-the-worker)). | `TestARunKilledAfterItsFirstReactionResumesWithoutCallingItAgain`, `TestARunCutByTheStopIsLeftForTheNextAttemptWhichResumesIt`, [`scripts/demo-worker-stop.sh`](../../scripts/demo-worker-stop.sh), [ADR 0006](../decisions/0006-queue-jobs-in-postgresql-with-river.md) |
| Third party waits are bounded by documented timeouts. | Met. Every call to a third party goes through one HTTP client, with a connect limit (`HTTP_CONNECT_TIMEOUT`, 5 s) and a limit on the whole call, body included (`HTTP_REQUEST_TIMEOUT`, 15 s), and a whole run is bounded by `WORKER_JOB_TIMEOUT` (5 min). The table of every wait, its limit, its variable and what happens at it is in [Calls to third parties](../architecture/overview.md#calls-to-third-parties). Against a fake that never answers, with short limits, a node fails after its limit with `github: commenting on octo-org/hello#12: no complete answer within 50ms (HTTP_REQUEST_TIMEOUT)` instead of hanging (`TestCommentGivesUpAfterTheRequestLimitOfTheSharedClient`, `TestSendEmailGivesUpAtTheRequestLimitOfTheSharedClient`), its run is recorded `failed` and the worker takes the next job (`TestANodeThatTimesOutFailsItsRunNamingTheLimitAndTheNextJobStillRuns`), the refresh of a token is bounded the same way (`TestATemporaryFailureBreaksNothingAndShowsNoToken`), and a run past `WORKER_JOB_TIMEOUT` is recorded `failed` with `context deadline exceeded` (`TestARunPastTheJobTimeoutIsRecordedFailed`). No code creates a client of its own (`TestNoCodeCreatesItsOwnHTTPClient`). Not configurable: the budgets that bound several calls together (20 s to check what a trigger watches, 8 s to exchange a code, 5 s to revoke a token), shorter than the limit of a call where they apply. The poll of a watched key has its own bound, 4 min of reading (`pollBudget`), which is not derived from `WORKER_JOB_TIMEOUT` ([polling](../architecture/polling.md)). | `TestAServerThatNeverAnswersIsGivenUpAfterTheRequestLimit`, `TestABodyThatNeverEndsIsBoundedToo`, `TestTheRequestLimitIsExactlyWhereAnAnswerStopsBeingAccepted`, `TestNoCodeCreatesItsOwnHTTPClient`, [calls to third parties](../architecture/overview.md#calls-to-third-parties) |
| Worker capacity can be changed through configuration rather than source modification. | Met, with two levers and no code change. **Concurrency per worker:** `WORKER_CONCURRENCY` sets how many jobs one worker runs at once (default 4, an integer from 1 to 32); another value makes the worker exit with status 1 and name the variable. **Number of workers:** `docker compose up -d --scale worker=3` runs three containers on the same queue, each job going to one of them. Observe both with [Scaling the worker](#scaling-the-worker). The limits (the `scheduler` is never scaled, 32 and PostgreSQL's connections) are in [in the worker](../architecture/workflow-model.md#in-the-worker). | `TestTheConcurrencyBoundsTheRunsExecutedAtOnceAndReachesIt`, `TestRunsQueuedForThreeWorkersAreEachExecutedOnce`, `TestReadConcurrencyTakesTheDefaultAndRefusesWhatIsNotAnIntegerFromOneToTheBound`, [`scripts/demo-worker-capacity.sh`](../../scripts/demo-worker-capacity.sh) |

## Scaling the worker

`scripts/demo-worker-capacity.sh [N]` (from the root of the repository, the stack up with the workers wanted, N = 24 by default) calls no third party and needs no account: it seeds N queued runs by SQL, of a workflow made of a trigger and one `core.condition`, while a lock on `run_steps` holds each run at the record of its first step. The runs `running` at that moment are the capacity. Then it releases the lock, waits for the N runs to succeed, and counts the `run started` lines of each worker container.

```bash
docker compose up -d --build --wait --scale worker=3     # WORKER_CONCURRENCY empty: 4
scripts/demo-worker-capacity.sh
```

```text
== 3 worker container(s); each one says how many jobs it runs at once:
worker-3 INFO worker started concurrency=4
worker-2 INFO worker started concurrency=4
worker-1 INFO worker started concurrency=4
== locking run_steps for 25s, then seeding 24 runs
== 10s after the seeding, the lock still held
runs running: 12
runs queued:  12
== lock released: waiting up to 60s for 24 runs to succeed
runs by status:
succeeded|24
== 'run started' lines of these runs, by container
      6 worker-1
      9 worker-2
      9 worker-3
runs started: 24 lines for 24 different runs (want 24 and 24)
all 24 runs succeeded
```

Three workers of four jobs hold 12 runs, and every run is started once, by one container (the split between containers varies from one run of the script to the next). Change the configuration and recreate the workers:

```bash
WORKER_CONCURRENCY=2 docker compose up -d --wait --scale worker=3 worker
scripts/demo-worker-capacity.sh
```

The log lines now read `worker started concurrency=2`, the count `runs running: 6` with `runs queued:  18`, and the end `all 24 runs succeeded` with 24 different runs started once (8, 7 and 9 on the three containers in the run observed). With `--scale worker=1`, `WORKER_CONCURRENCY=32` and `scripts/demo-worker-capacity.sh 40`: `runs running: 32`, `runs queued:  8`, `all 40 runs succeeded`. During that hold, `docker compose exec db psql -U area -d area -Atc "select client_addr, count(*) from pg_stat_activity where datname='area' and client_addr is not null group by 1 order by 2 desc"` listed 35 connections for the worker (and 1 for the API), under the 43 it may open.

A value the worker refuses stops it at start-up. `WORKER_CONCURRENCY=0 docker compose run --rm --no-deps worker` exits with status 1 and prints `ERROR queue concurrency err="WORKER_CONCURRENCY: 0 is not between 1 and 32"`; `-1` and `33` print the same with their value, and `abc` prints `WORKER_CONCURRENCY: "abc" is not an integer`. Started with `docker compose up`, the container exits and restarts until the value is fixed: `docker compose logs worker` shows the error.

Keep `scheduler` at one container: `--scale worker=3` leaves it alone, and `docker compose ps scheduler` lists one.

## Stopping the worker

`scripts/demo-worker-stop.sh [N]` (from the root of the repository, the stack up) stops the worker, sends N signed GitHub "pull request opened" deliveries (3 by default), shows their `process-event` jobs `available` and no run, restarts `db`, shows the jobs still there, starts the worker and waits up to 60 s for N runs `succeeded`. It needs:

- `GITHUB_WEBHOOK_SECRET`, the one in `.env`, exported in the shell;
- `DEMO_INSTALLATION_ID`, `DEMO_REPOSITORY_ID` and `DEMO_REPOSITORY` (`owner/name`): an installation of the GitHub App and a repository it can see ([setting up GitHub](../architecture/setting-up-github-and-gmail.md));
- a user who connected GitHub and enabled a workflow whose trigger is "pull request opened" on that repository. To call no third party, give it a condition that is false (`left` `a`, `operator` `equals`, `right` `b`) and its only reaction in `then`.

Run on this branch with a workflow that watches the repository (enabled in the database, as in [GitHub webhooks](../architecture/github-webhooks.md#the-trigger-of-an-opened-pull-request)) but no connected GitHub account, the first half works and the worker takes the three jobs; the end does not, since the owner's access cannot be checked again without a connection, so each job is `retryable` and no run is created. With a connected account that sees the repository, the end must show `all 3 runs succeeded`, which is not tried yet:

```text
== docker compose stop worker
== sending 3 signed deliveries
delivery 1 (pull_request.id 1797258524001): 200
delivery 2 (pull_request.id 1797258524002): 200
delivery 3 (pull_request.id 1797258524003): 200
== while the worker is stopped
process-event jobs available: 3 (want 3)
runs: 0 (want 0)
== docker compose restart db: the queue is in its volume
process-event jobs available after the restart: 3 (want 3)
== docker compose start worker
process-event jobs still available: 0 (want 0)
runs by status:
only 0 of 3 runs succeeded within 60s
```

(Compose's own lines are left out.) The script exits with status 1, and `docker compose exec db psql -U area -d area -c "select kind, state, attempt from river_job where kind = 'process-event'"` lists three `retryable` jobs. With a connected account that sees the repository, the last lines must read `process-event jobs still available: 0 (want 0)`, `succeeded|3` and `all 3 runs succeeded`.

A worker killed between two reactions is shown by `TestARunKilledAfterItsFirstReactionResumesWithoutCallingItAgain` (`TEST_DATABASE_URL=… go test -count=1 -v -run Killed ./cmd/worker/` from `back/`, about 20 s), not by the script: killing a process between two real third-party calls cannot be timed by hand.
