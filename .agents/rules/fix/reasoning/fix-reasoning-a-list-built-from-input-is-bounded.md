---
trigger: glob
globs: "back/**"
description: "A list of errors built from client input is bounded in entries and in the client-chosen text each entry repeats"
---

# RULE: A list built from client input is bounded

Why: a limit on the request body does not limit the answer.

## Rule

Before returning or logging a list whose length comes from the client's input:

1. **Bound the number of entries** at the place every entry goes through, never at each producer.
2. **Bound every client-chosen string an entry repeats** (an id, a field name): entries × length is quadratic in the request, whatever the limit on the body.
3. **Test it with the two maxima together** (a long name, many entries) and assert the size of the answer.

## Example

- ❌ **Before (wrong)**: one error per invalid `{{ }}`, each repeating the whole step id → a request of 48 KB answered with 769 MB.
- ✅ **After (right)**: the validator's `add` keeps the first 100 errors and cuts the names to 64 characters.
