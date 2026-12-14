---
trigger: glob
globs: "back/**, services/**"
description: A guard runs before the write it protects; a check placed after it is only an alarm
---

# RULE: A guard runs BEFORE the write it protects — a check placed after it is only an alarm

## Rule

1. **For each guard, name the write it protects, then check that it runs BEFORE it**, in the real execution order. If the write is already done when the check fails, it is an alarm, and it is called that.
2. **When the write cannot be preceded by the check**, first write to a location nobody consumes (a transaction not yet committed, a temporary file, a staging table), check, then publish.
3. **Code reused as is does not exempt you from rereading the order.** A defect found in copied code is reported.
4. **In a PR, the word "guard" is reserved for a check that blocks the write.**

## Example

- ❌ **Before (wrong)**: updating the workflow from the request body, then checking that the caller owns it — another user's workflow has already been overwritten.
- ✅ **After (right)**: check that the workflow exists, that the caller owns it and that the body is valid, then write.
