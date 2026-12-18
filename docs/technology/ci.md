# Continuous integration – technology selection

- **Status:** Decided
- **Date:** 2026-12-01
- **Authors / defended by:** Esteban

## Need

Every pull request and every push to `main` must be checked by a machine, because the local pre-commit hooks can be skipped (`--no-verify`, or a member who never installed them). The CI must refuse:

- a commit message or a pull request title that is not a Conventional Commit;
- a pull request whose description does not link its Linear issue;
- two decision records with the same number;
- Go code that is not formatted, fails `go vet` or the linter, fails a test or does not build;
- generated server code that differs from what `oapi-codegen` produces from `back/openapi.yaml` (ADR 0002);
- an `openapi.yaml` that the OpenAPI linter refuses;
- a known vulnerability reachable from the back end, a web or mobile dependency with a high or critical advisory, and a committed secret;
- a Dockerfile that hadolint refuses, an image of `compose.yaml` that does not build, a stack that does not start, or a web client that does not reach the API;
- a mobile client that does not type check, whose generated API client differs from `back/openapi.yaml`, or whose APK does not build.

The repository is private and belongs to a personal GitHub account: every run counts against the account's free Actions minutes, and some settings need the owner (see [Settings outside the repository](#settings-outside-the-repository)).

The checks live in `.github/workflows/checks.yaml`; `HOWTOCONTRIBUTE.md` lists them with the command that runs each one locally. Versions were read on 2026-12-01 from each project's latest GitHub release.

## Decisions

### One workflow named `Checks`, with one final job

- **Options:** one workflow per part (back end, conventions, security); one workflow with a job per part.
- **Choice:** one workflow named `Checks`, a job per part, and a final job `all checks passed` that fails when any other job failed or was cancelled.
- **Why:** `.github/workflows/mirror.yaml` copies `main` to the Epitech repository after a successful run of a workflow named `Checks` on a push, so the name is imposed. GitHub's documentation ("Handling skipped but required checks") states that a workflow skipped by a path filter leaves its required checks "Pending" and blocks merging, while a job skipped by a condition reports "Success". Requiring only the final job lets the other jobs be skipped when their files did not change.
- **What we give up:** the job list of the final job (`needs:`) must be kept in step with the jobs: a new job not listed there is not required.

### Path filter with `dorny/paths-filter`

- **Options:** the workflow's own `paths:` filter; `dorny/paths-filter` v4.0.3 in a first job.
- **Choice:** `dorny/paths-filter`; the back-end job runs on a pull request only when `back/**` or the workflow changed, and always on a push to `main` and on the weekly run.
- **Why:** the workflow's `paths:` would skip the whole run, the case above that blocks merging.
- **What we give up:** one more third-party action, which needs `pull-requests: read`.

### Commit messages and titles: the repository's own hooks

- **Options:** commitlint (Node); replaying the `commit-msg` hooks of `.pre-commit-config.yaml`.
- **Choice:** `pre-commit run --hook-stage commit-msg --commit-msg-filename <file>` on every commit of the pull request (merge commits excluded) and on its title, with pre-commit 4.7.0.
- **Why:** one source for the rules, the same locally and in the CI. Measured locally: `feat(back): a good message` passes; `Update stuff` fails "Conventional Commit" (re-measured with conventional-pre-commit v4.5.0).
- **What we give up:** Python is installed in the job only to run pre-commit.

### Go checks before the commit

