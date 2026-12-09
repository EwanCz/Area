# AREA

## Contributing

Install the git hooks once after cloning (Conventional Commits and the commit message checks):

```bash
pre-commit install --hook-type pre-commit --hook-type commit-msg
```

## Running with Docker Compose

You need Docker with Compose. From the root of the repository:

```bash
cp .env.example .env              # then change POSTGRES_PASSWORD
docker compose up --build -d --wait
curl http://localhost:8080/api/health   # {"status":"pass"}
docker compose down               # add -v to also delete the database
```

| Service | What it is | Reachable at |
|---|---|---|
| `api` | The HTTP API described in [back/openapi.yaml](back/openapi.yaml) | `http://localhost:8080`, from this machine only; `API_PORT` in `.env` changes the port |
| `worker` | Will run the workflows; for now it connects to the database, then waits | not exposed |
| `scheduler` | Will queue the due jobs; for now it only starts and waits | not exposed |
| `db` | PostgreSQL 16, data kept in the `db-data` volume; used by `migrate`, `api` and `worker` | not exposed; `docker compose exec db psql -U area -d area` |
| `migrate` | Applies the database migrations once, then exits (status `Exited (0)` is normal) | not exposed |

`api`, `worker` and `scheduler` run from one image, built from [back/Dockerfile](back/Dockerfile). `docker compose up -d --scale worker=3` runs three workers. The web client and the Android application are not yet in the stack.

### The database

`POSTGRES_USER`, `POSTGRES_DB` and `POSTGRES_PASSWORD` of `.env` create the database the first time the volume is made; changing them later needs `docker compose down -v`. Compose builds `DATABASE_URL` from them for `api`, `worker` and `migrate`, and the same password is also given to PostgreSQL as it is written. **Use a password of letters, digits and `-` only**: with `@`, `/` or `:` in it, `docker compose up` exits with status 1 and `migrate` shows `lookup ss on 127.0.0.11:53` for the password `p@ss/w:rd`; written percent-encoded (`p%40ss%2Fw%3Ard`), it fails with `password authentication failed for user "area"`. Other characters were not tested.

`migrate` starts once `db` answers, and `api` and `worker` start only after it succeeded. If a migration fails, `docker compose up` exits with status 1, `migrate` shows `Exited (1)` and `api` and `worker` are never started. `api` and `worker` also refuse to start on a database that lacks the migrations of their build:

```bash
docker compose logs migrate        # No migration files to execute  (nothing to apply yet)
docker compose exec db psql -U area -d area -c '\dt atlas_schema_revisions.*'   # the one table Atlas keeps
```

Why it works this way, and how to observe each case: [docs/decisions/0004-apply-the-migrations-once-before-the-back-end-starts.md](docs/decisions/0004-apply-the-migrations-once-before-the-back-end-starts.md). To add a migration: [HOWTOCONTRIBUTE.md](HOWTOCONTRIBUTE.md#adding-a-database-migration).

### GitHub webhooks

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

## Project management

How the team plans and tracks its work (Scrumban, Linear, the weekly sync): [docs/project-management.md](docs/project-management.md).

## Architecture

The decisions taken so far are in [docs/decisions/](docs/decisions/), and the question each member answers with a decision record is in [docs/architecture/questions.md](docs/architecture/questions.md).

## Selected catalogue features

The seven additional features the team selected, why, who owns each, and how to observe each criterion: [docs/catalog/](docs/catalog/README.md).
