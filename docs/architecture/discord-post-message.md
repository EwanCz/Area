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

Whether Discord counts characters or UTF-16 units, and whether it refuses a text of spaces, is **not tried**. A text it refuses fails the step with its status ([errors](#errors)).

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

## Errors

The step fails, and so does the run, with an error that never holds the webhook:

| Case | Error |
|---|---|
| the connection is missing or broken | wraps `connections.ErrBlocked`, and Discord is not called |
| `text` empty, over 2000 characters or not text | `discord: text is empty`, `discord: text is more than 2000 characters`, `discord: text is not text`, before any call |
| the stored webhook cannot be read, or names no server or channel | `discord: the stored webhook cannot be read`, `discord: the stored webhook names no server or channel`, before any call |
| Discord answers anything but `200` | `discord answered <status>`: `400`, `404`, `429`, `500` and `204` are each tested |
| Discord answers `200` without a message id (no id, an empty id, not JSON, an answer over 64 KiB) | `discord answered 200 without the id of the message` |
| no complete answer within the limits of the client | `discord: no complete answer within 15s (HTTP_REQUEST_TIMEOUT)`, |
| Discord unreachable | `discord: ` and the cause, without the address |

The node reports the **status only**: it does not read the error body of Discord, nor the wait of a `429`. It also does not mark the connection broken when the webhook was deleted in the channel (`404`): that, and the rate limits, are the [failures of a post](#what-is-not-done-yet).

Observe it: `TestPostMessageFailsOnEveryAnswerButAMessage` (one case per row, one request each), `TestPostMessageKeepsABlockedConnectionVisible`, `TestPostMessageRefusesAWebhookThatNamesNoChannelBeforePosting`, `TestPostMessageErrorsNeverHoldTheWebhook` (it includes the timeout, checked against `nodetest.WantNamedLimit`).

## No retry

The node asks once. Discord takes no idempotency key, and a timeout or an error answer does not prove the message was not posted, so a retry could post it twice. A run executed twice posts twice: this is the open case of [decision 0003](../decisions/0003-store-each-event-once-and-run-each-reaction-once.md), as for `gmail.send_email`.

Observe it: every case of `TestPostMessageFailsOnEveryAnswerButAMessage` asserts that Discord received exactly one request.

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

- The failures of a post: Discord's error code in the message of the error, the wait of a `429`, and marking the connection broken when the webhook was deleted (`404`), so that the user connects again.
- The name and the avatar of the poster, embeds, files and threads.
- A real post: see above.
