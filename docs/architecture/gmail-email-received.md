# Gmail: a new email matches a search

The trigger `gmail.email_received` starts a workflow when a new email that matches a Gmail search arrives in the user's mailbox. It is the node `gmail.EmailReceived` (`back/internal/connectors/internal/gmail/email_received.go`), found by polling (`node.DetectionPolling`): it implements `node.Poller`, which asks Gmail's [`users.messages.list`](https://developers.google.com/workspace/gmail/api/reference/rest/v1/users.messages/list) and `users.messages.get` with the user's access token. The choice of a search and a date cursor is [ADR 0011](../decisions/0011-poll-gmail-with-a-search-and-a-date-cursor.md).

**Not yet usable in a workflow.** The trigger is not registered in `back/internal/connectors/connectors.go`, so `GET /api/about.json` does not list it, and no scheduler job calls `Poll` yet. What exists is the node and its tests, run against a fake Gmail; it has never been run against a real mailbox (ADR 0011, "How to observe it").

Observe what exists, from `back/`: `go test -v -count=1 -run 'EmailReceived|Watch|Poll' ./internal/connectors/internal/gmail/` prints 17 lines `--- PASS`, from `TestEmailReceivedKeepsTheNodeContract` to `TestPollCutsAndCleansWhatAThirdPartyWrote`, then `ok`.

## Parameter and keys

| Parameter | Required | What it takes |
|---|---|---|
| `query` | yes | a Gmail search as typed in the Gmail search box: `from:billing has:attachment` |

It publishes five keys, read by later nodes as `{{ trigger.<key> }}`: `date`, `from`, `message_id`, `snippet`, `subject`. The texts are written by a third party: `from` and `subject` are cut at 1,000 characters (`maxTextRunes`) and the character U+0000, which PostgreSQL refuses, is replaced. A message without a subject publishes an empty one.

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
3. It reads up to 10 pages (`maxPages`, **provisional**) of 100 message ids (`pageSize`, the largest Gmail gives), then each message in the `metadata` format. The same id listed twice is read once; a message deleted between the search and its reading is left out.
4. It returns the occurrences, each with the Gmail message id as its id: the caller stores an event once per id, so two polls that overlap start nothing twice ([ADR 0003](../decisions/0003-store-each-event-once-and-run-each-reaction-once.md)).

`PollResult.Complete` is `false` when the tenth page still had a next one. The order of Gmail's results is not documented, so the poll cannot tell which messages it has not seen: the caller must keep its cursor where it was. A mailbox with more than 1,000 matches since the cursor therefore never completes a poll (accepted in ADR 0011).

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

## What is not done yet

- The trigger is not registered, so no workflow can use it; `about.json` is unchanged.
- The scheduler job that calls `Poll`, the `poll_cursors` table and the cursor that advances with the stored events (ADR 0011) are not built.
- How the clients show a poll stopped by `ErrWatchChanged` is not decided.
- No run against a real mailbox: what `after:` compares, whether the metadata format returns `from`, `subject`, `date` and the snippet, and the order of the results are still read from Google's documentation.
