# How to contribute to AREA

This guide is for the members of the AREA team: how to set up the repository, propose a change, and extend the product with new Services, Actions, REActions and workflow nodes.

## Table of contents

1. [Setting up your environment](#setting-up-your-environment)
2. [Repository layout](#repository-layout)
3. [Contribution workflow](#contribution-workflow)
4. [Conventions](#conventions)
5. [Tests and checks](#tests-and-checks)
6. [Opening a pull request](#opening-a-pull-request)
7. [Extending the product](#extending-the-product)
8. [Reporting a bug or a vulnerability](#reporting-a-bug-or-a-vulnerability)

## Setting up your environment

You need Git, Make and [pre-commit](https://pre-commit.com/#install). The back end is written in Go and needs Go 1.26 or later (its server generator, `oapi-codegen` v2.9.0, requires it). The web client needs Node and npm (last built with Node 26.15.0 and npm 12.2.3; the CI runs Node 26); the mobile toolchain is not yet defined. To run the stack with Docker Compose, see the [README](README.md#running-the-stack).

```bash
git clone git@github.com:EwanCz/Area.git
cd Area
pre-commit install --hook-type pre-commit --hook-type commit-msg
```

Run the last command once per clone: without it, no hook checks your commits.

`make server` builds the three back-end binaries into `back/bin/`: `api`, `worker` and `scheduler`. `back/bin/api` and `back/bin/worker` need `DATABASE_URL` (see `.env.example`) to point at a database that already holds the migrations, and refuse to start otherwise (see [Adding a database migration](#adding-a-database-migration) to prepare one). Both also need `TOKEN_ENCRYPTION_KEY`, which `openssl rand -base64 32` generates. `back/bin/api` then listens on `API_ADDR` (default `:8080`); `curl localhost:8080/api/health` answers `{"status":"pass"}`, and `Ctrl-C` stops it. After changing `back/openapi.yaml`, regenerate the server with `cd back && go generate ./...` and commit the result.

For the web client, the commands that install its dependencies, start its development server and build its bundle are in the [README](README.md#the-web-client). After changing `back/openapi.yaml`, regenerate the typed API client with `cd front/web && npm run generate` and commit `front/web/src/api/generated/`. The `mobile` target is still a placeholder.

### Working with Claude Code

The repository ships a shared Claude Code setup: `.claude/` (instructions in `CLAUDE.md`, rules, skills, the `reviewer` agent, hooks, `settings.json`) and `.mcp.json`. Claude Code reads it on its own when started at the root of the repository. You need three more tools for it:

- `jq`, which the hooks of `.claude/hooks/` use to read what Claude is about to run. Without it, a hook fails and checks nothing.
- `gopls`, for the `gopls-lsp` plugin that `settings.json` enables: `go install golang.org/x/tools/gopls@latest`.
- `typescript-language-server`, for the `typescript-lsp` plugin, which reads the web client: `npm install -g typescript-language-server typescript`.

On the first start, Claude Code asks you to approve the Linear MCP server of `.mcp.json`, which the `linear-issues` skill needs.

The hooks act on what Claude runs, never on your own terminal:

| Hook | What it does |
|---|---|
| `guard-git.sh`, before each shell command | refuses a `git commit` on `main` or on a detached HEAD, and any git command with `--no-verify`; the branch is read in the folder the commit runs in (`git -C <dir>` or a leading `cd <dir>`), else in the repository root, so a commit in a worktree on another branch goes through |
| `gofmt-edited-file.sh`, after each file edit | runs `gofmt -w` on the file when it is a Go file |

Observe it: `echo '{"tool_input":{"command":"git push --no-verify"}}' | .claude/hooks/guard-git.sh | jq -r .hookSpecificOutput.permissionDecision` prints `deny`; with `"git status"` as the command, the hook prints nothing, which lets the command run.

`settings.json` also stops Claude from reading `.env` files with its Read tool. A command such as `cat .env` run through its shell is not blocked.

## Repository layout

| Path | Holds |
|---|---|
| `back/` | The application server, which owns all the business rules. `back/openapi.yaml` is the API contract; `back/cmd/` holds the three binaries (`api`, `worker`, `scheduler`), `back/internal/` their packages |
| `back/migrations/` | The database migrations (`.sql` files and their `atlas.sum`), and the Go package that tells each build which ones it expects |
| `front/web/` | The web client, the only place where workflows are built |
| `front/mobile/` | The Android client, which lists, enables, disables and monitors workflows |
| `back/internal/connectors/` | The services and node types of the product, and the one file that registers them (`connectors.go`) |
| `docs/` | Architecture, decisions, technology studies, catalog features, security, formats and accessibility |

## Contribution workflow

1. **Find or create an issue** in Linear (team "Area"). Discuss a significant change before coding it.
2. **Create a branch** from the latest `main`. Never commit on `main`.
   ```bash
   git fetch origin main
   git checkout -b feat/my-feature origin/main
   ```
3. **Make your change.** One pull request covers one topic.
4. **Update the documentation** in the same pull request (see [Documentation](#documentation)).
5. **Run the [tests and checks](#tests-and-checks).**
6. **Commit**, following the [commit conventions](#commit-messages).
7. **Push** your branch and **open a draft pull request**:
   ```bash
   git push -u origin feat/my-feature
   ```

## Conventions

### Branch names

```text
<type>/<slug>
```

- **Type:** one of the [commit types](#commit-messages), in lowercase.
- **Slug:** a short description of the work in English, in lowercase, with words separated by hyphens.

| Valid | Invalid | Why it is invalid |
|---|---|---|
| `feat/job-queue` | `Feat/job-queue` | The type has an uppercase letter |
| `docs/persistence-decision` | `docs_persistence` | There is no `/` after the type |
| `fix/webhook-signature` | `fix/stuff` | The slug does not describe the work |

- Create the branch from the latest `origin/main` (see [Contribution workflow](#contribution-workflow)).
- Commit only the work the branch name describes. A fix found along the way goes on its own branch.
- Do not reuse a branch once its pull request is merged.

No hook checks branch names.

### Commit messages

We follow [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/):

```text
<type>[(<scope>)][!]: <description>

[body]
```

- **Types:** `feat`, `fix`, `docs`, `style`, `refactor`, `perf`, `test`, `build`, `ci`, `chore`, `revert`.
- **Scope:** optional. It names a real area: `back`, `web`, `mobile`, `services`, `docs`, `ci`.
- **Description:** in English, imperative, starting with a lowercase letter, without a final period. It states the effect of the change.
- **Body:** optional. It explains why, with lines of at most 100 characters.
- A breaking change of `openapi.yaml` or `about.json` takes `!` and a `BREAKING CHANGE:` line.
- One commit has one intent.
- No ticket reference: the Linear link goes in the pull request.
- No `Co-Authored-By` trailer for an AI tool and no mention of an AI tool.

```text
feat(back): verify the signature of GitHub webhooks
fix(web): keep the workflow draft after connecting a service
```

Once installed, the hooks in `.pre-commit-config.yaml` reject a message that is not a Conventional Commit. They do not check the other rules above. Before a commit, they also check trailing whitespace, the end of files, YAML and TOML syntax, and leftover merge conflict markers; and, when the commit holds Go files, `gofmt` and golangci-lint on `back/` (the first such commit builds golangci-lint, a minute or two, then it is cached).

### Code

- Business rules belong to the application server, never to a client.
- Every HTTP route is RESTful and is written in `back/openapi.yaml` before its handler, and every response it documents gets a case in `documentedCases` (`back/cmd/api/internal/contract_test.go`).
- Every error the API answers is a problem document (RFC 9457, `application/problem+json`): the `Problem` schema of `back/openapi.yaml`, with a stable `code` the clients translate (`route.not_found`: lowercase words, a domain then a cause), a `type` that is `urn:area:problem:` followed by the code, and an English `detail` for developers. The codes are an enum of that schema, so a new code is added there first; `go generate ./...` then gives its Go constant (`api.CodeRouteNotFound`) and `npm run generate` the web client its TypeScript value (`ProblemCode`). The web client shows a code only through its translation, under `errors.codes` of `front/web/src/i18n/locales/en.json` and `fr.json` (`user.username_taken` is `errors.codes.user.username_taken`), and drops a code its `ProblemCode` does not list; a new code therefore also gets a translation in both files, or the test `has a … translation for every code of the contract` in `front/web/src/components/ErrorMessage.test.tsx` fails. A handler answers one by returning `problem.New(http.StatusNotFound, api.CodeRouteNotFound, "…")` as its error, with one `api.ProblemField` (`field`, and `step` for a workflow) per field refused for a 422; it never writes an error body itself. Any other error it returns answers `500` with the code `server.internal`, and its text goes to the log only. An unknown route answers the same shape: with `back/bin/api` running, `curl -i localhost:8080/api/nope` gives `404`, `Content-Type: application/problem+json` and `{"code":"route.not_found","detail":"No route GET /api/nope.","status":404,"title":"Not Found","type":"urn:area:problem:route.not_found"}`. Tests: `TestErrorsAreProblemDocuments` (a 401, a 404 and a 422), `TestAnUnexpectedErrorIsA500ThatHidesItsCause`. An operation of `back/openapi.yaml` needs a session unless it declares `security: []`; `session.Require` in `back/cmd/api/internal/session/session.go` answers `401` (`auth.session_required`) without one and gives the handler its user through `session.Caller(ctx)`. A new public operation is also added to `publicOperations` there, which `TestPublicOperationsAreThoseOpenAPIDeclaresPublic` checks against the description.
- Code comments are in English.
- Every user-facing text of a client is translated in at least two languages, and both clients target WCAG AA.
- Never commit secrets, `.env` files or build output.

The back end is formatted with `gofmt` and linted with golangci-lint (its default linters), and the web client is linted with Oxlint (`npm run lint`, type-aware); the CI refuses code that is not.

### Documentation

- A design decision that others must respect gets a record in `docs/decisions/`: copy [`0000-template.md`](docs/decisions/0000-template.md) and take the next free number, after checking the open pull requests.
- A technology comparison goes in `docs/technology/`.
- Every claim about the product comes with a way to observe it: a command with its expected output, a test name or steps in a client. What does not work yet is written as planned.

## Tests and checks

A bug fix or a new feature comes with tests that fail if the behavior breaks.

`make tests` is the entry point of the test suite. It runs the back-end tests (`go test ./...` in `back/`) and the web client tests (`npm test` in `front/web/`); the mobile client has no tests yet.

The tests that need PostgreSQL are skipped unless `TEST_DATABASE_URL` is set; the CI sets it, against a `postgres:16-alpine` service, so they always run there. Each of them creates a database of its own next to the one the variable names (its user needs the `CREATEDB` right) and drops it afterwards:

```bash
docker run --rm -d --name area-test-db -e POSTGRES_PASSWORD=pw -p 127.0.0.1:54330:5432 postgres:16-alpine
TEST_DATABASE_URL='postgres://postgres:pw@127.0.0.1:54330/postgres?sslmode=disable' make tests
docker stop area-test-db
```

### The API contract

`back/openapi.yaml` is the contract between the server and the clients, so a test fails when the two disagree. A handler that does not match the generated interface does not compile; `TestContract` (`back/cmd/api/internal/contract_test.go`) covers what compiling does not. It calls every exchange the description documents on the handler the server really serves, and checks the request and the response against `back/openapi.yaml` with `kin-openapi`, naming the route and the difference.

`TestContractCoversEveryDocumentedResponse` keeps that coverage complete: it fails when a route or a status of `back/openapi.yaml` has no case in `documentedCases`. Adding a route therefore means adding one case per response it documents, errors included; without it the contract test would stay green while checking nothing about that route.

Observe them:

```bash
cd back && go test -run TestContract ./cmd/api/internal/
```

→ `ok  github.com/EwanCz/Area/back/cmd/api/internal`. Both run inside `make tests` and inside the `back end` job of the CI, on every pull request.

To see them refuse a disagreement, break one on purpose in a scratch checkout:

| Change | Failure |
|---|---|
| `GetHealth` (`back/cmd/api/internal/server.go`) answers `api.GetHealth200JSONResponse{}`, leaving `status` empty | `GET /api/health: the 200 response does not match openapi.yaml: response body doesn't match schema #/components/schemas/Health: Error at "/status": value is not one of the allowed values ["pass"]` |
| `GetHealth` returns an error, so the strict handler answers an undocumented `500` | `GET /api/health: the 500 response does not match openapi.yaml: status is not supported` |
| a route is added to `back/openapi.yaml` with no case, here `GET /services` | `no case of documentedCases calls these responses of openapi.yaml: GET /services -> 200` |

Every pull request and every push to `main` run the `Checks` workflow (`.github/workflows/checks.yaml`); its last job, `all checks passed`, fails when any check fails. Run the same checks locally before pushing:

| Check on the pull request | Refuses | Run it locally |
|---|---|---|
| conventions and files: commit messages, title | a commit or a title that is not a Conventional Commit | the `commit-msg` hooks, installed by `pre-commit install --hook-type commit-msg` |
| conventions and files: Linear link | a description without `Closes`, `Fixes`, `Resolves` or `Part of ARE-<n>` | read your description |
| conventions and files: file hooks | trailing whitespace, a missing final newline, invalid YAML or TOML, merge markers | `pre-commit run --all-files` |
| conventions and files: decision records | two files of `docs/decisions/` with the same number | `ls docs/decisions` |
| conventions and files: workflows | an invalid workflow file | `docker run --rm -v "$PWD:/repo" -w /repo rhysd/actionlint:1.7.12` |
| back end | unformatted Go, a `go vet` or golangci-lint finding, a failing test, a broken build | formatting and lint run in the pre-commit hooks; in `back/`: `gofmt -l .`, `go vet ./...`, `go test -race ./...`, `go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 run` |
| back end: generated code | a generated server that differs from `back/openapi.yaml` | in `back/`: `go generate ./... && git diff --exit-code` |
| back end: vulnerabilities | a known vulnerability reachable from the code | in `back/`: `go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...` |
| back end: OpenAPI | an `openapi.yaml` the Redocly `recommended` rules refuse | `npx @redocly/cli@2.86.0 lint back/openapi.yaml` |
| web client | an Oxlint finding, a failing Vitest test, a TypeScript or Vite build error | in `front/web/`: `npm run lint`, `npm test`, `npm run build` |
| web client: generated client | generated files under `front/web/src/api/generated/` that differ from `back/openapi.yaml` | in `front/web/`: `npm run generate && git diff --exit-code -- src/api/generated` |
| web client: dependencies | a dependency with a `high` or `critical` advisory | in `front/web/`: `npm audit --audit-level=high` |
| docker stack: Dockerfiles | a hadolint finding | `git ls-files -z -- '*Dockerfile' \| xargs -0 docker run --rm -v "$PWD:/repo" -w /repo hadolint/hadolint:v2.16.1 hadolint` |
| docker stack: build | an image of `compose.yaml` that does not build, or a variable `compose.yaml` requires missing from `.env.example` | `sed -e '/_URL=$/b' -e 's/=$/=placeholder/' -e "s#^TOKEN_ENCRYPTION_KEY=.*#TOKEN_ENCRYPTION_KEY=$(openssl rand -base64 32)#" .env.example > /tmp/stack.env && docker compose --env-file /tmp/stack.env build` |
| docker stack: start | a stack that does not become healthy, or a web client that does not reach the API | with the same `/tmp/stack.env`: `docker compose --env-file /tmp/stack.env up -d --wait`, then `curl -fsS http://127.0.0.1:5173/api/health` (`{"status":"pass"}`); `docker compose --env-file /tmp/stack.env down -v` stops it |
| no secret committed | a key, token or password in the commits | `docker run --rm -v "$PWD:/repo" zricethezav/gitleaks:v8.30.1 git /repo` |

The back-end checks run only when `back/` or the workflow changed, the web checks only when `front/web/`, `back/openapi.yaml` or the workflow changed, and the docker stack checks only when `compose.yaml`, `.env.example`, a Dockerfile, `front/web/nginx.conf`, the Go module files, the migrations or the workflow changed; on `main` they always run, and every Monday too. Why each tool was chosen: [`docs/technology/ci.md`](docs/technology/ci.md).

## Opening a pull request

- Open it as a **draft**, targeting `main`.
- Write the title and the description in English. Identifiers are not translated.
- Do not mention AI tools in the pull request or its comments.

### Title

The title follows the [commit message](#commit-messages) format: `<type>[(<scope>)][!]: <description>`, for example `feat(back): verify the signature of GitHub webhooks`.

### Description

Copy this format into the description and replace every `<...>` placeholder:

```markdown
## Summary

<What the pull request does and why.>

Closes ARE-<n>

## Changes

- <One line per change.>

## Type of Change

<One or more of: feat, fix, docs, style, refactor, perf, test, build, ci, chore, revert.>

## Testing

<The commands you ran and their results.>

## Checklist

- [ ] The pull request covers a single topic
- [ ] Tests are added or updated
- [ ] The documentation is updated
- [ ] `back/openapi.yaml` matches the endpoints
- [ ] The tests, linters and builds that exist for the modified parts pass
```

- **Linear link:** keep it in `Summary`. Use `Part of ARE-<n>` instead of `Closes ARE-<n>` for a partial delivery.
- **Testing:** report only what you ran, never what you intend to run.
- **Checklist:** tick a box only if it is true and you have verified it.
- **Interface changes:** add screenshots.
- **Stacked pull request:** if it builds on another pull request, say so at the top of the description.

## Extending the product

During the defense, a trivial node type must be added by following this page. The procedure to add a Service is not yet written.

### Adding a workflow node

A workflow node is a trigger, a REAction or a condition. Every node type implements the interface `node.Node` of `back/internal/node` ([ADR 0005](docs/decisions/0005-declare-node-parameters-and-keys-in-go.md)): the engine and the save-time validation only use that interface, so a new node changes nothing in them.

1. **Implement `node.Node`** in the package of its service. `Definition` describes it: its type id `<service>.<name>` (the service is the part before the dot), its kind, its parameters and the keys it publishes. `Validate` checks the parameters when a workflow is saved, with no side effect and no network call; it starts with `node.CheckParams`, which refuses a missing or undeclared parameter and a value of the wrong type (a string is accepted for every type, since it may be a `{{ … }}` reference). `Execute` does the work with only what `node.Input` gives it (the resolved parameters, the shared HTTP client, the user's token, a logger) and returns the values of its keys. A call to the service goes through `in.HTTP`, never a client of the node's own (`TestNoCodeCreatesItsOwnHTTPClient` fails on one): `in.HTTP` carries the connect and request limits of the process, and a node that returns the error of `in.HTTP.Do` or of reading its body through `httpclient.Explain(ctx, in.HTTP, err)` makes a run past a limit fail with `<service>: no complete answer within 15s (HTTP_REQUEST_TIMEOUT)` ([calls to third parties](docs/architecture/overview.md#calls-to-third-parties)).
   ```go
   type sendEmail struct{}

   func (sendEmail) Definition() node.Definition {
   	return node.Definition{
   		Type:        "gmail.send_email",
   		Kind:        node.KindReaction,
   		Name:        "Send an email",
   		Description: "Sends an email from your Gmail account.",
   		Params: []node.Param{
   			{Name: "to", Type: node.TypeString, Required: true, Description: "One email address."},
   			{Name: "subject", Type: node.TypeString, Required: true, Description: "One line."},
   			{Name: "body", Type: node.TypeString, Description: "Plain text."},
   		},
   		Keys: []string{"message_id"},
   	}
   }

   func (s sendEmail) Validate(params node.Values) []node.FieldError {
   	return node.CheckParams(s.Definition(), params)
   }

   func (sendEmail) Execute(ctx context.Context, in node.Input) (node.Values, error) {
   	token, err := in.Token(ctx)
   	if err != nil {
   		return nil, err
   	}
   	// … call the Gmail API with in.HTTP and token …
   	_ = token
   	return node.Values{"message_id": "…"}, nil
   }
   ```
   A trigger sets `Kind: node.KindAction` and `Detection` (`node.DetectionWebhook` or `node.DetectionPolling`). The engine takes a trigger's keys from its event and never calls its `Execute`, which returns an error; a trigger whose parameters narrow the events that start it (a label) also implements `node.Matcher`, `Matches(params, data)`. A trigger whose events come from a place its user must be allowed to see (a repository) implements `node.Watcher`: `Watch(ctx, in)` checks it with the user's token when the workflow is enabled and returns a `node.Watch`, whose `Resource` must be what the service's `Parse` puts in `webhook.Delivery.Resource` for the same place; it refuses with an error wrapping `node.ErrNotWatchable` and a `node.FieldError`, the same for "absent" and "not visible". When the service can tell, by what `Watch` returned rather than by the parameters, whether the user still sees it, the trigger also implements `node.Rechecker`: `Recheck(ctx, in, watch)` gets the event's `Subscription` and `Resource`, and answers nil, an error wrapping `node.ErrNotWatchable` (the workflow gets no run for this event), or any other error (the worker tries again later); a `Watcher` without it is started on what `Watch` recorded. `github.pull_request_opened` (`back/internal/connectors/internal/github/pull_request_opened.go`) is a complete example of a trigger. A condition sets `Kind: node.KindCondition` and publishes `node.ResultKey`, `true` for the `then` branch. A parameter that takes a string, a number or a boolean uses `node.TypeAny`. A string parameter that takes one value of a fixed list, such as the operator of `core.condition`, lists them in `Options`: `GET /api/about.json` serves them as `options`, the web builder offers them as a choice, and `node.CheckParams` refuses any other value, a `{{ … }}` reference included (`TestCheckParamsAcceptsOnlyTheOptionsOfAParameter`, from `back/`: `go test -run Options -v ./internal/node/`). A required parameter is missing when `node.Missing(params, name)` says so (absent, null or an empty string): call it instead of rewriting that rule. `core.condition` (`back/internal/connectors/core/condition.go`) is a complete example of a condition, and `gmail.send_email` (`back/internal/connectors/internal/gmail/send.go`, [how it works](docs/architecture/gmail-send-email.md)) of a REAction that calls a third-party API. A REAction that posts through a webhook the provider created with the consent reads it with `in.Webhook(ctx)` and never asks for `in.Token`: the webhook does not depend on the access token, and asking for it would refresh it (`discord.post_message`, `back/internal/connectors/internal/discord/post.go`, [how it works](docs/architecture/discord-post-message.md)). A `Validate` that checks a value written as is skips a value holding a reference, `node.HasReference(text)`, which is known only when the run starts.
2. **Test it with `nodetest.Conformance(t, sendEmail{})`** (`back/internal/node/nodetest`): it fails when the definition breaks a rule of `node.Check` or when `Validate` accepts a missing required parameter. Then test what `Execute` sends against a fake of the service's API.
3. **Register it**: add it to `Nodes` of the `Provider` value of its service, in `service.go` of the package of the service (`back/internal/connectors/internal/gmail/service.go` for Gmail), which also holds the `node.Service` with its id, name, description and `node.AuthOAuth2` or `node.AuthNone`. A new service also exports its own `Provider` there, with its `OAuth2` client when its nodes need the account of the user (below; `provider.Provider`, from `back/internal/connectors/internal/provider`) and takes one entry in `providers` of `back/internal/connectors/connectors.go`, the list of providers written by hand, which `Registry` flattens for `node.NewRegistry`. Nothing else lists node types. `TestEveryRegisteredNodeKeepsTheContract` then runs the conformance test on it, and `back/bin/api` and `back/bin/worker` refuse to start, logging `node registry`, when two nodes share a type id, a node breaks a rule of `node.Check`, or its service is declared by no provider.

### Letting users connect a service

A service whose nodes need the account of the user, `node.AuthOAuth2`, declares its OAuth2 client in the `OAuth2` field of its `Provider` (`provider.OAuth2`), written in an `oauth2.go` of its package (`back/internal/connectors/internal/gmail/oauth2.go`): `Prefix`, the prefix of its variables (`GMAIL`), `Endpoint`, the addresses of the provider, with whatever its authorization address must carry (Google's `access_type=offline&prompt=consent`), and `Scopes`, the narrowest its nodes need. The reason for a value (Discord's webhook scope, GitHub's empty scopes, Google's offline access) is a comment next to it in that file. A service with no account, such as `core`, leaves the field nil. `OAuth2Configs` (`back/internal/connectors/oauth2.go`) is one loop over the providers and names no service: it reads the app with `provider.Env.App(prefix)`, sets `AuthStyleInParams`, and takes the redirect URL from `<PREFIX>_REDIRECT_URL`. Add `<PREFIX>_CLIENT_ID`, `<PREFIX>_CLIENT_SECRET` and `<PREFIX>_REDIRECT_URL` to `.env.example`, the three of them to the `api` service of `compose.yaml` and the first two to `worker`, then extend `TestOAuth2ConfigsAskEachProviderForWhatItsServiceNeeds`. The routes need no change ([how it works](docs/architecture/connecting-a-service.md)). If the provider offers revocation, it also declares the `Revoker` field of its `Provider`: `provider.Revoker{NeedsApp, New}`, written in the `revoke.go` of its package (`back/internal/connectors/internal/discord/revoke.go`). `New(id, secret, client)` returns the `connections.Revoker`, which may implement `connections.Discarder` too (the connections route asserts it); `NeedsApp` is `true` when the provider authenticates the revocation with the id and the secret of your app, and `Revokers` (`back/internal/connectors/revokers.go`, one loop over the providers) then gives the service no revoker while `<PREFIX>_CLIENT_ID` or `<PREFIX>_CLIENT_SECRET` is empty; with `NeedsApp` false (Google) `New` gets empty strings and the service always has one. A provider that takes the token as a form (RFC 7009) calls `revocation.FormToken` (`back/internal/connectors/internal/revocation`), which sends the refresh token, or the access token when there is none, and keeps every token and address out of its errors; do not write those lines again.

### Receiving the webhooks of a service

A service that pushes events implements `webhook.Receiver` (`back/internal/webhook`) in `back/internal/connectors/internal/<service>`: `Verify` checks the signature on the raw body, `Parse` turns the payload into a delivery or returns `webhook.ErrIgnored`. Declare it in the `Receiver` field of the `Provider` of the service, a function that takes the secret and returns the receiver (`receiver` in `back/internal/connectors/internal/github/webhook.go`); the provider also declares its `OAuth2` client, whose `Prefix` names the secret. `Receivers` (`back/internal/connectors/webhooks.go`, one loop over the providers) gives the service its receiver only when `<PREFIX>_WEBHOOK_SECRET` is not empty (`GITHUB_WEBHOOK_SECRET` for GitHub); without it the webhooks of the service answer `404`. Add that variable to `.env.example` and to the `api` service of `compose.yaml`. The route, `POST /api/webhooks/<service>`, needs no change.

### Adding a database migration

A feature that stores something adds a migration: a `.sql` file in `back/migrations/`, applied by the `migrate` service before the back end starts ([ADR 0004](docs/decisions/0004-apply-the-migrations-once-before-the-back-end-starts.md)). The application server never creates or changes a table itself, and never calls GORM's `AutoMigrate`.

1. **Write the file** `back/migrations/<YYYYMMDDHHMMSS>_<what>.sql`, in plain SQL, with a UTC time from `date -u +%Y%m%d%H%M%S`. The part before the first `_` is the version. Never edit a file that was already merged: a database that applied it does not run it again, so change the schema with a new file.
2. **Refresh `atlas.sum`**, the checksum of the folder, with the Atlas the project builds (no install needed). From the root of the repository:
   ```bash
   docker compose build migrate
   docker run --rm --user "$(id -u):$(id -g)" -v "$PWD/back/migrations:/migrations" \
     --entrypoint atlas area-migrate migrate hash --dir file:///migrations
   ```
   `cd back && go test ./migrations/` then passes; it fails with `atlas.sum lists … but the folder has …` when you forgot this step.
3. **Apply it and look.** `docker compose up -d --build --wait` rebuilds `migrate` and the back end with the new file. `docker compose logs migrate` shows `-- ok`, and `docker compose exec db psql -U area -d area -c 'select version, applied, total from atlas_schema_revisions.atlas_schema_revisions'` shows your version with `applied = total`. Without `--build`, `migrate` runs the previous image and fails with `Error: checksum mismatch`, which is also what a new file without a refreshed `atlas.sum` gives.
4. **Commit the `.sql` file and `atlas.sum` together.** If another branch added a migration, merging conflicts on `atlas.sum`: keep both `.sql` files and run step 2 again.

A migration must keep working for the code of the previous build for one release, because a database that is ahead is accepted: add a column before the code uses it, and drop one only once no build reads it.

To apply the migrations on a database that Compose does not run, build the image with `docker build --target migrate -t area-migrate back`, then `docker run --rm --network <network of the database> -e DATABASE_URL=postgres://… area-migrate`.

### Vocabulary

| Term | Meaning |
|---|---|
| Service | A third-party integration a user subscribes to |
| Action | An event a Service detects |
| REAction | A task the product performs in response |
| Workflow node | A step of a workflow: trigger, REAction or condition |

### Requirements for the extension points

- Node implementations must share a documented interface that covers validation and execution.
- Node types must register at startup, isolated from the workflow execution logic, without loading third-party code dynamically.
- Adding a node type must not change the engine: its commit touches only the new node and its registration.
- A new Action or REAction must appear in `about.json` without a second hard-coded catalog or a change to the payload shape.
- An Action must not fire again and again for the same occurrence.
- Data passes between nodes through declared keys, such as `{{ trigger.subject }}`. An undeclared key must be rejected when the workflow is saved, and substitution must never run user-supplied code.
- A new Service, Action or REAction must answer a real need of a team member.

## Reporting a bug or a vulnerability

For a **bug**, create a Linear issue with:

- the commit and your environment;
- the steps to reproduce;
- the expected and actual behaviors;
- the relevant logs or screenshots, without secrets.

For a **security vulnerability**, do not open a public issue or pull request: tell the team privately.
