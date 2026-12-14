---
name: pull-requests
description: "How AREA pull requests are written, opened, followed and merged. Use before every gh pr create or gh pr edit, before pushing to a branch that has a pull request, when its CI fails, when resolving merge conflicts, and when moving its Linear issue (In Progress, In Review, Done)."
---

# RULE: Pull requests

## Writing it

1. **English**, title and description; identifiers are not translated. The title follows Conventional Commits (`core/commit.md`); no AI mention anywhere.
2. **Structure**: `.github/PULL_REQUEST_TEMPLATE.md` when it exists, otherwise the last merged PR, otherwise `## Summary` · `## Changes` · `## Type of Change` · `## Testing` · `## Checklist`. Boxes are ticked only for what is true and verified. `## Testing` gives the commands actually run and their result, never an intention. A PR stacked on another says so at the top.
3. **Linear link**: the Summary holds `Closes ARE-<n>` (or `Fixes`, `Resolves`); a partial delivery uses `Part of ARE-<n>`. Never in a comment or a commit message. Right after opening, read the issue on Linear: the PR must be listed.
4. **Opened as a draft**: `gh pr create --draft`, always. Only the user marks it ready; a PR opened ready by mistake gets `gh pr ready <n> --undo`.
5. **Check a PR text before publishing it, in the call before**: a check whose output must be read (a search for forbidden words, a diff) runs alone; `gh pr create` or the edit goes in the next call, once the output was read.
6. **A shared text** (PR description, issue, comment) is replaced only if it is unchanged since it was read: use a server-enforced conditional update when the endpoint supports one; otherwise run the write inside `if diff -q … ; then gh api -X PATCH … ; fi` (this reduces collisions, though it is not atomic against concurrent edits). When it changed, rebuild from the current text.

## Following its CI

1. Right after opening or pushing, read the checks once (`gh pr checks <n>`), never in a loop and never inferred from the local build. A pending check is reported as pending.
2. On a failing check, read its log (`gh run view <id> --log-failed`), fix on the branch, push, read again. The final answer states the CI state of every PR touched. Never enable auto-merge unless asked.
3. **The CI builds the merge with the base.** Before every push, fetch the PR's actual base branch (`git fetch origin <base>`) and compare `git merge-base HEAD origin/<base>` with `git rev-parse origin/<base>`; when the base moved, merge it in a temporary worktree on a temporary branch (`git worktree add -b tmp/<slug> <tmp> origin/<base>`), search it for every name the branch renamed or removed, build and test, then remove the worktree and temporary branch before pushing.

## Conflicts

1. **Resolve alone** when the answer is deducible: one side is a superset, a rename composes with an edit, an accumulation list (union of both sides), a comment.
2. **Stop and ask** when both sides changed the same logic, the conflict touches a contract (`openapi.yaml`, `about.json`, a migration, a pinned version), it would delete the other side's code, or it is large (more than ~10 hunks or ~40 lines).
3. Never `git checkout --ours/--theirs` on a whole file; edit the markers. A union reads the lines around the block, and is checked by building, not by the absence of markers. A side that moved code keeps every line the other side added to the old place.
4. Before committing: `git diff --check`, no `<<<<<<<` left, build and tests green. Report what was resolved and how.

## Keeping the Linear issue up to date

1. **The status follows the pull request**: In Progress when the work starts, In Review when the PR opens, Done once it is merged. An issue reopened by a follow-up PR goes back to In Review.
2. **Every checkbox of the issue description is decided when the PR opens, and again when it merges**: the Mandatories, a checklist of checks or criteria. Tick a box only after checking it against its evidence (a test that was seen failing, a page updated, a command run). A box that is only partly true stays unticked, with a comment saying what is missing.
3. **A decision taken during the work, or a point deferred to another issue, goes in a comment** on the issue, with the issue that takes it over.
4. **Report the Linear changes** in the answer: statuses moved, boxes ticked, comments posted.

## Example

- ❌ `gh pr create --title "…" --body "Covers ARE-48"` → ready for review, no Linear link, CI never read.
- ✅ `gh pr create --draft` with `Closes ARE-49` in the Summary → issue read on Linear, PR listed → `gh pr checks` read → "draft PR opened, CI pending on `web`".
- ❌ Issues moved to Done after their PRs merged, the three Mandatories boxes of each left unticked.
- ✅ The PR opens → issue In Review, each box checked against its test or page and ticked, a box only partly true left unticked with a comment → merge → Done.
