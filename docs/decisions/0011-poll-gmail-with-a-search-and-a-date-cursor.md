# 0011 – Poll Gmail with its search and a date cursor

- **Status:** Proposed
- **Date:** 2026-12-14
- **Defended by:** Noah
- **Linear:** ARE-130

## Context

The trigger `gmail.email_received` starts a workflow when a new email matches a search the user typed, in Gmail's search syntax (`from:billing has:attachment`). Gmail sends no webhook to a server of ours, so something must look. [ADR 0003](0003-store-each-event-once-and-run-each-reaction-once.md) already says an event is stored once under the unique key (service, subscription, provider id) and that a poll advances its cursor only in the transaction that stores the events it found, but it names Gmail's `historyId` as that cursor, and [the extension catalog](../catalog/eng-ext.md) says "Pub/Sub push, backed by a poll". The ticket leaves both open. Four questions follow.

Facts read in Google's documentation on 2026-12-14 (every figure below comes from these pages, none from memory):

- `users.history.list` takes `maxResults`, `pageToken`, `startHistoryId`, `labelId` and `historyTypes[]`, and **no search query**. "A `historyId` is typically valid for at least a week, but in some rare circumstances may be valid for only a few hours"; an invalid one "typically returns an HTTP 404" and the application "should perform a full sync" ([`users.history.list`](https://developers.google.com/workspace/gmail/api/reference/rest/v1/users.history/list), [synchronization](https://developers.google.com/workspace/gmail/api/guides/sync)).
- `users.messages.list` takes `q`, "the same query format as the Gmail search box", which "cannot be used when accessing the api using the `gmail.metadata` scope". `after:` takes a date, read as midnight in the PST timezone, or a number of seconds ([`users.messages.list`](https://developers.google.com/workspace/gmail/api/reference/rest/v1/users.messages/list), [filtering](https://developers.google.com/workspace/gmail/api/guides/filtering)). No page says in which order `messages.list` returns its results, nor which date `after:` compares (the one of the `Date` header or the one Gmail recorded).
- Quotas: 6,000 units per minute per user and 1,200,000 per project. `history.list` costs 2 units, `messages.list` 5, `messages.get` 20 (60 with `format=full` or `raw`) and `messages.send` 100. Past a quota the answer is `403: User rate limit exceeded`, with an exponential backoff advised and no `Retry-After` mentioned ([quotas](https://developers.google.com/workspace/gmail/api/reference/quota)).
- Notifications through Pub/Sub "might be delayed or dropped" ([push notifications](https://developers.google.com/workspace/gmail/api/guides/push), quoted in ADR 0003).

## Why this deserved a record

It fixes the cursor of ADR 0003 for the one service that polls, adds a table, gives the empty scheduler its first job, and decides what an event of Gmail is the identity of. A wrong identity is costly to correct once events and runs exist: two workflows of one user could be deduplicated into one. It affects the connector (Gmail owner), the worker and the scheduler (ENG-ASYNC owner) and the documentation pages that still say otherwise.

## Options considered

### Question 1 – How does the server learn that an email arrived?

**Option 1A – Polling only.**

- Pros: one path to write, test and demonstrate; no Google Cloud topic, no public HTTPS endpoint for Google to call, no `watch` to renew (it expires after seven days, and ADR 0001 records that no service of the product has a subscription that expires).
- Cons: an email is seen at the next poll, not at once.

**Option 1B – Pub/Sub push, backed by a poll.**

- Pros: an email is seen within seconds.
- Cons: Gmail says notifications may be dropped, so the poll must exist anyway and the product carries two paths that report the same email; it needs a topic, a push endpoint reachable from Google and a renewal job; none of this can be shown on a laptop without a tunnel.

### Question 2 – How does a poll find the new emails that match the search?

**Option 2A – `messages.list` with the user's search and a date: `q = "<query> after:<seconds>"`.**

- Pros: Google applies the search, so every Gmail operator works; no `historyId` that expires, so no full-synchronisation path; an overlap between two polls is harmless, since the unique key of ADR 0003 stores a message once.
- Cons: the order of the results is not documented, so a poll must read every page since the cursor, within a bound; `after:` is a date, so what it compares must be checked; a poll costs 5 units even when nothing is new, 20 more per email found.

**Option 2B – `history.list` from a recorded `historyId`, then one search per new message to check the query.**

- Pros: keeps the `historyId` of ADR 0003 and of the ticket; `history.list` costs 2 units.
- Cons: `history.list` cannot apply the search, so each new message of the mailbox costs a second call to learn whether it matches, matching or not; a `historyId` that is too old answers 404 and needs a full-synchronisation path that must itself use the search of 2A.

**Option 2C – `history.list` alone, matching in the server.** Rejected: the Gmail search syntax is evaluated by Google, and rewriting its operators here would never be complete; the ticket asks for "Gmail search syntax".

### Question 3 – What does a poll watch, and where does its cursor live?

A message can match two searches of one user. The events table is unique on (service, subscription, provider id) and does not hold the resource in that identity (ADR 0003), so **the subscription of a Gmail event must say which search found it**: with the account alone, the second workflow's event would be dropped as a duplicate of the first and that workflow would never start.

**Option 3A – One poll per Gmail account and normalised search.** The subscription and the resource of the event, and the row of the cursor, are all this key. Workflows with the same account and search share one poll and one event, whoever owns them (see *Decided after the first draft*: the first draft said "per user", the code never did that). The cursor lives in a new table `poll_cursors`, written in the transaction that stores the events.

- Pros: one Gmail call serves every workflow with the same search; each email is one event per key; the poll uses the token of the oldest enabled workflow's owner whose connection works.
- Cons: a table to add; reconnecting another Gmail account leaves the recorded key stale (see *Decided after the first draft*).

**Option 3B – One poll per workflow, the cursor in `workflow_watches`.**

- Pros: no new table.
- Cons: two workflows with the same search call Gmail twice and store the same email as two events; the cursor shares a row that exists for another purpose.

### Question 4 – Who puts the polls in the queue?

River stays the queue in both options.

**Option 4A – The `scheduler` process, one instance.** It is an insert-only River client, the way `queue.Inserter` is in the API (a client never started, which River documents for this use): a loop reads the due polls in the database and inserts one unique `poll` job per key. The worker takes the job.

- Pros: ADR 0001 already plans this process and Compose already starts it; no change to ADR 0001 or ADR 0006.
- Cons: while it is down, no poll is queued, and a restart is what brings polling back.

**Option 4B – A periodic job of the worker's River client.** The elected leader enqueues periodic jobs, so one worker is leader at a time and another takes over when it dies.

- Pros: no single process whose loss stops polling.
- Cons: River keeps the periodic schedule in memory and starts it over at each change of leader, so the due polls must be read from the database anyway; `back/cmd/scheduler` goes away and ADR 0001 and ADR 0006 are revised for one service.

## Decision

**1A, 2A, 3A and 4A.**

- **Polling only.** No topic, no push endpoint, no renewal.
- **Search and date.** A poll asks `messages.list` for `q = "<the user's search> after:<cursor in seconds>"`, reads every page up to a bound, reads each new message with `messages.get` in the `metadata` format, and stores one event per message, with the Gmail message id as provider id. `full` is never used: it costs three times as much.
- **One poll per (Gmail account, normalised search).** The subscription and the resource of the event are that key; the account is the address Gmail gives for the token of the connection. Enabling the workflow records it in `workflow_watches` and creates the cursor at that time, so no older email starts anything. The cursor lives in `poll_cursors`, and a poll advances it only in the transaction that stores its events (ADR 0003).
- **The scheduler queues the polls.** It runs as its own process, one instance, and inserts one unique `poll` job per key, so two polls of one key do not pile up; the unique key of the events remains what guarantees one run per email.
- **Provisional values:** one poll per key every 60 seconds, set by a variable; 10 pages of 100 messages at most per poll; the cursor starts a few minutes before the poll that reads it, so an email whose date is slightly older than the last poll is still found (5 minutes; the trial below did not measure the delay between a delivery and the search finding it, so the margin stays a guess). A quota error never moves the cursor.
- **Scopes.** `gmail.send` and `gmail.readonly`, as already requested (`gmail.Scopes`): `gmail.metadata` refuses the search, and `gmail.readonly` is the narrowest scope that allows it.
- **The data of an event** (`from`, `subject`, `snippet`, `date`, `message_id`) is the text of a third party. It is stored like every event, never logged, and **not deleted yet**: [ADR 0003](0003-store-each-event-once-and-run-each-reaction-once.md) plans 30 days, deleted by a scheduled job that does not exist on this branch or on `main` (see *Decided after the first draft*).

## Consequences

- Detection takes up to the poll period plus the wait in the queue plus one call of at most 15 seconds (the limit proposed for every third-party call in the pull request that adds the shared HTTP client, not merged yet); the timeline is written with the code and the page that describes it.
- An email found before the cursor's margin is never started; a `Date` header in the past hides nothing, since `after:` compares the delivery time (trial below).
- A poll costs 5 units a minute per key, so a user with ten different searches spends 50 of the 6,000 units a minute. An email found costs 20 units **each time it is read, and it is read 5 or 6 times**: the cursor stands 5 minutes behind the start of the poll that moved it, the poll runs every 60 seconds, and the duplicate is only dropped after `messages.get` (the unique key of the events). Timeline: delivery at t=0, first poll that sees it between t=0 and t=60 s, then one poll per 60 s while the delivery is not older than the cursor's 5 minutes, that is until about t=300 s. The cost is therefore about 100 to 120 units per email, not 20. Computed from the code and the quota page, not measured on a mailbox.
- A quota answer (`403` or `429`), a timeout or a `5xx` leaves the cursor where it was and the poll is tried again; the connection is marked broken only when Google answers `invalid_grant`, as for the token refresh ([life of a connection](../architecture/persistence-model.md#life-of-a-connection)).
- The poll is a job like any other: it runs in the worker, so its timeout, its capacity and its resume after a stop are those of ENG-ASYNC.
- Pages that said otherwise were corrected with the code: the `historyId` cursor in ADR 0003, "Pub/Sub push" in [`eng-ext.md`](../catalog/eng-ext.md), "planned, not yet registered" for `gmail.send_email` and "Not built" for the scheduler in the architecture pages, and `429` alone for the sending quota in [`gmail-send-email.md`](../architecture/gmail-send-email.md).

### Decided after the first draft

- **The bound of 10 pages: the cursor stays.** When a poll reads 1,000 messages and a next page remains, it cannot tell which ones it has not seen (the order is not documented), so it does not move the cursor and logs a warning with the number of pages read. The next poll reads the same window, and the unique key of the events stores nothing twice. The team accepts the residual case on 2026-12-14: with more than 1,000 emails matching one search since the cursor, a poll never finishes and the workflow does not start for the emails past the bound. The product is a student project and a mailbox with that many matches is out of its scope; no client shows this state.
- **A user who reconnects another Gmail account** while workflows are enabled: the key recorded at enabling names the old account. The poll compares the account of the token with the key; when they differ it stops, queues nothing for that key and the user must connect Gmail again with the account the workflow was enabled with (decided 2026-12-14). Still to settle with the code: how the clients show it. `blockedBy` follows the state of a connection, and a connection to another account is working, so the poll must record the stop in a way the workflow list can read.

- **A poll that fails keeps nothing of what it read, and a key with too many matches never heals (decided 2026-12-15, review of the pull request).** `messages.get` costs 20 units and the quota is 6,000 a minute per user, so about 300 messages read in one minute end in a `403` or `429`; the poll then returns an error and stores nothing (as the section above says of any failure), the cursor does not move, and the next poll reads the same window and meets the same wall. The same holds with more than 1,000 matches (the bound of pages): a poll that is `Complete=false` does not move the cursor either, and reading 1,000 messages costs about 20,000 units, over the quota, so it fails first. Because the cursor only moves on a poll that completes, the window only grows: **the key does not recover when the burst ends.** The team keeps this behaviour: a poll that returns what it read before the error (so the cursor could move) and a cursor moved past the oldest message read (which needs the undocumented order of the results to be checked) are not built. The way out is to disable the last workflow that watches the key and enable it again: disabling deletes the cursor and enabling creates a new one at that moment ([how a poll is queued and stored](../architecture/gmail-email-received.md#how-a-poll-is-queued-and-stored)). Derived from reading the code and the tests named there; not tried end to end.
- **One email is read 5 or 6 times** (see the consequence above): not fixed. Listing the ids first and reading only those not yet in `events` would bring the cost back to 20 units an email; it is not done, and the arithmetic of this page is the corrected one.
- **A key is shared by every user who watches the same account and search (decided 2026-12-15).** The key holds the Gmail account and the digest of the search, never a user (the first draft said it did). Two AREA users who reach the same mailbox and enable the same search share one poll, which uses the token of the oldest owner whose connection works. If one of them then loses access (their connection breaks, or they reconnect as another account) but leaves the workflow enabled, the poll of the other still stores the events, `process-event` finds the first workflow through `workflow_watches`, and a run is created whose `trigger_data` holds the sender, subject and snippet of an email of a mailbox that user no longer reaches. Gmail is a `node.Watcher` but not a `node.Rechecker`, so nothing checks the owner again at that point. It needs one mailbox shared between two AREA users. The team accepts it as a limit; the options not taken are a `Recheck` for Gmail (the current account of the owner must be the key's account) and a key per user and account.
- **A cursor can outlive its last watcher (decided 2026-12-15, accepted).** `workflows.Store.Delete` reads the watches of a workflow without locking its row, then deletes it and releases the keys it read; a `Replace` or an `Enable` of the same workflow, which lock the row, can commit in between. The cascade then removes the new watch, only the old key is released, and the cursor of the new key stays. The scheduler queues a poll for it every minute and the worker only logs `no owner could poll`; a later workflow with the same key inherits that old cursor, so it would read from the old date and could start on emails older than its enabling. Read in the code, not reproduced; the window is narrow and the result is permanent. Not fixed. The claim in [the architecture page](../architecture/gmail-email-received.md#how-a-poll-is-queued-and-stored) that a cursor goes with the last workflow holds for a disabling or a deletion that does not race with another change of the same workflow.
- **The poll budget and the period have no guard (decided 2026-12-15, not fixed).** The 4 minutes of reading (`pollBudget`) are not derived from `WORKER_JOB_TIMEOUT` (5 minutes by default): with a job timeout under 4 minutes, the context of the job ends before the budget does, the write of what was read uses the same parent, and nothing is saved. `POLL_PERIOD` has no minimum (a value of `1ms` polls without a pause), and a `429` is not waited out: the next poll is the next period. Keep `WORKER_JOB_TIMEOUT` above 4 minutes and `POLL_PERIOD` at 60 seconds or more.
- **The events are not deleted (found 2026-12-15, to be built in its own pull request).** [ADR 0003](0003-store-each-event-once-and-run-each-reaction-once.md) decides 30 days; no job deletes them yet, and [the persistence model](../architecture/persistence-model.md) says so. An event holds the sender, subject and snippet of an email, and its subscription holds the Gmail address in clear; an event belongs to no user, so deleting a user does not reach it. Until the job exists, those texts stay as long as the database does.

### Still open

- **The normalisation of the search** (surrounding spaces, runs of spaces). Two spellings of one search only poll twice, which is harmless; the exact rule is written with the code.

## How to observe it

The trigger node, the cursor table, the `poll` job and the scheduler are built and tested against a fake Gmail ([page](../architecture/gmail-email-received.md#how-a-poll-is-queued-and-stored)); the trial on a real mailbox was run on 2026-12-14 (below). What is shown, and how:

| Claim | Demonstration |
|---|---|
| `history.list` has no search, `messages.list` finds by `q` and `after:` | the trial below, run on a real mailbox: `TestEmailReceivedAgainstARealMailbox` |
| A poll finds one new matching email once, and the same email twice is one event | `TestTwoPollsOfTheSameEmailsStoreThemOnce` (`./cmd/worker/`), with PostgreSQL and a fake poller; the search itself: `TestPollSearchesTheQueryInParenthesesAfterTheCursorAndReadsEachMessage` (`./internal/connectors/internal/gmail/`) |
| Two searches of one user that match one email give two events | the two keys differ: `TestWatchGivesOneKeyToTwoSpellingsOfASearchAndTwoToTwoSearches`; one message id under two keys is two events: `TestTheSameMessageUnderTwoKeysIsTwoEvents` (`./internal/events/`) |
| A failed poll leaves the cursor in place | `TestAPollThatFailsStoresNothingAndKeepsTheCursor` (a `503` answer; a `403` or `429` is the same path, one error of the service) |
| The scheduler queues one `poll` job per due key | `TestTicksQueueOnePollPerWatchedKeyUntilItEnds` (`./cmd/scheduler/`): not yet a test with two schedulers on one database, since the uniqueness is the queue's |

**The trial** (run on 2026-12-14, one mailbox of a test account, the token of the OAuth 2.0 Playground with the scopes `gmail.send` and `gmail.readonly`): the test sends four emails to the account, the fourth with a `Date` header two days old, polls them, then moves the cursor around their dates. Observe it: `GMAIL_LIVE_ACCESS_TOKEN=<token> go test -count=1 -v -run TestEmailReceivedAgainstARealMailbox ./internal/connectors/internal/gmail/` (from `back/`), which sends four emails to that mailbox and leaves them there. Its output, with the account written `<account>`:

```text
account read from /profile: "<account>", key "<account>/dfa0b62a…"
poll since 2026-12-14T20:32:08+01:00 found 4 emails, complete true
result 0: date 2026-12-14T19:33:12Z subject "AREA live poll … dated" from "<account>" snippet "Sent by TestEmailReceivedAgainstARealMailbox."
result 1: date 2026-12-14T19:33:11Z subject "AREA live poll … #3"
result 2: date 2026-12-14T19:33:10Z subject "AREA live poll … #2"
result 3: date 2026-12-14T19:33:09Z subject "AREA live poll … #1"
after: the second of the latest email (19:33:12Z) finds 1 of the 4 emails
after: one second after the latest email (19:33:13Z) finds 0 of the 4 emails
after: the second of the earliest email (19:33:09Z) finds 4 of the 4 emails
--- PASS: TestEmailReceivedAgainstARealMailbox (12.61s)
```

What it shows:

- **`after:` compares the delivery time, not the `Date` header.** The fourth email says it is two days old and was found by a poll that started a minute before the sending, with the date of its delivery.
- **`after:<seconds>` includes that second**: the email delivered at 19:33:12 is found by `after:` of that second and not by the next one. A cursor that stands on the second of an event reads it again, which the unique key of the events absorbs.
- **The metadata format returns** the sender, the subject, the snippet and the date (`internalDate`), as the trigger publishes them.
- **The order** of the four results was the newest first. Google does not document it, so the poll still reads every page and does not rely on it.
- **Not measured**: the delay between a delivery and the search finding it (the test polls every 2 seconds, up to 15 times, and found the four emails; the whole test lasted 12.6 seconds including the sending), and a mailbox with more than 100 matches, so the page bound is not observed live. The 5-minute margin of the cursor is still a guess, kept for that reason.

## Revisions

- 2026-12-14 – Built: the table `poll_cursors`, the `poll` job in the worker, the scheduler and the registration of `gmail.email_received`. The cursor of a completed poll is its start less 5 minutes (**provisional**), a poll is tried once and queued again by the next period, and the poll uses the token of the first owner of a key whose connection works.
- 2026-12-14 – Both open cases decided with the team: the cursor stays when the bound of pages is reached, and a poll stops when the account of the token is not the one recorded.
- 2026-12-15 – Review of the pull request: the key is the account and the search (no user), an email is read 5 or 6 times, a failed poll keeps nothing and a key with too many matches does not heal, the retention is not built, and three limits are accepted (shared key, cursor race, no guard on the budget and the period).
