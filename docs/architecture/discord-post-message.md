# Discord: post a message

The REAction `discord.post_message` posts a message in the Discord channel the user chose when they [connected Discord](connecting-a-service.md#discord-a-webhook-in-one-channel). It is the node `discord.PostMessage` (`back/internal/connectors/internal/discord/post.go`), registered in `back/internal/connectors/connectors.go`, so `GET /api/about.json` lists it under the service `discord`. It posts through the webhook Discord created with the consent, with the shared HTTP client the engine gives every node (5 s to connect and 15 s for the whole call by default, [calls to third parties](overview.md#calls-to-third-parties)).

Observe it, from `back/`: `go test -v -count=1 -run TestEveryRegisteredNodeKeepsTheContract ./internal/connectors/` prints `--- PASS: TestEveryRegisteredNodeKeepsTheContract/discord.post_message`. `about.json` is generated from the same registry (`TestGenerateServicesMirrorsTheRegistry`).

**Nothing here was observed at the real Discord yet.** Every answer of Discord below comes from a fake server written from the issue and Discord's documentation; the [live test](#posting-in-a-real-channel) is what settles it.

## Parameter and key

| Parameter | Required | What it takes |
|---|---|---|
| `text` | yes | the message: text with at least one character that is not a space, 2000 characters at most |

The node has no `channel` parameter: the webhook is the channel. To post elsewhere, the user connects Discord again and picks another channel, which replaces the connection.

It publishes `message_url`, the page of the message: `https://discord.com/channels/<server id>/<channel id>/<message id>`. The server and the channel come from the stored webhook, the message id from Discord's answer. Later nodes read it as `{{ <step id>.message_url }}`.

## What is refused when the workflow is saved

`Validate` makes no network call. For a `text` written as is, with no `{{ }}` reference, it refuses:

- more than 2000 characters (`is more than 2000 characters`), counted in characters, not bytes: 2000 `é` or 2000 `😀` pass, 2001 do not;
- nothing but spaces and line breaks (`is empty`). An empty text is refused as a missing parameter (`is required`).

A text holding a reference is checked when the run starts, once its value is known, since a substituted value was never validated: the same rules, and the step fails before any call to Discord.

Whether Discord counts characters or UTF-16 units, and whether it refuses a text of spaces, is **not tried**. A text it refuses fails the step with the code `discord.message_refused`, or with its status ([when Discord refuses](#when-discord-refuses-or-does-not-answer)).

Observe it: `go test -v -count=1 -run 'TestPostMessageValidate|TestPostMessageChecksTheTextAgainWhenTheRunStarts|TestAWorkflowRefusesAMessage' ./internal/connectors/...` runs one case per rule above, including the lengths 0, 1, 2000 and 2001; the refused texts of the second test reach the fake Discord not at all.

## What it sends

One request, `POST https://discord.com/api/webhooks/<webhook id>/<webhook token>?wait=true`, with `Content-Type: application/json` and the body

```json
{"content": "<text>", "allowed_mentions": {"parse": []}}
```

- `wait=true` makes Discord answer with the message it created. Without it, Discord answers `204` and no message, and there would be no `message_url`.
- `allowed_mentions.parse` is always the empty list, never `null`. The text is posted as it is, so `@everyone`, `@here`, `<@42>` and `<@&7>` appear as words, and the issue states that none of them notifies anyone. A value substituted from an earlier node, such as the title of a pull request, is never interpreted. That Discord pings nobody was **not observed**: the live test posts `@everyone` for that.
- The stored values `id` and `token` are escaped before they enter the path, so a value holding `/`, `?` or `..` cannot name another address.
- The token of the webhook is part of the address. No error the node returns holds the address, and the run record holds the parameters (`text`) and the keys, never the webhook. A failed call reports the cause only (`connection refused`, `no complete answer within 15s`).

Observe it: `go test -v -count=1 -run 'TestPostMessageSendsTheRequestOfTheIssue|TestPostMessageCannotPingAnyone|TestPostMessageKeepsTheStoredWebhookInsideItsPath|TestPostMessageErrorsNeverHoldTheWebhook' ./internal/connectors/internal/discord/`. The first compares the method, the path, the query, the content type and the whole body with what the issue asks; the last one searches the error of seven ways of failing (Discord unreachable, no answer in time, a body that breaks, a `500`, an unreadable webhook, a webhook without id, a source that fails) for the token and for `/webhooks/`.

## How the node gets the webhook, and why not the token

A node reads only its `node.Input`. The webhook is stored encrypted with the connection, and the engine hands it to the node as `Input.Webhook`, which `connections.Store.Webhook` serves (`back/internal/connections/tokens.go`). The node never calls `Input.Token`.

The reason is the access token of this scope, which expires after 7 days. `Input.Token` refreshes an expired token, and a refresh Discord refuses marks the connection **Not working**, although the webhook still posts. `Store.Webhook` reads the connection and decrypts it: it contacts no provider and marks nothing. It returns an error wrapping `connections.ErrBlocked` when the connection is missing or broken, so a run of a user who disconnected Discord fails as the other services do.

Observe it:

- `go test -v -count=1 -run 'TestWebhook' ./internal/connections/` (needs `TEST_DATABASE_URL`): a connection whose access token expired 8 days ago gives its webhook, and its row is unchanged and not broken.
- `go test -v -count=1 -run TestAWorkflowPostsInTheChannelOfAConnectionWhoseAccessTokenExpired ./internal/connectors/` (needs `TEST_DATABASE_URL`) runs a workflow with the real engine, the real store and the real node, on a connection whose access token expired 8 days ago. The engine has no token source, so a call to `Token` would fail the step. The fake Discord receives `/api/webhooks/123/webhook-secret?wait=true` and the body `{"content":"PR by octocat","allowed_mentions":{"parse":[]}}`, and the step publishes `https://discord.com/channels/789/456/9001`.
- `TestPostMessageSendsTheRequestOfTheIssue` and the others hand the node a `Token` that fails the test when called.

## When Discord refuses or does not answer

Each answer of Discord has its own outcome. The step fails (and so does the run) with an error that never holds the webhook, and, when Discord's answer says why, with a **code** (`errorCode` of a step in [`openapi.yaml`](../../back/openapi.yaml), `node.Failure` in the Go code) that the web client translates, in English and in French, in the history of the runs. The text stays next to it, in English, for a client that does not know the code.

| Discord answers | Meaning | What the run records | Connection | Test |
|---|---|---|---|---|
| `429` | rate limited: the message was **not** posted | the node waits what Discord asks and posts again; after the bounds below, the step fails with `discord.rate_limited` | untouched | `TestARateLimitedPostIsPostedAgainAfterTheWaitDiscordAsks` (`429` then `200`: 2 requests, one message), `TestARateLimitThatKeepsComingBackFailsAfterThreeRetries` (4 requests, nothing posted), `TestARunRecordsWhyDiscordRefusedAPostAndBreaksTheConnectionWhenTheWebhookIsGone/429_for_good` |
| `404` with the code `10015` (unknown webhook) | the webhook was deleted at Discord | `connection.webhook_deleted` | marked **broken** with that reason: the user connects Discord again | `TestADeletedOrRefusedWebhookIsReportedAsAConnectionFailure`, `TestARunRecordsWhyDiscord…/404,_code_10015`, `TestAWebhookDiscordRefusesMarksItsConnectionBroken` |
| `401` | Discord refuses the token of the webhook | `connection.webhook_refused` | marked **broken** with that reason | same tests, `/401` |
| `400` | Discord refuses the message | `discord.message_refused`, with Discord's reason in the text | untouched | `TestAMessageDiscordRefusesFailsTheStepWithItsReason` (empty, `Invalid Form Body` for a text too long, no reason, a reason of 200 and of 250 characters) |
| `5xx`, no complete answer within the limits, a dropped connection, a `200` whose body breaks | the outcome is **unknown**: the message may have been posted | `discord.outcome_unknown`; **never retried** | untouched | `TestAnAnswerThatDoesNotProveTheMessageWasNotPostedIsNeverRetried` (one request each), `TestARunRecordsWhyDiscord…/500` |
| a text empty after substitution, or over 2000 characters | refused before any call | `discord.message_refused` | untouched | `TestAMessageTheNodeRefusesCarriesTheCodeOfARefusedMessage` (0, spaces only, 1, 2000 and 2001 characters; no request for the refused ones) |
| any other answer (`403`, another `404`, `204`, …) | not told apart | no code: `discord answered <status>` | untouched | `TestPostMessageFailsOnEveryAnswerButAMessage`, `TestADeletedOrRefusedWebhookIsReportedAsAConnectionFailure` |

A `5xx` is only the status `500` to `599`: `499` and `600` carry no code.

### What a `429` costs: the wait, and its bounds

A `429` carries the wait twice, in the header `Retry-After` and in the field `retry_after` of the body, in seconds and possibly with a fraction. The node reads the body first, then the header; a value that is not a finite number of 0 or more (`-1`, `soon`, `NaN`, an HTTP date) is no wait, and the step fails with `discord.rate_limited` without waiting or guessing one. A wait of 0 posts again at once, and counts as a retry.

- **At most 3 retries** (`maxRetries`), so 4 posts: a message limited 3 times and then accepted is posted; a fourth `429` fails the step. Nothing is posted in that case.
- **At most 15 s of waiting in all**, the request limit of the HTTP client the engine gives the node (`HTTP_REQUEST_TIMEOUT`, [calls to third parties](overview.md#calls-to-third-parties)); it is 15 s when the limit is not set. A wait of exactly what is left is made, one millisecond more is not: `Retry-After: 15` waits, `15.001` fails at once, `300` fails at once, and two waits of 8 s fail at the second. A step holds a worker for 75 s at most (4 posts of 15 s at most, and the waits).
- **The wait ends with the context.** When the worker stops, the step is cut and not recorded, so the run resumes later; posting again is safe, since a `429` proves nothing was posted.

Observe it: `TestTheWaitIsTheOneDiscordAsksOrTheStepFails` (the 16 ways of asking), `TestTheStepNeverWaitsMoreThanAnHTTPCall`, `TestTheWaitFollowsTheRequestLimitOfTheClient`, `TestTheWaitEndsWhenTheContextDoes`. The tests give the node a `sleep` that records instead of waiting, so none of them waits for real, except the last one, which cuts a real wait of 10 s after 50 ms.

Two workflows posting in the same channel at once share nothing in the node: each one is limited and waits on its own (`TestTwoPostsInTheSameChannelAtOnceEachPostOnce`, run with `-race`). A webhook has its own limit at Discord, per channel, so there is no limit shared between users here.

### A webhook that Discord does not accept any more

After a `404` with the code `10015` or a `401`, the engine marks the connection broken (`Engine.Break`, wired in `back/cmd/worker/engine.go` to `connections.Store.BreakWebhook`). The services page then shows Discord as **Not working** with the reason, and the workflows that post fail before their first node until the user connects again ([life of a connection](persistence-model.md#life-of-a-connection)). The connection is marked only if it still holds the webhook that failed: a user who connected again meanwhile keeps the new webhook. Two failures at once mark it once, and an already broken connection keeps its first reason.

Observe it: `TestAWebhookDiscordRefusesMarksItsConnectionBroken`, `TestAWebhookThatNoLongerIsTheStoredOneBreaksNothing`, `TestBreakingAMissingOrBrokenConnectionIsNotAnErrorAndKeepsTheFirstReason`, `TestTwoBreaksAtOnceMarkTheConnectionOnce` (`go test -v -run 'Webhook|Break' ./internal/connections/`, needs `TEST_DATABASE_URL`), and through a whole run with the real node, store and engine: `TestARunRecordsWhyDiscordRefusedAPostAndBreaksTheConnectionWhenTheWebhookIsGone`, `TestAConnectionBrokenByADeletedWebhookBlocksTheNextRuns` (`go test -v -run 'TestARun|TestAConnectionBroken' ./internal/connectors/`).

### The other failures

| Case | Error |
|---|---|
| the connection is missing or broken | wraps `connections.ErrBlocked`, and Discord is not called (`TestPostMessageKeepsABlockedConnectionVisible`) |
| `text` not text | `discord: text is not text`, before any call |
| the stored webhook cannot be read, or names no server or channel | `discord: the stored webhook cannot be read`, `discord: the stored webhook names no server or channel`, before any call (`TestPostMessageRefusesAWebhookThatNamesNoChannelBeforePosting`) |
| Discord answers `200` without a message id (no id, an empty id, not JSON, an answer over 64 KiB) | `discord answered 200 without the id of the message`, no code |
| no complete answer within the limits of the client | `discord: no complete answer within 15s (HTTP_REQUEST_TIMEOUT)`, with the code `discord.outcome_unknown` |
| Discord unreachable | `discord: ` and the cause, without the address, with the code `discord.outcome_unknown` |

### What is read of Discord's answer, and what never appears

The body of every answer is read through `httpclient.ReadAnswer`, at most 64 KiB (`maxAnswer`, the bound of the Gmail node, which calls the same function). Of an error body the node keeps only Discord's `message` (and, for an `Invalid Form Body`, the message of the field `content`), cut at 200 characters (`maxReason`). A reason that repeats the token or the address of the webhook is replaced by `Discord gave no reason that can be shown`. No error holds the address of the webhook: `TestNoFailureOfAPostHoldsTheWebhook` makes Discord echo the token and the address in each kind of answer, and `TestPostMessageErrorsNeverHoldTheWebhook` searches the errors of seven ways of failing.

### The codes

| Code | Of | Meaning for the user (web client) |
|---|---|---|
| `discord.rate_limited` | the step | Discord kept limiting the channel; nothing was posted |
| `discord.message_refused` | the step | the message is refused (empty, or over 2000 characters); nothing was posted |
| `discord.outcome_unknown` | the step | Discord did not answer in time or failed; the message may or may not have been posted, and is not posted again |
| `connection.webhook_deleted` | the step, and `reason` of the connection | the webhook of the channel was deleted at Discord; connect Discord again |
| `connection.webhook_refused` | the step, and `reason` of the connection | Discord refuses the webhook; connect Discord again |

Observe it: `TestEveryCodeOfAFailureIsInTheContract` checks that `openapi.yaml` lists the five. In the web client, `npx vitest run src/workflows/WorkflowPage.test.tsx -t 'tells why a post failed'` shows each code in English and in French in the run history, and `npx vitest run src/services/ServicesPage.test.tsx -t 'webhook'` the two reasons on the services page.

## No retry after an unknown outcome

After a `5xx`, a timeout or a dropped connection the node asks once. Discord takes no idempotency key, and these do not prove the message was not posted, so a retry could post it twice. The step is recorded as failed, so a run executed again does not post again: it ends with the same error ([decision 0003](../decisions/0003-store-each-event-once-and-run-each-reaction-once.md)). What stays open is a crash after Discord posted and before the step is recorded: the run executes the step again and posts twice, as for `gmail.send_email`.

Observe it: `TestAnAnswerThatDoesNotProveTheMessageWasNotPostedIsNeverRetried` asserts that Discord received exactly one request for a dropped connection, a body that breaks, no answer in time, and a `500`, `502`, `503`, `504` and `599`.

## Posting in a real channel

`TestPostMessageToARealChannel` posts one message through the real Discord API. It is skipped unless two variables are set, and **has not been run against Discord yet**:

- `DISCORD_LIVE_WEBHOOK_URL`: the address of a webhook made by hand in the settings of a channel (Edit Channel, Integrations, Webhooks, New Webhook, Copy Webhook URL), `https://discord.com/api/webhooks/<id>/<token>`;
- `DISCORD_LIVE_CHANNEL`: `<server id>/<channel id>`, taken from the address of the channel in the browser (`https://discord.com/channels/<server id>/<channel id>`), since the address of a webhook does not hold them.

```bash
cd back
DISCORD_LIVE_WEBHOOK_URL=<address> DISCORD_LIVE_CHANNEL=<server id>/<channel id> \
  go test -v -count=1 -run TestPostMessageToARealChannel ./internal/connectors/internal/discord/
```

Without them it prints `--- SKIP: TestPostMessageToARealChannel` with `DISCORD_LIVE_WEBHOOK_URL and DISCORD_LIVE_CHANNEL are not set`. With them it must log `posted, message_url https://discord.com/channels/<server id>/<channel id>/<message id>`; the message `AREA live test: café ✓ @everyone` then appears in the channel without notifying anyone, and the address opens it. The webhook is the user's own: delete it in the channel's settings afterwards.

## What is not done yet

- The name and the avatar of the poster, embeds, files and threads.
- A real post, and a real rate limit: the answers of Discord above, `429` included, come from a fake server written from Discord's documentation; whether a real `429` carries `retry_after` as the tests assume was **not observed**. See above for the test that posts through the real API.
