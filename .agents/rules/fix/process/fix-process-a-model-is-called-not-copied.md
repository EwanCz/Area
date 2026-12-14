---
trigger: always_on
description: Code written on the model of an existing function calls the shared steps, it never copies them
---

# RULE: Code written "on the model of" another function shares its steps, it never copies them

## Rule

1. **When a plan says "as X does" or "on the model of X"** for steps of code (refreshing an OAuth token, paging through a third-party API, a retry loop), the change extracts those steps into one function that both call. The second copy is where the duplication starts.
2. **Search the neighbouring folders before writing a helper**: the reuse dimension of the reviewer subagent (`.agents/agents/reviewer.md`) applies while writing, not only at review.
3. **The extracted function goes in a package every caller may import** without creating an import cycle. A caller that would create a cycle keeps its own code, and the report says why.

### A comment that names the model is the symptom

1. **Before writing a comment such as "same as the GitHub trigger" next to steps or values**, share them: the comment says the copy exists and will drift. The shared values go in one place (a constant, a shared function), and the comment goes away.

### A helper written in a second file is searched for by what it computes

1. **Before writing a helper of formatting or computation** (how a date reads, how a backoff delay grows), search the change itself and the files it touches for the same computation, by what it computes rather than its name.
2. **The shared step goes into the function both already call**, as a parameter, so no third copy can start.

## Example

- ❌ **Before (wrong)**: `GmailTrigger.Poll()` written "on the model of `GithubTrigger.Poll()`": the same fifteen lines of token refresh and paging with other names.
- ✅ **After (right)**: the token refresh and paging extracted into one shared function of the services package, called by both triggers.
- ❌ **Before (wrong)**: `formatRunDate()` in the run history page and `formatLastRun()` in the workflow list, written in the same pull request, each formatting a timestamp in the user's language.
- ✅ **After (right)**: one `formatDateTime(date, locale)` called by both pages.
