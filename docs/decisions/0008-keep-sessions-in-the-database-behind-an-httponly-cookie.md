# 0008 – Keep sessions in the database, behind an HttpOnly cookie

- **Status:** Proposed
- **Date:** 2026-12-09
- **Defended by:** Tristan
- **Linear:** ARE-85

## Context

After a login, every request must name its user from a credential the server checks, never from an id the client sends. Any API replica must accept the credential, since the API keeps no state in memory (ADR 0001, SYS-K8S). After a logout, the same credential must be refused. The web client calls the API on its own origin (`/api`, through a proxy). The Android client is not started yet. The choice binds both clients and every handler that needs its caller, so it comes before the first protected route.

## Options considered

### Option A – A random token, whose hash is stored in a `sessions` table

- Pros: every replica reads the same table. A logout deletes the row, so the token is refused at once. Expiry is a column the query compares. A copy of the table holds only SHA-256 hashes, which open no session.
- Cons: one indexed read per request that needs a session. Six `GET /api/users/me` took 0.9 to 2.4 ms each, against 0.4 to 0.7 ms for `GET /api/health` (Intel i7-1355U, Docker Compose, 2026-12-09).

### Option B – A signed token (JWT)

- Pros: a replica checks the signature without reading the database.
- Cons: refusing a token after a logout needs a list of revoked tokens, read on every request, so the database read comes back. It also needs a signing key shared by every replica, kept secret and rotated.

### How the credential travels

- **An `HttpOnly` cookie**: scripts cannot read it, so an XSS in the web client cannot steal it. The browser sends it by itself, and a future OIDC callback can set the same cookie. Android sends it from a cookie jar (OkHttp, Ktor and Dio have one).
- **An `Authorization: Bearer` header**: the web client would keep the token where a script can read it (`localStorage`).

## Decision

Option A, carried by the cookie `area_session` (`Path=/api; Max-Age=604800; HttpOnly; Secure; SameSite=Lax`). A session lasts `users.SessionLifetime`, **7 days** after the login whatever the activity, **provisional** until the mobile client says whether it needs longer.

`POST /api/sessions` checks the password, then opens a session. An unknown username and a wrong password get the same `401`, after the same amount of work: an unknown username is checked against a dummy hash. When the server requires confirmation (`REQUIRE_ACCOUNT_CONFIRMATION=true`), a right password on an unconfirmed account gets `403`, so only who knows the password learns the account is unconfirmed. The requirement is off by default until a user can confirm an account by email; it must be turned on once that exists, since the subject requires a confirmed account. `DELETE /api/sessions/current` deletes the row and drops the cookie. It answers `204` even without a live session, since there is nothing left to end.

Every operation of `openapi.yaml` needs a session unless it declares `security: []`. The strict middleware `session.Require` refuses by default: an operation missing from `publicOperations` answers `401` to anonymous callers, and a test compares that list with the description.

## Consequences

- `SameSite=Lax` keeps the browser from sending the cookie with a cross-site `POST`, `PATCH` or `DELETE`, which blocks cross-site request forgery on the routes that change something. A cross-site `GET` still carries it, so a `GET` must never change anything.
- `Secure` restricts the cookie to HTTPS, apart from `http://localhost`, where curl 8.23 still sends it (the README flow). A deployment reached by another host name must serve HTTPS, or nobody stays logged in.
- Each login deletes every expired session, so no job is needed to empty the table.
- Rate limiting of logins belongs to SEC-AUTH and is not done here.

## How to observe it

| Claim | Command | Expected |
|---|---|---|
| The cookie carries these attributes | `TEST_DATABASE_URL=… go test -run TestCreateSessionSetsAnHttpOnlyCookieOfSevenDays -v ./cmd/api/internal/routes/sessions/`, from `back/` | `PASS` |
| Only the hash of the token is stored | `TEST_DATABASE_URL=… go test -run TestLogInOpensASessionOfSevenDaysStoringOnlyTheTokenHash -v ./internal/users/`, from `back/` | `PASS` |
| An unknown username and a wrong password get the same answer | `TEST_DATABASE_URL=… go test -run TestCreateSessionAnswersTheSame401 -v ./cmd/api/internal/routes/sessions/`, from `back/` | `PASS` |
| No cookie, an unknown token or a token after logout gets `401` | `TEST_DATABASE_URL=… go test -run TestGetMeAnswers401WithoutALiveSession -v ./cmd/api/internal/routes/users/`, from `back/` | `PASS` |
| An expired session is refused | `TEST_DATABASE_URL=… go test -run TestAuthenticateRefusesAnUnknownAnExpiredOrAnEndedSession -v ./internal/users/`, from `back/` | `PASS` |
| Only `security: []` operations are public | `go test -run TestPublicOperationsAreThoseOpenAPIDeclaresPublic -v ./cmd/api/internal/session/`, from `back/` | `PASS` |
| The whole flow | the login commands of the README | `201`, `200`, `204`, then `401` |
| An unconfirmed account logs in only while confirmation is not required | `TEST_DATABASE_URL=… go test -run 'UnconfirmedAccount' -v ./internal/users/ ./cmd/api/internal/routes/sessions/`, from `back/` | `PASS` for each |

## Revisions

- 2026-12-09 – Account confirmation made a setting, `REQUIRE_ACCOUNT_CONFIRMATION`, off by default: until confirmation emails exist, an unconfirmed account could not log in at all.
- 2026-12-16 – Android client measured by the prototype of ARE-178 (a Fairphone 6 on Android 16, React Native 0.88.2 with Expo 58.1.3, [front end §15](../technology/frontend.md)). A `Secure` cookie set by a server reached over `http://localhost` through `adb reverse` is not sent back: `GET /api/users/me` answers `401` right after a successful login. The same cookie without `Secure` is kept and sent back, survives the app process being killed, and is refused after the logout. The decision holds, and the consequence above on HTTPS applies to the Android client: it needs an HTTPS address of the server (ARE-180). Later the same day the same test over HTTPS, on the deployment `https://area.eperoz.fr`, gave the same result as the variant without `Secure` over `http`: the real cookie is kept, sent back, survives the app process being killed, and is refused after the logout. The 7 days stay provisional: the prototype did not test a session that long (the answer of the login gives an `expiresAt` 7 days ahead).
