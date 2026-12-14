---
trigger: glob
globs: "back/**"
description: Client text bound for PostgreSQL is checked for U+0000 before the insert, as a 4xx, never left to the database
---

# RULE: PostgreSQL refuses the character U+0000 — validation refuses it first

Why: `text` refuses the byte 0x00 and `jsonb` the escape `\u0000`; a JSON body can carry both, so a check that skips them turns a bad input into a database error, a 500 and a logged statement.

## Rule

1. **Every check of client text that is stored** (a name, a parameter value, a key of a JSON object, nested values included) refuses U+0000 with a field error, before the store is called.
2. **Its test sends `"\u0000"`**, at the top level and nested, and expects the field error, not a store error.

## Example

- ❌ **Before (wrong)**: `workflows.Validate` accepted `{"to": "a\u0000b"}`; `Store.Create` then failed with `unsupported Unicode escape sequence (SQLSTATE 22P05)`.
- ✅ **After (right)**: `Validate` returns `{Step: "node_1", Param: "to", Message: "holds the character U+0000, which cannot be stored"}`.
