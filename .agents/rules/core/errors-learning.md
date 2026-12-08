---
trigger: always_on
description: Self-correction — create a corrective fix-* rule after a mistake in the code so it cannot happen again; a mistake outside the code produces no rule
---

# RULE: Self-correction through new rules — for mistakes in the code only

Every time a mistake reaches **the code of the repository**, or would have reached it, create a **corrective rule** so it does not happen again, as part of handling the mistake, never later.

## What counts as the code

**Produces a rule**: the sources of `back/`, `front/`, `services/`; tests and doubles; Dockerfiles, Compose, `go.mod`, `package.json`, `pubspec.yaml`, linter configs; `.github/workflows/`; `back/openapi.yaml`, `about.json`, database migrations.

**Produces no rule**: shell syntax, git commands, the local machine, my own checking scripts, `docs/` pages, commit and PR text, how I answer or plan. Name the mistake in one line, fix it, go on; at most a one-line note in my local memory, never in the repository.

Test: **would the mistake show in the diff of the code, the build files or the CI, or in the behavior of the running product?**

**Triggers**: a wrong deduction that produced a defect; a bug, crash, build or CI failure, warning, or a test that cannot fail; a request about the code misunderstood; a mistake a rule already covers, made again; any correction the user makes to the code.

## Procedure

1. **Name the mistake** in a sentence, without burying it in apologies.
2. **Check no rule already covers it**: if one does, extend it under a `### <short title>` subheading of its "Rule" section.
3. **Otherwise create two files with the same name**:
   - the rule, `.agents/rules/fix/<category>/fix-<category>-<slug>.md` (and mirror it in `.claude/rules/` if shared with teammates), holding only what prescribes:
     ```markdown
     ---
     trigger: always_on        # or `glob` with `globs: "back/**, services/**"` if scoped to part of the repo
     description: <one line>
     ---

     # RULE: <short title>

     Why: <one sentence, only if needed>

     ## Rule
     <imperative, self-contained instructions>

     ## Example
     - ❌ **Before (wrong)**: <what was done>
     - ✅ **After (right)**: <what to do instead>
     ```
     If `<category>` is a new folder, register `.agents/rules/fix/<category>` in `.agents/rules.json`.
   - the history, `.agents/rules-history/fix-<category>-<slug>.md`, never loaded: `## Context`, `## Mistake`, `## Root cause`, then the rule. Read it before extending a rule or when its scope is unclear. Imported rules have no history.
4. **Add the rule to the situation table of `.agents/AGENTS.md`** when it belongs to a situation listed there.
5. **Confirm**: give the file name, the rule in one sentence, and resume with the correction applied.

## Rules about rules

- One rule = one specific mistake; categories `reasoning`, `execution`, `interpretation`, `format`, `process`, `architecture`.
- **Keep it short**: the rule and one example. Every always-loaded byte is paid by every session of every member.
- **Scope it with `trigger: glob` and `globs`** (comma-separated string, e.g. `"back/**, services/**"`) whenever it concerns only one part of the repository (`back/**`, `front/**`, test files); the frontmatter must stay valid YAML with a valid `trigger` (quote a description containing `: `), or Antigravity silently drops the rule.
- English; no secrets, personal data or details of another project.

## Example

- ❌ A test that cannot fail is noticed; I apologize and move on → the mistake can happen again.
- ✅ Mistake named → `fix/process/fix-process-<slug>.md` and its history created → confirmed → work resumes with the correction.
