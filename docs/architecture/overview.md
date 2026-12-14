# Architecture overview

## Receiving a webhook

A service that pushes events calls `POST /api/webhooks/{service}`. The API checks the signature on the bytes it received, turns the payload into an event, stores it with its `process-event` job, and answers. No workflow runs inside the request ([ADR 0001](../decisions/0001-run-the-back-end-as-a-modular-monolith.md), [ADR 0003](../decisions/0003-store-each-event-once-and-run-each-reaction-once.md)). The worker does not take these jobs yet: it fetches only the kinds it handles, `run-workflow`, so a `process-event` job waits `available` without consuming an attempt (`TestAProcessEventJobWaitsForItsWorker`).

| You want to… | Look at |
|---|---|
| see the answers of the route | `back/openapi.yaml` |
| change the order of the checks | `back/cmd/api/internal/routes/webhooks/webhooks.go` |
| read the webhooks of a service | `webhook.Receiver` (`back/internal/webhook`), implemented under `back/internal/connectors` |
| change how an event is stored | `back/internal/events` |

Only an opened GitHub pull request is stored (`github.pull_request_opened`). Every other signed event, `ping` included, is answered `200` and dropped.

Limits:

- A body is at most 5 MiB (`maxWebhookBody`), and a whole request has 30 s to arrive (`readTimeout`); the 64 KiB limit of the other routes (`maxBodyBytes`) does not apply under `/api/webhooks/`.
- Every refusal is a problem document with a `code`: `webhook.signature_invalid` (401), `webhook.not_configured` (404), `webhook.body_too_large` (413), `webhook.unreadable` (400) and `webhook.unavailable` (503).
- A save that takes more than 5 s (`saveTimeout`) is answered `503`.
- GitHub signs the body only, not the `X-GitHub-Delivery` and `X-GitHub-Event` headers. The identity of an event is therefore read in the body (`pull_request.id`), so a signed body sent again under a new delivery id is still one event. What is not covered: a signed body is a valid request for as long as the secret does not change, so HTTPS between GitHub and the server is what keeps it from being captured. See [GitHub webhooks](github-webhooks.md#what-identifies-an-event).

Observe it, from `back/`: `TEST_DATABASE_URL=… go test ./cmd/api/internal/... ./internal/events/ ./internal/connectors/...`. `TestWebhookAnswers` covers each refusal and both sides of the 5 MiB limit, `TestADeliveryReceivedTwiceIsStoredAndQueuedOnce` the duplicate, even under a new `X-GitHub-Delivery`, `TestSaveKeepsNoEventWhenItsJobCannotBeQueued` the single transaction, and `go test ./cmd/api/` the slow body (`TestServeGivesUpOnABodyThatNeverEnds`).