- **Options:** the CI only; golangci-lint's own pre-commit hooks (`golangci-lint`, which lints only the changes since `HEAD`, and `golangci-lint-full`, both run from the repository root with `--fix`); local hooks.
- **Choice:** two local hooks in `.pre-commit-config.yaml`, run only when the commit holds Go files: `gofmt` (fails when a file is not formatted) and `cd back && golangci-lint run` on the whole module, without `--fix`, with golangci-lint v2.15.0 installed by pre-commit itself (`language: golang`). The CI's file step skips both (`SKIP=gofmt,golangci-lint`), since its back-end job runs the same checks.
- **Why:** a formatting or lint error is caught on the member's machine instead of costing a red CI run and a fixing commit. The official hooks run from the root, where there is no `go.mod` (the module is in `back/`), and `--fix` would rewrite files during the commit. Measured: both hooks pass on the current code; in a separate worktree, an unformatted file fails `gofmt` and an unchecked `f.Close()` fails golangci-lint (`errcheck`).
- **What we give up:** the first commit with Go files builds golangci-lint, a minute or two once per machine; each commit with Go files takes a few seconds more; committing Go needs Go installed. The hooks can be skipped (`--no-verify`): the CI stays the check that counts. pre-commit installs every hook's environment before it runs, the skipped ones included, so the CI would build golangci-lint on every run (about 2 minutes, measured): it caches `~/.cache/pre-commit` with `actions/cache` v6.1.0, keyed on `.pre-commit-config.yaml`, and builds again only when that file changes.

### Linear link in the description

- **Options:** a GitHub app; a pattern in the workflow.
- **Choice:** the description must match `\b(closes|fixes|resolves|part of) +ARE-[0-9]+`, case ignored. Pull requests opened by Dependabot are exempt: their author is set by GitHub, and the exemption only skips this check.
- **Why:** nothing to install. Measured on seven descriptions: `Closes ARE-144`, `Part of ARE-68 (…)` and `closes are-12` pass; `Covers ARE-48`, `Fixes #12` and `xcloses ARE-1` fail; two spaces after the word pass.
- **What we give up:** the pattern does not check that the issue exists.

### Go version in the CI: `1.26.x`

- **Options:** `go-version-file: back/go.mod`; `stable`; `1.26.x`.
- **Choice:** `go-version: "1.26.x"` with `check-latest: true` in `actions/setup-go` v7.1.0, the newest patch of the minimum version `back/go.mod` declares (`go 1.26.0`).
- **Why:** with `go-version-file`, setup-go installs exactly 1.26.0, without the security fixes of later patches, and govulncheck would report the standard library of that version forever. `stable` would build with a newer Go, so a function added after 1.26 would pass the CI and break for a member on 1.26. Without `check-latest`, setup-go keeps the patch preinstalled on the runner: on 2026-12-11 that was 1.26.11, and govulncheck failed on three flaws of `net/http` that 1.26.12 fixes.
- **What we give up:** the minor version is written twice, in `back/go.mod` and in the workflow; raising one means raising the other (the workflow says so next to the value).

### Go linter: golangci-lint with its default linters

- **Options:** `staticcheck` alone; golangci-lint with a chosen set of linters; golangci-lint with its defaults.
- **Choice:** golangci-lint v2.15.0, default linters, no configuration file, through `golangci/golangci-lint-action` v9.3.0.
- **Why:** it runs `staticcheck`, `govet`, `errcheck`, `ineffassign` and `unused` in one tool. Measured on the back-end skeleton: three `errcheck` findings, all real (unchecked `Close` errors in a test), fixed; then `0 issues.`
- **What we give up:** no stricter rule yet; a configuration file comes with the first rule the team wants to add or tune.

### Vulnerabilities: govulncheck

- **Options:** OSV-Scanner, which reads the lockfiles of every ecosystem; `golang/govulncheck-action` v1.1.0; govulncheck v1.10.0 run in the back-end job.
- **Choice:** `go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...` in the back-end job, so it uses the job's Go version; it runs on every pull request that touches `back/`, on every push to `main` and every Monday.
- **Why:** the back end is the only code today. govulncheck reports only the vulnerabilities whose vulnerable function our code can reach, which is the failure threshold: govulncheck gives no severity score to compare with. The action installs Go `stable` by default (its `go-version-input` defaults to `stable` and takes precedence over a version file), not the version the code is built with. Measured on the skeleton: `No vulnerabilities found.`
- **What we give up:** the web and mobile dependencies have their own audit (below).

### Web dependencies: npm audit

