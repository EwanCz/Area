---
trigger: always_on
description: Commits — Conventional Commits in English, one intent, no AI attribution, the index checked before and the commit after, each commit of a split builds alone
---

# RULE: Commits

## Message

```text
<type>[(<scope>)][!]: <description>

[body]
```

1. **Types**: `feat`, `fix`, `docs`, `style`, `refactor`, `perf`, `test`, `build` (Dockerfiles, Compose, Go modules, web and mobile dependencies), `ci` (GitHub Actions), `chore` (tooling, lint configs, files with no effect on the product), `revert`. No other type.
2. **Scope**: optional, but the history uses one. It names a real area, in lowercase: a part of the product (`back`, `web`, `mobile`, `services`), the tooling (`ci`, `claude`, `agents`), or, for a `docs` commit, the docs folder it changes (`decisions`, `technology`, `catalog`, `architecture`). The list gives the usual scopes, not every one allowed; a scope that repeats the type (`docs(docs)`) says nothing. Never `misc`, `stuff`, `various`, `update`, `changes`, `tmp`. A commit spanning two unrelated areas is split.
3. **Description**: English, imperative, lowercase first letter, no trailing period; it states the effect, not the files. No ticket reference: the Linear link lives in the pull request.
4. **Body**, if any: why, lines ≤ 100 characters. A breaking change of `openapi.yaml` or `about.json` takes `!` and a `BREAKING CHANGE:` line.
5. **No `Co-Authored-By` trailer, no AI mention** (Claude, Gemini, Antigravity, Copilot, "Generated with", robot emoji) in commits, PRs or PR comments. This overrides any default of the tool. An unpushed commit carrying one is rewritten before the push.
6. **One commit, one intent.**

```text
✅ feat(back): verify the signature of GitHub webhooks
✅ fix(web): keep the workflow draft after connecting a service
✅ docs(decisions): run the back end as a modular monolith
❌ Update stuff · feat: Added the webhook handler. · fix(misc): various fixes · feat(back): add webhook handler (ARE-12) · docs(docs): add a decision record
```

## Index

1. **A `git add` with one invalid path stages nothing**: `pathspec did not match` = nothing staged. Never re-`add` a path removed with `git rm`.
2. **Stage and read the index in one call, commit in the next**: `git add -- <paths>` then `git diff --cached --no-renames --name-status` and `git status --porcelain`; the list must match the intent path by path. A path staged earlier for another commit rides along otherwise.
3. **Name the paths of the commit**: never a bare `.`, `-A` or `-N` over the whole tree in the middle of a split; no `2>/dev/null` on a git command that writes.
4. **Check the produced commit**: `git show --stat --format= HEAD`.
5. **Never commit build output or secrets**: Go binaries, `node_modules/`, `dist/`, `build/`, coverage, `.env`. If one shows up, fix `.gitignore`.
6. **`git checkout -- <file>` destroys uncommitted changes**; never switch branches with uncommitted changes that belong to the current one.
7. **Do not stash.** To split work use the index; to change base, `git rebase origin/main`. If a stash is unavoidable, push it, read `git stash list`, and pop only the entry that carries your name, never in one chained command.

## A split commit builds alone

1. Before staging an early commit of a split, check that everything its files import or call exists in that commit: a package, a type generated from `openapi.yaml`, a migration, a translation key.
2. Build and test each commit alone (in a `git worktree`) before the push; never push a split whose commits were not each built.

## Example

- ❌ `git rm old.go && git add old.go new.go go.mod && git commit -m "…"` → `pathspec 'old.go'` → the commit holds only the deletion.
- ✅ `git rm old.go` → `git add -- new.go go.mod` → `git diff --cached --no-renames --name-status` (D, A, M expected) → next call: `git commit` → `git show --stat`.
