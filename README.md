# AREA

AREA is an automation platform in the spirit of IFTTT and Zapier. A user connects the Services they use, then builds a **workflow**: it starts on an **Action** a Service detects — a pull request opened, an email received — and runs the **REActions** that answer it, optionally behind one condition with two branches. The application server owns every rule: it detects the Actions on its own, with no client open, validates each workflow when it is saved, and runs it. The web client is the only place a workflow is built; the Android client lists, enables, disables and monitors them. Both talk to the server through one contract, [back/openapi.yaml](back/openapi.yaml).

## Deployed instance

The stack built from `main` is deployed at **`https://area.eperoz.fr`**:

| What | Where |
|---|---|
| Web client | `https://area.eperoz.fr/` |
| HTTP API | `https://area.eperoz.fr/api/` (for example `https://area.eperoz.fr/api/health`) |
| Browsable API interface (Swagger UI) | `https://area.eperoz.fr/docs/` |
| OpenAPI description | `https://area.eperoz.fr/api/openapi.yaml` |

Observe it:

```bash
curl -sS https://area.eperoz.fr/api/health                 # {"status":"pass"}
curl -sSI https://area.eperoz.fr/docs/ | head -1           # HTTP/2 200
curl -sS https://area.eperoz.fr/api/openapi.yaml | head -3 # openapi: 3.0.3 / info: / title: AREA API
```

## Repository layout

| Path | Holds |
|---|---|
| [back/](back/) | Go application server (`cmd/api`, `cmd/worker`, `cmd/scheduler`), workflow engine, connectors, PostgreSQL migrations and [back/openapi.yaml](back/openapi.yaml) |
| [front/web/](front/web/) | React, Vite and TypeScript web client, generated API client, and its nginx proxy ([front/web/nginx.conf](front/web/nginx.conf)) |
| [front/mobile/](front/mobile/) | Android client (not implemented yet) |
| [docs/](docs/) | architecture, decision records (ADRs), technology comparisons, catalog criteria and project management |
| [compose.yaml](compose.yaml) | Docker Compose stack running `migrate`, `api`, `worker`, `scheduler`, `web` and `db` |
| [Makefile](Makefile) | local build and test targets (`server`, `web`, `tests`, `clean`, `fclean`, `re`) |

## Requirements

Running the stack needs **Docker with Compose**, and nothing else: the back end, the migrations, the database and the web client all come from images Compose builds. The commands below were last run with Docker 29.10.2 and Docker Compose 5.8.1.

