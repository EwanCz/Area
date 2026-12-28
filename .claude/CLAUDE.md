# AREA — project context for Claude Code

## Hard rules

- Agents may commit, following `rules/core/commit.md`: [Conventional Commits](https://www.conventionalcommits.org/) (enforced by `.pre-commit-config.yaml` via `conventional-pre-commit`), one intent per commit, on a branch made from `origin/main`, never on `main`.
- Pull requests are opened as drafts and link their Linear issue (`Closes ARE-<n>`).
- No `Co-Authored-By` trailer and no AI mention in commits, PRs or PR comments (`rules/core/commit.md`); `.claude/settings.json` also turns off Claude Code's own attribution.

## What this project is

AREA is an Epitech "umbrella" group project: clone the IFTTT/Zapier concept. Full spec lives in three PDFs in `subject/` (not tracked by git: `*.pdf` is ignored, get them from the Epitech intranet) — read them before planning non-trivial work. Read them with `pdftotext -layout`.

- `subject/area-project.pdf` — subject: functional/technical requirements, milestones, grading.
- `subject/area-additional_features.pdf` — catalogue of optional features (AI-\*, ENG-\*, SEC-\*, SYS-\*) with detailed acceptance criteria.
- `subject/area-security_evidence.pdf` — required evidence format for any selected SEC-\* feature (attack scenario → reproduction → observed evidence → protection → verification → limits).

Selected catalogue features (each a Linear parent issue): ENG-ADMIN, ENG-ADR, ENG-ASYNC, ENG-EXT, SYS-K8S, SYS-HEALTH, SEC-AUTH.

### Deliverable shape

- An **application server** exposing an OpenAPI-described HTTP API (all business logic and rules live here).
- A **web client** (browser) — the only place workflows are *built* (the "builder" is web-only).
- A **mobile client** (Android) — lists, enables/disables and monitors workflows; does not build them.
- Full-stack frameworks are discouraged: client/server must stay cleanly split so different members can own each side against the OpenAPI contract.
- Whole stack must run reproducibly via **Docker Compose**.

### Domain model

- **Service**: a third-party integration a user subscribes to (e.g. Gmail, GitHub, Discord...). Pick real things the team actually uses.
- **Action**: an event a service detects (`hook`); **REAction**: a task the product performs in response.
- **AREA**: one Action wired to one REAction — the smallest possible workflow.
- **Workflow**: a chain of nodes (`trigger` → `reaction`(s) → optional `condition` with two branches, no nesting, branches terminate and don't merge) walked by the server once the Action fires.
- **Hooks** run server-side, independent of any client being open, and must not re-fire on the same occurrence indefinitely (dedup/idempotency is an architectural decision to document).
- Data flows between nodes via declared keys and key-path references (e.g. `{{ trigger.subject }}`); undeclared key paths must be rejected at save time; substitution never evaluates user-supplied code.

### Auth

- Local auth (username/password) **and** OIDC (login via an external identity provider) are both required.
- When a Service must act later on a user's behalf, store **OAuth2** delegated credentials for that service (this is separate from OIDC: OIDC = who the user is, OAuth2 = what the app can do on their behalf).
- How external identities map to local users, and the lifecycle of delegated credentials, are our own data/security design decisions — must be documented.

### Required base properties (always keep these true)

- `GET` service-discovery endpoint listing Services/Actions/REActions with enough metadata for clients to work without a hard-coded catalogue.
- Workflow structural validity (linear chain, ≤1 condition, no nesting, branches don't merge) is checked **at save time**, server-side.
- OpenAPI description is the contract between clients and server — keep it in sync, a test should fail if implementation and spec disagree.
- Both clients: WCAG AA accessibility, usable in ≥2 languages end-to-end (registration → creating an AREA).


## Milestones

1. **Plan** (week 1): tech-selection docs (front/back/persistence, each comparing options with evidence), chosen additional features + rationale, task breakdown, PM method/tools.
2. **MVP** (week 4): reproducibly deployable product, one end-to-end workflow (trigger + ≥2 reactions + 1 condition), first technical docs, updated plan, visible progress on ≥1/3 of selected catalogue points.
3. **Final Product**: everything selected, full `README.md`/`HOWTOCONTRIBUTE.md` docs, accessibility audit report, final planning artifacts, post-mortem, live presentation + technical defense (evaluators can ask to reproduce any claim live — keep a fallback recording for demos depending on unreliable third parties).

## Repo layout (current skeleton)

```
back/          — application server (Go)
front/web/     — web client (the workflow builder lives here)
front/mobile/  — Android client
Makefile       — `server`, `web`, `tests`, `clean`, `fclean`, `re` (`mobile` not implemented yet)
docs/          — architecture/, decisions/ (ADRs for architecture decisions, copy 0000-template.md), technology/ (front end, back end, persistence: the comparison, the choice and its consequences, never an ADR), catalog/ (one page per selected feature: criterion → how to observe it), security/, formats/, accessibility/
back/openapi.yaml — the API contract, written before the handlers
```

Stack (see `docs/technology/`): Go back end with PostgreSQL; web client in React + Vite + TypeScript, API client generated by orval, SWR, react-i18next, Vitest, Oxlint; Android client planned in React Native, `front/mobile/` still empty.

## Go development

Before any Go coding, review, debugging, troubleshooting, or setup task, load the `golang-how-to` skill first — it picks the other `golang-*` skills the task needs (from `samber/cc-skills-golang`, versions pinned in `skills-lock.json`). Do not load them all by default. Only some of the skills it names are installed (`ls .claude/skills`): skip a missing one, and say so when it matters for the task.

## Mobile development

Before any work in `front/mobile/` (code, review, debugging, upgrade), load `expo-overview` first: it routes to the other Expo skills the task needs. Do not load them all by default. For performance (lists, re-renders, startup, bundle size) add `react-native-best-practices` and `vercel-react-native-skills`.

These skills describe Expo in general, not AREA. Where they disagree with `docs/architecture/mobile-client.md`, `docs/technology/frontend.md` or an ADR, the project documents win, and the disagreement is reported. Two differences to keep in mind: the client is Android only (the iOS and Apple HIG parts of `expo-native-ui` and `expo-ui` do not apply), and the APK is built in Docker without EAS (the `eas-*` skills are not installed on purpose).

## Hooks and settings

`.claude/settings.json` (shared) runs two hooks, which need `jq` on the machine: `.claude/hooks/guard-git.sh` refuses a commit on `main` or a detached HEAD and any `--no-verify`; `.claude/hooks/gofmt-edited-file.sh` runs `gofmt -w` on each Go file Claude edits. It also denies reading `.env` files and enables the `gopls-lsp` plugin (needs `go install golang.org/x/tools/gopls@latest`) and the `typescript-lsp` plugin (needs `npm install -g typescript-language-server typescript`). `.mcp.json` declares the Linear MCP server the `linear-issues` skill uses.

Claude Code never edits this file on its own: when a convention or the stack changes, update it in the same pull request.

## Skills

- `golang-how-to` and the `golang-*` skills: Go work, see above.
- `expo-overview` and the `expo-*` skills (from `expo/skills`): the Android client, see "Mobile development". `react-native-best-practices` (from `callstackincubator/agent-skills`) and `vercel-react-native-skills` (from `vercel-labs/agent-skills`): React Native performance.
- `grill-me` (manual only, `/grill-me`): a question-by-question interview that stress-tests a plan or a design before it is written down; it uses `grilling`.
- `linear-issues`: creating or breaking down Linear issues (parent with its template, sub-issues as concrete behaviour, dependencies).
- `pull-requests`: writing, opening and following a pull request, conflicts, and the Linear status that follows it.
- `new-fix-rule`: after a mistake reached the code, creates the corrective `fix-*` rule.
- `document-feature`: before committing a finished feature, puts it on the right docs pages (`docs/`, README, HOWTOCONTRIBUTE, `openapi.yaml`, an ADR), every claim with its demonstration. It supersedes `golang-documentation` for project docs; `golang-documentation` still applies to godoc comments.

## Rules

Every file in `.claude/rules/` is a rule; a violated rule is a defect. Rules without `paths` load every session; rules with `paths` (`back/**`, `front/**`, test files, scripts) load only when a matching file is read, so read them explicitly before writing in a part of the repo you have not opened yet. On a mistake in the code, the `new-fix-rule` skill creates a new `fix-*` rule, added to the table below when it belongs to one of its situations. Paths below are relative to `.claude/rules/`.

| Situation | Apply |
|---|---|
| Reviewing | delegate to the `reviewer` agent (`.claude/agents/reviewer.md`), briefed as its description says |
| Committing | `core/commit.md` |
| Creating a branch, pushing, switching branch | `core/branch-and-push.md` |
| Opening or updating a PR, resolving conflicts | the `pull-requests` skill |
| Adding or changing an HTTP route | `fix/architecture/fix-architecture-a-route-of-the-api-is-restful.md` |
| Touching auth, webhooks or validation | `core/security.md`, `fix/reasoning/fix-reasoning-an-exception-to-a-check-is-read-as-the-forger.md`, `fix/reasoning/fix-reasoning-a-guard-after-the-write-is-only-an-alarm.md`, `fix/reasoning/fix-reasoning-a-library-may-fail-without-throwing.md`, `fix/reasoning/fix-reasoning-postgres-refuses-the-nul-character.md`, `fix/reasoning/fix-reasoning-a-list-built-from-input-is-bounded.md` |
| Writing a test | `fix/process/fix-process-green-test-locking-a-defect-and-overly-deterministic-fake.md`, `fix/reasoning/fix-reasoning-bounded-contract-check-the-empty-state.md`, `fix/execution/fix-execution-a-test-helper-opens-a-dependency-like-the-server.md` |
| Writing a screen | `fix/process/fix-process-a-screen-without-mockup-is-validated-as-a-picture.md`, `fix/process/fix-process-an-interaction-is-tested-with-every-input-method.md`, `fix/reasoning/fix-reasoning-a-detour-comes-back-to-where-it-started.md` |
| Writing docs | the `document-feature` skill, `fix/format/fix-format-a-documented-claim-comes-with-its-demonstration.md` |
| Exploring the code | `fix/process/fix-process-query-the-graphify-graph-before-exploring.md` |
| Finishing a plan | `core/simplify-after-plan.md` |

Personal working habits (shell quirks, how an agent reports or plans) belong in each developer's `~/.claude/rules/`, not here.

## Working conventions

- Prefer small, verifiable changes consistent with "State of the art" + "Proof of Concept" practice: justify technology choices against requirements rather than defaulting to familiar tools, and build quick demos to de-risk unproven pieces before committing to them in the main codebase.
- Don't implement a feature from the catalogue halfway and call it done — check its full acceptance-criteria list in `subject/area-additional_features.pdf` before marking it complete.
- Any new Service/Action/REAction should map to a real use case someone on the team actually needs, not be added just to hit `S`/`A`/`R` counts.
