---
trigger: glob
globs: "**/*.sh, .github/**, Makefile"
description: A shell script the CI lints is run through shellcheck, with the CI's options, before it is pushed
---

# RULE: A shell script the CI lints goes through shellcheck before the push

Why: a script that runs locally can still fail shellcheck: a glob used as a command name, an unquoted variable or an unchecked `cd` all run, and all fail a lint job.

## Rule

1. **When a CI step lints shell scripts, run its command on every `.sh` you change before pushing**: read the step in `.github/workflows/` and run it with the same options. Exit code 0, read without a pipe. Without such a step, run `shellcheck <script>` anyway.
2. **When shellcheck is not installed, run it from its Docker image** (`koalaman/shellcheck`). If neither works, say so in the report.
3. **Never run a command through a glob**: resolve it into a variable first, `apk=$(echo "$build"/app-*.apk)`, then `"$apk"`.

## Example

- ❌ **Before (wrong)**: `"$build"/area-server-* --help` in a script → `SC2211 (warning): This is a glob used as a command name`.
- ✅ **After (right)**: `server=$(echo "$build"/area-server-*)`, then `"$server" --help`, and shellcheck run before the push.
