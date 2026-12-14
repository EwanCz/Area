---
trigger: glob
globs: "back/**, front/**, services/**"
description: Each step of a sequence requests an absolute state and checks its result; it never assumes where the previous step left it
---

# RULE: A multi-step sequence ASSERTS its starting state — it never assumes where the previous step left it

## Rule

1. **Every step names the state it requires, in absolute terms**: `SetEnabled(workflowID, true)`, never `Toggle(workflowID)`. Idempotent: already in the requested state ⇒ immediate success.
2. **The first step re-asserts**, even when initialization "already did the job": initialization runs once, the sequence as many times as it is replayed (retry, reconnection, next run).
3. **A failing transition interrupts the sequence**: it returns a result the caller checks, not a `void` with an error log while the sequence carries on.
4. **Replaying is the nominal case.** Facing any state kept between two runs (run in progress, job queue, sequence counter), ask: *what does the second run look like if the first stopped halfway?*
5. **A silent inversion is worse than a failure**: when two values of the same type differ only by their origin (source/destination, old/new, client/server), guarantee the origin through the type or the construction.

### Applying the state already in force does nothing

1. **An action that applies a choice** (a filter, a setting, a tab) **compares it with the state in force first**, and does nothing when they are equal: no new request, no list emptied and filled again.
2. **Test it with the choice left as it is**: confirming an unchanged dialog sends nothing.

## Example

- ❌ **Before (wrong)**: `toggleEnabled()` on each tap on the switch → one retried request inverts the state between client and server.
- ✅ **After (right)**: the client sends `PATCH /workflows/{id}` with `{"enabled": true}` or `{"enabled": false}`, an absolute state, and the server answers with the state it applied.
- ❌ **Before (wrong)**: "Apply" on an unchanged run history filter asked the server again, and the list blinked while the same rows came back.
- ✅ **After (right)**: the filter is compared with the one in force and nothing is sent when they are equal; a test applies the same filter and sees no request.
