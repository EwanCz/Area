---
name: document-feature
description: Writes or updates the AREA documentation for a finished feature (docs/ pages, README.md, HOWTOCONTRIBUTE.md, back/openapi.yaml, an ADR), in the house style, with every claim backed by a demonstration. Use it whenever a feature is finished, before committing it or opening its pull request, as soon as the change adds or modifies something another member uses or the evaluator checks (an endpoint, a service, an action or reaction, a workflow node, a catalog criterion, a setting, a format, a command), and whenever someone asks to document, describe or write a page about part of the product, even if they never say "docs".
---

# Documenting a feature

This skill supersedes `golang-documentation` for project documentation (README, HOWTOCONTRIBUTE, `docs/`, `openapi.yaml`): the subject imposes `HOWTOCONTRIBUTE.md` and this layout, not a `CONTRIBUTING.md` or a `CHANGELOG`. `golang-documentation` still applies to godoc comments in Go code.

The docs are read by the other members, who build against them, and by the Epitech evaluator, who checks the subject's criteria against them and may ask for any claim to be shown live. They stay worth reading only if every page states what the code really does and says how to observe it. This skill puts a finished feature on the right pages and checks that nothing it changed is left described the old way.

The reader to write for: a member of another part of the team (web, mobile, back end) who will use the feature tomorrow without opening its code, and an evaluator who wants to check it in five minutes.

## 1. Learn what the feature does, from the code

Read, in this order:

1. The diff of the branch: `git diff origin/main...HEAD`, or the files the user names.
2. The tests of the feature. They state the guarantees (ordering, edge cases, errors) more precisely than the implementation.
3. `back/openapi.yaml` for every endpoint the feature adds or changes.
4. The Linear issue or the pull request description, for the intent and the acceptance criteria only.

Document what the code does on this branch, not what the issue hopes for.

## 2. Decide what needs documenting

Document anything another member will call or configure, or the evaluator will check: an endpoint, a service, an action or reaction, a workflow node, a catalog criterion, a setting or environment variable, a format (`about.json`, the workflow export), a limit or timeout, a command, a design decision.

Skip a refactor that changes no behavior, a private helper, a test-only change, a rename. Say so in one line with the reason.

Then look for what the feature made false in the existing pages: a "not yet" sentence, a planned behavior written as planned, a sentence that describes the old behavior. List the names of what the feature replaces or changes (the old endpoint, screen or type, the words that described it: "provisional", "polling only", a removed constant, a renamed field), search every page for each one (`git grep -n -i -e '<word>' -- docs README.md HOWTOCONTRIBUTE.md back/openapi.yaml`), and rewrite every hit that describes the old behavior in the same change, whichever page it is on. The pages the feature is about are never the whole list.

## 3. Choose the pages

| Page | Holds | Update it when the feature… |
|---|---|---|
| `back/openapi.yaml` | the API contract: every endpoint, request, response and error | adds or changes an endpoint (written before the handler, so it is usually already done: check it matches) |
| `docs/catalog/<feature>.md` | one selected catalog feature: an optional "why we chose it" paragraph, the owner, then one row per acceptance criterion of the subject with how to observe it | implements or changes a criterion of that feature |
| `docs/architecture/overview.md`, `workflow-model.md`, `persistence-model.md` | how the system works today: the parts, the workflow model and its failure semantics, the data model | changes how a part works, the workflow model, the failure behavior or the data model |
| `docs/decisions/NNNN-<decision>.md` | one architecture decision: context, options considered, decision, consequences, revisions, who defends it | makes a design choice others must respect, or revises one (copy `0000-template.md`); never a technology choice, which goes in `docs/technology/` |
| `docs/security/<feature>.md` | the security evidence note, in the format of `subject/area-security_evidence.pdf` | adds or changes a protection of a SEC feature |
| `docs/formats/about-json.md`, `workflow-export.md` | the schema of a format the product defines, and its versioning policy | changes that format |
| `docs/accessibility/audit.md` | the WCAG AA audit: what was measured, with which tool, on which screens, fixed and left | changes a screen the audit covers |
| `HOWTOCONTRIBUTE.md` | how to add a service, an action, a reaction or a workflow node, step by step | changes any step of that procedure |
| `README.md` | setup, operation, the commands and the resulting endpoints and artifacts, the public API (a link to the served OpenAPI interface) | changes a command, a variable, a port or a requirement |

