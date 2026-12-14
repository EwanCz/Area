---
trigger: glob
globs: ".github/**"
description: A version range given to a setup action of the CI resolves to the patch cached on the runner unless the latest is asked for
---

# RULE: A version range in the CI is not its newest patch

## Rule

When a `setup-*` action gets a version range (`1.26.x`) to receive security fixes, set the option that looks for the newest one (`check-latest: true` in `actions/setup-go`), and read the installed version in the log of the run.

## Example

- ❌ **Before (wrong)**: `go-version: "1.26.x"` alone → the runner's 1.26.11 is used while 1.26.12 is out, and govulncheck fails.
- ✅ **After (right)**: `go-version: "1.26.x"` with `check-latest: true` → 1.26.12.
