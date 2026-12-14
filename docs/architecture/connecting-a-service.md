# Connecting a service

A user connects a service (GitHub, Gmail) so that the product can act on their account later, with no client open. The product uses the OAuth2 authorization code flow with PKCE, in `connections.Authorizer` (`back/internal/connections/authorizer.go`). What happens to the tokens afterwards: [life of a connection](persistence-model.md#life-of-a-connection).

Which requests connect a service?

```mermaid
sequenceDiagram
  accTitle: Connecting a service
  accDescr: The browser starts the connection at the API, consents at the provider, comes back to the API which exchanges the code for tokens, and ends on the services screen.
  participant B as Browser
  participant A as API
  participant P as Provider
  B->>A: POST /connections
  A-->>B: provider's address
  B->>P: consent
  P-->>B: back with a code
  B->>A: GET callback
  A->>P: code
  P-->>A: tokens
  A-->>B: services screen
```

1. `POST /api/connections` draws a random `state` and a PKCE secret, stores them in [`authorizations`](persistence-model.md#authorizations), and answers the address of the provider.
2. The provider sends the browser to `GET /api/connections/{service}/callback`, whether the user consented or refused.
3. The API deletes the `state`, so it works once, then exchanges the code for tokens and stores the connection, in 8 s at most (`finishBudget`; the call itself has the 15 s of `HTTP_REQUEST_TIMEOUT` at most, [calls to third parties](overview.md#calls-to-third-parties)). It replaces the one the user had to the same service; the old tokens are not revoked, since revoking them at Google would end the new ones too.
4. It always sends the browser to the services screen, with `?service=<id>` and, when the service was not connected, an `error` code ([`openapi.yaml`](../../back/openapi.yaml) lists them). With an `error`, the connection the user had is unchanged.

## What stops an attack

| Attack | What stops it | Test |
|---|---|---|
| The attacker starts a connection and sends the provider's address to a victim, whose account would end up connected to the attacker's | the callback must carry the session of the user who started, not only the `state` | `TestAUserCannotGetTheAccountOfAnotherOne` |
| A callback is forged or sent again | the `state` is random, lasts 10 minutes (`authorizationLifetime`), and works once, for one user and one service | `TestAStateWorksOnceForItsUserAndService`, `TestSimultaneousCallbacksExchangeOneCode` |
| A code is intercepted | PKCE: the provider refuses it without a secret that never leaves the server | `TestAUserConnectsAService` |
| The browser is sent to the attacker's site | both redirects come from the configuration, never from a request | `TestNoRequestChoosesWhereABrowserIsSent` |
| A user starts connections endlessly | one row per user and service: starting again replaces it | `TestAUserHasOneAuthorizationPerServiceWithItsStateHashed` |

A user who unticks one of the permissions at Google is not connected (`connection.scopes_missing`): the workflows would fail later, with no one watching.

## The addresses

Whoever controls the environment of the server controls the list: `GITHUB_REDIRECT_URL` and `GMAIL_REDIRECT_URL` are where each provider sends the browser back, and `CONNECTIONS_RETURN_URL` where it ends. Each provider compares the first two, character for character, with those registered in its app ([README](../../README.md#services-and-their-oauth-apps)). `api` refuses to start when one is not an `http` or `https` address, or when a service can be connected without `CONNECTIONS_RETURN_URL`.

The browser must reach the callback under the same host name as the web client, such as `localhost` for both, otherwise it does not send the session cookie and the answer is `connection.state_invalid`.

## Observe it

Without any app, from `back/`, with a PostgreSQL at `TEST_DATABASE_URL`:

```bash
go test -v ./internal/connections/ ./cmd/api/internal/routes/connections/
go test -v -run WithoutWhereToSend ./cmd/api/     # TestAPIRefusesToStartWithoutWhereToSendAConnectedUser
```

With the stack running, `GITHUB_CLIENT_ID` and `GITHUB_CLIENT_SECRET` set (any value is enough) and a session in the file `cookies` ([README](../../README.md#running-the-stack)):

```bash
curl -b cookies -X POST http://localhost:8080/api/connections -H 'Content-Type: application/json' -d '{"service":"github"}'
                                  # 202, {"authorizationUrl":"https://github.com/login/oauth/authorize?client_id=…&state=…"}
curl -i -b cookies 'http://localhost:8080/api/connections/github/callback?state=wrong&code=x'
                                  # 303, Location: http://localhost:5173/services?error=connection.state_invalid&service=github
```

From the browser: [connecting a service in the web client](../../README.md#connecting-and-disconnecting-a-service).

A real consent at GitHub and at Google was tried on 2026-12-12. Registering the two apps and checking a real connection, step by step: [setting up GitHub and Gmail](setting-up-github-and-gmail.md).
