---
description: A CI step that reads .env.example gets the names of the variables, never their values; its secrets are empty on purpose
paths: [".github/**", "compose.yaml", ".env.example"]
---

# RULE: `.env.example` names the variables, it holds no secret

## Rule

1. **A CI step that feeds `.env.example` to a tool** (`docker compose --env-file`, a test, a script) treats it as the list of variables, never as working values: its secrets are empty on purpose, and `${VAR:?…}` in `compose.yaml` refuses an empty value.
2. **Fill every empty value at once**, not the one variable that fails today: `sed 's/=$/=placeholder/' .env.example > "$RUNNER_TEMP/stack.env"`. A variable missing from the file still fails, and a secret added later needs no change to the CI.
3. **A placeholder is enough to build, not to start.** A step that starts the stack gives the variables the program validates at start-up a value it accepts: an encryption key of the right length (`openssl rand -base64 32`), and an empty address where the program refuses a placeholder and Compose has a default (the `*_URL` variables, which the API checks when it starts: `want an http or https address without a query`). Read the log of the first start rather than guessing which ones.
4. **Measure the cases before the push**: the file with placeholders builds; the file without one required line fails; and, for a step that starts the stack, the stack is healthy with that file.

## Example

- ❌ **Before (wrong)**: `docker compose --env-file .env.example build` → green until `TOKEN_ENCRYPTION_KEY=` (empty) became required → every pull request red.
- ✅ **After (right)**: the empty values filled with `placeholder` in a copy, the build passes, and a removed `POSTGRES_DB=` line still fails it.
