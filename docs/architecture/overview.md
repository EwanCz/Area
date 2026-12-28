# Architecture overview

AREA's server is one Go module, `back/`, built into one image and started as three processes: the API, the worker and the scheduler ([ADR 0001](../decisions/0001-run-the-back-end-as-a-modular-monolith.md) says why a modular monolith and not services). They share one PostgreSQL database, which also holds the job queue ([ADR 0006](../decisions/0006-queue-jobs-in-postgresql-with-river.md)). The clients talk to the API only, through the contract `back/openapi.yaml`.

This page describes the code on `main` on 2026-12-15. Where a part is not built yet, it says so.

## The parts

| Part | Holds | Never holds | Today |
|---|---|---|---|
| **API** (`back/cmd/api`, Compose service `api`) | every route of `back/openapi.yaml`, under `/api`: accounts and sessions, workflows and their validation at save time, connections to services, webhooks. It records a run or an event together with its job | no node of a workflow runs in a request: a request records and queues, the worker executes | built |
| **Worker** (`back/cmd/worker`, service `worker`) | the jobs of the queue: `process-event` turns an event into runs, `run-workflow` executes a run through the engine (`back/internal/engine`), `purge-events` deletes the events kept longer than `EVENT_RETENTION` | no HTTP route | built: it takes both kinds of job ([in the worker](workflow-model.md#in-the-worker)) |
| **Scheduler** (`back/cmd/scheduler`, service `scheduler`) | the jobs that come at a time: polls of services without webhooks, timers, renewals of webhook subscriptions | no workflow execution | built for polls: it queues one `poll` job per watched key every `POLL_PERIOD` (60 s, at least 10 s), see [polling](polling.md#how-a-poll-is-queued-and-stored); timers and renewals are not built |
| **Database** (PostgreSQL 16, service `db`) | users, sessions, workflows, connections (tokens encrypted, [ADR 0010](../decisions/0010-encrypt-the-tokens-of-the-connected-services.md)), events, runs, and River's jobs | — | built; migrations applied by the `migrate` service before the back end starts ([ADR 0004](../decisions/0004-apply-the-migrations-once-before-the-back-end-starts.md)) |
| **Queue** (River, inside the database) | a job written in the same transaction as the event or run it serves | no second store: there is no queue service to run | jobs are written, and the worker consumes them |
| **Web client** (`front/web`) | the screens, the workflow builder | no business rule: the API decides, the client shows | built in part (sign-up, login, services, the workflows and their runs, the builder); served by the `web` service (nginx), which sends `/api` to the API; in development, `npm run dev` does the same through Vite's proxy |
| **Mobile client** (`front/mobile`) | listing, enabling and monitoring workflows | the builder (web only) | not started |
| **Entry point** | Compose publishes the web client on `127.0.0.1:${WEB_PORT:-5173}` and the API on `127.0.0.1:${API_PORT:-8080}` | no TLS, no route other than `/api` sent to the API (`front/web/nginx.conf`) | built: the browser uses the web client's address, and nginx sends `/api` to the API |

## Containers

What runs, and who talks to whom.

```mermaid
flowchart LR
    accTitle: Containers of AREA
    accDescr: The web client calls the API. The API, the worker and the scheduler share one PostgreSQL database, which holds the job queue. Services send webhooks to the API; the worker calls the services' APIs.
    web[Web client] -->|/api, JSON| api[API]
    svc[Third-party services] -->|webhooks| api
    api --> db[(PostgreSQL + River queue)]
    worker[Worker] --> db
    scheduler[Scheduler] --> db
    worker -->|reactions| svc
```

## A webhook becoming a run

The path of an event, from the service that reports it to the reactions it starts.

```mermaid
sequenceDiagram
    accTitle: A webhook becoming a run
    accDescr: The service posts a webhook; the API checks its signature, stores the event and its process-event job in one transaction, and answers. Later, the worker takes the job, records one run per matching workflow with its run-workflow job, then executes each run and calls the services.
    participant S as Service
    participant A as API
    participant D as PostgreSQL
    participant W as Worker
    S->>A: POST /api/webhooks/{service}
    A->>D: event + process-event job (one transaction)
    A-->>S: 200
    W->>D: take process-event
    W->>D: one run + run-workflow job per matching workflow
    W->>S: each reaction, in order
```

A run is recorded and queued in one transaction too (`back/internal/runs`), so a run never exists without the job that executes it ([ADR 0006](../decisions/0006-queue-jobs-in-postgresql-with-river.md)).

## Receiving a webhook

A service that pushes events calls `POST /api/webhooks/{service}`. The API checks the signature on the bytes it received, turns the payload into an event, stores it with its `process-event` job, and answers. No workflow runs inside the request ([ADR 0001](../decisions/0001-run-the-back-end-as-a-modular-monolith.md), [ADR 0003](../decisions/0003-store-each-event-once-and-run-each-reaction-once.md)). The worker takes each `process-event` job and records one run, with its `run-workflow` job, per enabled workflow that watches the event (`TestTheWorkerTurnsAStoredEventIntoASucceededRun`; [in the worker](workflow-model.md#in-the-worker)).

| You want to… | Look at |
|---|---|
| see the answers of the route | `back/openapi.yaml` |
| change the order of the checks | `back/cmd/api/internal/routes/webhooks/webhooks.go` |
| read the webhooks of a service | `webhook.Receiver` (`back/internal/webhook`), implemented under `back/internal/connectors` |
| change how an event is stored | `back/internal/events` |

Only an opened GitHub pull request (`github.pull_request_opened`) and an opened GitHub issue (`github.issue_opened`) are stored. Every other signed event, `ping` included, is answered `200` and dropped.

Limits:

- A body is at most 5 MiB (`maxWebhookBody`), and a whole request has 30 s to arrive (`readTimeout`); the 64 KiB limit of the other routes (`maxBodyBytes`) does not apply under `/api/webhooks/`.
- Every refusal is a problem document with a `code`: `webhook.signature_invalid` (401), `webhook.not_configured` (404), `webhook.body_too_large` (413), `webhook.unreadable` (400) and `webhook.unavailable` (503).
- A save that takes more than 5 s (`saveTimeout`) is answered `503`.
- GitHub signs the body only, not the `X-GitHub-Delivery` and `X-GitHub-Event` headers. The identity of an event is therefore read in the body (`pull_request.id`, or `issue:` and `issue.id`), so a signed body sent again under a new delivery id is still one event. What is not covered: a signed body is a valid request for as long as the secret does not change, so HTTPS between GitHub and the server is what keeps it from being captured. See [GitHub webhooks](github-webhooks.md#what-identifies-an-event).

Observe it, from `back/`: `TEST_DATABASE_URL=… go test ./cmd/api/internal/... ./internal/events/ ./internal/connectors/...`. `TestWebhookAnswers` covers each refusal and both sides of the 5 MiB limit, `TestADeliveryReceivedTwiceIsStoredAndQueuedOnce` the duplicate, even under a new `X-GitHub-Delivery`, `TestSaveKeepsNoEventWhenItsJobCannotBeQueued` the single transaction, and `go test ./cmd/api/` the slow body (`TestServeGivesUpOnABodyThatNeverEnds`).

## Calls to third parties

Every call the back end makes to a third party goes through one HTTP client, built once at the start of the `api` and of the `worker` by `httpclient.New` (`back/internal/httpclient`) from two variables. It reaches the nodes (`node.Input.HTTP`, handed by `engine.Engine.HTTP`), the check that a trigger makes of what it watches (`Watch` when a workflow is enabled, `Recheck` in the worker), the refresh of an OAuth2 token, the exchange of a code when a user connects a service, and the revocation of a token. A process that cannot read its limits does not start: `HTTP_REQUEST_TIMEOUT=soon` stops the `api` and the `worker` with status 1, naming the variable.

| Which wait | Limit | Variable | What happens at the limit |
|---|---|---|---|
| Opening the connection to a third party, for every call below | 5 s | `HTTP_CONNECT_TIMEOUT` | The call fails with `no connection within 5s (HTTP_CONNECT_TIMEOUT)`. |
| One call, from its start to the last byte of its answer: a node, the check of a trigger, a token refresh, the exchange of a code, a revocation. A slow answer, a body that never ends or arrives a byte at a time, and the redirects the call follows all count. | 15 s | `HTTP_REQUEST_TIMEOUT` | The call fails with `no complete answer within 15s (HTTP_REQUEST_TIMEOUT)`, after the service it called: `github: commenting on octo-org/hello#12: …`, `gmail: …`, `refreshing the token of github: …`, `connecting github: …`. A node that fails so fails its step, the run is recorded `failed` with `step "node_1": …`, the job completes and the worker takes the next job. |
| The wait of a node after Discord answers `429`, all its waits together | the limit of one call, 15 s by default, at most 3 retries | `HTTP_REQUEST_TIMEOUT` | A wait that would pass the limit is not made: the step fails with `discord.rate_limited` ([Discord](discord-post-message.md#what-a-429-costs-the-wait-and-its-bounds)). |
| A whole run: every step and every wait of it together | 5 min | `WORKER_JOB_TIMEOUT` | The run is recorded `failed` with `context deadline exceeded`, and the worker takes the next job ([in the worker](workflow-model.md#in-the-worker)). |
| One refresh of a token: the wait for another refresh of the same connection, the call, saving its result | 30 s with the defaults: 10 s, then `HTTP_REQUEST_TIMEOUT`, then 5 s | `HTTP_REQUEST_TIMEOUT` for the call | The node that needed the token fails with the error above; the connection is not broken, and the next call refreshes again ([life of a connection](persistence-model.md#life-of-a-connection)). |
| The check of what a trigger watches, when a workflow is saved enabled, all its calls together | 20 s (`watchBudget`), not configurable | none | The route answers `502` `service.unavailable`, and nothing is written ([GitHub webhooks](github-webhooks.md#what-an-enabled-workflow-watches)). |
| The reading of one poll: every call it makes to the service, all together | 4 min (`pollBudget`), not configurable, and not derived from `WORKER_JOB_TIMEOUT`: under 4 min the job ends first and nothing is saved | none | The poll stops reading, and the events it read are still stored, outside the budget ([polling](polling.md#how-a-poll-is-queued-and-stored); `TestAPollThatSpentItsReadingBudgetStillStoresWhatItRead`, with PostgreSQL). |
| The listing of the repositories of a user for the builder, all its calls together | 20 s (`listBudget`), not configurable | none | The route answers `502` `service.unavailable` ([picking a repository](github-repository-picker.md#the-route)). |
| The recheck of an owner for an event, in the worker, all its calls together | 20 s (`recheckBudget`), not configurable | none | The workflow gets no run yet; the job fails once the other workflows were tried, and the queue runs it again. |
| The exchange of a code at the callback of a connection, and saving its tokens | 8 s (`finishBudget`), not configurable, so shorter than the 15 s of a call | none | The browser is sent back to the services screen with `error=connection.failed`; the connection the user had is kept ([connecting a service](connecting-a-service.md)). |
| The revocation of a token when a user disconnects a service | 5 s (`revokeTimeout`), not configurable, so shorter than the 15 s of a call | none | The failure is logged; the user is disconnected all the same. |

A call that reaches a limit says which one, the service it was for and the variable that sets it, and never holds the token. The limits of the first two rows are Go durations (`5s`, `500ms`): a value that is not a positive duration is refused at start. The 15 s is the whole call, not the time between two bytes: a partner that sends one byte every 20 ms is given up at 15 s too (`TestABodyThatTricklesIsBoundedToo`), and so is a chain of redirects that is slow as a whole (`TestTheRequestLimitCountsTheRedirectsOfTheCall`).

The call of a node follows the redirects it is given (GitHub redirects a renamed repository); the calls that hold a token or a client secret (the refresh, the exchange, the revocation) follow none, which would hand them to another address (`httpclient.NoRedirect`).

**No code creates a client of its own.** `TestNoCodeCreatesItsOwnHTTPClient` reads every Go file of the back end except `back/internal/httpclient` and fails on an `http.Client` or `http.Transport` literal, `new` of either, `http.DefaultClient`, `http.DefaultTransport`, `http.Get`, `Head`, `Post` or `PostForm`; a node takes the client of its `node.Input`, and `Registry.Input` refuses a nil one (`TestRegistryRefusesAnInputWithoutTheSharedHTTPClient`).

Observe it, from `back/`:

- Each limit of a call, against a fake that never answers, with short limits (`go test -count=1 -v ./internal/httpclient/` prints `--- PASS` for `TestAServerThatNeverAnswersIsGivenUpAfterTheRequestLimit` (200 ms), `TestABodyThatNeverEndsIsBoundedToo` (headers at once, body never), `TestAConnectionThatNeverOpensIsGivenUpAfterTheConnectLimit` (100 ms) and `TestTheRequestLimitIsExactlyWhereAnAnswerStopsBeingAccepted` (an answer 250 ms under a limit of 400 ms is accepted, one 250 ms over it fails), and `ok`).
- The nodes, with the error naming the service and the limit: `go test -count=1 -v -run 'GivesUp|JustUnder|BodyThatNeverEnds' ./internal/connectors/...` (`TestCommentGivesUpAfterTheRequestLimitOfTheSharedClient`, `TestLookupsGiveUpAfterTheRequestLimitOfTheSharedClient`, `TestSendEmailGivesUpAtTheRequestLimitOfTheSharedClient`, the two `…JustUnderTheLimitAndRefusesOneJustOver`, the two `…BodyThatNeverEnds`, `TestSendGivesUpAtTheRequestLimitOfTheSharedClient` for a revocation).
- The refresh and the exchange (`TEST_DATABASE_URL=… go test -count=1 -run 'TestATemporaryFailureBreaksNothingAndShowsNoToken|TestACallbackThatCannotConnectKeepsWhatTheUserHad' ./internal/connections/`, the cases `hangs` and `body never ends`): `refreshing the token of github: no complete answer within 300ms (HTTP_REQUEST_TIMEOUT)` and `connecting github: no complete answer within 300ms (HTTP_REQUEST_TIMEOUT)`, with a connection that stays as it was.
- A run: `TEST_DATABASE_URL=… go test -count=1 -run 'TestANodeThatTimesOutFailsItsRunNamingTheLimitAndTheNextJobStillRuns|TestARunPastTheJobTimeoutIsRecordedFailed' ./cmd/worker/` shows the run `failed` with `step "node_1": fake: no complete answer within 200ms (HTTP_REQUEST_TIMEOUT)`, its job completed at the first attempt, and the next run `succeeded`; the second test shows the run-level limit.
- The configuration: `TestReadLimitsTakesTheDefaultsAndRefusesAnInvalidValue`, `TestTheEngineOfTheWorkerCallsThirdPartiesWithTheConfiguredLimits`, `TestWorkerRefusesToStartWithAnInvalidHTTPLimit` and `TestAPIRefusesAnInvalidLimitOfTheCallsToThirdParties`. With the stack (`cp .env.example .env`, `TOKEN_ENCRYPTION_KEY` set in it): `HTTP_REQUEST_TIMEOUT=2s HTTP_CONNECT_TIMEOUT=1s docker compose up -d --wait api worker` is healthy and `docker compose exec worker sh -c 'echo $HTTP_CONNECT_TIMEOUT $HTTP_REQUEST_TIMEOUT'` prints `1s 2s`; with `HTTP_REQUEST_TIMEOUT=soon docker compose up -d api worker`, both containers restart in a loop and `docker compose logs api worker` ends on `ERROR limits of the calls to third parties err="HTTP_REQUEST_TIMEOUT: time: invalid duration \"soon\""` (the worker's line says `ERROR engine`).
- The guard: `go test -count=1 -v -run 'TestNoCodeCreatesItsOwnHTTPClient|TestOwnClientSees' ./internal/httpclient/` passes; a file with `var own = &http.Client{}` in any other package makes the first fail with `http.Client literal: builds or reaches an HTTP client of its own`.

Not shown by a test: the values of `watchBudget`, `recheckBudget`, `finishBudget` and `revokeTimeout` themselves (`TestARevocationThatFailsIsLoggedAndDisconnectsAnyway` checks that the revocation has a deadline of 5 s at most, and `TestEnablingIsRefusedBeforeAnythingIsWritten` that a check over its budget is refused), and the connect limit against a real network (the test replaces the dial).

## Where to look

| You want to… | Look at |
|---|---|
| change a limit on a call to a third party, or how one is made | `back/internal/httpclient`, and the table in [Calls to third parties](#calls-to-third-parties) |
| add or change a route | `back/openapi.yaml` first, then its handler under `back/cmd/api/internal/routes/` |
| add a service, an action or a reaction | `back/internal/connectors` (the only code that names them), and [HOWTOCONTRIBUTE.md](../../HOWTOCONTRIBUTE.md) |
| change what a node must offer | `back/internal/node` ([ADR 0005](../decisions/0005-declare-node-parameters-and-keys-in-go.md)) |
| change the rules checked when a workflow is saved | `back/internal/workflows` ([Workflow model](workflow-model.md)) |
| change how a run walks the nodes | `back/internal/engine` |
| change how runs and events are recorded and queued | `back/internal/runs`, `back/internal/events`, `back/internal/queue` |
| change a table | a migration in `back/migrations/` ([Persistence model](persistence-model.md)) |
| change how a service is connected and its tokens kept | `back/internal/connections` ([Connecting a service](connecting-a-service.md)) |
| see what each process starts | `back/cmd/api`, `back/cmd/worker`, `back/cmd/scheduler` |
