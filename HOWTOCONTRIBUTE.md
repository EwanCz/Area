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

You need Git, Make and [pre-commit](https://pre-commit.com/#install). The back end is written in Go and needs Go 1.26 or later (its server generator, `oapi-codegen` v2.9.0, requires it). The web client is written in TypeScript with React and Vite and needs Node.js 26 (CI runs Node 26; packages accept Node `^22.22.2 || ^24.15.0 || >=26.0.0`). The mobile toolchain and the Docker Compose setup are not yet defined.

```bash
git clone git@github.com:EwanCz/Area.git
cd Area
pre-commit install --hook-type pre-commit --hook-type commit-msg
```

Run the last command once per clone: without it, no hook checks your commits.

`make server` builds the three back-end binaries into `back/bin/`: `api`, `worker` and `scheduler`. `back/bin/api` listens on `API_ADDR` (default `:8080`, see `.env.example`); `curl localhost:8080/api/health` answers `{"status":"pass"}`, and `Ctrl-C` stops it. After changing `back/openapi.yaml`, regenerate the server with `cd back && go generate ./...` and commit the result.

For the web client, install its dependencies once with `cd front/web && npm ci`. `npm run dev` starts the Vite development server and proxies `/api` to `http://localhost:8080`. `make web` runs TypeScript type checking (`tsc -b`) and builds the production bundle into `front/web/dist/`. After changing `back/openapi.yaml`, regenerate the typed API client with `cd front/web && npm run generate` and commit `front/web/src/api/generated/`. The `mobile` target is still a placeholder.

## Repository layout

| Path | Holds |
|---|---|
| `back/` | The application server, which owns all the business rules. `back/openapi.yaml` is the API contract; `back/cmd/` holds the three binaries (`api`, `worker`, `scheduler`), `back/internal/` their packages |
| `front/web/` | The web client, the only place where workflows are built |
| `front/mobile/` | The Android client, which lists, enables, disables and monitors workflows |
| `services/` | Planned location of the third-party integrations |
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
- Every HTTP route is RESTful and is written in `back/openapi.yaml` before its handler.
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
| no secret committed | a key, token or password in the commits | `docker run --rm -v "$PWD:/repo" zricethezav/gitleaks:v8.30.1 git /repo` |

The back-end checks run only when `back/` or the workflow changed, and the web checks only when `front/web/`, `back/openapi.yaml` or the workflow changed; on `main` they always run, and every Monday too. Why each tool was chosen: [`docs/technology/ci.md`](docs/technology/ci.md).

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

**The procedures to add a Service, an Action, a REAction or a workflow node are not yet written**, because the server has no extension point yet. They must be added here, step by step and reproducible, by the change that creates each extension point. During the defense, a trivial node type must be added by following this page.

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
