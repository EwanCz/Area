---
trigger: always_on
description: Branches and pushes — a branch per unit of work made from origin/main before the first commit, the branch reread before every git command that rewrites history, a push proven by SHAs, rules reread after HEAD moves
---

# RULE: Branches and pushes

## Branch before the first commit

1. **Before the first `git commit` of a unit of work**, compare `git branch --show-current` with the work. If the name does not describe it, do not commit there. Never commit on `main`. A fix found along the way goes on its own branch.
2. **Create the branch from the fresh remote ref**, named `<type>/<slug>`:
   ```bash
   git fetch origin main
   git checkout -b <type>/<slug> origin/main
   git log --oneline origin/main..HEAD   # empty on a fresh branch
   ```
   `git checkout -b` alone starts from HEAD and carries its commits.
3. **A branch whose PR is merged is dead**: a commit put on it is orphaned.
4. **Repairing misplaced commits**: never rebase or force-push the user's working tree. Create a temporary worktree on a named temporary branch (`git worktree add -b tmp/<slug> <tmp> origin/main`), cherry-pick there, push, remove the worktree, and delete the temporary branch (`git branch -D tmp/<slug>`). Never delete the misused branch before its commits are pushed elsewhere.

## Every command that rewrites history checks the branch in the same call

1. `commit`, `commit --amend`, `rebase`, `reset`, `cherry-pick`, `merge`, `push` run only behind a read of the current branch in the same call:
   ```sh
   [ "$(git branch --show-current)" = "feat/job-queue" ] || { echo "WRONG BRANCH"; exit 1; }
   ```
   An empty output is a detached HEAD: do not commit, reattach first (`git reflog show HEAD -5`). Temporary repair and base-validation worktrees use a named temporary branch (`tmp/<slug>`) so this guard passes in them too.
2. Never put a mutating git command behind a fallible command on another line of a script: run the fallible step, read its exit code, then run git in the next call. Prefer `git -C <dir>` to `cd`.
3. Never `--amend` with nothing staged. When `git log` surprises you, read `git reflog` first.

## A push is proven, never assumed

1. Push a new branch with `git push -u origin <branch>`. Never `-q` or `&& echo pushed`: read the `old..new` line; "Everything up-to-date" after a local commit is an error.
2. After the push, `git rev-parse HEAD`, `git ls-remote --heads origin <branch>` and the PR's `headRefOid` match.

## Rules reread after HEAD moves

After `checkout`, `switch`, `pull`, `merge` or `rebase`, run `git diff --stat <session start commit> HEAD -- .agents/ .claude/` and read every rule it lists before writing code: the newer version of a rule wins.

## Example

- ❌ On `ci/build-and-test`, `git checkout -b feat/logger` → the new branch carries the CI commits.
- ✅ `git checkout -b feat/logger origin/main` → `git log --oneline origin/main..HEAD` empty → commit → `git push -u origin feat/logger` → SHAs match.