Split the why from the how: the reasoning and the rejected options go to an ADR; the architecture or catalog page says what exists and how to observe it, and links to the ADR. Never explain the same thing on two pages: two copies drift apart within a month.

## 4. Write in the house style

### Voice

- English, like the code and the pull requests.
- Describe the code in the present tense and the third person. Address the reader as "you" only to guide them ("Observe it: …").
- Say plainly what exists and what does not: "not yet implemented", "planned". Planned behavior is never written in the present tense as if it worked; a rule the code will have to follow is written with "must".
- No Linear identifiers or pull request numbers in the pages, except in the `Linear:` field of an ADR.

### Every claim comes with its demonstration

Apply `fix-format-a-documented-claim-comes-with-its-demonstration.md`: a command with its expected output, a test name, a script or numbered steps in a client, run on the current code before it is written. This is what makes a page count as evidence for the evaluator.

### One concept, one short section

A concept takes a paragraph or a few bullets, about 50 to 200 words. Every sentence carries a fact a teammate can rely on: what it does, in which unit, what it guarantees, what happens at the edge, what it never does. The why of a design is told through its consequence, introduced by "so".

The pages are not an API reference: `openapi.yaml` is. Do not copy endpoint schemas into a page; link to the endpoint.

### Names, values, units

- Endpoints, files, folders, packages, fields and constants go in backticks.
- A constant is cited by its name, with its value the first time: "`LoginAttemptsPerMinute` (5)".
- Every quantity has its unit: seconds, requests per minute, bytes, runs.
- A value expected to change is marked **provisional** in bold, with what will revise it.

### Structure

- The page title is the only first-level heading; then `##` and `###`, no level skipped.
- Tables for parallel facts: the criteria table of a catalog page (Criterion, How to observe it, Proof), a "Where to intervene" table (You want to…, Look at).
- A table row or list item that restates a rule written elsewhere keeps its conditions ("retried if the reaction is marked idempotent", never just "retried"), or points to the rule. After editing either one, reread the other.

### Diagrams and structure pages

- A diagram answers one question, written in the sentence above it: about seven boxes at most, one to four words each, every arrow the same way. A flow that comes back (request and reply) is a sequence diagram of four or five participants. Questions asked in order go in a table, never in diamonds. No diagram is better than a confusing one.
- Diagrams are in Mermaid so GitHub renders them, with `accTitle` and `accDescr` for screen readers; check the rendering on GitHub at 100 %.
- A page about structure (`overview.md`) is a map, not an inventory: the coarse parts, what each holds and never holds, where to look, one worked example rather than a table of every case.

## 5. Templates

### Catalog page: `docs/catalog/<feature>.md`

````markdown
# <ID> – <Name>

Why we chose it: <2–3 sentences, optional>
Owner: <member>

| Criterion (from the subject) | How to observe it | Proof |
|---|---|---|
| <criterion, copied from subject/area-additional_features.pdf> | <command and expected output, or steps> | <test name, ADR, evidence note> |
````

Copy each criterion word for word from the subject, so the evaluator recognizes it. A criterion not met yet keeps its row with "not yet implemented".

### Decision: `docs/decisions/NNNN-<decision>.md`

Copy `docs/decisions/0000-template.md`, take the next number, and name the file after the decision as a short sentence (`0003-run-jobs-from-a-postgres-queue.md`). A revision adds a dated line under `## Revisions`; a reversal is a new ADR, and the old one's status becomes "Superseded by NNNN".

## 6. Check before handing back

1. Every endpoint, field, constant, file and folder the text names exists with that spelling and value: search for each one (`git grep -n`). A wrong name in the documentation is worse than none.
2. Every demonstration on a page touched was run on this branch, and its output matches the page.
3. Every internal link points to a file that exists.
4. Reread the first paragraph of every section you touched as someone from another part of the team: it must say what the thing is and where it lives without the rest of the page.

## 7. Report

Tell the user, in a few lines:

- the pages touched, and the place in each;
- every sentence changed in text that already existed, before and after;
- the demonstrations run, with their result;
- what was deliberately left undocumented, and why;
- the line for the pull request's `## Changes`.

The documentation goes in the same pull request as the feature, so the docs never describe code that is not on `main`.
