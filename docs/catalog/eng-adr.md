# ENG-ADR – Architecture decision records

- **Owner:** Esteban
- **Domain:** software engineering
- **Points:** 1
- **Milestone:** MVP (the three records), FINAL (every member defends them)

> "Leave the reasons behind important architecture choices, not a novel."

## Why we chose it

The important architecture choices are the team's to make, and every member must be able to defend them live. Writing each one down with its real alternatives forces the team to compare before deciding, and gives every member the same reasons to defend. We had started doing it before selecting the feature: the records live in `docs/decisions/`.

What we want to learn: how to write a decision short enough to be read, with alternatives rejected for this project rather than called bad, and how to keep records honest when a decision changes (dated revisions, superseded records).

## Acceptance criteria

| Acceptance criterion | How to observe it | Proof |
|---|---|---|
| At least three significant architecture decision records are committed, one of them about the workflow engine, each saying why it deserved a record. | Met: five records are accepted, 0001 to 0005, among them the record about the workflow engine, `0003-store-each-event-once-and-run-each-reaction-once.md`. Each has a "Why this deserved a record" section, and the template asks for it. Observe it: `grep -L '^## Why this deserved a record' docs/decisions/[0-9]*.md` prints only the records still `Proposed` (today `0006-queue-jobs-in-postgresql-with-river.md`). | `docs/decisions/` |
| Each gives context, real alternatives, decision and accepted consequences. | Met for every record: each has the sections Context, Options considered (at least two options), Decision and Consequences. Observe it: `grep -L -e '^## Consequences' docs/decisions/[0-9]*.md` prints nothing. | `docs/decisions/` |
| Rejected alternatives are rejected for this project, not declared universally bad. | Met for 0001 to 0005, reread on 2026-12-09: each rejected option's cons give a reason tied to this product, its team or its deadline. The template asks for it. | the Options considered of each record |
| Records are dated and carry a status, and superseded decisions point to their replacement. | Met: every header gives `Status` and `Date`, and each revision is dated under `## Revisions`. No record is superseded yet; the template says a superseded record's status becomes `Superseded by NNNN`, linked to its replacement. Observe it: `grep -L -e '^- \*\*Status:\*\*' docs/decisions/[0-9]*.md` and the same with `Date` print nothing. | `docs/decisions/` |
| Any group member can say what the product would look like under a rejected option the evaluator picks. | Not yet: a short session per milestone where a member describes the product under a rejected option of a record they did not write. | Not yet |
