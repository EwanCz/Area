# Plan updates

- **Status:** MVP update
- **Date:** 2026-12-14

The plan is the Linear project "Area": every task is an issue, on a milestone, with an owner, a due date and its dependencies ([project-management.md](project-management.md)). This page says, at each milestone, how far that plan got, what changed in it and why, and what it became. The figures are read in Linear on the date of each section.

## MVP (2026-12-14)

### Where the plan stands

The MVP milestone holds 50 issues that describe one piece of work each (the parent issues that only group them are not counted):

| State | Issues | Which |
|---|---|---|
| Done | 29 | ARE-14, 29, 30, 32, 68, 69, 71, 73, 74, 75, 76, 83, 85, 88, 89, 90, 95, 100, 101, 108, 109, 110, 124, 138, 139, 140, 144, 145, 152 |
| In review (pull request open) | 8 | ARE-31, 91, 93, 99, 112, 132, 133, 135 |
| Not started or in progress | 13 | ARE-15, 16, 17, 18, 92, 94, 97, 111, 122, 123, 125, 126, 151 |

All 21 issues not done are past their due date. Five of the issues done were finished after it: ARE-69, 88, 89, 109 and 110, by one to three days.

**What the MVP asks, and where it stands:**

| MVP deliverable (subject) | State | Issues |
|---|---|---|
| A reproducibly deployable product | the back end, the worker, the scheduler, the database and the web client start with `docker compose up --build`; the web client answers at `http://localhost:5173` | ARE-122, 123 |
| A workflow running end to end: a trigger, two reactions, one condition | **not yet.** The nodes exist (the condition on `main`; the trigger "a pull request is opened", "send an email" and "comment on a pull request" in review). Still missing: the worker handlers that turn an event into runs and execute a run, the substitution of `{{ }}` references, and the builder in the web client, in review | ARE-15, 16, 92, 94; 111, 132, 133, 135 in review |
| A first technical documentation of the core architecture | `docs/architecture/` (overview, workflow model, persistence model, connecting a service, GitHub webhooks) | ARE-125, 126 |
| An updated plan and an analysis of meaningful changes | this page | — |
| Progress on at least a third of the selected catalog points | ENG-EXT (interface, registry, `about.json`), ENG-ADR (ten records), ENG-ASYNC (the queue, River, is in place, but no job is executed yet) | [docs/catalog/](catalog/README.md) |
| The OpenAPI description served | in review | ARE-99 |

### What changed, and why

Each change: what the plan said, what happened, the evidence that caused it, and what it cost.

| # | The plan said | What happened | Evidence | Cost |
|---|---|---|---|---|
| 1 | a job queue to choose: River or a Redis queue ([ADR 0003](decisions/0003-store-each-event-once-and-run-each-reaction-once.md), 2026-12-01) | River, in PostgreSQL ([ADR 0006](decisions/0006-queue-jobs-in-postgresql-with-river.md), 2026-12-07) | the only option that writes an event and its job together without an outbox, and it adds no service to run (ADR 0006) | a load on the queue is a load on the API's database; each River upgrade can bring migrations to add by hand (ADR 0006, Harder) |
| 2 | a run queued after it is recorded | a run and its job written in one transaction (ADR 0006, revision of 2026-12-10) | a queue that cannot be reached must not leave a run that nothing executes | nothing to replay at start-up, so less code |
| 3 | an account must be confirmed before it logs in | confirmation is a setting, `REQUIRE_ACCOUNT_CONFIRMATION`, off by default ([ADR 0008](decisions/0008-keep-sessions-in-the-database-behind-an-httponly-cookie.md), revision of 2026-12-09; ARE-153, a new issue) | no confirmation email can be sent yet, so a new account could never log in | an unconfirmed account could log in until confirmation emails existed; since 2026-12-16 they are sent, and the setting is on by default (ARE-84) |
| 4 | the condition compares values | it compares strictly typed values, and parameters get a fourth type, `any` ([ADR 0009](decisions/0009-compare-strictly-typed-values-in-the-condition.md), [ADR 0005](decisions/0005-declare-node-parameters-and-keys-in-go.md) revision of 2026-12-09) | the choice decides the branch a run takes, and a silent wrong answer would send a workflow down the wrong branch with nothing on screen to show it (ADR 0009) | a comparison of values of different types fails the run instead of guessing a branch; one more parameter type for the clients to draw |
| 5 | delegated OAuth2 tokens stored | stored encrypted with AES-GCM ([ADR 0010](decisions/0010-encrypt-the-tokens-of-the-connected-services.md), 2026-12-11) | whoever reads a token can act on that user's GitHub or Gmail account, and a token cannot be hashed, since the worker must send it as it is (ADR 0010) | one required secret, `TOKEN_ENCRYPTION_KEY`; losing it disconnects every service. Adding it broke the stack build of every open pull request until the CI filled empty secrets (2026-12-12) |
| 6 | services 4 and 5 to choose by 2026-12-10 | Linear and Jira (ARE-138, done 2026-12-09) | both send signed, retried webhooks, so both can give Actions ([eng-ext.md](catalog/eng-ext.md)); the team runs its own work in Linear. **Jira has no real use case yet**: the team does not use it (ARE-138, comment of 2026-12-07) | Jira does not count until it has a use a member would demo, or it is replaced; the `[SERVICE]` issues of Linear and Jira are not created yet |
| 7 | the CI issue closed once each check is seen failing on a demo pull request | closed without the demo (ARE-71, 2026-12-12, team decision) | every check runs and is required on `main`; the demo would cost time before the MVP | the acceptance criteria are not proven red; three checks wait for code that does not exist yet (web formatter, mobile, Kubernetes manifests) |
| 8 | the Plan documents as delivered on 2026-12-01 | corrected after the Plan review: security detailed in the back-end selection, version control justified | the review's grades (back end 4/5, project management 2/4) | — |
| 9 | the end-to-end workflow by 2026-12-13 (ARE-94) | not running on 2026-12-14 (see above) | three causes, given by the team: **the base took longer than planned**: connecting a service with OAuth2 was done on 2026-12-13 instead of 2026-12-10 (ARE-88), storing its tokens on 2026-12-12 instead of 2026-12-10 (ARE-89), the login screens on 2026-12-12 instead of 2026-12-11 (ARE-109); **the work was in series**: ARE-94 is blocked by five issues (ARE-91, 92, 132, 133, 135), none done on 2026-12-14, so one delay pushed the others, although the substitution (ARE-92) depended on nothing and could have started earlier; **availability**: other courses took the members' time in the week before the MVP | the MVP is delivered without its end-to-end workflow unless the chain lands before the review |

### The plan from here

Until the MVP review (2026-12-15), the team works only on what the MVP needs, in this order:

1. **The end-to-end workflow**: merge the nodes in review (ARE-132, 133, 135), write the worker handlers that turn an event into runs and execute a run (ARE-15, 16), then the substitution of references (ARE-92), and run the MVP workflow (ARE-94).
2. **The OpenAPI description served** (ARE-99, in review) and the core architecture documentation (ARE-125, 126).

The other late issues (the builder ARE-111, the deduplication of occurrences ARE-97, the timeouts ARE-18, the restart guarantees ARE-17, the user journey ARE-151) get their new due date and owner at the MVP retrospective, which is recorded here. The FINAL milestone (2027-01-17) keeps its scope until then.

The lessons for the planning of FINAL, from the causes above: start the issues that depend on nothing as soon as possible (ARE-92 did not need to wait), and plan the base with the margin it actually took.
