# Gmail: a new email matches a search

The trigger `gmail.email_received` starts a workflow when a new email that matches a Gmail search arrives in the user's mailbox. It is the node `gmail.EmailReceived` (`back/internal/connectors/internal/gmail/email_received.go`), found by polling (`node.DetectionPolling`): it implements `node.Poller`, which asks Gmail's [`users.messages.list`](https://developers.google.com/workspace/gmail/api/reference/rest/v1/users.messages/list) and `users.messages.get` with the user's access token. The choice of a search and a date cursor is [ADR 0012](../decisions/0012-poll-gmail-with-a-search-and-a-date-cursor.md).

It is registered in `back/internal/connectors/connectors.go`, so `GET /api/about.json` lists it under the service `gmail`. It was run once against a real mailbox on 2026-12-14 (ADR 0012, [the trial](../decisions/0012-poll-gmail-with-a-search-and-a-date-cursor.md#how-to-observe-it): `TestEmailReceivedAgainstARealMailbox`, which needs `GMAIL_LIVE_ACCESS_TOKEN`); everything else below is observed against a fake Gmail.

Observe the node, from `back/`: `go test -v -count=1 -run 'EmailReceived|Watch|Poll' ./internal/connectors/internal/gmail/` prints 18 lines `--- PASS` and 1 `--- SKIP` (`TestEmailReceivedAgainstARealMailbox`, which needs `GMAIL_LIVE_ACCESS_TOKEN`), then `ok` (run on 2026-12-15). Observe the registration: `go test -v -count=1 -run TestRegistryHoldsTheGmailTriggerThatIsPolled ./internal/connectors/` prints `--- PASS`.

## Parameter and keys

| Parameter | Required | What it takes |
|---|---|---|
| `query` | yes | a Gmail search as typed in the Gmail search box: `from:billing has:attachment` |

It publishes five keys, read by later nodes as `{{ trigger.<key> }}`: `date`, `from`, `message_id`, `snippet`, `subject`. The texts are written by a third party: `from` and `subject` are cut at 1,000 characters (`maxTextRunes`) and the character U+0000, which PostgreSQL refuses, is replaced. A message without a subject publishes an empty one.

`date` is the time Gmail delivered the email (RFC 3339, UTC), never the `Date` header the sender wrote: observed on a real mailbox, where an email dated two days back was published with the date of its delivery.

Observe it: `TestEmailReceivedIsATriggerFoundByPollingThatPublishesFiveKeys`, `TestPollOfAMessageWithoutSubjectPublishesAnEmptyOne`, `TestPollCutsAndCleansWhatAThirdPartyWrote`.

## What is refused when the workflow is saved

`Validate` makes no network call. It refuses a `query` that:

- is empty once its spaces are removed (`is empty`);
- is longer than 500 characters (`maxQueryRunes`, **provisional**): 500 is accepted, 501 is refused;
- holds a `{{ }}` reference: a trigger has no earlier step to take a value from, and the text would be sent to Gmail as typed;
- holds the character U+0000.

Observe it: `go test -v -count=1 -run TestEmailReceivedValidate ./internal/connectors/internal/gmail/` runs one case per rule.

## What an enabled workflow watches

`Watch` asks Gmail for the address of the account the token belongs to (`/profile`) and returns one key, used as both the subscription and the resource: `<account in lowercase>/<SHA-256 of the search, in hexadecimal>`. The search is reduced to its words first, so `from:a  b` and `from:a b` share one key, and two different searches of one user have two keys. The key holds a digest of the search, never the search, so it stays at most 319 characters (254 for the address, a slash, 64 for the digest).

Observe it: `TestWatchKeysThePollByAccountAndSearch`, `TestWatchGivesOneKeyToTwoSpellingsOfASearchAndTwoToTwoSearches`, `TestWatchFailsWhenGmailFailsOrGivesNoAccount`.

## How a poll works

`Poll(ctx, in, watch, since)` returns what arrived after `since`:

1. It reads the account of the token again and compares it with the recorded key. When they differ it returns an error wrapping `node.ErrWatchChanged`, **before any search**: the user reconnected another Gmail account, and the workflow must not start on a mailbox they never chose. The error never holds a token.
2. It searches `(<the search>) after:<since in seconds>`. The parentheses keep an `OR` typed by the user from taking the date with it.
3. It reads up to 10 pages (`maxPages`, **provisional**) of 100 message ids (`pageSize`, the largest Gmail gives), then each message in the `metadata` format. The same id listed twice is read once; a message deleted between the search and its reading is left out, and so is one whose answer cannot be decoded (a Subject longer than the 64 KiB read of an answer, `maxAnswer`): it is logged with its id only, so it cannot stop every later poll. Observe it: `TestPollLeavesOutAMessageDeletedAfterTheSearch` and `TestPollLeavesOutAMessageItsAnswerCannotBeDecodedAndLogsOnlyItsId` (from `back/`, `go test -v -count=1 -run 'LeavesOutAMessage' ./internal/connectors/internal/gmail/`).
4. It returns the occurrences, each with the Gmail message id as its id: the caller stores an event once per id, so two polls that overlap start nothing twice ([ADR 0003](../decisions/0003-store-each-event-once-and-run-each-reaction-once.md)).

`PollResult.Complete` is `false` when the tenth page still had a next one. The order of Gmail's results is not documented, so the poll cannot tell which messages it has not seen: the caller must keep its cursor where it was. A mailbox with more than 1,000 matches since the cursor therefore never completes a poll (accepted in ADR 0012).

Observe it: `TestPollSearchesTheQueryInParenthesesAfterTheCursorAndReadsEachMessage`, `TestPollReadsEveryPageUpToItsBound`, `TestPollGivesAMessageListedTwiceOnce`, `TestPollLeavesOutAMessageDeletedAfterTheSearch`, `TestPollOfAMailboxWithNothingNewReadsNoMessage` (an empty result reads no message), `TestPollStopsBeforeAnySearchWhenTheAccountIsNotTheRecordedOne`.

## Errors

A poll that fails returns the error and **nothing it found**, so the caller keeps its cursor and the next poll finds the same messages again:

| Case | Error |
|---|---|
| the connection is missing or broken | wraps `connections.ErrBlocked`, and Gmail is not called |
| Gmail answers anything but `200` | an error with the status and the reason Google gives |
| the account request answers without an address | `gmail answered 200 without the address of the account` |

`Execute` always fails (`a trigger is not executed`): the engine takes a trigger's keys from its event.

Observe it: `TestPollFailsOnAnyOtherAnswerAndReturnsNothingFound`, `TestPollKeepsABlockedConnectionVisibleAndCallsNothing`, `TestEmailReceivedIsNeverExecuted`.

## How a poll is queued and stored

The mechanism is the generic one of [polling](polling.md): the scheduler queues one `poll` job per key every `POLL_PERIOD`, the worker polls with the token of the oldest enabled workflow that watches the key, and the events and the cursor are written in one transaction. What is Gmail's:

- **The key** is the Gmail account and the digest of the search ([what an enabled workflow watches](#what-an-enabled-workflow-watches)), so two workflows of one user with the same search share one poll and one event, and one email found by two searches is two events (`TestTheSameMessageUnderTwoKeysIsTwoEvents`, `./internal/events/`).
- **The cursor margin** of 5 minutes (**provisional**) is read by `after:`, which compares the delivery time ([ADR 0012](../decisions/0012-poll-gmail-with-a-search-and-a-date-cursor.md#how-to-observe-it)).
- **The delay** of a new email, counted on a timeline: an email is delivered at t=0 just after a poll read the mailbox; the scheduler queues the next poll at t=60 s (`POLL_PERIOD`); a free worker takes it at once and reads the mailbox (one search of 5 units, then one reading of 20 units per message found), which takes seconds and is cut at 4 minutes (`pollBudget`); the events are stored and `process-event` queues the runs at the end of that poll. So the workflow starts about 60 s after the delivery at worst when the worker is free, and up to 60 s plus the 4 minutes of reading when the poll is slow. A poll still running at t=60 s makes the scheduler queue nothing for that key until it ends, so a slow poll can skip a period.

Observe it, with a database (`TEST_DATABASE_URL=…`, from `back/`): `go test -count=1 -v -run TestAPollOfTheRealGmailTriggerReadsTheMailboxWithTheSharedClient ./cmd/worker/` polls the real `gmail.EmailReceived` against a fake Gmail through the worker's own client and stores one event per message; the claims about the queue, the cursor and a failed poll are shown by the tests of [polling](polling.md#observe-it).

## What is not done yet

- The 5-minute margin of the cursor is a guess: the trial did not measure the delay between a delivery and the search finding it, nor a mailbox with more than 100 matches (the page bound).
- Two users who watch the same account and the same search share one key, so one poll serves both; it uses the token of the first owner whose connection works. If one of them loses access but leaves the workflow enabled, the other's poll still starts that workflow, since Gmail has no `Rechecker` (accepted, ADR 0012).
- One poll reads at most 1,000 messages (10 pages of 100); with more matches since the cursor, it never completes (accepted in ADR 0012). A failure in the middle of a poll stores nothing, so about 300 matches since the cursor (20 units each, 6,000 units a minute) fail every poll too, and the key does not recover when the burst ends: disable the last workflow that watches it and enable it again to start a new cursor.
- An email is read 5 or 6 times, about 100 to 120 quota units, because the cursor stands 5 minutes behind and the duplicate is only dropped after the reading (ADR 0012, computed, not measured).
- How the clients show a poll stopped because the token reaches another account (`node.ErrWatchChanged`) is not decided ([polling](polling.md#what-is-not-done-yet)).
