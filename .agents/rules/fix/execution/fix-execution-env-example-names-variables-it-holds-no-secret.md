---
trigger: glob
globs: ".github/**, compose.yaml, .env.example"
description: A CI step that reads .env.example gets the names of the variables, never their values; its secrets are empty on purpose
---

# RULE: `.env.example` names the variables, it holds no secret

## Rule

1. **A CI step that feeds `.env.example` to a tool** (`docker compose --env-file`, a test, a script) treats it as the list of variables, never as working values: its secrets are empty on purpose, and `${VAR:?…}` in `compose.yaml` refuses an empty value.
2. **Fill every empty value at once**, not the one variable that fails today: `sed 's/=$/=placeholder/' .env.example > "$RUNNER_TEMP/stack.env"`. A variable missing from the file still fails, and a secret added later needs no change to the CI.
3. **Measure both cases before the push**: the file with placeholders passes; the file without one required line fails.

## Example

- ❌ **Before (wrong)**: `docker compose --env-file .env.example build` → green until `TOKEN_ENCRYPTION_KEY=` (empty) became required → every pull request red.
- ✅ **After (right)**: the empty values filled with `placeholder` in a copy, the build passes, and a removed `POSTGRES_DB=` line still fails it.
