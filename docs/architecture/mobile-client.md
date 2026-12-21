# Mobile client

The Android client lists the workflows of a user, enables and disables them, and shows what each run did. It is not started: `front/mobile/` holds only a `.gitkeep`. This page is the design written before the code, on 2026-12-15. It states what the client must do and what it must never do. Every sentence in the future tense or with "must" is a requirement, not a behavior that exists. The technology is **provisional**: React Native with Expo is the first choice and Kotlin the fallback, decided after the prototype described [at the end](#what-the-prototype-must-show-first). Nothing below depends on that choice, which is why the client talks to the server only through [`back/openapi.yaml`](../../back/openapi.yaml).

## What the client does

| In the first version | Not in the first version | Why |
|---|---|---|
| Register, log in with a password, log out | Login through an identity provider (OIDC) | `openapi.yaml` has no route for it yet |
| List the workflows, enable and disable one | Build or edit a workflow | The subject makes the builder web only |
| Show a workflow's runs and one run's steps | Connect a service (OAuth2) | A workflow whose service is not connected shows as blocked and sends the user to the web client |
| Set the address of the server | iOS, push notifications | The subject treats iOS as a bonus. Push notifications through FCM need Google services, which a device without them does not have (this is an inference, not a measured fact) |
| French and English, WCAG AA | A local database | The server is the only source of truth: the client keeps the address, the language and the session, nothing else |

The subject counts services, actions and reactions on the less complete of the two clients, so this client must also show every service, action and reaction the server declares, by its name, whether or not the user connected the service. It reads them from `GET /api/about.json` and names none of its own: a service added to the server appears without a new release. It reads the catalogue only; it connects no account.

The main flow in two languages is, for this client, registering, enabling a workflow, then reading its history. The subject words it as "from registration to the creation of an AREA", which a client that cannot build has no way to complete; this is our reading of it.

## Parts and boundaries

```mermaid
flowchart LR
    accTitle: Parts of the mobile client
    accDescr: The screens read and change data through the generated API client. A small layer in front of it adds the server address and turns a refusal into an error. The settings hold the address and the language. The phone's network layer keeps the session cookie.
    screens[Screens] --> data[Generated API client + address layer]
    screens --> settings[Settings: address, language]
    data -->|"/api, JSON, session cookie"| api[(API)]
    settings --> data
```

| Part | Holds | Never holds |
|---|---|---|
| **Screens** | the display, the translated labels, the loading, empty and error states | a business rule: the API decides and the client shows |
| **Data access** | the client generated from `back/openapi.yaml`, and a layer that puts the address of the server in front of each path and turns a response outside 2xx into an error carrying its problem document | a call written by hand: a call missing from the contract is a design error |
| **Settings** | the address of the server and the chosen language | a secret: an address is not one |
| **Session** | the cookie `area_session`, kept by the network layer of the phone | the password, ever |

The generated paths already start with `/api`, because `servers` is `/api`, a path relative to the address that serves the contract. The layer in front of the client only prepends the address the user typed, so the generated client is used unchanged. The user can type the address of the web client (its nginx sends `/api` to the API) or the address of the API itself.

## The screens and the calls they make

Each screen is drawn in a picture and approved before it is coded. No routes are added: every call below exists in `openapi.yaml`.

| Screen | Does | Calls | States it must handle |
|---|---|---|---|
| **Server address** | first launch, and from the settings | `GET /api/health` | checking, address refused, server unreachable |
| **Sign up** | creates an account | `POST /api/users` | a field refused, username taken |
| **Log in** | opens the session | `POST /api/sessions` | wrong credentials, account not confirmed |
| **Workflows** | lists them; enables or disables | `GET /api/workflows`, `PATCH /api/workflows/{id}` | loading, empty, next page, blocked, a change refused |
| **Runs of a workflow** | newest first | `GET /api/workflows/{id}/runs` | empty, next page |
| **A run** | status and steps, followed while it runs | `GET /api/runs/{id}` | `queued`, `running`, `succeeded`, `failed`, a failed step with its error |
| **Services** | every service the server declares, with its actions, reactions and conditions, by name and description | `GET /api/about.json` | loading, error |
| **Settings** | language, address, log out | `DELETE /api/sessions/current` | none |

At launch the client checks the session with `GET /api/users/me`. A `401` on any protected call sends the user to the log-in screen, which sends them back to the screen they came from once the session is open again. A `401` from `POST /api/sessions` stays on the log-in screen and shows the wrong-credentials state.

`GET /api/about.json` is public too (`security: []`), so the Services screen needs no session either. `GET /api/health` is public, so the first-launch screen works before any log-in. It answers `200` as soon as the API process serves requests and checks no dependency, so the client treats the status `200` as the only proof and reads nothing from the body.

A confirmation link cannot confirm an account yet: the web client says "Confirming an account through its link is not available yet." Until the server can, the log-in screen shows the `403` of an unconfirmed account as a message and offers nothing else.

## Keeping the screens up to date

The server has no stream of changes, so the client asks again.

- **The list of workflows** asks again 5 s after the previous answer arrived, while the screen is visible, and when the user pulls it down.
- **A run** asks again every second while its status is `queued` or `running`, and stops when it is `succeeded` or `failed`. With the SWR library, `refreshInterval` accepts a function that "will receive the latest data and should return the interval in milliseconds" ([SWR, API](https://swr.vercel.app/docs/api)), so the stop is a function of the status. The page does not say what the library does when that function returns 0; the prototype measures it.
- **Out of the foreground**, nothing is asked. On a return to the foreground, the screen asks once at once. React Native has no tab focus, so SWR needs `initFocus` to count the return of the app as a focus ([SWR, React Native](https://swr.vercel.app/docs/advanced/react-native)).

The worst case for a run, written step by step and **to be measured** on a phone:

| Time | Event |
|---|---|
| 0 | the server records `succeeded` |
| at most 1 s plus one request | the next request goes out, if the interval counts from the end of the previous answer |
| plus one request | the answer arrives, the screen changes, the asking stops |

So the screen shows the end of a run after about one second plus two request times. If the request in flight read the run just before it ended, the next one is the one that shows it. A real stream (server-sent events) would need a new route and a change of the contract, which is a decision of the whole team.

## Switches and lists

- **A switch sends the state asked for, never "the other one"**: `PATCH /api/workflows/{id}` with `{"enabled": true}` or `{"enabled": false}`. It then shows the state the server answered, so a refusal leaves it where it was. While a change is on its way, the switch stays focusable and says it is busy (`aria-disabled` on the web client, `front/web/src/workflows/EnabledSwitch.tsx`), so a screen reader keeps its place.
- **A refused change is translated from the problem `code`**, never from the status alone. Three refusals of `PATCH /api/workflows/{id}` are specific to enabling: `409` (`connection.required`) when a connection is required (the message sends the user to the web client), `422` (`workflow.source_unreachable`) when the user may not watch what the trigger names (for example, the service's app is not installed on the repository or the user cannot see it, so the message points to access rather than a retry), `502` (`service.unavailable`) when the service is unavailable.
- **The workflow and run lists are paged** (`GET /api/workflows` and `GET /api/workflows/{id}/runs`; the catalogue at `GET /api/about.json` is not paged): `limit` from 1 to 100 (20 when left out) and `offset` from 0; past the last page the page is empty. Because the server counts and fetches in two separate queries, `total` can differ from the returned page under concurrent writes (for example, a non-empty `items` array alongside `total: 0`); the client must show the returned `items` whenever `items` is non-empty and never treat `total === 0` alone as an empty page. The tests of a paged list use no item, exactly one page, one page plus one item, an offset past the end, and a non-empty page with `total: 0`.
- **Every error message with a known problem `code` is chosen from it**, checked against the generated `ProblemCode`, never against a pattern of our own. Transport failures (including the server-unreachable state) and responses with a missing or unknown code (such as a non-JSON proxy error) must fall back to translated generic messages.

## The session and the address

- **The session is the cookie of [ADR 0008](../decisions/0008-keep-sessions-in-the-database-behind-an-httponly-cookie.md)**: `area_session`, 7 days, the server unchanged. The mobile client must confirm that the cookie holds on the phone before the ADR records it; the prototype does this first, since the React Native documentation says "Cookie based authentication is currently unstable." ([Networking](https://reactnative.dev/docs/network), v0.89). The page lists an iOS defect with `302` redirects and does not describe Android.
- **An address is checked after it is parsed**: the scheme must be `http` or `https` and the host must not be empty, because a URL parser accepts `javascript:…` without an error. Then `GET <address>/api/health` must answer `200`. Only then is the address kept.
- **Changing the address logs the user out**: the cookie belongs to the old server, so the client deletes it.
- **Clear text is blocked by Android from API level 28 by default** ("On Android, as of API Level 28, clear text traffic is also blocked by default", same page). The released build must accept only HTTPS. The development build alone allows `http`, to reach the computer through `adb reverse`.
- **The `Secure` attribute of the cookie must not be weakened** to make a demonstration work: the defense runs over HTTPS.

## Languages and accessibility

The client must show every screen in French and in English, start in the language of the phone, and let the user choose another in the settings. It must meet WCAG AA: a label on every control, a run status never carried by colour alone, a logical focus order, errors announced to a screen reader, and touch targets of at least 48 dp. The audit uses TalkBack on a phone and a committed script that computes the contrast of the theme colours. Its results go to [`docs/accessibility/audit.md`](../accessibility/audit.md), which is empty today.

## The APK and the checks

- **Docker Compose must build an installable APK** without a manual step and without a build service of a third party. It is signed with a throwaway key generated at each build, so anyone can build one; an APK signed with another key cannot be installed over it, and the page of the build says so.
- **The CI must run only when `front/mobile/` or `back/openapi.yaml` changes**: regenerate the API client and fail on any difference from the committed one, run the type check, the linter and the tests, then build the APK.
- **The tests cover the logic only**: the check of an address, the rule that stops the asking, the translation of an error. The screens are checked by hand with TalkBack.

## What the prototype must show first

A throwaway prototype of two days at most: log in, list the workflows, switch one. It must show, in this order, that:

1. **the session cookie holds**: after logging in and fully closing the app, `GET /api/users/me` answers `200`; after logging out, `401`. It is measured over `http` through `adb reverse`, then over `https`. If it fails, the choices are Kotlin, whose network layer manages cookies, or a bearer token, which changes the server and the contract and is a decision of the team;
2. **an APK builds in Docker Compose** with no manual step and without Expo's online build service, with `expo prebuild` then `./gradlew assembleRelease`. This path comes from the Expo documentation and a third-party guide and has not been tried;
3. **TalkBack reads the list screen**;
4. **the generated client works unchanged** behind the address layer.

If one of these fails, the client moves to Kotlin or the team decides. The versions of the tools are copied from their own output in the report of the prototype. The decision is then recorded in an ADR, which links back to this page.

## How to observe what is already true

| Claim | Command, from the repository root | Expected |
|---|---|---|
| Every route the screens call exists | `grep -n -E '^  /(health\|about.json\|users\|users/me\|sessions\|sessions/current\|workflows\|workflows/\{id\}\|workflows/\{id\}/runs\|runs/\{id\}):' back/openapi.yaml` | ten lines, one per route |
| `GET /api/about.json` lists every registered service with its nodes, by name | `go test -C back ./cmd/api/internal/routes/about -run 'TestGenerateServicesMirrorsTheRegistry\|TestGetAboutCatalogue'` | `ok  github.com/EwanCz/Area/back/cmd/api/internal/routes/about`: verifies the catalogue mirrors the registry and the endpoint serves every service and node with its name, description and kind |
| The generated paths are relative to `/api` | `sed -n '6,7p' back/openapi.yaml` | `servers:` then `- url: /api` |
| The server has no stream of changes | `git grep -q -i -E 'text/event-stream\|websocket' -- back ':!*_test.go'; echo $?` | `1` (no match) |
| `GET /api/health` needs no session | `sed -n '31,39p' back/openapi.yaml` | contains `security: []` |
| An account cannot be confirmed through its link yet | `grep -n 'not available yet' front/web/src/i18n/locales/en.json` | the line `Confirming an account through its link is not available yet.` |
| The mobile folder holds no code | `git ls-files front/mobile` | `front/mobile/.gitkeep` only |
