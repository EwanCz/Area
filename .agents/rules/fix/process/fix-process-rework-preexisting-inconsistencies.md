---
trigger: always_on
description: A spotted inconsistency is reworked or reported, even if pre-existing — never silently extended
---

# RULE: A spotted inconsistency gets REWORKED, even if it is pre-existing — never silently extended

Why: "minimal diff" is about functional scope, not quality. Every extension of a bad pattern raises the cost of removing it.

## Rule

1. **Any spotted inconsistency** (violation of the repository conventions or of `.agents/rules/`: magic value, off-convention naming, bypassed layer, business logic in a client…) **is dealt with, even if it predates the current work.** "The file already did it this way" is never a reason to extend it.
2. **Assess the impact before acting**:
   - **Contained impact** (current file or folder, identical behavior, provable by the build and tests) → **refactor directly**, in a `refactor` commit separate from the functional change.
   - **High impact** (several folders, the API contract, the workflow engine, risk of behavior change, a teammate currently working on it) → **STOP, ask**, with the finding, the rework option and its cost.
   - **Unsure where the line is** → ask. Asking is always allowed; silently extending never is.
3. **The inconsistency is always reported** in the PR or report, even when the rework is deferred by decision.
4. Also applies to **subagents**: their briefs carry this rule.

## Example

- ❌ **Before (wrong)**: the handler builds its SQL by string concatenation → I add my query the same way "to stay consistent with the file".
- ✅ **After (right, contained impact)**: I move the existing queries to parameterized ones (dedicated `refactor` commit), then add mine the same way.
- ✅ **After (right, high impact)**: "Two handlers return errors in different shapes. Unifying them touches the OpenAPI contract and both clients. (a) I do it now in a dedicated commit, (b) I add my endpoint with the documented shape and we unify right after. Which do you prefer?"
