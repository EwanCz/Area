# Project management – method and tools

- **Status:** Decided
- **Date:** 2026-11-30

## Need

Four students build AREA part-time, next to other courses, over seven weeks. The work spans a Go back end, a web client and an Android client, and three milestones have fixed dates:

| Milestone | Date | What is delivered |
|---|---|---|
| PLAN | 2026-12-01 | technology selection, feature selection and ownership, task breakdown, this page |
| MVP | 2026-12-14 | a deployable product with one end-to-end workflow, first technical docs, progress on a third of the catalog points |
| FINAL | 2027-01-17 | every selected feature, the full documentation, the post-mortem, the defense |

The method must therefore keep the team working toward dates it does not choose, absorb unplanned work (a third-party API that behaves differently from its documentation, a broken build), stay light enough for part-time members, and show at any moment who does what.

## Methods considered

| Criterion | Kanban | Scrum | Scrumban |
|---|---|---|---|
| How work is paced | continuous flow, no time box | sprints of one or two weeks with a fixed scope | continuous flow on the board, reviewed and replanned every week |
| Fixed milestone dates | nothing in the method ties the flow to a date: the risk is drifting until the week before | sprints line up with the milestones | the weekly cycle checks progress against the next milestone |
| Unplanned work | taken in at any time | waits for the next sprint, or breaks the sprint scope | taken in at any time, within the work-in-progress limit |
| Ceremonies | none required | planning, daily stand-up, review, retrospective | one weekly sync (review and planning), a retrospective per milestone |
| Load on part-time members | lowest | highest: four ceremonies per sprint | low: one meeting per week |
| Visibility of who does what | the board | the board and the sprint backlog | the board and the current cycle |

**Kanban** alone fits part-time work but gives no regular point where the team checks itself against a date. **Scrum** gives that point, but its ceremonies cost more than the team's availability allows, and a fixed sprint scope fights the unplanned work that third-party integrations bring.

## Choice

**Scrumban**: a Kanban board with a limit on work in progress, paced by one-week Linear cycles and a weekly sync.

- It keeps Kanban's flow and low overhead, so unplanned work is taken in when it appears.
- The weekly cycle gives Scrum's regular checkpoint against the next milestone, without its other ceremonies.

**What we give up:** no daily stand-up, so a blocked member can stay blocked until the next sync unless they say so on their own. The rule below asks them to.

## How work moves

Every task is a Linear issue (team "Area", project "Area"), written with the `linear-issues` skill: a parent per feature, service or mechanism, and sub-issues that each describe one piece of behaviour.

| Status | Meaning | To enter it |
|---|---|---|
| Backlog | known, not planned yet | the issue exists |
| Todo | planned for the current or next cycle | assigned, on a milestone, its blockers known |
| In Progress | someone works on it | a branch exists |
| In Review | its pull request waits for review | a draft pull request links the issue (`Closes ARE-<n>`) |
| Done | merged | the pull request is merged; Linear closes the issue |

Rules:

- **Work in progress**: at most two issues In Progress per member, so work gets finished before more is started.
- **Every issue** is assigned, placed on a milestone, and has its dependencies set (`blocked by` / `blocks`).
- **Blocked for more than a day**: say it in the team channel at once, not at the next sync.

## The weekly sync

One meeting per week, 30 to 60 minutes, which also closes the Linear cycle:

1. **Review**: what was merged, what is In Review, against the next milestone's deliverables.
2. **Blockers**: issues blocked or In Progress for more than a week.
3. **Planning**: the issues moved to Todo for the next cycle, each with its owner.

At each milestone, the sync adds a short retrospective (what to keep, what to change), whose conclusions feed the post-mortem.

## Tools

| Tool | Used for |
|---|---|
| **Linear** | issues, one-week cycles, the milestones PLAN, MVP and FINAL, the board |
| **GitHub** | the repository, branches and pull requests; Linear issues are mirrored as GitHub issues |
| **CodeRabbit** | an automated first review on every pull request |
| **pre-commit** | hooks on every commit: Conventional Commits, no AI attribution, whitespace and end of files |

The pull request rules (draft, title, description, `Closes ARE-<n>`) are in [HOWTOCONTRIBUTE.md](../HOWTOCONTRIBUTE.md#opening-a-pull-request).

## Still to set up

- **Linear cycles**: one week each, starting on the day of the sync. They are not enabled yet; until they are, the milestones are the only time boxes.
- **CI**: there is none yet; it must run the linters, the tests and the build on every pull request (see HOWTOCONTRIBUTE).

## Revisions

- 2026-11-30 – First version: Scrumban with a weekly sync chosen over Kanban and Scrum.
