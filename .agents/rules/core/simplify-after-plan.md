---
trigger: always_on
description: Run a simplification pass once the last step of an approved plan is done, before the final gates
---

# RULE: Run a simplification pass at the end of every plan application

## Goal

A plan applied step by step leaves traces of the path taken: a helper used once, a duplicated block, a parameter that no caller varies. A simplification pass reviews the changed code for reuse, simplification, efficiency and altitude, then applies the fixes. It runs once the whole plan is applied, never between steps.

## Rule

1. **When the last step of an approved plan is done**, run a dedicated simplification pass on the resulting diff (reviewing every changed file for reuse, dead helpers, duplicated blocks, unnecessary parameters, efficiency and clarity, and applying safe simplifications) before announcing the work finished.
2. **It runs before the final gates**: the build, the tests and the linters of every part the diff touches (back end, web, mobile) are run (or rerun) on the code the simplification pass leaves, never on the code it started from.
3. **It is a step of the plan application, not of every small edit.** A one-line fix or an answer to a question does not trigger it; applying a plan does.
4. **Report what it changed** in the final answer: the simplifications applied, or "nothing to simplify". A simplification that changes behavior or a public contract is stopped and put to the user, as `fix-process-rework-preexisting-inconsistencies.md` requires for high-impact changes.
5. **The simplification pass hunts quality, not bugs.** It does not replace the review of `core/code-review.md`.
6. **Commits stay atomic**: the simplifications go in the commit of the step they simplify, or in a separate `refactor` commit when they cut across steps.

## Example

- ❌ **Before (wrong)**: the last step of the plan is done, tests are green, "plan applied" is announced; a helper called from one place and a copied loop remain.
- ✅ **After (right)**: last step done → simplification pass → the copied loop is merged into the existing helper → the build, the tests and the linters run on the simplified code → the answer lists what was simplified.
