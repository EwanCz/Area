# GitHub webhooks

GitHub pushes events to `POST /api/webhooks/github`. The API answers `404` there until `GITHUB_WEBHOOK_SECRET` is set in `.env`. A GitHub App has one webhook URL, so each developer registers their own.

GitHub cannot call `localhost`, so in development it reaches your machine through a tunnel. We use [ngrok](https://ngrok.com), for development only:

- its free plan gives each account one domain that [stays the same](https://ngrok.com/docs/pricing-limits/free-plan-limits), so the URL of your App is set once;
- it is a tunnel, so the signature must be checked against the bytes GitHub sent. [smee.io](https://smee.io), which GitHub's documentation proposes, was set aside because its client decodes the JSON and writes it again before forwarding it (`JSON.stringify` in `smee-client` 5.0.0).

It needs an account, and while it runs, everything the API serves is reachable from the internet: stop it when you are done.

To receive real deliveries on your machine (tried on 2026-12-09 with a real App: opening a pull request answered `200` and stored one event):

1. Create an ngrok account, install the agent, then `ngrok config add-authtoken <your token>`.
2. Start the tunnel to the port of the API (`API_PORT`, 8080 by default): `ngrok http 8080`. It prints your domain.
3. In GitHub, *Settings → Developer settings → GitHub Apps → New GitHub App*: set the webhook URL to `https://<your domain>/api/webhooks/github`, set a webhook secret (`openssl rand -hex 32`), give the repository permission *Pull requests: Read-only* and subscribe to the *Pull request* event.
4. Put the same secret in `GITHUB_WEBHOOK_SECRET`, then `docker compose up -d --build --wait`.
5. Install the App on a test repository and open a pull request. `docker compose logs api` shows `webhook received service=github delivery=<id> type=github.pull_request_opened duplicate=false`, and `docker compose exec db psql -U area -d area -c 'select service, type from events;'` (user and database from `.env.example`) lists one `github` row of type `github.pull_request_opened`.

GitHub does not send a failed delivery again by itself. You can redeliver one of the past 3 days in the App's settings, *Advanced → Recent deliveries*.

To check the route without GitHub, send a signed ping from the root of the repository; it answers `200`, and `401` with any other signature:

```bash
secret=$(grep '^GITHUB_WEBHOOK_SECRET=' .env | cut -d= -f2-)
signature=$(printf '{}' | openssl dgst -sha256 -hmac "$secret" | awk '{print $NF}')
curl -i -X POST http://localhost:8080/api/webhooks/github \
  -H 'X-GitHub-Event: ping' -H "X-Hub-Signature-256: sha256=$signature" --data-binary '{}'
```

## What identifies an event

An event is identified by the installation of the App and `pull_request.id`, read in the signed body. GitHub signs the body only, not `X-GitHub-Delivery`, so a header-based id would let someone who captured a signed delivery send it again under a new GUID and get a second event. A redelivery from the App's settings carries the same body, so it is recognized too.

Observe it, from `back/`, with a PostgreSQL reachable at `TEST_DATABASE_URL`: `go test ./cmd/api/internal/routes/webhooks/ -run TestADeliveryReceivedTwiceIsStoredAndQueuedOnce` sends the same signed body twice with two different `X-GitHub-Delivery` values and expects one event and one job (it fails with `events = 2, jobs = 2` when the id is read from the header), and `go test ./internal/connectors/internal/github/ -run TestParseGivesTheSameIDWhateverTheDeliveryHeader` the id read from the body.
