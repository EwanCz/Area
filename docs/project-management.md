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

Every task is a Linear issue (team "Area", project "Area"): a parent per feature, service or mechanism, and sub-issues that each describe one piece of behaviour.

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
| **Git** | version control ([Version control](#version-control)) |
| **GitHub** | the repository, branches and pull requests, the CI (GitHub Actions); Linear issues are mirrored as GitHub issues |
| **CodeRabbit** | an automated first review on every pull request |
| **pre-commit** | hooks on every commit: Conventional Commits, whitespace and end of files |

The pull request rules (draft, title, description, `Closes ARE-<n>`) are in [HOWTOCONTRIBUTE.md](../HOWTOCONTRIBUTE.md#opening-a-pull-request).

## Version control

How the code is versioned, where it lives, how a change reaches `main`, and what enforces the rules. Every setting below was read on the repository on 2026-12-14.

### Git

The project is handed in as a Git repository, so no other version control system was considered.

### Hosting: our own GitHub repository, mirrored to Epitech's

The team works on `EwanCz/Area`. After every successful run of the `Checks` workflow on a push to `main`, `.github/workflows/mirror.yaml` pushes the repository to Epitech's, `EpitechPGE3-2026/G-YEP-500-NAN-5-1-area-1`.

| Option | Why not, or why |
|---|---|
| Work on Epitech's repository directly | the team does not control its settings (rulesets, secrets, installed apps such as Linear and CodeRabbit), and the CI cannot run on it |
| GitLab | the hand-in is a GitHub repository, so a GitLab project would need its own mirror too, with no gain for the team |
| **Our GitHub repository, mirrored** (chosen) | the team sets the rules of `main`, runs the CI on every pull request, and Epitech's repository receives only what passed it |

Observe it: the mirror holds the same commit as `main`.

```bash
gh api repos/EwanCz/Area/commits/main --jq .sha | cut -c1-7                                  # 96fb89e
gh api repos/EpitechPGE3-2026/G-YEP-500-NAN-5-1-area-1/commits/main --jq .sha | cut -c1-7    # 96fb89e
```

### Branching: one short branch per change, merged by pull request

A change is made on a branch created from `origin/main`, named `<type>/<slug>` (`feat/serve-api-docs`). It reaches `main` only through a pull request, opened as a draft, and the branch is deleted when it is merged. This is GitHub flow ([GitHub docs](https://docs.github.com/en/get-started/using-github/github-flow)).

| Model | What it is | Why not, or why |
|---|---|---|
| Git flow ([Driessen, 2010](https://nvie.com/posts/a-successful-git-branching-model)) | long-lived `develop` and `main`, release and hotfix branches | made for versioned releases; its author's 2020 note advises a much simpler workflow, such as GitHub flow, for continuously delivered software. AREA has no versioned release, only milestones |
| Trunk-based development ([trunkbaseddevelopment.com](https://trunkbaseddevelopment.com/short-lived-feature-branches/)) | commits straight to trunk, or branches of one person that live about two days | the closest to ours; committing straight to `main` would skip the review and the CI the subject asks for on every contribution |
| **GitHub flow** (chosen) | short branches, a pull request each, `main` always deployable | review and CI on every change, and the pull request is where each member's contribution can be read |

Observe how short the branches are, over the last 59 merged pull requests (2026-12-14): median 18 h from opening to merge, 75 % merged within 27 h, 51 within 48 h, the longest 140 h.

```bash
gh pr list --state merged --limit 60 --json createdAt,mergedAt --jq '[.[] | ((.mergedAt|fromdateiso8601) - (.createdAt|fromdateiso8601))/3600] | sort | {count: length, median_h: (.[length/2|floor]|floor)}'
# count 59, median_h 18 (printed over several lines)
```

**Merge commits, not squash (team decision).** A pull request is merged with a merge commit, so every commit of the branch stays on `main` as it was written: one intent each, in Conventional Commits. The history then shows who did what step by step, which each member's individual defense relies on. Squash would keep one commit per pull request and lose those steps. The repository allows merge commits only, and the ruleset requires them:

```bash
gh repo view EwanCz/Area --json mergeCommitAllowed,squashMergeAllowed,rebaseMergeAllowed,deleteBranchOnMerge
# {"deleteBranchOnMerge":true,"mergeCommitAllowed":true,"rebaseMergeAllowed":false,"squashMergeAllowed":false}
git log --first-parent --merges --oneline origin/main | wc -l      # 50 merge commits on main
```

### What protects `main`

The repository ruleset `Base` applies to `main`:

- a pull request is required, with **one approving review**;
- the merge method is **merge only**;
- the check **`all checks passed`** must be green, on a branch up to date with `main`;
- **no force-push** and **no deletion** of `main`.

CodeRabbit adds an automated first review on every pull request; the approval must come from a member.

```bash
gh api repos/EwanCz/Area/rulesets/28086238 --jq '[.rules[].type]'
# pull_request, required_status_checks, non_fast_forward, deletion (printed over several lines)
```

### Conventions, and what enforces them

Commit messages and pull request titles follow [Conventional Commits](https://www.conventionalcommits.org/). They are enforced twice, so skipping one does not get a change in:

1. **On each machine**, `pre-commit` runs `conventional-pre-commit` on the message, and checks whitespace, end of files, YAML, TOML, merge conflicts, `gofmt` and golangci-lint on what is committed (`.pre-commit-config.yaml`).
2. **In the CI**, the `conventions and files` job replays the same hooks on every commit of the pull request and on its title. So a member who never installed the hooks, or committed with `--no-verify`, still sees the pull request fail.

The hook that refused AI attribution lines was removed on 2026-12-02, by team decision.

```bash
git commit -m "Update stuff"
# Conventional Commit......................................................Failed
# [Bad commit message] >> Update stuff
# Your commit message does not follow Conventional Commits formatting
```

The step-by-step rules (branch names, commit messages, opening a pull request) are in [HOWTOCONTRIBUTE.md](../HOWTOCONTRIBUTE.md).

## Revisions

- 2026-11-30 – First version: Scrumban with a weekly sync chosen over Kanban and Scrum.
- 2026-12-14 – Version control: Git, our GitHub repository mirrored to Epitech's, GitHub flow with merge commits, the ruleset of `main`, and the conventions with what enforces them (after the Plan review: "no version control tool is mentioned").
