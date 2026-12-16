# Polling the services that send no webhook

A service that sends no webhook (Gmail, whose push needs Google Cloud Pub/Sub) is asked at a regular interval what is new. A trigger that does this implements `node.Poller` (`back/internal/node/node.go`): `Poll(ctx, in, watch, since)` returns the occurrences that happened after `since`, each with the id the service gives it, and whether it read everything it found (`PollResult.Complete`). The choices behind it are in [decision 0011](../decisions/0011-poll-with-a-scheduler-process-and-a-date-cursor.md).

## How a poll is queued and stored

Three parts, each in its own process:

1. **Enabling** a workflow whose trigger is a `node.Poller` records its key in [`workflow_watches`](persistence-model.md#workflow_watches) and creates the cursor of the key in [`poll_cursors`](persistence-model.md#poll_cursors), set to that moment, unless another workflow already watches the key. Nothing older than the enabling starts the workflow. Disabling or deleting the last workflow that watches the key deletes the cursor.
2. **The scheduler** (`back/cmd/scheduler`) queues one `poll` job per key of `poll_cursors` every `POLL_PERIOD` (60 s by default, **provisional**, never below 10 s: the scheduler refuses to start with a shorter one). A job still waiting, running or retrying for a key is not queued twice, and a poll is tried once: when it fails, the next period queues it again.
3. **The worker** works the job (`pollWorker`, `back/cmd/worker/poll.go`). It reads the cursor, then polls with the token of the oldest enabled workflow that watches the key; an owner whose connection is broken, or whose token now reaches another account (`node.ErrWatchChanged`), is passed over for the next one (20 at most). When no owner can poll, nothing is stored and the cursor stays. The occurrences become `events` (one per provider id; the subscription is the key, the resource is the one the polling owner's workflow recorded) and their `process-event` jobs, and the cursor moves, **in one transaction**: a poll that fails or is cut stores nothing and moves nothing.

The cursor moves only when the poll read everything it found, to the start of the poll less 5 minutes (`cursorMargin`, **provisional**), and never backwards. The next poll reads the last 5 minutes again, which stores nothing twice: the events are unique by provider id. So an occurrence dated a little before the poll that could have seen it is still found.

Timeline of a new occurrence, at worst: it happens just after a poll read the service (t=0); the scheduler queues the next poll at `POLL_PERIOD` (60 s); the worker takes the job at once if it is free, then calls the service (up to 4 minutes for the whole reading, `pollBudget`; writing what it read is outside that budget); its `process-event` job then starts the runs. The detection delay is about `POLL_PERIOD` plus the time of the poll, plus the wait in the queue when the workers are busy.

What a poll found is a third party's text and is never logged. The events it stores are deleted once they are older than `EVENT_RETENTION` (720 h, **provisional**) by the `purge-events` job of the worker ([retention of events](workflow-model.md#retention-of-events)).

## Observe it

With a database, from `back/` (`TEST_DATABASE_URL=… go test -count=1 -v -run '<test>' <package>`):

| Claim | Test |
|---|---|
| Each occurrence found is one event with its job; the cursor moves to the start less 5 minutes | `TestAPollStoresWhatItFoundOnceAndMovesTheCursorToItsStartLessFiveMinutes` (`./cmd/worker/`) |
| The same occurrences polled twice are stored once (two overlapping polls) | `TestTwoPollsOfTheSameEmailsStoreThemOnce` (`./cmd/worker/`) |
| A poll that found nothing still moves the cursor | `TestAPollThatFoundNothingStillMovesTheCursor` |
| A poll stopped at its bound stores what it read and keeps the cursor | `TestAPollStoppedAtItsBoundStoresWhatItReadAndKeepsTheCursor` |
| A failed poll stores nothing and keeps the cursor, so no occurrence is lost | `TestAPollThatFailsStoresNothingAndKeepsTheCursor`; the transaction itself: `TestSaveAllWritesNothingWhenAfterFails` (`./internal/events/`) |
| A broken connection or another account passes to the next owner | `TestAnOwnerWhoseConnectionIsBrokenIsPassedOverForTheNextOne`, `TestAnOwnerWhoseTokenReachesAnotherAccountIsPassedOverAndNothingIsStoredWhenAllAre` |
| The reading of a poll is bounded, and what it read is still stored | `TestAPollThatSpentItsReadingBudgetStillStoresWhatItRead` |
| What was found is never logged | `TestWhatAPollFoundIsNeverLogged` |
| The cursor never goes back | `TestAdvanceMovesACursorForwardOnly` (`./internal/polls/`) |
| The first poll starts from the enabling, not from the history | `TestTrackKeepsTheCursorOfAKeyThatIsAlreadyPolled` (`./internal/polls/`): a new key's cursor is "about now"; `TestEnablingAWorkflowWhoseTriggerIsPolledCreatesTheCursorOfItsKey` (`./cmd/api/internal/routes/workflows/`) |
| One job per key while its poll waits or runs, queued again once it is done | `TestQueueKeepsOnePollWaitingPerKeyAndQueuesAgainOnceItIsDone` (`./internal/polls/`), `TestTicksQueueOnePollPerWatchedKeyUntilItEnds` (`./cmd/scheduler/`) |
| `POLL_PERIOD` is at least 10 s | `TestPollPeriodIsRefusedBelowTenSecondsAndAcceptedFromThem` (`./cmd/scheduler/`); `POLL_PERIOD=9s scheduler` exits with status 1 and prints `POLL_PERIOD: 9s is below the minimum of 10s` |
| The cursor exists while a workflow watches the key and goes with the last one | `TestTheCursorOfAPolledKeyLivesAsLongAsAWorkflowWatchesIt`, `TestDeletingAnEnabledPolledWorkflowKeepsTheCursorUntilTheLastOneIsGone` (`./internal/workflows/`) |

## What is not done yet

- The 5-minute margin, the 60 s period and the 4-minute budget are guesses: they are revised by the trial of the first connector that polls on a real service.
- How the clients show a poll stopped by `node.ErrWatchChanged` is not decided: the worker logs it (`no owner could poll`, with the counts) and keeps the cursor, but no screen shows it.
- A poll that cannot complete never moves the cursor, so the window only grows; the way out is to disable the last workflow of the key and enable it again ([decision 0011](../decisions/0011-poll-with-a-scheduler-process-and-a-date-cursor.md#consequences)).
- The cursor of a key can outlive its last workflow when a deletion races with a change of the same workflow (accepted, decision 0011).
- `pollBudget` (4 minutes) is not derived from `WORKER_JOB_TIMEOUT` (5 minutes by default; under 4 minutes nothing is saved), and a quota answer is not waited out: the next poll is the next period.
