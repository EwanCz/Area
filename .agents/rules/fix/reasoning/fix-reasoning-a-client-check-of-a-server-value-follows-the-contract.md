---
trigger: glob
globs: "front/**"
description: A client check of a value the server sends is derived from the enum or pattern of openapi.yaml, never from an assumed format
---

# RULE: A client check of a server value follows the contract

Why: a check written from an assumed format refuses every real value once the contract fixes another one, and the screen silently falls back.

## Rule

1. **Before writing a check of a value the server sends** (an error `code`, a status, an enum member, an id), read its schema in `back/openapi.yaml` and derive the check from it: the generated enum (`Object.values(ProblemCode)`) or the declared pattern, never a regex of your own.
2. **Test it with a real value of the contract**, taken from the generated enum, plus one value outside it.

## Example

- ❌ **Before (wrong)**: `ErrorMessage` accepted codes matching `^[A-Za-z0-9_]+$`; the contract's codes are dotted (`user.username_taken`), so every server error showed the generic message.
- ✅ **After (right)**: `readProblem` keeps a code only if `ProblemCode` lists it; a test translates `user.username_taken` and drops `user`.
