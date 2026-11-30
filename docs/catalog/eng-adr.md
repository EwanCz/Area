# ENG-ADR – Architecture decision records

- **Owner:** Esteban
- **Domain:** software engineering
- **Points:** 1
- **Milestone:** MVP (the three records), FINAL (every member defends them)

> "Leave the reasons behind important architecture choices, not a novel."

## Why we chose it

The subject leaves the important architecture choices to the group and asks each member to defend them live. Writing each one down with its real alternatives forces the team to compare before deciding, and gives every member the same reasons to defend. We had started doing it before selecting the feature: the records live in `docs/decisions/`.

What we want to learn: how to write a decision short enough to be read, with alternatives rejected for this project rather than called bad, and how to keep records honest when a decision changes (dated revisions, superseded records).

## Acceptance criteria

| Criterion (from the subject) | How to observe it | Proof |
|---|---|---|
| At least three significant architecture decision records are committed, one of them about the workflow engine, each saying why it deserved a record. | Partly met: two records are accepted, `0001-run-the-back-end-as-a-modular-monolith.md` and `0004-generate-the-go-server-from-openapi-yaml.md`. Not yet: the record about the workflow engine (how an event becomes runs without repeating a reaction), and the "why it deserved a record" part in each. | `docs/decisions/` |
| Each gives context, real alternatives, decision and accepted consequences. | Met for 0001 and 0004: each has the sections Context, Options considered, Decision and Consequences. | `docs/decisions/0001-…`, `docs/decisions/0004-…` |
| Rejected alternatives are rejected for this project, not declared universally bad. | To check on every record before the MVP. | Not yet |
| Records are dated and carry a status, and superseded decisions point to their replacement. | Met for 0001 and 0004: each header gives `Status` and `Date`, and each revision is dated under `## Revisions`. No record is superseded yet. | `docs/decisions/` |
| Any group member can say what the product would look like under a rejected option the evaluator picks. | Not yet: a short session per milestone where a member describes the product under a rejected option of a record they did not write. | Not yet |
