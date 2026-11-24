---
description: Code review — how to launch it, severities, AREA criteria (API, workflows, OAuth, clients), anti-false-positive rules, report format
trigger: always_on
---

# RULE: Code review — criteria, severities and launch procedure

## Goal

When the user asks for a **review** ("run a review", "review this PR"), the agent applies **this rule in full**. It defines what we look for, how we rank it, what we are allowed to report, and how the review is delegated.

A review that does not follow this rule is not a review: it is a read-through.

## 1. Launch procedure

1. **Delegate to a subagent**, never review in the main context: the review must be done by a reader who did not write the code and does not carry the author's intent bias.
2. **The agent's brief explicitly contains**:
   - the **exact diff** (`git diff origin/main...HEAD` or the list of files);
   - the **functional context** (what the PR is meant to do, and why, and its Linear issue);
   - the **path of this rule** + the `.claude/rules/` relevant to the diff;
   - the **gates already passed** (build, tests, linters, OpenAPI contract test) with their real output;
   - the order to **verify every finding in the code before reporting it**.
3. **Never hand the agent an invariant "to assert" that you have not measured yourself**. Ask it to derive and measure, not to confirm a hypothesis.
4. **Several agents in parallel** if the diff spans disjoint areas (e.g. one for the back end, one for the web client, one for CI and Docker). One agent for a coherent diff.
5. The report comes back to the user **with the findings, not with a summary of the diff**, separating what the agent verified from what it assumes.

## 2. Severities

Every finding carries **exactly one** severity:

| Severity | Definition | Examples |
|---|---|---|
| **Critical** | Crash, data loss or corruption, exploitable flaw | SQL injection, a route that reads another user's workflow (IDOR), a webhook accepted without its signature, a token logged in clear, a panic on a malformed request |
| **Warning** | Bug, performance regression, structural anti-pattern, violation of a `.claude/rules/` | off-by-one in pagination, an N+1 query, business logic in a client, an endpoint missing from `openapi.yaml`, a reaction retried without idempotency |
| **Info** | Style, readability, minor suggestion | improvable naming, possible simplification |

**Tie-break**: when unsure between two levels, pick **the lower one**. A `Critical` that is not one destroys trust in all the others.

## 3. What we look for — general dimensions

In order of importance:

1. **Design** — is the code in the right place (server vs client, engine vs service integration, handler vs store)? Business rules belong to the application server, never to a client.
2. **Functionality** — does the code do what the author intended? Edge cases, concurrency, unhandled errors, behavior in common browsers **and** on Android.
3. **Complexity** — can it be simpler? **Over-engineering** is a finding: code that solves a speculative future problem instead of the current need.
4. **Tests** — do they exist, and **would they actually fail** if the code broke? Traps to look for (see `fix-process-green-test-locking-a-defect-and-overly-deterministic-fake.md`): assertion copied from observed output, assertion that recognizes a shape instead of a value, test double tamer than the real dependency (a third-party API that never times out, a frozen clock, a webhook never delivered twice).
5. **Contract** — every endpoint the diff adds or changes is in `back/openapi.yaml`, errors included, and the generated clients are up to date.
6. **Naming** — do names say what the thing is?
7. **Comments** — in English, no ticket references, only the why the code cannot show.
8. **Style / consistency** — compliant with the linters and neighboring conventions.
9. **Documentation** — README, `HOWTOCONTRIBUTE.md` and `docs/` updated if behavior, setup, the API or the catalogue changes.
10. **Every line** — the diff is read entirely. A line you do not understand is said, not skimmed.
11. **Context** — read around the diff. Does the change improve or degrade overall code health?
12. **Reuse** — does the diff invent a helper, type or component that already exists? A concept that gets a second shape is a finding.
13. **Accessibility and languages** — a client change keeps WCAG AA (labels, contrast, keyboard focus) and puts every user-facing text in the translation files, in both languages.

## 4. What we look for — security and robustness (always)

The server receives requests from **untrusted** clients and webhooks from the internet.