Working on the code outside Docker needs Go 1.26 or later, Node and npm (the web client was last built with Node 26.15.0 and npm 12.2.3, and its CI runs Node 26), Make and pre-commit: see [HOWTOCONTRIBUTE.md](HOWTOCONTRIBUTE.md#setting-up-your-environment).

## Setup

```bash
cp .env.example .env
```

Then set in `.env`:

- `POSTGRES_PASSWORD`, with **letters, digits and `-` only** ([The database](#the-database) says what other characters do);
- `TOKEN_ENCRYPTION_KEY`, to what `openssl rand -base64 32` prints.

`.env` is ignored by git, and it is the only file to edit before starting.

| Variable | Read by | What it sets |
|---|---|---|
| `POSTGRES_USER`, `POSTGRES_DB`, `POSTGRES_PASSWORD` | Compose, for `db` and for the `DATABASE_URL` it builds for `migrate`, `api` and `worker` | the database, created the first time the volume is made |
| `TOKEN_ENCRYPTION_KEY` | Compose, for `api` and `worker`, and both started outside Compose | required: the key that encrypts the tokens of the connected services in the database ([ADR 0010](docs/decisions/0010-encrypt-the-tokens-of-the-connected-services.md)), 32 bytes in base64. Losing or changing it makes every user connect their services again |
| `API_PORT` | Compose, for `api` | the port the API answers on, on this machine (default `8080`) |
| `WEB_PORT` | Compose, for `web` | the port the web client answers on, on this machine (default `5173`) |
| `API_ADDR` | a back-end binary started outside Compose | the address it listens on (default `:8080`); Compose passes `:8080` itself |
| `DATABASE_URL` | a back-end binary started outside Compose | the database it connects to; Compose ignores it and builds its own |
| `REQUIRE_ACCOUNT_CONFIRMATION` | `api`, through Compose or started outside it | `true` or unset (default): an unconfirmed account cannot log in (`403`) until it opens the link of its confirmation email. `false`: it can. Any other value stops the API at start-up; its log says `account confirmation required=true` or `required=false` |
| `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_FROM` | `worker`, through Compose or started outside it | the server that sends the confirmation emails, and the address they come from. Compose sends them to its Mailpit while `SMTP_HOST` is empty; outside Compose, an empty `SMTP_HOST` sends none. See [Confirmation emails](#confirmation-emails) |
| `CONFIRMATION_URL` | `worker`, through Compose or started outside it | the page of the web client the link of a confirmation email opens (default `http://localhost:<WEB_PORT>/confirm`); required, as an `http` or `https` address, once `SMTP_HOST` is set |
| `MAILPIT_PORT` | Compose, for `mailpit` | the port of Mailpit's inbox on this machine (default `8025`) |
| `GITHUB_WEBHOOK_SECRET` | Compose, for `api` | optional: the secret of the webhook of a GitHub App. While it is empty, `POST /api/webhooks/github` answers `404`. Setting up an App and receiving its events: [docs/architecture/github-webhooks.md](docs/architecture/github-webhooks.md) |
| `GITHUB_CLIENT_ID`, `GITHUB_CLIENT_SECRET` | Compose, for `api` and `worker` | optional: the client id and secret of the same GitHub App. While either is empty, nobody can connect GitHub, disconnecting it deletes the stored tokens but does not revoke them at GitHub, and an expired GitHub token cannot be refreshed |
| `GMAIL_CLIENT_ID`, `GMAIL_CLIENT_SECRET` | Compose, for `api` and `worker` | optional: the client id and secret of the Google OAuth client used for Gmail. While either is empty, nobody can connect Gmail and an expired Gmail token cannot be refreshed |
| `DISCORD_CLIENT_ID`, `DISCORD_CLIENT_SECRET` | Compose, for `api` and `worker` | optional: the client id and secret of the Discord application. While either is empty, nobody can connect Discord, and disconnecting it deletes the stored credentials but does not delete the webhook at Discord |
| `WORKER_JOB_TIMEOUT`, `WORKER_RESCUE_AFTER` | `worker`, through Compose or started outside it | optional, Go durations (`5m`, `90s`): how long one attempt of a job may run before its run is recorded failed (default `5m`), and how long a job stays `running` before the queue takes it back from a worker that died (default `6m`). `WORKER_RESCUE_AFTER` must be longer than `WORKER_JOB_TIMEOUT`: otherwise, or with a value that is not a positive duration, the worker exits with status 1 and names the variable ([ENG-ASYNC](docs/catalog/eng-async.md)) |
| `POLL_PERIOD` | `scheduler`, through Compose or started outside it | optional, a Go duration (`60s`, `2m`): how often the scheduler queues the poll of each key a workflow watches by polling (default `60s`, **provisional**). A value that is not a duration, or is below `10s`, makes the scheduler exit with status 1 and name the variable: `POLL_PERIOD=9s` prints `POLL_PERIOD: 9s is below the minimum of 10s`, test `TestPollPeriodIsRefusedBelowTenSecondsAndAcceptedFromThem` |
| `WORKER_CONCURRENCY` | `worker`, through Compose or started outside it | optional, an integer from 1 to 32: how many jobs one worker runs at the same time (default `4`). Another value (`0`, a negative number, text, `33`) makes the worker exit with status 1 and name the variable. Several workers add up: see [Capacity of the workers](#capacity-of-the-workers) |
| `HTTP_CONNECT_TIMEOUT`, `HTTP_REQUEST_TIMEOUT` | `api` and `worker`, through Compose or started outside it | optional, Go durations (`5s`, `500ms`): how long a call to a third party (a service, the refresh of a token) waits to open its connection (default `5s`), and for its whole answer, body included (default `15s`). A node past the second fails its run with `no complete answer within 15s (HTTP_REQUEST_TIMEOUT)`, after the service it called. A value that is not a positive duration stops the process with status 1 and names the variable. Every wait, its limit and what happens at it: [calls to third parties](docs/architecture/overview.md#calls-to-third-parties) ([ENG-ASYNC](docs/catalog/eng-async.md)) |
| `EVENT_RETENTION` | `worker`, through Compose or started outside it | optional, a Go duration (`720h`; `30d` is not one): how long a stored event is kept before the worker deletes it (default `720h`, 30 days). Under `72h` (`71h`, `abc`) the worker exits with status 1 and names the variable. See [Retention of events](docs/architecture/workflow-model.md#retention-of-events) |
| `GITHUB_REDIRECT_URL`, `GMAIL_REDIRECT_URL`, `DISCORD_REDIRECT_URL` | Compose, for `api` | where GitHub, Google and Discord send a user back (default `http://localhost:<API_PORT>/api/connections/github/callback`, and the same with `gmail` and `discord`) |
| `CONNECTIONS_RETURN_URL` | Compose, for `api` | the services screen of the web client, where a user ends up after connecting a service (default `http://localhost:<WEB_PORT>/services`, so `http://localhost:5173/services`) |

### Services and their OAuth apps

`back/internal/connectors/connectors.go` registers GitHub, Gmail and Discord, which a user connects with OAuth2, and `core`, which needs no account. **The stack starts without any third-party account, OAuth application or API key**: the GitHub, Gmail and Discord variables of `.env.example` may stay empty, and **Connect** then answers **This service cannot be connected on this server.** Users can connect GitHub, Gmail and Discord once each developer has registered their own app:

- **GitHub**: a GitHub App with the *Callback URL* `http://localhost:8080/api/connections/github/callback`; its client id and secret go in `GITHUB_CLIENT_ID` and `GITHUB_CLIENT_SECRET`.
- **Gmail**: a Google Cloud project with the Gmail API enabled, your account among its test users, and an OAuth client of type *Web application* with the redirect URI `http://localhost:8080/api/connections/gmail/callback`; its id and secret go in `GMAIL_CLIENT_ID` and `GMAIL_CLIENT_SECRET`.
- **Discord**: an application of the [Developer Portal](https://discord.com/developers/applications), with no bot, and the redirect `http://localhost:8080/api/connections/discord/callback` in its *OAuth2* tab; its client id and secret go in `DISCORD_CLIENT_ID` and `DISCORD_CLIENT_SECRET`. A user who connects Discord picks one channel, and connects again to post in another. Registering this app and a real consent were not tried yet.

The address registered must be the one of `GITHUB_REDIRECT_URL`, `GMAIL_REDIRECT_URL` or `DISCORD_REDIRECT_URL`, character for character. Every step, from registering the apps to a connection checked in the database: [docs/architecture/setting-up-github-and-gmail.md](docs/architecture/setting-up-github-and-gmail.md). How a service gets connected: [docs/architecture/connecting-a-service.md](docs/architecture/connecting-a-service.md).

The five Services the team decided on (GitHub, Gmail, Discord, Linear and Jira), their webhook systems and their planned Actions and REActions are listed in [docs/catalog/eng-ext.md](docs/catalog/eng-ext.md). Each one must come with its own registered OAuth application, and the change that implements it must add the variables holding its client id and secret to `.env.example` and a row to the table above.

## Running the stack

From the root of the repository:

```bash
docker compose up --build -d --wait     # exits 0 once db, api and web are healthy
curl http://localhost:8080/api/health   # {"status":"pass"}
curl http://localhost:5173/api/health   # {"status":"pass"}, the same answer through the web client
curl -i -X POST http://localhost:8080/api/users -H 'Content-Type: application/json' \
  -d '{"username":"tristan","email":"tristan@example.com","password":"correct horse"}'
                                  # 201 Created, the account with "confirmed":false
```

The account cannot log in yet: the login answers `403` (`auth.account_unconfirmed`). The sign-up queued a confirmation email, which Compose's Mailpit catches. Open its link from the inbox at `http://localhost:8025`, or confirm with `curl`:

```bash
token=$(curl -s http://localhost:8025/view/latest.txt | grep -o 'token=[A-Z0-9]*' | cut -d= -f2)
curl -i -X POST http://localhost:8080/api/account-confirmations -H 'Content-Type: application/json' \
  -d "{\"token\":\"$token\"}"                                  # 204: the account is confirmed
curl -i -X POST http://localhost:8080/api/account-confirmations -H 'Content-Type: application/json' \
  -d "{\"token\":\"$token\"}"                                  # 404 confirmation.not_found: a link works once
```

Then log in. Keep the session cookie in a file with `-c` and send it back with `-b`:

```bash
curl -c cookies -X POST http://localhost:8080/api/sessions -H 'Content-Type: application/json' \
  -d '{"username":"tristan","password":"correct horse"}'   # 201, Set-Cookie: area_session=…
curl -b cookies http://localhost:8080/api/users/me          # 200, the account
curl -b cookies -c cookies -X DELETE http://localhost:8080/api/sessions/current   # 204
curl -b cookies http://localhost:8080/api/users/me          # 401: the session is over
```

With `REQUIRE_ACCOUNT_CONFIRMATION=false` in `.env`, an unconfirmed account logs in too. `docker compose down` stops the stack; add `-v` to also delete the database.

The addresses it results in:

| What | Where |
|---|---|
| The HTTP API | `http://localhost:8080`, every route under `/api`: `http://localhost:8080/api/health`. From this machine only (Compose binds `127.0.0.1`); `API_PORT` in `.env` changes the port |
| The web client | `http://localhost:5173`, from this machine only; `WEB_PORT` in `.env` changes the port: see [The web client](#the-web-client) |
| The browsable API interface | `http://localhost:5173/docs/` (Swagger UI, proxied to the API; also at `http://localhost:8080/docs/`). See [The public API](#the-public-api) |
| The API description | `http://localhost:8080/api/openapi.yaml` |
| The emails the stack sends | `http://localhost:8025`, Mailpit's inbox, from this machine only; `MAILPIT_PORT` in `.env` changes the port: see [Confirmation emails](#confirmation-emails) |

### What the stack runs

| Service | What it is | Reachable at |
|---|---|---|
| `api` | The HTTP API described in [back/openapi.yaml](back/openapi.yaml) | see the addresses above |
| `worker` | Takes the queued runs from the queue and executes them | not exposed |
| `scheduler` | Queues the `poll` job of each watched key every `POLL_PERIOD`. Run one only: do not scale it | not exposed |
| `web` | The web client: nginx serving the built files of `front/web`, and sending every request under `/api` and `/docs` to `api` | `http://localhost:5173`, see the addresses above |
| `db` | PostgreSQL 16, data kept in the `db-data` volume; used by `migrate`, `api` and `worker` | not exposed; `docker compose exec db psql -U area -d area` |
| `migrate` | Applies the database migrations once, then exits (status `Exited (0)` is normal) | not exposed |
| `mailpit` | Catches every email the worker sends while `SMTP_HOST` is empty, so nothing leaves this machine | `http://localhost:8025`, its inbox |

`api`, `worker` and `scheduler` run from one image, built from [back/Dockerfile](back/Dockerfile); `web` has its own, built from [front/web/Dockerfile](front/web/Dockerfile). `docker compose up -d --scale worker=3` runs three workers (`docker compose ps` then lists `area-worker-1` to `area-worker-3`).

### Confirmation emails

A sign-up queues a `send-confirmation` job in the same transaction as the account, so no account is stored without its email being queued. The worker draws the token, stores only its SHA-256 and emails the link `CONFIRMATION_URL?token=…`, in English or in French after the `Accept-Language` of the sign-up. A link works once, for `users.ConfirmationLifetime` (15 minutes), and a newer link makes the earlier ones stop working. `POST /api/confirmation-emails` asks for a new one: it answers `202` whether the address names an unconfirmed account or not, and queues at most one email a minute per account (`users.confirmationSpacing`). How the tokens are stored: [account_confirmations](docs/architecture/persistence-model.md#account_confirmations).

The worker sends through the SMTP server of `SMTP_HOST`, on `SMTP_PORT` (default `587`, with STARTTLS when the server offers it; `465` uses TLS from the start), logging in with `SMTP_USERNAME` and `SMTP_PASSWORD` when the username is set. Each email comes from `SMTP_FROM`, one bare address. A send that fails is tried again by the queue, 5 attempts in all, the last about 6 minutes after the first plus the time the failed ones took (at most 30 s each), and each attempt sends a new link. Without `SMTP_HOST` (outside Compose), the worker logs `SMTP_HOST is not set` at start-up and drops each job, so with `REQUIRE_ACCOUNT_CONFIRMATION` on, no new account can log in.

To send real emails, for example from your Gmail account, set in `.env`: `SMTP_HOST=smtp.gmail.com`, `SMTP_PORT=587`, `SMTP_USERNAME` and `SMTP_FROM` to your address, and `SMTP_PASSWORD` to an [app password](https://myaccount.google.com/apppasswords) of that account, never its password. Then `docker compose up -d worker`.

Observe it:

- the curl flow of [Running the stack](#running-the-stack): `204`, then `404` for the same token;
- `TEST_DATABASE_URL=… go test -v ./internal/users/ -run 'Confirm|Link|Queue'`, from `back/`: once only (`TestALinkConfirmsTheAccountOnceAndStoresOnlyTheHashOfItsToken`), 15 minutes (`TestALinkWorksFifteenMinutesAndNotASecondLater`), the newest link only (`TestANewLinkMakesTheEarlierOnesStopWorking`), one a minute (`TestANewLinkIsQueuedOnlyForAnUnconfirmedAccountAMinuteAfterTheLast`), two confirmations at once (`TestTwoConfirmationsWithTheSameTokenAtOnceConfirmOnce`);
- `TEST_DATABASE_URL=… go test -v ./cmd/worker/ -run 'Job|Send'`: the French email whose link confirms, and a failed send tried again whose link never works (`TestAFailedSendingIsTriedAgainAndOnlyItsOwnLinkWorks`);
- `go test -v ./internal/mail/`, against a fake SMTP server: TLS starts before the login (`TestSendStartsTLSWhenOfferedBeforeItLogsIn`), port 465 speaks TLS from the first byte (`TestSendSpeaksTLSFromTheFirstByteOnPort465`), a certificate that is not trusted stops the email before the password is sent (`TestSendRefusesAServerWhoseCertificateIsNotTrusted`), a server that never answers is left after 30 s (`TestSendGivesUpOnAServerThatNeverAnswers`, shortened in the test), a line break in a header is refused (`TestSendRefusesALineBreakInAHeader`). No email was sent through Gmail itself while building this.

### Capacity of the workers

Two levers, neither needs a code change:

- **Jobs per worker:** `WORKER_CONCURRENCY` in `.env` (an integer from 1 to 32, default 4). Apply it with `docker compose up -d --wait worker`, which recreates the workers; their log says `worker started concurrency=<n>`.
- **Number of workers:** `docker compose up -d --scale worker=3`. Each queued run is taken by one of them, and none publishes a port. Scale `worker` only: `scheduler` must stay at one container.

The capacity is the number of workers times `WORKER_CONCURRENCY`, as long as PostgreSQL has the connections: a worker opens up to `max(WORKER_CONCURRENCY, 10) + 11` of them, 21 by default, against 100 for a stock PostgreSQL shared with the API ([the numbers](docs/architecture/workflow-model.md#in-the-worker)). [scripts/demo-worker-capacity.sh](scripts/demo-worker-capacity.sh) shows the runs held at once and which container ran each ([ENG-ASYNC](docs/catalog/eng-async.md#scaling-the-worker)).

### The database

`POSTGRES_USER`, `POSTGRES_DB` and `POSTGRES_PASSWORD` of `.env` create the database the first time the volume is made; changing them later needs `docker compose down -v`. Compose builds `DATABASE_URL` from them for `api`, `worker` and `migrate`, and the same password is also given to PostgreSQL as it is written. **Use a password of letters, digits and `-` only**: with `@`, `/` or `:` in it, `docker compose up` exits with status 1 and `migrate` shows `lookup ss on 127.0.0.11:53` for the password `p@ss/w:rd`; written percent-encoded (`p%40ss%2Fw%3Ard`), it fails with `password authentication failed for user "area"`. Other characters were not tested. The same `password authentication failed` error greets a password changed in `.env` while the old volume is still there, which is what `docker compose down -v` fixes.

`migrate` starts once `db` answers, and `api` and `worker` start only after it succeeded. If a migration fails, `docker compose up` exits with status 1, `migrate` shows `Exited (1)` and `api` and `worker` are never started. `api` and `worker` also refuse to start on a database that lacks the migrations of their build.

```bash
docker compose logs migrate
# first run on a new volume: Migrating to version 20261207133706 (3 migrations in total):
#                            … -- 3 migrations
# every run after it:        No migration files to execute
docker compose exec db psql -U area -d area \
  -c 'select version, applied, total from atlas_schema_revisions.atlas_schema_revisions'
#     version     | applied | total
#  20261207132126 |       2 |     2   ← applied = total on every row
```

Why it works this way, and how to observe each case: [docs/decisions/0004-apply-the-migrations-once-before-the-back-end-starts.md](docs/decisions/0004-apply-the-migrations-once-before-the-back-end-starts.md). To add a migration: [HOWTOCONTRIBUTE.md](HOWTOCONTRIBUTE.md#adding-a-database-migration).

## The web client

The web client is a Vite, React and TypeScript application in `front/web/`, and the only place a workflow is built. It is the `web` service of the Compose stack: [front/web/Dockerfile](front/web/Dockerfile) builds the static files, and nginx serves them on `http://localhost:5173`. [front/web/nginx.conf](front/web/nginx.conf) sends every request under `/api` and `/docs` to the `api` service, so the browser talks to one address and the session cookie needs no CORS. Any other path answers the client's page, whose router shows the screen.

```bash
docker compose up --build -d --wait     # exits 0 once web answers too
curl http://localhost:5173/api/health   # {"status":"pass"}, answered by the API through nginx
curl -s -o /dev/null -w '%{http_code} %{content_type}\n' http://localhost:5173/services   # 200 text/html
curl -s -o /dev/null -w '%{http_code}\n' http://localhost:5173/assets/missing.js          # 404: a missing file is not the client's page
```

To work on the client with hot reload, stop the container, since both want port 5173, then start the development server:

```bash
docker compose stop web
cd front/web
npm ci                # once per clone
npm run dev           # ➜  Local:   http://localhost:5173/
```

Its development server proxies `/api` to `http://localhost:8080` (`front/web/vite.config.ts`), so the rest of the stack must be up. Once the development server is stopped, `docker compose up -d` starts `web` again.

`make web` type-checks the project and builds the production bundle, the one the image of `web` serves:

```bash
make web
ls front/web/dist     # assets  favicon.svg  index.html
```

### Signing up, logging in and out from the browser

With the stack running, open `http://localhost:5173`:

1. A page that needs a session (`/workflows`, or `/`) sends you to **Log in**. Follow **Sign up**.
2. Each field shows the server's rule under it (username: 3 to 32 characters among letters, digits, `_`, `.` and `-`; password: 8 to 64 characters) and is checked before anything is sent. Submit: the page **Check your email** names the address the confirmation link went to.
3. Sign up again with the same username, in any case: **This username is already taken.** appears under the username field.
4. Log in before confirming: **Confirm your account before logging in.**, with a link **Get a new confirmation link** to the page that sends one to the email you type.
5. Open the email in Mailpit (`http://localhost:8025`) and follow its link: **Account confirmed**, with **Log in**. Follow the same link again: **This link no longer works**, with **Get a new link**.
6. Log in with a wrong password, then with an unknown username: both answer **Wrong username or password.**
7. Log in with the right password: you land on the page step 1 sent you away from, with **Logged in as** and your username in the header. Reloading keeps you logged in, and `document.cookie` in the browser console is empty: the session cookie is `HttpOnly`.
8. **Log out** brings you back to **Log in**, and `/workflows` asks you to log in again.

The tests of these screens run with `cd front/web && npm test` (`src/router.test.tsx`, `src/auth/*.test.tsx`, `src/auth/schemas.test.ts`).

### Connecting and disconnecting a service

With the stack running, and `GITHUB_CLIENT_ID` and `GITHUB_CLIENT_SECRET` set in `.env` (any value shows everything except the consent itself, which needs [a registered app](#services-and-their-oauth-apps)):

1. Log in, then open `http://localhost:5173/services`. There is one card per service of `GET /api/about.json` that needs an account: **GitHub**, **Gmail** and **Discord**.
2. **Connect** on GitHub sends the browser to GitHub's consent page. The provider sends it back to this screen, which says whether the service is connected, and if not, why.
3. **Connect** on Gmail, without `GMAIL_CLIENT_ID`, answers **This service cannot be connected on this server.**
4. **Disconnect**, on a connected service, asks for a confirmation first. A connection that stopped working is marked **Not working**, with the reason and a **Reconnect** button.

No page links to this screen yet. Its tests: `cd front/web && npx vitest run src/services`.

### Following the workflows and their runs

`/workflows`, the page you land on after logging in, lists your workflows 20 per page (`?page=2` for the next ones): each with its trigger, the status and date of its newest run, and a switch that turns it on or off. A workflow that a missing or broken connection keeps from running says which service blocks it. Its name opens `/workflows/{id}`: the workflow's runs, newest first, 20 per page. Each run opens to show every node of the workflow in the order the engine walks them: succeeded, failed with its error and the parameters it received, or not executed (on the branch the condition did not take, or after the run stopped). The list, and the runs on the page of a workflow, are asked for again every 5 s while the tab is visible, so a run that ends shows without a reload, within 5 s plus the time of two requests (SWR counts the 5 s from the last answer). The header of a workflow's page, its switch and the services that block it, is not polled.

No worker executes a run yet, so the runs, and the workflow they belong to, come from the database. With the stack and `npm run dev` running, and your account from the steps above (`tristan` here):

1. `docker compose exec -T db psql -U area -d area -v username=tristan < docs/demo/runs.sql` answers `INSERT 0 1`, `INSERT 0 1`, `INSERT 0 3`, `INSERT 0 1`.
2. Open `http://localhost:5173/workflows`: one row, **Demo**, last run **Queued**, switch on. The trigger reads as `GET /api/about.json` names it (**GitHub · …**), or as its type `github.pull_request_opened` when the server does not list it. The reaction `gmail.send_email` is registered, so it reads as `GET /api/about.json` names it; the reaction `discord.send_message` of the demo exists on no server (the Discord reaction is `discord.post_message`), so it reads as its type.
3. Turn the switch off, then reload: it stays off, as `PATCH /api/workflows/{id}` stored it. Turn it back on.
4. Open **Demo**. The older run reads **Failed** and **Failed at “gmail.send_email”**; open it: `trigger` and `node_1` **Succeeded**, `node_2` **Failed: token expired**, and **Parameters received** shows `{"to": "eve@example.com"}`.
5. Keep the page open and end the queued run as a worker would: `docker compose exec -T db psql -U area -d area < docs/demo/end-run.sql` answers `UPDATE 1` and `INSERT 0 3`. Within 5 s, without a reload, the newest run reads **Succeeded**; open it: all three nodes **Succeeded**.

The tests of these screens, including the 5 s polling, the page bounds and a refused switch: `cd front/web && npx vitest run src/workflows`.

### Building a workflow

**New workflow**, on `/workflows`, opens the builder at `/workflows/new`; **Edit**, on a workflow's page, opens it on that workflow at `/workflows/{id}/edit`. The canvas draws the steps in the order the server walks them, the condition's **If true** branch on the left and **Otherwise** on the right; the panel beside it sets the parameters of the step chosen. Steps are added with the **+** buttons only, never dragged or wired by hand, so the canvas cannot draw a shape the server refuses. Every step below works with the keyboard alone: Tab, Enter, the arrow keys in a menu, Escape to close it.

1. **Choose a trigger** → **A pull request is opened**, then **Pick a repository** (with GitHub connected, [the repositories you reach](docs/architecture/github-repository-picker.md)) or type it as `owner/name`.
2. **Add a step** → **Condition**. **Insert a value in left** → **base_branch** writes `{{ trigger.base_branch }}`; the menu lists only the keys of the steps before this one. Choose **equals** as `operator`, type `main` as `right`.
3. The first **Add a reaction**, under **If true** → **Send an email**: type `to`, insert **title** in `subject`. The same button again → **Comment on a pull request**: insert **repository**, **number**, and **author** after `Thanks @` in `text`.
4. Open any **+** or **Add a reaction** menu: **Condition** is greyed and reads **A workflow holds one condition at most.**; choosing it adds nothing.
5. Type a name and **Save**: the workflow's page opens, and `GET /api/workflows/{id}` answers the definition built.
6. **Edit**, empty `to` in **Send an email**, **Save**: the server answers `422`; the step reads **1 error** and the field **The server refuses this parameter: is required**. The server words its reasons in English only, so the part after the colon stays English on the French screen, marked `lang="en"`.

A step whose service is not connected says so in the panel, with a **Connect** button (it needs the OAuth app of [Connecting and disconnecting a service](#connecting-and-disconnecting-a-service)). The draft is kept in the tab's `sessionStorage` while the browser is at the provider; the provider sends it back to `/services`, which sends it straight on to the builder, the draft restored, with **Gmail is connected.** or the reason it is not. Saving a disabled workflow never needs its services connected; enabling it does.

Its tests: `cd front/web && npx vitest run src/workflows/builder`. **builds the MVP workflow with the keyboard only and saves it** checks the body of the `POST /api/workflows` it sends; **keeps the draft while the user connects a service, and comes back to it** follows the detour to the provider and back.

Every text of the interface is in English and French (`front/web/src/i18n/locales/en.json` and `fr.json`), and a test fails when a key is missing in one of them. The client always starts in English: choosing the language is not implemented yet.

## The Android client

`front/mobile/` is still empty, and `make mobile` is a placeholder:

```bash
make mobile   # not implemented
```

The Android client must list, enable, disable and monitor workflows; it never builds them, which is the web client's job. `make mobile` must build an APK, and this section must then give the command and the path the file lands in. Neither exists yet.

## The public API

[back/openapi.yaml](back/openapi.yaml) is the contract between the server and both clients, and a route is written there before its handler. It describes these routes today, each with every answer and error:

| Route | Does |
|---|---|
| `GET /api/openapi.yaml` | `200`, `application/yaml`: this description, embedded in the binary when it is built. Swagger UI, at `/docs/`, reads it; `/docs/` is a page for people, outside `/api` and outside the description |
| `GET /api/health` | `200` with `{"status":"pass"}`, as soon as the API process serves requests. It checks no dependency yet; the per-dependency checks come with SYS-HEALTH |
| `POST /api/users`, `GET /api/users/me` | sign up; read the account of the session |
| `POST /api/sessions`, `DELETE /api/sessions/current` | log in, which sets the `area_session` cookie; log out |
| `GET`, `POST /api/workflows`; `GET`, `PUT`, `PATCH`, `DELETE /api/workflows/{id}` | the workflows of the session's user: list a page of them, create, read, replace, enable or disable, delete. Another user's workflow answers `404`, as a missing one; `blockedBy` lists the services that keep a workflow from running. Enabling a workflow whose trigger watches a repository checks that its user can see it: `422` `workflow.source_unreachable` (the App is not installed on it, or the user cannot see it), `409` `connection.required` (GitHub is not connected, or its connection is broken), `502` `service.unavailable` ([what an enabled workflow watches](docs/architecture/github-webhooks.md#what-an-enabled-workflow-watches)) |
| `GET`, `POST /api/connections`; `DELETE /api/connections/{service}` | the services the session's user connected, with their state and never their tokens; start connecting one, which answers the page of the provider where the user consents; disconnect one, which deletes its tokens and revokes them at GitHub or Google |
| `GET /api/connections/github/repositories` | the repositories the session's user reaches through the GitHub App, a page at a time, with their `owner/name` and the ids of the repository and of the installation; `409` `connection.required` without a working GitHub connection, `502` `service.unavailable` when GitHub fails ([picking a repository](docs/architecture/github-repository-picker.md)) |
| `GET /api/connections/{service}/callback` | called by the browser the provider sends back, never by a client: stores the connection, then sends the browser to the services screen |
| `POST /api/webhooks/{service}` | called by a service, never a client: an event, authenticated by the signature of its body |

Every route except health, sign-up, log-in, logout, webhooks and the callback answers `401` without a live session. The callback sends the browser to the services screen with an error instead.

The server and the description cannot drift apart unnoticed: `TestContract` (`back/cmd/api/internal/contract_test.go`) calls every exchange the description documents on the handler the server really serves and checks both against `back/openapi.yaml`, and `TestContractCoversEveryDocumentedResponse` fails when a documented response has no case.

```bash
cd back && go test -run TestContract ./cmd/api/internal/
# ok  github.com/EwanCz/Area/back/cmd/api/internal  0.019s
```

The running API serves this description and a browsable interface to it, Swagger UI ([why Swagger UI](docs/technology/backend.md#browsable-interface-swagger-ui)):

```bash
curl -s http://localhost:8080/api/openapi.yaml | head -1   # openapi: 3.0.3
curl -sI http://localhost:8080/docs/ | head -1             # HTTP/1.1 200 OK
```

Open `http://localhost:8080/docs/` in a browser: every route is listed by tag, and **Try it out**, then **Execute**, calls it from the page. The page is served by the API itself, on the same address, so the session cookie set by `POST /sessions` is sent with the next calls: log in from the page with an existing account, and `GET /users/me` answers `200` with that account instead of `401`. Tests: `TestTheDescriptionIsTheCommittedFile`, `TestDocsServeSwaggerUIReadingTheDescription`, `TestDocsAnswerOnlyWhatTheyServe` (`back/cmd/api/internal/docs_test.go`).

## Receiving webhooks on this machine

The Actions of GitHub, Linear and Jira arrive as signed webhooks ([docs/catalog/eng-ext.md](docs/catalog/eng-ext.md)), which a third party can only deliver to a public address. The stack binds the API to `127.0.0.1` only, so nothing has to be reachable from the internet to run the commands on this page.

To receive GitHub's deliveries, give your local API a public URL through an ngrok tunnel and register it in your GitHub App, as [docs/architecture/github-webhooks.md](docs/architecture/github-webhooks.md) describes. The server verifies a delivery's signature on the raw body before anything runs, so a forged request sent to the tunnel is answered `401` and triggers nothing: `cd back && go test -run 'TestWebhookAnswers/wrong_signature' ./cmd/api/internal/routes/webhooks/` answers `ok`.

## Contributing

Install the git hooks once after cloning (Conventional Commits and the commit message checks):

```bash
pre-commit install --hook-type pre-commit --hook-type commit-msg
```

Everything else — the toolchains, the branch, commit and pull request conventions, the tests and checks, how to add a workflow node or a migration — is in [HOWTOCONTRIBUTE.md](HOWTOCONTRIBUTE.md).

## Documentation

| Page | What it holds |
|---|---|
| [HOWTOCONTRIBUTE.md](HOWTOCONTRIBUTE.md) | setting up the toolchains, the conventions, the tests and checks, and how to extend the product |
| [docs/project-management.md](docs/project-management.md) | how the team plans and tracks its work: Scrumban, Linear, the weekly sync |
| [docs/plan-updates.md](docs/plan-updates.md) | how far the plan got at each milestone, what changed in it and why, and what it became |
| [docs/catalog/](docs/catalog/README.md) | the seven additional features selected, their owners, and how to observe each acceptance criterion |
| [docs/decisions/](docs/decisions/) | the architecture decision records; [docs/architecture/questions.md](docs/architecture/questions.md) lists the question each member answers with one |
| [docs/technology/](docs/technology/) | the comparisons behind the back end, front end, persistence and CI choices |
| [back/openapi.yaml](back/openapi.yaml) | the API contract |
