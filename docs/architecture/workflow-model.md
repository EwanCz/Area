# Workflow model

A workflow is a trigger, then reactions run one after the other, then at most one condition that sends the run down one of its two branches. Its JSON shape is described in the [persistence model](persistence-model.md#the-definition); this page states which workflows are valid.

## Structure checked at save time

`workflows.Validate` (`back/internal/workflows/validate.go`) checks a workflow before it is saved and returns the rules it breaks, each with the id of the step (empty for a rule about the whole workflow, or for a step without id) and, when the rule is about one, the parameter. Once the routes call it on every save, the engine never meets an invalid workflow.

Some rules of the subject cannot be broken at all, because the shape of the definition has no way to express the mistake: it has one `trigger`, a `reactions` list, and one optional `condition` with a `then` and an `else` list. So a chain that forks, a second `condition` field, a branch that continues after the condition or two branches that merge cannot be written. A second trigger or a nested condition can be written, as a step whose type is a trigger or a condition node: the kind rule below refuses it.

The other rules are checked:

| Rule | Refused example |
|---|---|
| Every step has an id of lowercase letters, digits and `_`, used by no other step, branches included | two steps named `node_4`, one in each branch |
| Every step's type is a node of the registry | a step of type `github.removed` after that node was taken out |
| Each place holds a node of its kind: the trigger an action, the condition a condition, every other step a reaction | a condition inside a branch (nesting), a trigger in the chain |
| No parameter holds the character U+0000, which PostgreSQL refuses in `jsonb` | a recipient `"a\u0000b"` |
| Every step's parameters pass its node's own check: required ones present and not empty, no undeclared one, and a value that cannot be a `{{ }}` reference (a number, a boolean, a list or an object) of the declared type; a string fits every type | a Gmail reaction without its recipient; `42` for a text parameter |
| The workflow holds at least one reaction, in the chain or in a branch | a trigger alone |
| One branch of the condition may be empty, not both | a condition with nothing in `then` nor in `else` |

Two decisions of the team are in this table. **An empty branch is valid**, so "if the pull request targets `main`, mail me; otherwise nothing" can be written; a condition with both branches empty does nothing, so it is refused. **A workflow needs a reaction**, because the subject defines an AREA as an action wired to a reaction.

The answer is bounded, so a small request cannot make the server build a huge one: `Validate` reports the first 100 problems, and cuts the step id and the parameter name each repeats after 64 characters. `TestARefusalStaysSmallWhateverTheWorkflowHolds` (`back/cmd/api/internal/routes/workflows/workflows_test.go`) sends two requests of about 46 KB and fails on an answer over 256 KiB.

## References between steps

A parameter passes data from an earlier step with `{{ <step id>.<key> }}`, for example `{{ trigger.subject }}`, anywhere in a text and in nested values. `workflows.Validate` refuses a reference unless:

| Rule | Refused example |
|---|---|
| What is between `{{` and `}}` is a step id, a dot and a key, spaces around allowed | `{{ trigger. }}`, `{{ trigger }}`, `{{ trigger.author.login }}` |
| The step comes before on the same path: the chain, then the condition, then the reactions before it in its own branch | a reaction reading a later one, a branch reading the other branch, the condition reading itself |
| The step's node declares the key (`Keys` of its definition; a condition publishes `result`) | `{{ trigger.body }}` when the trigger publishes `author` and `subject` |

A problem names the step, the parameter and the reference. Text with single braces or a `{{` never closed is plain text. A reference to a step whose type is unknown is not reported again: the unknown type already is. When the workflow runs, the engine replaces each reference with its value before calling the node, substituting data only and never evaluating code (see [Running a workflow](#running-a-workflow)).

`POST /api/workflows` and `PUT /api/workflows/{id}` run these checks before anything is stored, and check the name of the workflow too: 1 to 100 characters (`workflows.MaxNameLength`), without the character U+0000. A workflow that breaks a rule answers `422` with the code `workflow.invalid` and one entry of `errors` per problem: `step` names the step and `field` its parameter, or `field` is `name`; both are absent for a rule about the whole workflow. `TestAnInvalidWorkflowIsRefusedWithEachRuleItBreaks` (`back/internal/api/workflows_test.go`) sends an empty name and a reaction without its required parameter, to both routes, and reads the two entries.

## Running a workflow

`engine.Run` (`back/internal/engine/engine.go`) walks a workflow once its trigger published its data. It returns a `Result` and stores nothing itself; `engine.Resume` is the same walk with a `Replay`, which hands each step to a function as soon as it ends and takes the steps an earlier attempt recorded instead of running them ([in the worker](#in-the-worker)). `runs.Store.Finish` records a `Result` in [`runs`](persistence-model.md#runs) and [`run_steps`](persistence-model.md#run_steps). A run is recorded with its `run-workflow` job, which the worker takes to execute it ([in the worker](#in-the-worker)).

Before the first node, `Engine.Ready` checks that the user has a working connection to every OAuth2 service the workflow names (`Definition.OAuth2Services`: the trigger, the reactions, the condition and both branches). When one is missing or broken, the run ends `failed` with an error that wraps `connections.ErrBlocked` and names it, `workflow blocked: secure: connection.missing`, and no node runs, not even one before the node that needs the service. Nothing is stored and `enabled` does not change, so the workflow runs again once the user reconnects the service. The engine of the worker (`newEngine`, `back/cmd/worker/engine.go`) sets `Ready` to `connections.Store.Ready`: with a nil `Ready`, nothing is checked.

Every route that answers a workflow says so in `blockedBy`: one entry per service that blocks it, with the reason `connection.missing` or `connection.broken`, and `[]` when none does. It is computed at each request from the connections of the user, by the same `connections.Blocks` as the run, so the two cannot disagree. `TestADisconnectedServiceBlocksEveryWorkflowThatUsesIt` (`back/cmd/api/internal/routes/workflows/workflows_test.go`) follows four workflows through a disconnection, a broken connection and the reconnection.

1. The trigger's data is kept as the keys of the step `trigger`; it is the first entry of `Result.Steps`.
2. Each reaction runs in order. The registry gives the node's code, which receives its parameters and the user's credentials, and the keys it returns are kept under the step's id (`node_2`). Its entry of `Result.Steps` keeps the parameters it received as `Params` (`TestStepKeysAndParams`), so a run's history shows what each node was asked. A service with no account (`core`) gets no token; an OAuth2 service gets a function that asks the credential source for the token of the workflow's user, which fails with `ErrNoCredentialSource` when there is none. The source of the worker is `connections.Tokens.Token`, which refreshes an expired token ([life of a connection](persistence-model.md#life-of-a-connection)).
3. At the condition, the engine runs the node and reads the boolean it publishes under `result`: `true` runs `then`, `false` runs `else`, and that branch ends the run. `Result.Branch` says which was taken, even when it is empty, which succeeds.
4. A node that fails, an unknown node type, a condition that publishes no boolean, a node that publishes a value JSON cannot hold (`ErrKeysNotJSON`: a `NaN`, a channel; `TestANodeThatPublishesAValueJSONCannotHoldFails`) or a cancelled context ends the run with the status `failed`. The step that failed appears in `Result.Steps` with its error, its parameters and no keys, even if its node returned some; the steps after it are absent, so they never ran. A node that knows why it failed returns a `node.Failure` (`back/internal/node/failure.go`): a code clients translate (`node.CodeOf`) around the English error, recorded in `run_steps.error_code` and shown as `errorCode` of the step (`TestCodeOf`). When the code starts with `connection.`, the engine also calls `Engine.Break` with the webhook the step used, which marks that connection broken (`TestAStepFailingWithAConnectionCodeBreaksTheConnectionItUsed`); a failing `Break` is logged and changes nothing in the step (`TestABreakThatFailsKeepsTheErrorOfTheStep`), and any other code breaks nothing (`TestAStepFailureThatIsNotAConnectionOneBreaksNothing`).

Before a node runs, `(*run).resolve` (`back/internal/engine/resolve.go`) substitutes every `{{ <step id>.<key> }}` in its parameters (nested lists and objects included) from the keys earlier steps published, walking parameter names in sorted order so the first error is deterministic. A standalone reference (`{{ trigger.number }}`, with no text around it) keeps the published value's native type (`string`, `float64`, `bool`, defensively copied list or object), except on parameters declared `string`, which always receive text so text-only nodes accept numbers and booleans. An embedded reference (`PR #{{ trigger.number }}: {{ trigger.title }}`) is written into text: strings verbatim, every other JSON value as compact JSON without HTML escaping. Substitution makes one left-to-right pass over the stored parameter text, so a value holding `{{ … }}` or code is never re-scanned or evaluated. If a referenced step or key was not published in this run (or is `null`), or if a `{{ … }}` is malformed, the step fails (`ErrMissingValue` or `ErrInvalidReference`, naming the parameter and reference) before the node is called, and never substitutes an empty string; `""`, `0` and `false` are real values and succeed. The job queue is ENG-ASYNC.

### In the worker

The `worker` service first takes each `process-event` job (`processWorker`, `back/cmd/worker/process.go`), queued by the webhook with its event. It reads the event, then finds with `workflows.Store.Watching` the enabled workflows whose trigger has the event's type and that watch the event's `resource`, as recorded when each was enabled after checking its user may see it ([what an enabled workflow watches](github-webhooks.md#what-an-enabled-workflow-watches)). A trigger that implements `node.Matcher` narrows them further by its parameters; none does today. When the trigger implements `node.Rechecker`, its `Recheck` then asks the service, with the owner's token, whether the owner still sees what the event concerns ([GitHub](github-webhooks.md#on-each-event)); a trigger without it starts on what was recorded at enabling. For each workflow left, `runs.Store.Create` records a `queued` run with the event's data and its `run-workflow` job.

- One run per watching workflow, of any user, none for another resource, trigger type, a disabled workflow or one that watches nothing (`TestAnEventQueuesARunForEveryWorkflowThatWatchesIt`, `TestAnEventStartsNoWorkflowThatDoesNotWatchIt`).
- `Recheck` gets the owner's token and the event's subscription and resource (`TestEachOwnerIsCheckedAgainWithTheirTokenOnWhatTheEventConcerns`), once per owner and event however many of their workflows watch it (`TestAnOwnerOfSeveralWorkflowsIsCheckedOncePerEvent`). An owner the service refuses gets no run, logged `workflow skipped`, and the other workflows of the event get theirs; the job succeeds (`TestAnOwnerWhoLostAccessGetsNoRunAndTheOthersDo`).
- A check the service could not answer, an owner without a working connection, or a run that could not be recorded does not stop the other workflows: once every workflow was tried, the job fails and River runs it again, and the workflows the event already started are left out then, neither checked nor recorded twice (`TestACheckThatCouldNotBeDoneRunsTheJobAgainForThatWorkflowOnly`, `TestAJobThatCouldNotRecordEveryRunRecordsTheRestWhenRunAgain`). River's defaults apply (`MaxAttemptsDefault`, 25 attempts, the n-th retried about n⁴ s after it failed, with some jitter): a workflow whose owner does not reconnect within about 20 days gets no run for this event.
- A job run again records no second run (`TestAnEventProcessedTwiceQueuesOneRunPerWorkflow`).
- An event deleted before its job, of a type no node has (logged with its `type`), or without a `resource` completes its job with no run (`TestAnEventDeletedBeforeItsJobQueuesNothing`, `TestAnEventOfATypeNoNodeHasQueuesNothingAndSaysSo`, `TestWatchingAnEmptyResourceFindsNone`).
- The event's data is never logged: `docker compose logs worker` shows `run queued event_id=… workflow_id=… run_id=…` and `event processed … watching=<n> queued=<n> failed=<n>` (`TestAnEventQueuesOneRunOfTheWorkflowThatWatchesIt`).

Then it takes each `run-workflow` job (`executeWorker`, `back/cmd/worker/jobs.go`): `runs.Store.Start` marks the run `running`, `RecordedSteps` reads what an earlier attempt of the job did, `engine.Resume` walks the workflow and `RecordStep` commits each step as soon as it ends, then `Finish` records how the run ended. It is its own process, sharing only the database, which holds the queue ([ADR 0006](../decisions/0006-queue-jobs-in-postgresql-with-river.md)).

- A run that ends `failed` completes its job: the queue never retries it, so its reactions are not called again (`TestAFailingNodeFailsItsRunAndTheNextJobStillRuns`). The job fails, and River runs it again, only when the start or the end of the run could not be recorded.
- A job whose run already ended or no longer exists does nothing (`TestAJobOfAnEndedOrUnknownRunDoesNothing`).
- Every log line of a run, a node's own included, carries `run_id` (`TestEveryLogLineOfARunCarriesItsID`): `docker compose logs worker` shows `run started run_id=…` and `run ended run_id=… status=…`.
- One worker runs `WORKER_CONCURRENCY` jobs at once, 4 when it is unset, an integer from 1 to 32 (`maxConcurrency`). 0, a negative number, text, a decimal and 33 make it exit with status 1 and name the variable before it opens the database (`TestReadConcurrencyTakesTheDefaultAndRefusesWhatIsNotAnIntegerFromOneToTheBound`, `TestWorkerRefusesToStartWithAConcurrencyThatIsNotAPositiveInteger`). With more runs queued than that, the others wait in the queue and none is lost (`TestTheConcurrencyBoundsTheRunsExecutedAtOnceAndReachesIt`: at 1, 2 and 32, exactly that many runs are held at once, never more). The start line says it: `worker started concurrency=4`.
- Workers scale by number: `docker compose up -d --scale worker=3` runs three containers on one database, and the capacity is the sum of theirs. The `worker` service publishes no port, has no container name and keeps nothing in memory from one job to the next (its stores read the database at each job, and the engine is copied per run), so nothing prevents a second container. The queue hands a job to one client only (one statement selects the available jobs `FOR UPDATE SKIP LOCKED` and sets them `running`, and a job already locked is skipped by the other clients): `TestRunsQueuedForThreeWorkersAreEachExecutedOnce` queues 12 runs for three real queue clients of two jobs each, sees all six slots busy at once, and finds each run executed once, each job completed at its first attempt by one client. `runs.Store.Start` does not choose between two workers: it lets a `running` run be started again, since that is how a run resumes after a kill. The exclusion rests on the queue's lock on the job, and on `WORKER_RESCUE_AFTER` being longer than `WORKER_JOB_TIMEOUT`, so the queue never hands a job to a second worker while the first can still be running it.
- Connections to PostgreSQL: a job holds at most one connection of the worker's pool at a time (a step's queries, or the lock of a token refresh), so the worker sizes that pool to `max(WORKER_CONCURRENCY, 10)` (`sizeDatabasePool`; 10 is `database.MaxOpenConns`, the API's size too: `TestTheDatabasePoolOfTheWorkerHoldsOneConnectionPerRunningJob`). The queue has a pool of its own of 10 (`queueConns`) for fetching jobs, recording their end and its maintenance, which no job holds while it runs, so it does not grow with the concurrency (`TestTheQueuePoolDoesNotGrowWithTheConcurrency`; the test at 32 runs 32 jobs on it), plus one connection kept for its notifications. A worker therefore opens at most `max(c, 10) + 11` connections: 21 by default, 43 at 32. PostgreSQL's default `max_connections` is 100, the API takes up to 10, and `w` workers up to `w × (max(c, 10) + 11)`: 4 workers at the default or 2 at 32 fit; 3 workers at 32 (139) do not, and need a PostgreSQL started with more connections. The bound of 32 is that choice: **provisional**, until a load test says what a single database serves.
- The `scheduler` is not scaled: it queues the poll of each watched key (a poll still waiting or running is not queued again, so a second copy would queue nothing twice, but it would double the reads of the database) and will queue timers, which several copies would queue several times. `docker compose up -d --scale worker=3` leaves it at one container.
- On `SIGTERM` the worker stops taking jobs and gives the runs in flight `softStop` (10 s); then their context is cancelled and the engine stops before its next step. Such a run is not recorded `failed`: it stays `running`, its job fails with the cancel and River runs it again, after the restart; that attempt skips the steps recorded (`TestARunCutByTheStopIsLeftForTheNextAttemptWhichResumesIt`). A node whose own call was cut by the cancel is not recorded failed: it runs again (`TestANodeCutByTheStopIsNotRecordedFailedAndRunsAgain`). Compose gives the worker a `stop_grace_period` of 15 s, so Docker does not kill it before `softStop` ends.
- A worker killed outright (`SIGKILL`, a crash) leaves its job `running`. The queue takes it back after `WORKER_RESCUE_AFTER` (6 min) and runs it again; one attempt of a job may last `WORKER_JOB_TIMEOUT` (5 min), after which its run is recorded `failed` with `context deadline exceeded` (`TestARunPastTheJobTimeoutIsRecordedFailed`). Each call to a third party inside it has its own, shorter limits ([calls to third parties](overview.md#calls-to-third-parties)): a node past them fails its run with an error that names the service and the limit, and the worker takes the next job (`TestANodeThatTimesOutFailsItsRunNamingTheLimitAndTheNextJobStillRuns`). The worker refuses to start when the rescue is not longer than the timeout (`TestReadTimeoutsTakesTheDefaultsAndRefusesARescueNotLongerThanTheTimeout`, `TestWorkerRefusesToStartWithARescueNotLongerThanTheJobTimeout`). Timeline of a kill: the attempt starts at t=0; the job is eligible for rescue at t=6 min; the leader looks for such jobs every 30 s, so it is taken back by t=6 min 30 s, then run again after a 1 s retry delay. When the killed worker was the leader, another worker becomes leader about 15 to 20 s after the kill, which can add to that.
- A job that runs again does not call a step already recorded: a succeeded step publishes its recorded keys again (so the condition keeps its branch), a recorded failed step ends the run with its error without being called again, and the first step not recorded runs. `TestARunKilledAfterItsFirstReactionResumesWithoutCallingItAgain` kills the worker during the second reaction of a run and starts another: the run ends `succeeded`, the first reaction called once and the second twice. The second runs again because it was in flight: a reaction killed after the provider acted and before its step was recorded runs again, which no provider of ours prevents, since neither GitHub comments nor Gmail sending take an idempotency key ([ADR 0003](../decisions/0003-store-each-event-once-and-run-each-reaction-once.md)). The same happens when the record of a step cannot be written: the job fails and the step runs again on retry.

The tests are in `back/cmd/worker/` (`process_test.go`, `jobs_test.go`, `resume_test.go`, `kill_test.go`, `queue_test.go`, `capacity_test.go`) and `back/internal/engine/replay_test.go`; from `back/`, `TEST_DATABASE_URL=postgres://… go test -count=1 ./cmd/worker/ ./internal/engine/` answers `ok` for both, the kill test taking about 20 s. Stopping one process does not stop the other: after `docker compose stop api`, `docker compose ps` still lists `worker` running; after `docker compose stop worker`, `curl -s -o /dev/null -w '%{http_code}\n' http://localhost:8080/api/health` prints `200`.

### The condition

`core.condition` (`back/internal/connectors/core/condition.go`) takes `left`, `operator` and `right`, and publishes `result`. `left` and `right` have the parameter type `any` (a string, a number or a boolean), `operator` is a `string`; `GET /api/about.json` lists them so (`go test -count=1 -run TestGetAboutCatalogue ./cmd/api/internal/routes/about/` from `back/` answers `ok`). It is strictly typed and never guesses, as [decision 0009](../decisions/0009-compare-strictly-typed-values-in-the-condition.md) states: when it cannot compare, the node fails and so does the run.

| Operator | Accepts | `right` |
|---|---|---|
| `equals`, `not_equals` | two values of the same type: string, number or boolean | required |
| `contains`, `starts_with`, `ends_with` | two strings | required |
| `greater_than`, `less_than`, `greater_or_equal`, `less_or_equal` | two numbers | required |
| `is_empty` | a string | ignored |

It fails when an operand is absent or null, when the types do not fit the operator (`contains needs strings, got number and string`), when an operand has another Go type than string, number or boolean, and when the operator is unknown. At save time `Validate` refuses an unknown operator, a missing `right`, and an operand that is a list or an object; it does not compare the types of the two operands, because either may still be a reference.

### Observe it (running)

```bash
cd back
go test -count=1 -v -run 'TestThenBranchTaken|TestElseBranchTaken|TestSecondNodeFailsThirdNeverRuns|TestConditionFailsNoBranch' ./internal/engine/
```

Expected: four `--- PASS` lines then `ok  github.com/EwanCz/Area/back/internal/engine`. `TestThenBranchTaken` and `TestElseBranchTaken` check that the nodes of the other branch ran zero times; `TestSecondNodeFailsThirdNeverRuns` checks that the third node is never called and that the run is `failed`; `TestConditionFailsNoBranch` checks that a failing condition takes no branch. The other cases of the engine (no reaction, no condition, an empty chosen branch, an unknown type, a context cancelled before or between steps, tokens by auth mode, a service that is not connected) run with `go test -count=1 ./internal/engine/`.

```bash
TEST_DATABASE_URL=… go test -count=1 -v -run 'TestABlockedWorkflow|TestAWorkflowOfADisconnectedService' ./internal/engine/
```

Expected: two `--- PASS` lines then `ok`. `TestABlockedWorkflowRunsNoNodeUntilItsServiceIsConnected` checks that a blocked run calls no node; `TestAWorkflowOfADisconnectedServiceFailsWithItsReason` runs a workflow while its service is connected, after it is disconnected, and once it is connected again. The second needs a database, and is skipped without `TEST_DATABASE_URL`.

```bash
go test -count=1 -v -run 'TestExecute|TestValidate' ./internal/connectors/core/
```

Expected: `TestExecuteComparesAccordingToTheOperator`, `TestExecuteRefusesTypesTheOperatorDoesNotAccept`, `TestExecuteFailsWhenAnOperandIsAbsent` and `TestValidate` all `--- PASS`, then `ok`.

```bash
go test -count=1 -v -run 'TestResolve' ./internal/engine/
go test -count=1 -v -run 'TestConditionComparesResolvedTriggerValues' ./internal/connectors/
```

Expected: `TestResolveSubstitutesPublishedValues`, `TestResolvePreservesTypesAndFormatsTextParams`, `TestResolveNeverRescansOrEvaluatesValues`, `TestResolveNestedValuesAndDefensiveCopies`, `TestResolveFailsBeforeCallingNodeOnMissingOrInvalidReference`, `TestResolveMissingErrorIsDeterministicAcrossParameters` and `TestConditionComparesResolvedTriggerValues` all `--- PASS`, then `ok`.

The engine asks the registry only: `git grep -n "internal/connectors" -- back/internal/engine` finds nothing (exit code 1).

### Observe it (save-time rules)

```bash
cd back && go test -run Validate -v ./internal/workflows/
```

`TestValidateAcceptsEveryValidShape` passes six valid shapes, among them a single reaction without a condition and a condition with an empty branch. `TestValidateRefusesEachBrokenRule` passes fifteen broken workflows, each refused with exactly one problem, which names its step when the rule is about one. `TestValidateReferences` accepts eight workflows with valid references and refuses eleven: ten with one problem naming the step, the parameter and the reference, and a reference to a step of unknown type with the unknown type alone.

## When something happens twice, or a value is missing

[ADR 0003](../decisions/0003-store-each-event-once-and-run-each-reaction-once.md) decides what happens when an occurrence arrives twice or a job runs twice. It is built: the database refuses a second copy, the worker turns an event into runs once each, and a run executed again does not call a step already recorded.

| Case | What happens | Built |
|---|---|---|
| A service sends the same occurrence twice (a retried webhook, a new delivery id for the same body) | stored once: an event is unique on its service, its subscription and the provider's occurrence id (`UNIQUE (service, subscription, provider_id)`) | yes. `TestSaveIgnoresTheSameOccurrence`, and `TestADeliveryReceivedTwiceIsStoredAndQueuedOnce` on the webhook route |
| The job that turns an event into runs runs twice | no second run: a run is unique on its event and its workflow (`UNIQUE (event_id, workflow_id)`) | yes. `TestCreateStartsAWorkflowOncePerEvent`, and `TestAnEventProcessedTwiceQueuesOneRunPerWorkflow` on the job |
| The job that executes a run runs twice | a run that ended is not executed again; a running one resumes: a step already recorded is not called again, and a step in flight when the worker died runs again. No connector passes an idempotency key: neither provider offers one | yes. `TestAJobOfAnEndedOrUnknownRunDoesNothing`, `TestARunKilledAfterItsFirstReactionResumesWithoutCallingItAgain` ([in the worker](#in-the-worker)) |
| Two polls overlap, or a poll and a webhook report the same occurrences | each occurrence is stored once, queued once and starts each workflow that watches it once, whatever the order the occurrences arrive in and however many times their jobs run | yes. `TestOccurrencesReportedTwiceStartEachWorkflowOnce` (`back/cmd/worker`): two concurrent `SaveAll` calls, the one a poll makes, with the same three occurrences in opposite orders, each job run twice, six runs for two workflows. `SaveAll` writes the events in the order of their identity, so two polls never wait for each other's rows (`TestSaveAllOfTheSameOccurrencesInOppositeOrdersFailsForNeither`: 200 events each way; without the order PostgreSQL aborts one poll with `deadlock detected`) |
| An occurrence arrives after its event was deleted | stored as a new event and starts the workflows again: the unique constraint only remembers an event while it is kept. `EVENT_RETENTION` is at least 72 h, longer than the 3 days GitHub redelivers a delivery | yes. `TestAnOccurrenceReceivedAfterItsEventWasDeletedIsStoredAgain`; `TestReadRetentionTakesThirtyDaysAndRefusesLessThanTheTimeGitHubRedelivers` |
| A step references a key the run does not have at run time | fails the run before the node is called (`ErrMissingValue`, naming the parameter and reference), never sends an empty value; values are substituted verbatim in one pass and never evaluated | yes. `TestResolveFailsBeforeCallingNodeOnMissingOrInvalidReference`, `TestResolveMissingErrorIsDeterministicAcrossParameters`, `TestResolveNeverRescansOrEvaluatesValues` (`back/internal/engine/resolve_test.go`); save-time checks also refuse references to undeclared keys (see [References between steps](#references-between-steps)) |

Observe what is built, from `back/`, with a database:

```bash
TEST_DATABASE_URL=… go test -count=1 -v -run 'TestSaveIgnoresTheSameOccurrence|TestCreateStartsAWorkflowOncePerEvent|TestCreateWithoutEventIsNeverADuplicate' ./internal/events/ ./internal/runs/
```

Expected: three `--- PASS` lines, then `ok` for each package. `TestCreateWithoutEventIsNeverADuplicate` checks the other side: runs started without an event (by hand) are never refused as copies of one another.

### Retention of events

An event is kept so that a delivery arriving again is recognised. The worker deletes it once it is old enough: the `purge-events` job is inserted by the queue every hour and when a worker starts, by the one worker River elects leader, so several workers purge once. It deletes the events received strictly before `now - EVENT_RETENTION`, in batches of `events.DeleteBatch` (1000), each batch committed on its own: a purge cut by a stop or an error keeps what it deleted and the next hour carries on.

- `EVENT_RETENTION` is a Go duration (`720h`, not `30d`); empty means 720 h, 30 days, **provisional** until the team has seen the volume of events. Under 72 h the worker refuses to start and names the variable: GitHub redelivers a delivery of the past 3 days, and an event purged before that would start its workflows a second time.
- An event received exactly at the limit is kept; one microsecond older is deleted.
- The runs of a deleted event stay, with their trigger data and no event (`ON DELETE SET NULL`). A `process-event` job still waiting for a deleted event ends with no run ([`TestAnEventDeletedBeforeItsJobQueuesNothing`](#in-the-worker)).

Observe it, from `back/`, with a database:

```bash
TEST_DATABASE_URL=… go test -count=1 -v -run 'DeleteBefore|ThePurge|WorkerPurges|Retention' ./internal/events/ ./cmd/worker/
```

Expected: every test passes. `TestDeleteBeforeKeepsTheEventReceivedAtTheCutoffAndDeletesTheOnesBefore` holds the boundary, `TestAWorkerPurgesTheOldEventsWhenItStarts` runs the real queue with the periodic job, and `TestThePurgeDeletesTheEventsPastTheRetentionAndKeepsTheRunsTheyStarted` checks the kept run. `TestWorkerRefusesToStartWithARetentionShorterThanThreeDays` shows the refusal of `EVENT_RETENTION=71h`.
