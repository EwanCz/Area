---
name: linear-issues
description: Creates or updates AREA issues in Linear (team "Area", project "Area") with the team's templates and conventions — a big-feature parent issue (catalog feature, service, core mechanism) and its sub-issues, each sub-issue a concrete piece of behaviour that explains how it works, with dependencies between them. Use it whenever someone asks to create, plan, break down, split or file issues, tickets or tasks for AREA, to turn a catalog feature, a service or a mechanism into work items, or to add sub-issues, even if they never say "Linear".
---

# AREA issues in Linear

Linear is the team's task list and syncs to GitHub issues (repository `EwanCz/Area`). The evaluator reads the task breakdown at Plan, so every issue must be actionable, explain what to build, and show its dependencies.

## 1. Before creating anything

1. **Look for an existing issue** with `list_issues` (team `Area`, a keyword of the feature). Extend it rather than creating a duplicate.
2. **Read the source**: for a catalog feature, its acceptance criteria in `Subject/area-additional_features.pdf` (`pdftotext -layout`), and for a SEC feature `Subject/area-security_evidence.pdf` too; for a service or a mechanism, the matching parts of `Subject/area-project.pdf`.
3. **Ask the user what the sources do not settle** (owner, milestone, a design choice), in one message, before creating issues.

## 2. The parent issue

Pick the template by kind, and pass it to `save_issue` (`template`): it sets the label, the priority and the project.

| Kind | Template | Title |
|---|---|---|
| A feature of the catalogue | `[FEATURE] Catalog` | `[CATALOG] <ID> – <topic>` (`[CATALOG] SEC-AUTH – Authentication hardening`) |
| A third-party service | `[FEATURE] Service` | `[SERVICE] <name>` |
| A mechanism of the product (async engine, API, auth) | `[FEATURE] Core mechanism` | `[CORE] <name>` |
| A document that builds nothing: a decision record, a technology selection, a Plan deliverable | none: `**Description**`, `**Done when**`, then the `**Mandatories:**` checklist of `[FEATURE] Sub Issue` | `[DOCS] <document>` (`[DOCS] ADR 0001 – Run the back end as a modular monolith`) |

Every prefix is in upper case. `[CORE]` is for something the product does, never for a document about it.

Fill every section from the sources. Copy acceptance criteria word for word, each with where it can be observed. Leave blank only what belongs to the team ("Why we chose it", owner, milestone, who can defend it) and say so in the report.

**Delete the "Sub-issues:" preset list at the end of the template** (PoC, ADR, Implementation, Tests, Docs): the real sub-issues replace it.

## 3. The sub-issues: concrete behaviour, never process steps

Each sub-issue is **one piece of behaviour of the feature** ("Admin role and access guard", "Reject replayed login callbacks"), never a process step (PoC, ADR, Implementation, Tests, Docs): tests and docs are already required by every sub-issue's checklist.

- **Title**: the parent's prefix and id, then the behaviour: `[CATALOG] SEC-AUTH – Exact redirect allow list`, `[SERVICE] GitHub – Push trigger`, `[CORE] Async execution – Retry with backoff`.
- **Template**: `[FEATURE] Sub Issue`, with `parentId` set to the parent.
- **Description**, under `**Description**`, explains how it works, so a member can build it without asking:
  - what it does and why, in a few sentences;
  - **how it works**: the mechanism step by step;
  - endpoints, as a proposal (method, path, answers and errors);
  - edge cases and failure behaviour;
  - decisions still to take, each with the options;
  - out of scope;
  - done when: the observable result, matching the parent's acceptance criteria it covers.
- Keep the template's `**Mandatories:**` checklist as it is.

## 4. Dependencies

Set `blockedBy` / `blocks` between sub-issues when one needs another first, and `relatedTo` with issues of other features that share a piece (a shared store, a shared HTTP client, the same endpoint). Say in the description why the link exists.

## 5. After creating

1. Read each created issue back (`get_issue`): title prefix, parent, relations.
2. New issues sync to GitHub on their own; check that the GitHub issue exists rather than assuming it.
3. **Report** to the user: a table of the sub-issues (id, what it covers, blocked by), the links to other features, the choices you made that the sources did not settle (numbers, limits, a design choice), and what is left blank for the team.

## Example

- ❌ Parent `[CATALOG] ENG-ADMIN – Administration` with sub-issues "PoC", "ADR", "Implementation" (a bullet list), "Tests", "Docs": nobody knows what to build.
- ✅ Sub-issues "Admin role and access guard", "List and search users", "Disable and enable a user", "Disable and enable a service", "Audit log", each explaining how it works, with the guard blocking the others.
