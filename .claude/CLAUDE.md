# AREA — project context for Claude Code
 
## Hard rules

- **Never run `git commit`** (or any command that creates a commit) in this repository, even if asked indirectly or as part of a larger task. Always leave changes staged/unstaged and let the user commit themselves.
- Commit messages in this repo must be [Conventional Commits](https://www.conventionalcommits.org/) (enforced by `.pre-commit-config.yaml` via `conventional-pre-commit`) — keep that in mind when drafting a message for the user to use, even though you won't run the commit.

## What this project is

AREA is an Epitech "umbrella" group project: clone the IFTTT/Zapier concept. Full spec lives in the three PDFs at the repo root — read them before planning non-trivial work:

- [area-project.pdf](../area-project.pdf) — subject: functional/technical requirements, milestones, grading.
- [area-additional_features.pdf](../area-additional_features.pdf) — catalogue of optional features (AI-\*, ENG-\*, SEC-\*, SYS-\*) with detailed acceptance criteria.
- [area-security_evidence.pdf](../area-security_evidence.pdf) — required evidence format for any selected SEC-\* feature (attack scenario → reproduction → observed evidence → protection → verification → limits).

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
services/      — presumably per-service integration code/config
Makefile       — `server`, `web`, `mobile`, `tests`, `clean`, `fclean`, `re` targets (currently stubs)
```

## Go development

Before any Go coding, review, debugging, troubleshooting, or setup task, load the `samber/cc-skills-golang@golang-how-to` skill first — it routes to whichever other Go skills the task needs.

## Required Go skills

The following Go skills from `samber/cc-skills-golang` MUST always be applied when working on this project. Load them at the start of every Go-related task, regardless of whether the user explicitly mentions them.

- `samber/cc-skills-golang@golang-code-style`
- `samber/cc-skills-golang@golang-data-structures`
- `samber/cc-skills-golang@golang-design-patterns`
- `samber/cc-skills-golang@golang-documentation`
- `samber/cc-skills-golang@golang-error-handling`
- `samber/cc-skills-golang@golang-modernize`
- `samber/cc-skills-golang@golang-naming`
- `samber/cc-skills-golang@golang-safety`
- `samber/cc-skills-golang@golang-security`
- `samber/cc-skills-golang@golang-testing`
- `samber/cc-skills-golang@golang-troubleshooting`

## Working conventions

- Prefer small, verifiable changes consistent with "State of the art" + "Proof of Concept" practice: justify technology choices against requirements rather than defaulting to familiar tools, and build quick demos to de-risk unproven pieces before committing to them in the main codebase.
- Don't implement a feature from the catalogue halfway and call it done — check its full acceptance-criteria list in `area-additional_features.pdf` before marking it complete.
- Any new Service/Action/REAction should map to a real use case someone on the team actually needs, not be added just to hit `S`/`A`/`R` counts.