- **Input**: every body, query parameter and header is validated **before** use; sizes are bounded; an unknown field or a malformed body is refused with a 4xx, never a panic.
- **Authorization**: every route that takes a resource id checks that the caller owns it (or is an admin); the caller comes from its credential, never from a client-sent id.
- **Injection**: SQL through parameters only; no user input in a shell command, a template rendered as HTML, or a URL the server fetches without an allow list (SSRF).
- **OAuth and sessions**: `state` checked and single-use, PKCE where the provider supports it, redirect URIs from an exact allow list, tokens stored encrypted or at least never logged.
- **Webhooks**: signature verified on the raw body before anything runs; a replayed delivery does not run twice.
- **Concurrency**: data shared between handlers and workers is protected or handed over through the queue; a job picked by two workers is impossible or harmless.
- **Denial of service**: a caller cannot make the server allocate, store or run proportionally to a value it controls; third-party calls have timeouts.
- **Secrets**: no key, token or password in the code, the repository, the logs or the Docker images; every variable in `.env.example`.

## 5. Repository-specific gates

**Violating one of these = `Warning` at least, `Critical` if the impact is a crash, data loss or a flaw.**

| Gate | Source |
|---|---|
| Every HTTP route is RESTful and written in `openapi.yaml` first | `fix-architecture-a-route-of-the-api-is-restful.md` |
| Business logic only in the application server | the subject |
| Conventional Commits, **no `Co-Authored-By` trailer** or AI mention | `core/commit.md` |
| A documented claim comes with its demonstration | `fix-format-a-documented-claim-comes-with-its-demonstration.md` |
| Pre-existing inconsistency touched: fixed or reported, never extended | `fix-process-rework-preexisting-inconsistencies.md` |

### Verification gates

The commands are filled in once each part of the stack exists. Until then, the gate is: the build, the tests and the linter of every part the diff touches, run with their real output, and the CI of the PR.

| Gate | Command |
|---|---|
| Back end: build, tests, lint | *to be defined* (`go build ./...`, `go test ./...`, `golangci-lint run`) |
| Web client: build, tests, lint | *to be defined* |
| Mobile client: build, tests, lint | *to be defined* |
| OpenAPI description matches the implementation | *to be defined* |
| The whole stack builds and starts | `docker compose up --build` |

## 6. Reporting rules (anti false positives)

These rules take precedence over exhaustiveness. A noisy report does not get read.

1. **Every finding is verified in the code before being written.** Cite `file:line`. A finding without an exact location is not reported.
2. **Every finding has a concrete failure scenario**: inputs / state → wrong output or crash. If you cannot write it, the finding is not ready — downgrade it to `Info` or drop it.
3. **No finding on code the diff does not touch**, unless the diff worsens it or directly depends on it (context finding, stated as such).
4. **No personal preference disguised as a defect.** A matter of taste is an `Info` prefixed with `Nit:`.
5. **Never claim a gate result you did not run.** "Tests pass" requires the real output and an exit code read directly, never through a pipe.
6. **Explicitly report what could not be verified** rather than implying full coverage.

## 7. Output format

```markdown
## Verdict

<GO | GO-with-changes | NO-GO> — <one sentence>

## Critical (n)

### <short title>

- **Where**: `back/webhook/github.go:42`
- **Defect**: <one sentence>
- **Failure**: <inputs/state → consequence>
- **Fix**: <the direction, not an essay>

## Warning (n)

<same structure>

## Info (n)

<short list, one line each>

## Not verified

<what could not be, and why>
```

**Verdict**: `NO-GO` only if there is at least one `Critical`. `GO-with-changes` if `Warning`s must be addressed before merge.

## Example

- ❌ **Before (wrong)**: "I read the PR, looks clean, a few style remarks" — no severity, no location, no scenario, review done by the person who wrote the code.
- ✅ **After (right)**: subagent briefed with the diff + this rule + the real gates → `Critical` on `back/workflow/handler.go:42` ("`GET /workflows/{id}` loads the workflow by id without comparing its owner to the session user → any logged-in user reads any workflow, including its connected service names"), verdict `NO-GO`.