- **Options:** OSV-Scanner v2.7.1, one scanner for every lockfile; `npm audit`, built into npm.
- **Choice:** `npm audit --audit-level=high` in the web job, right after `npm ci`, so it runs whenever that job does. The mobile job runs the same command (exit 0 on 2026-12-18; 3 `moderate` advisories on `minimatch`, through Expo, are printed and none blocks).
- **Why:** Go keeps govulncheck, which reports only the flaws our code can reach; OSV-Scanner would add a second scanner for Go without that filter. `npm audit` needs nothing installed, and `--audit-level` sets "the minimum level of vulnerability for npm audit to exit with a non-zero exit code" ([npm docs](https://docs.npmjs.com/cli/v11/commands/npm-audit/)). The threshold is `high`: a `high` or `critical` advisory fails the pull request; `low` and `moderate` ones are printed only. Dev dependencies are included: they run in the CI and on every member's machine. Measured on 2026-12-12: `found 0 vulnerabilities`.
- **What we give up:** a `moderate` advisory does not block; Dependabot's weekly pull requests still bring its fix.

### Secrets: gitleaks

- **Options:** trufflehog; `gitleaks/gitleaks-action` v3.0.0.
- **Choice:** `gitleaks-action` v3 on every pull request, push and weekly run, with its pull request comments turned off.
- **Why:** its README states the license key is "Only required for Organizations, not personal accounts", which is our case. Without comments, the job needs no write permission.
- **What we give up:** a leak is reported in the job's log and summary, not as a comment on the line.

### OpenAPI linter: Redocly CLI

- **Options:** vacuum (Go, v0.43.0); Redocly CLI (Node, 2.86.0); Spectral (Node).
- **Choice:** Redocly CLI 2.86.0, ruleset `recommended`, run with `npx` on Node 22 (it needs Node 22.12 or later).
- **Why (team choice):** a stable major version, a version pinned in the workflow rather than a script downloaded at run time (vacuum's documented CI install pipes `install_vacuum.sh` into `sh`), and the same vendor as Redoc, which was a candidate for the browsable API interface (Swagger UI was chosen instead: [backend.md](backend.md#browsable-interface-swagger-ui)). In its source at 2.86.0, `recommended` makes `no-empty-servers` and `security-defined` errors: `openapi.yaml` therefore declares a server and marks `/health` public with `security: []`.
- **What we give up:** Node is installed in the back-end job; locally, running the linter needs Node or Docker.

### Workflow files: actionlint

- **Options:** none; actionlint 1.7.12.
- **Choice:** actionlint 1.7.12 from its Docker image, on every run.
- **Why:** a typo in a workflow can disable a check silently. Measured: no finding on `mirror.yaml` and `checks.yaml`.
- **What we give up:** one Docker image pulled per run.

### Dependency updates: Dependabot

- **Options:** Renovate; Dependabot.
- **Choice:** Dependabot, weekly, for the Go modules of `back/`, the npm packages of `front/web/` and the GitHub Actions, with titles `build(deps): …` (`build(deps-dev): …` for a web development tool) and `ci(deps): …`.
- **Why:** built into GitHub, nothing to install; the prefixes make its pull requests pass the commit message check.
- **What we give up:** the mobile dependencies are not in `.github/dependabot.yml` yet.

### Database tests: a PostgreSQL service container

- **Options:** skip the tests that need PostgreSQL in the CI; start PostgreSQL in a step (`docker run`); a service container of the job.
- **Choice:** a `postgres:16-alpine` service on the back-end job, the image of `compose.yaml`, with `TEST_DATABASE_URL` set on the test step. GitHub starts it before the steps and waits for its health check ([Creating PostgreSQL service containers](https://docs.github.com/en/actions/use-cases-and-examples/using-containerized-services/creating-postgresql-service-containers)).
- **Why:** skipped, the storage and migration tests would pass in the CI whatever the code does; a service container needs no script and is removed with the job.
- **What we give up:** a few seconds of start-up on every back-end run; the image tag is written twice, in `compose.yaml` and in the workflow.

### Docker images: hadolint and `docker compose build`

- **Options:** `docker compose build`; `docker buildx bake` on `compose.yaml` with the GitHub Actions cache ([Docker docs](https://docs.docker.com/build/ci/github-actions/cache/)).
- **Choice:** a `docker stack` job that runs hadolint 2.16.1 (its Docker image) on every tracked `Dockerfile`, then `docker compose build` with `.env.example`, each empty value of it (the secrets) replaced by `placeholder`, then `docker compose up -d --wait`, which waits for the healthcheck of every service, and one `curl`: `/api/health` through the web client's address returns `{"status":"pass"}`, which only the API can answer (the client's own page would answer another content). The logs of the stack are printed when a step fails. On a pull request it runs only when a file that shapes the images changes (the `stack` filter of `checks.yaml`); it always runs on `main` and every Monday.
- **Why:** the same commands as [HOWTOCONTRIBUTE.md](../../HOWTOCONTRIBUTE.md#tests-and-checks). `compose.yaml` refuses to start without the `POSTGRES_*` variables (measured: `required variable POSTGRES_DB is missing a value`), so building with `.env.example` also fails when a required variable is missing from it. Its secrets are empty on purpose, and `compose.yaml` refuses an empty `TOKEN_ENCRYPTION_KEY` (measured: `required variable TOKEN_ENCRYPTION_KEY is missing a value`); a build only needs them set, so the job fills them with `placeholder`, for every secret added later too. Starting is stricter than building: the API refuses a `placeholder` where it expects an address (measured: `the redirect URL of github is "placeholder": want an http or https address without a query`, the same for `GMAIL_REDIRECT_URL` and `CONNECTIONS_RETURN_URL`), and the token key must be 32 bytes in base64 (`back/internal/connections/cipher.go`). So the job leaves the `*_URL` variables empty, where Compose's default applies, and writes a key made by `openssl rand -base64 32`. Bake would cache the layers between runs, but it is a second way to build that no member runs. hadolint's default threshold fails on any finding: on 2026-12-12 it refused `back/Dockerfile` twice, an unpinned `apk add git` (ignored on that line, with the reason) and `USER nobody` (now `USER 65534`, the same user by its uid, which Kubernetes' `runAsNonRoot` can check).
- **What we give up:** no layer cache, so each run builds Atlas from source. A back-end change that builds with `go build` but not in the image is caught on `main`, not on its pull request.

### Mobile client: checks and APK build

- **Options:** run the mobile checks on every pull request; run them behind a filter of their own, as for the web; build the APK in the job of the checks or in a job of its own.
- **Choice:** two jobs, each behind a filter of `changed parts`. `mobile client` (filter `mobile`: `front/mobile/**`, `back/openapi.yaml`, the workflow) runs `npm ci`, `npm audit --audit-level=high`, `npm run typecheck`, then `npm run generate && git diff --exit-code -- src/api/generated`. `android apk` (filter `apk`: `front/mobile/**`, the workflow) runs the commands of [frontend.md](frontend.md) §15, point 2 (`docker build --target build`, `docker create`, `docker cp`) and checks that the file holds an `AndroidManifest.xml`. On a pull request each runs only when its files change; both always run on `main` and every Monday, and both are in the `needs:` of `all checks passed`.
- **Why:** the checks take seconds and the APK minutes, so the first answer does not wait for the second. The APK filter leaves out `back/openapi.yaml`: its content comes from the committed files, the generated client among them, so a contract change that is regenerated and committed changes `front/mobile/` and rebuilds the APK, and one that is not fails `mobile client`. A pull request that touches neither path skips both jobs; a skipped job reports Success and `all checks passed` is the only check the ruleset `Base` requires, so it is not blocked ([the first decision](#one-workflow-named-checks-with-one-final-job)). The generated-client check is the web's own step. The Android command line tools of the `Dockerfile` are the numbered archive of revision 24.0, refused unless its SHA-256 matches.
- **Measured:** on 2026-12-16, in a worktree, on three states of `back/openapi.yaml`: unchanged, exit 0; a summary edited, exit 1 with one generated file modified; a new operation in a new tag, exit 1, because orval also edits the tracked `index.ts`, so `git diff` is enough and `git status` is not needed. A wrong SHA-256 for the tools fails the image build (`cmdline-tools.zip: FAILED`, exit 1). On the standard `ubuntu-latest` runner, pull request #305, 2026-12-18, no layer cache: `mobile client` 22 s. `android apk` ran twice on the same `Dockerfile`: 13 min 5 s (run 50372288991, Gradle `BUILD SUCCESSFUL in 6m 7s`) and 8 min 3 s (run 50375231673, second attempt, Gradle 5m 4s). Each time 329 tasks ran, `cmdline-tools.zip: OK` was printed and the APK weighed 20,981,400 bytes, the size of the one built on 2026-12-16 on the author's machine (the contents were not compared). The cause of the 5-minute gap was not looked for. Memory and disk use were not measured: both runs passed.
- **What we give up:** 8 to 13 minutes of a runner at each change of `front/mobile/`, with no layer cache: the Android SDK is downloaded each time. 2 to 3 of those minutes pass between the end of Gradle and the end of the step (the image is exported, then `docker create` and `docker cp`); a faster way was not tried. The job downloads Gradle, its libraries and the Android SDK at each run, so a failed download fails it: on 2026-12-18, two of its five attempts failed that way (`actions/checkout` could not reach github.com; Gradle could not resolve a plugin, with no cause in its log) and both passed when rerun, so a red `android apk` is rerun by hand. Decision of 2026-12-18: no retry of the build step and no layer cache. The steps a cache would cover (packages, SDK) took about 160 s of the first run's 785 s, Gradle's own 5 to 6 minutes would stay, and a cached build would use `docker buildx build`, which the author's machine does not have. The APK is not kept: its signature belongs to the work that builds it in the stack (ARE-115). No linter and no logic test yet: the client has no such code, and they come with the address and login screen (ARE-113). `sdkmanager` of revision 24.0 prints that it is deprecated in favour of `android sdk`: pinning the revision keeps the build working until we move.

### Triggers

- **Choice:** pull requests (opened, updated, reopened, and edited, so a new title or description is checked again), pushes to `main`, and every Monday at 06:00 UTC.
- **Why:** the push run feeds the mirror; the weekly run reports a vulnerability published after the code was merged, or a secret found by a newer gitleaks rule.

## Not checked yet

| What | Added by |
|---|---|
| Web client: formatting | when a formatter is chosen (see `docs/technology/frontend.md` §16) |
| Mobile client: lint, logic tests | the first logic code of the client (ARE-113) |
| Kubernetes manifests (kubeconform) | the changes that add the manifests (SYS-K8S) |

## Settings outside the repository

Only the owner of the repository can set these:

- **Branch protection on `main`**, requiring `all checks passed` before merging: on, through the repository ruleset `Base` (read with `gh api repos/EwanCz/Area/rulesets` on 2026-12-12).
- **Dependabot alerts**, in the repository's security settings.
- **The `GIT_SSH_PRIVATE_KEY` secret** that `mirror.yaml` uses: once `Checks` exists, every successful push to `main` starts the mirror, which fails without it.

## Revisions

- 2026-12-01 – First version: the `Checks` workflow, Dependabot, and the choices above.
- 2026-12-02 – `gofmt` and golangci-lint added as pre-commit hooks for commits that hold Go files; the CI caches the hook environments.
- 2026-12-02 – conventional-pre-commit updated to v4.5.0; the commit hook that refused AI attribution lines was removed by team decision, as not needed: the rule against them stays in `HOWTOCONTRIBUTE.md`, no hook or check enforces it.
- 2026-12-07 – The back-end job runs the tests that need PostgreSQL against a service container.
- 2026-12-12 – The web dependencies are audited and updated by Dependabot; a `docker stack` job lints the Dockerfiles and builds the Compose stack.
- 2026-12-14 – The `docker stack` job also starts the stack and checks that the web client reaches the API through its proxy.
- 2026-12-18 – A `mobile client` job and an `android apk` job check the Android client; the Android command line tools of its Dockerfile are pinned.
