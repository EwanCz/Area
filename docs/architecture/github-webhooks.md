# GitHub webhooks

GitHub pushes events to `POST /api/webhooks/github`. The API answers `404` there until `GITHUB_WEBHOOK_SECRET` is set in `.env`. A GitHub App has one webhook URL, so each developer registers their own.

GitHub cannot call `localhost`, so in development it reaches your machine through a tunnel. We use [ngrok](https://ngrok.com), for development only:

- its free plan gives each account one domain that [stays the same](https://ngrok.com/docs/pricing-limits/free-plan-limits), so the URL of your App is set once;
- it is a tunnel, so the signature must be checked against the bytes GitHub sent. [smee.io](https://smee.io), which GitHub's documentation proposes, was set aside because its client decodes the JSON and writes it again before forwarding it (`JSON.stringify` in `smee-client` 5.0.0).

It needs an account, and while it runs, everything the API serves is reachable from the internet: stop it when you are done.

To receive real deliveries on your machine (tried on 2026-12-09 with a real App: opening a pull request answered `200` and stored one event):

1. Create an ngrok account, install the agent, then `ngrok config add-authtoken <your token>`.
2. Start the tunnel to the port of the API (`API_PORT`, 8080 by default): `ngrok http 8080`. It prints your domain.
3. In GitHub, *Settings → Developer settings → GitHub Apps → New GitHub App*: set the webhook URL to `https://<your domain>/api/webhooks/github`, set a webhook secret (`openssl rand -hex 32`), give the repository permission *Pull requests: Read and write* that the GitHub nodes need ([setting up the App](setting-up-github-and-gmail.md#1-register-the-github-app)) and subscribe to the *Pull request* event.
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

## The trigger of an opened pull request

`github.pull_request_opened` (`back/internal/connectors/internal/github/pull_request_opened.go`) is the trigger of the MVP workflow. It takes one parameter, `repository`, typed as `owner/name`: an owner of 1 to 39 letters, digits and hyphens that starts with a letter or a digit, then a name of 1 to 100 letters, digits, `.`, `_` and `-`, other than `.` and `..`. A workflow whose trigger holds anything else, a number or a `{{ }}` reference included, is refused when it is saved. The repository is not listed from the user's account yet: the builder will need a route that lists them.

`Parse` turns a delivery into an event only for the event `pull_request` with `action: opened`. Every other action (`closed`, `edited`, `synchronize`, `reopened`, `ready_for_review`, `converted_to_draft`…) is answered `200` and stored nowhere. A draft is opened too, so it starts the trigger; GitHub sends `ready_for_review` when it leaves draft, which is ignored, so a pull request counts once. The event publishes seven keys, the ones the trigger declares, which later steps read as `{{ trigger.<key> }}`:

| Key | Type | Read from |
|---|---|---|
| `repository` | string | `repository.full_name` |
| `number` | number | `number` |
| `title` | string | `pull_request.title` |
| `author` | string | `pull_request.user.login` |
| `base_branch` | string | `pull_request.base.ref` |
| `url` | string | `pull_request.html_url`, the page of the pull request |
| `draft` | boolean | `pull_request.draft`; a workflow that must skip drafts tests it in its condition, `{{ trigger.draft }}` `equals` `false` |

A payload without `pull_request.html_url` is refused with `400`, like one without the other members. The trigger's `Matches` (`node.Matcher`) accepts an event of the same repository, compared without regard to case since GitHub's names are case-insensitive.

Not yet: nothing turns an event into a run. The event is stored and its `process-event` job queued, but the job is not written, so opening a pull request must start the matching workflows once it is; that job must also check that the user can see the repository, since `Matches` compares names only. GitHub sends nothing, and nothing is logged, when the App is not installed on the repository or lacks the *Pull requests* permission.

Observe it, from `back/`:

- `go test -v -run 'Fixture|EveryOtherAction|KeysOfItsTrigger' ./internal/connectors/internal/github/` reads `testdata/pull_request_opened.json`, the payload GitHub documents for an opened pull request: the seven keys with the values of the file, a draft with `draft` true, six other actions ignored, and the keys of the event equal to those of the trigger; `go test -v -run 'TestParseRefusesWhatItCannotRead/no_html_url' ./internal/connectors/internal/github/` refuses a payload without `html_url`.
- `go test -v -run 'Validate|Matches' ./internal/connectors/internal/github/` checks owners of 39 and names of 100 characters accepted, 40 and 101 refused, and the matching rules; `go test -v -run OpenedPullRequest ./internal/connectors/` checks that the registry holds the trigger and that a workflow referencing `{{ trigger.url }}` is valid while `{{ trigger.body }}` is refused.
- With the stack running and `GITHUB_WEBHOOK_SECRET` set, from the root of the repository, deliver the fixture signed with your secret; it answers `200`, and the event holds the seven keys:

  ```bash
  secret=$(grep '^GITHUB_WEBHOOK_SECRET=' .env | cut -d= -f2-)
  fixture=back/internal/connectors/internal/github/testdata/pull_request_opened.json
  signature=$(openssl dgst -sha256 -hmac "$secret" < "$fixture" | awk '{print $NF}')
  curl -i -X POST http://localhost:8080/api/webhooks/github -H 'X-GitHub-Event: pull_request' \
    -H "X-Hub-Signature-256: sha256=$signature" --data-binary @"$fixture"
  docker compose exec db psql -U area -d area -Atc "select type, data from events;"
  # github.pull_request_opened|{"url": "https://github.com/Codertocat/Hello-World/pull/2", "draft": false, "title": "Update the README with new information.", "author": "Codertocat", "number": 2, "repository": "Codertocat/Hello-World", "base_branch": "master"}
  ```
- `curl -s localhost:8080/api/about.json` lists the trigger under `github`, with `"kind": "action"`, `"detection": "webhook"`, the parameter `repository` and the seven keys.
