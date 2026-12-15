# Setting up GitHub and Gmail

A user can connect GitHub and Gmail from the services screen only once the server holds the client id and secret of an app registered at each provider. Each developer registers their own apps, for their own machine. This page goes from nothing to both services connected: register the two apps, fill `.env`, start the stack, then check each step of a connection. [Step 7](#7-add-discord-optional) adds Discord. How a connection works and what protects it: [connecting a service](connecting-a-service.md).

Neither app is needed to run the stack: without them, **Connect** answers **This service cannot be connected on this server.**

## What you will get

| Variable | Who gives it | Example of its shape |
|---|---|---|
| `GITHUB_CLIENT_ID` | GitHub, on the page of your GitHub App | `Iv23li…` (not the *App ID*, which is a number) |
| `GITHUB_CLIENT_SECRET` | GitHub, generated on that page and shown once | 40 hexadecimal characters |
| `GMAIL_CLIENT_ID` | Google, on your OAuth client | `…apps.googleusercontent.com` |
| `GMAIL_CLIENT_SECRET` | Google, shown when the client is created | `GOCSPX-…` |
| `DISCORD_CLIENT_ID`, `DISCORD_CLIENT_SECRET` | Discord, step 7 only | a long number, and a secret shown once |
| `GITHUB_REDIRECT_URL`, `GMAIL_REDIRECT_URL`, `DISCORD_REDIRECT_URL` | you, and only if the API is not at `http://localhost:8080` | `http://localhost:8080/api/connections/<github, gmail or discord>/callback` |
| `TOKEN_ENCRYPTION_KEY` | you: `openssl rand -base64 32` | 44 characters ending in `=` |

You never choose a client id or a secret: a value you made up is refused by the provider at the consent page.

## 1. Register the GitHub App

AREA uses a GitHub App, the same one whose webhook delivers the GitHub events ([GitHub webhooks](github-webhooks.md)). If you already made one for the webhook, open it and go to step 4; a GitHub App has one callback list, so both uses share it.

1. On GitHub: your avatar → *Settings* → *Developer settings* → *GitHub Apps* → *New GitHub App*.
2. Fill in:
   - *GitHub App name*: any name free on GitHub, such as `area-dev-<your username>`.
   - *Homepage URL*: `http://localhost:5173`.
   - *Callback URL*: `http://localhost:8080/api/connections/github/callback`, exactly.
   - *Expire user authorization tokens*: keep it ticked. GitHub then gives a refresh token, and the worker renews an access token that expired.
   - *Request user authorization (OAuth) during installation*: leave it unticked.
   - *Webhook*: untick *Active*, unless you set up the webhook now with [GitHub webhooks](github-webhooks.md).
   - *Permissions*: none is needed to connect. The GitHub nodes need two repository permissions. *Pull requests: Read and write*: the trigger "a pull request is opened" reads pull requests, and the reaction "comment on a pull request" writes the comment. *Issues: Read and write*: the trigger "an issue is opened" reads issues (*Read-only* is enough for it), and the reaction "create an issue" writes one. Under *Subscribe to events*, tick *Pull request* and *Issues*: GitHub offers each event only once its permission is set, and without them it sends no delivery. On an App made earlier with *Read-only*, or without *Issues*, change it here, then the account that installed the App accepts the new permission (GitHub emails it, and shows it under *Settings* → *Applications* → *Installed GitHub Apps*); until then GitHub keeps the old one, and the reactions answer 403. Enabling a workflow lists the installations and repositories the user can see ([what an enabled workflow watches](github-webhooks.md#what-an-enabled-workflow-watches)), which GitHub documents under *Metadata: read*, a permission every GitHub App has: no other permission should be needed, to try on a real App.
   - *Where can this GitHub App be installed?*: *Only on this account*.
3. *Create GitHub App*.
4. On the *General* page of the App, copy the *Client ID*, then under *Client secrets* click *Generate a new client secret* and copy it at once: GitHub never shows it again. A lost secret is replaced by generating a new one and deleting the old one.

5. *Install App* (left menu of the App) → your account → *Only select repositories* → the repositories your workflows act on → *Install*. A user's token reaches only the repositories the App is installed on: on any other one, the reaction answers 404, and enabling a workflow whose trigger names it answers `422` (`workflow.source_unreachable`).

The *App ID*, the *private key* (`.pem` file) and the *webhook secret* are other values: AREA does not use the first two, and the third goes in `GITHUB_WEBHOOK_SECRET`.

## 2. Register the Google OAuth client for Gmail

Google may rename these menus; the steps stay the same.

1. On [console.cloud.google.com](https://console.cloud.google.com), signed in with any Google account: project picker at the top left → *New project* → a name such as `area-dev` → *Create*, then check the new project is selected.
2. *APIs & Services* → *Library* → search *Gmail API* → *Enable*.
3. *APIs & Services* → *OAuth consent screen* (it may open as *Google Auth Platform*) → *Get started*:
   - *App information*: name `AREA (dev)`, your email as the support email.
   - *Audience*: *External*.
   - *Contact information*: your email; accept the policy, then *Create*.
4. *Audience* → *Test users* → *Add users*: add every Google account that will connect Gmail, yours included. While the app is in *Testing*, Google refuses any other account (`access_denied`).
5. *Clients* (or *Credentials* → *Create credentials* → *OAuth client ID*):
   - *Application type*: *Web application*.
   - *Authorized redirect URIs* → *Add URI*: `http://localhost:8080/api/connections/gmail/callback`, exactly. Leave *Authorized JavaScript origins* empty.
   - *Create*, then copy the *Client ID* and the *Client secret* at once: recent consoles show the secret only then.

AREA asks Google for `gmail.send` and `gmail.readonly` (`gmail.Scopes`, `back/internal/connectors/internal/gmail/oauth2.go`), with `access_type=offline` and `prompt=consent` so that Google gives a refresh token at every consent.

### Why the app stays in *Testing*

`gmail.readonly` is a restricted scope: opening the app to every Google account needs Google's verification, which asks for a domain, a privacy policy, a demo video and a yearly security assessment by an approved lab. In *Testing*, up to 100 test users connect, each clicks *Continue* past **Google hasn't verified this app**, and Google [ends the refresh token after 7 days](https://developers.google.com/identity/protocols/oauth2#expiration). The connection then shows **Not working** with **Reconnect**: reconnect Gmail the day before a demo.

## 3. Fill `.env`

Compose reads `.env` only, never `.env.example`. `.env` is ignored by git; `.env.example` is committed, so a real id or secret written there ends up on GitHub with the next `git add`.

```bash
cp .env.example .env                                   # once, if .env does not exist
echo "TOKEN_ENCRYPTION_KEY=$(openssl rand -base64 32)" # paste it in .env, replacing the empty line
```

Then set in `.env`:

```bash
POSTGRES_PASSWORD=<letters, digits and - only>
TOKEN_ENCRYPTION_KEY=<the output above>
GITHUB_CLIENT_ID=<from step 1>
GITHUB_CLIENT_SECRET=<from step 1>
GMAIL_CLIENT_ID=<from step 2>
GMAIL_CLIENT_SECRET=<from step 2>
```

Leave `GITHUB_REDIRECT_URL`, `GMAIL_REDIRECT_URL` and `CONNECTIONS_RETURN_URL` empty or as they are: Compose then uses `http://localhost:<API_PORT>/api/connections/github/callback`, the same with `gmail`, and `http://localhost:5173/services`. Set the first two only when the API runs at another address, such as another `API_PORT`; each must then be the address registered at the provider, character for character, with no trailing `/`.

Keep `TOKEN_ENCRYPTION_KEY`: with another key, the stored tokens cannot be read, and every user must connect their services again ([ADR 0010](../decisions/0010-encrypt-the-tokens-of-the-connected-services.md)). Every variable: [README](../../README.md#setup).

## 4. Start the stack and the web client

From the root of the repository:

```bash
docker compose up --build -d --wait     # exits 0 once db, api and web are healthy
curl http://localhost:8080/api/health   # {"status":"pass"}
```

After changing `.env` later, `docker compose up -d` restarts `api` and `worker` with the new values; the web client needs no restart.

Open the web client at `http://localhost:5173`, never `127.0.0.1:5173`: the provider sends the browser back to `localhost:8080`, and the browser sends the session cookie there only if the web client is on the same host name. Otherwise every connection ends with `connection.state_invalid`. Sign up, log in, then open `http://localhost:5173/services`: no page links to it yet.

## 5. Check the configuration without a consent

These requests need neither app, and were run with placeholder ids. Log in with `curl` as the [README](../../README.md#setup) shows, keeping the cookie in the file `cookies`, then:

```bash
curl -b cookies -X POST http://localhost:8080/api/connections \
  -H 'Content-Type: application/json' -d '{"service":"gmail"}'
# 202, {"authorizationUrl":"https://accounts.google.com/o/oauth2/auth?access_type=offline&prompt=consent
#   &client_id=…&code_challenge=…&code_challenge_method=S256
#   &redirect_uri=http%3A%2F%2Flocalhost%3A8080%2Fapi%2Fconnections%2Fgmail%2Fcallback
#   &response_type=code&scope=https%3A%2F%2Fwww.googleapis.com%2Fauth%2Fgmail.send+…&state=…"}
```

The `client_id` is the one of `.env`, and the decoded `redirect_uri` must be the address registered at Google. The same request with `"service":"github"` answers `https://github.com/login/oauth/authorize?…` with no `scope`, since a GitHub App holds its permissions. A callback that no connection started is refused:

```bash
curl -i -b cookies 'http://localhost:8080/api/connections/github/callback?state=wrong&code=x'
# HTTP/1.1 303 See Other
# Location: http://localhost:5173/services?error=connection.state_invalid&service=github
```

## 6. Connect from the browser

Tried on 2026-12-12 with a real GitHub App and a real Google client: both services connected, and the row of Gmail held an encrypted token, a refresh token and both scopes. The screen's tests (`cd front/web && npx vitest run src/services`) check each message against a simulated answer of the API.

On `http://localhost:5173/services`:

1. **Connect** on GitHub, then *Cancel* on GitHub's page: back on the screen, **GitHub was not connected.** with the reason.
2. **Connect** on GitHub and authorize: back on the screen, **GitHub is connected.** and the card says **Connected**.
3. **Connect** on Gmail: pick a test user's account (*Use another account* if it is not listed), *Continue* past the warning, tick both permissions, *Continue*: **Gmail is connected.** A permission left unticked ends with **Gmail was not connected.** and the connection is not stored.
4. Reload the page: both cards still say **Connected**.
5. Check the tokens are stored encrypted:

   ```bash
   docker compose exec db psql -U area -d area \
     -c "SELECT service, left(access_token, 4) AS token_start, scopes, broken_reason FROM connections;"
   ```

   One row per service, `broken_reason` empty, and `token_start` is never `ghu_` (a GitHub token in clear) or `ya29` (a Google one).
6. **Disconnect** on GitHub, confirm: the card says **Not connected**, and the App leaves GitHub's *Settings* → *Applications* → *Authorized GitHub Apps*. For Gmail, AREA leaves [myaccount.google.com/permissions](https://myaccount.google.com/permissions).

## 7. Add Discord (optional)

**Not tried yet:** no Discord application was registered for this page, and no real consent was made. The steps follow [Discord's documentation of OAuth2](https://discord.com/developers/docs/topics/oauth2) and its Developer Portal, which may rename its menus; what the code does with Discord's answers is tested against a simulated Discord (see the end of this step).

Discord is connected with the scope `webhook.incoming`: the user picks a server and a channel at Discord, which creates a webhook there for the product. It needs no bot. [How it works](connecting-a-service.md#discord-a-webhook-in-one-channel).

1. On the [Developer Portal](https://discord.com/developers/applications), signed in to Discord: *New Application* → a name such as `AREA (dev)` → *Create*.
2. *OAuth2* tab: copy the *Client ID*; *Reset Secret* and copy the *Client Secret* at once, since Discord shows it once.
3. Same tab, *Redirects* → *Add Redirect*: `http://localhost:8080/api/connections/discord/callback`, then *Save Changes*. It must equal `DISCORD_REDIRECT_URL` character for character. Do not create a bot.
4. In `.env`, set `DISCORD_CLIENT_ID` and `DISCORD_CLIENT_SECRET`, leave `DISCORD_REDIRECT_URL` empty (Compose then uses the address above), then `docker compose up -d`.
5. On `http://localhost:5173/services`, **Connect** on Discord: Discord asks for a server and a channel; then **Discord is connected.** and the card says **Connected**. The row must hold the encrypted webhook:

   ```bash
   docker compose exec db psql -U area -d area \
     -c "SELECT service, webhook IS NOT NULL AS has_webhook, left(webhook, 4) AS webhook_start FROM connections WHERE service = 'discord';"
   ```

   `has_webhook` must be `t` and `webhook_start` must not be `{"ap` (the start of a webhook in clear). Connect again and pick another channel: the first webhook must leave the settings of its channel. **Disconnect**: the webhook must leave the channel, and the application Discord's list of authorized apps.

A user connects one channel per connection. What was run on this code, with a simulated Discord, from `back/` with `TEST_DATABASE_URL` set: `go test -v -run 'Discord|Webhook' ./internal/connections/ ./internal/connectors/...`.

## When it goes wrong

| You see | Cause | Fix |
|---|---|---|
| **This service cannot be connected on this server.** | `.env` lacks the client id or secret of that service, or `api` was not restarted | fill both, then `docker compose up -d` |
| `docker compose up` stops on `set TOKEN_ENCRYPTION_KEY in .env` | no `.env`, or the key is empty | step 3 |
| `service "migrate" didn't complete successfully: exit 1`, and `docker compose logs migrate` shows `password authentication failed for user "area"` | the database volume was created with another `POSTGRES_PASSWORD`, such as one of an older `.env`: PostgreSQL reads it only when the volume is created | put the old password back, or `docker compose down -v`, which deletes the database and every account in it |
| **GitHub was not connected. Something went wrong. Try again later.** after authorizing, and `docker compose logs api` shows `the provider answered 200 with the error "incorrect_client_credentials"` | `GITHUB_CLIENT_SECRET` is not a secret GitHub generated, or it was deleted on the App's page | generate a new client secret (step 1.4), put it in `.env`, then `docker compose up -d` |
| GitHub: *The redirect_uri is not associated with this application.* | the *Callback URL* of the App differs from `GITHUB_REDIRECT_URL` | make them equal, character for character |
| Google: `Error 400: redirect_uri_mismatch` | the redirect URI of the client differs from `GMAIL_REDIRECT_URL` | same |
| Google: `Error 401: invalid_client`, or a 404 page at GitHub | the client id is wrong, or was put in `.env.example` instead of `.env` | copy it again from the console into `.env` |
| Discord: `Invalid OAuth2 redirect_uri` | the redirect of the application differs from `DISCORD_REDIRECT_URL` | same |
| Google: `Error 403: access_denied` | the account is not a test user | step 2.4 |
| Back on the screen with `error=connection.state_invalid` in the address | the web client was opened at `127.0.0.1`, or the connection was started more than 10 minutes ago | open `http://localhost:5173`, then **Connect** again |
| A run of "comment on a pull request" fails with `not found, or the GitHub App is not installed on the repository` | the App is not installed on that repository, or the repository or the number is wrong | step 1.5 |
| A run of "comment on a pull request" fails with `the GitHub App lacks a permission on the repository` | the App has *Pull requests: Read-only*, or the account that installed it has not accepted *Read and write* yet | step 1.2, *Permissions* |
| A run of "create an issue" fails with `the GitHub App lacks a permission on the repository` | the App has no *Issues: Read and write*, or the account that installed it has not accepted it yet | step 1.2, *Permissions* |
| A run of "create an issue" fails with `github answered 410` | issues are turned off in the settings of that repository | turn them on in the repository's *Settings*, section *Features* |
| Opening an issue starts no workflow, and `docker compose logs api` shows no `webhook received` | the App is not subscribed to *Issues*, or has no *Issues* permission | step 1.2, *Permissions* and *Subscribe to events* |
| Gmail shows **Not working** a week later | the refresh token of an app in *Testing* lasts 7 days | **Reconnect** |

`docker compose logs api --tail 50` shows what the API answered.
