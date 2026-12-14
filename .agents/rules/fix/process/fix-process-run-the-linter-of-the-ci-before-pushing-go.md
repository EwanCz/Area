---
trigger: glob
globs: "back/**"
description: "Go code is linted with the CI's golangci-lint version before it is pushed"
---

# RULE: Lint Go with the version of the CI before pushing

## Rule

1. **Before pushing a change under `back/`, run golangci-lint at the version `.github/workflows/checks.yaml` pins**, from `back/`. Not installed is not a reason to skip it: `go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@<that version> run`.
2. `go vet` and `gofmt` do not replace it.

## Example

- ❌ **Before (wrong)**: `case <-done:` on a `chan error` pushed after `go vet` only → `errcheck` fails the CI.
- ✅ **After (right)**: the pinned linter run first reports it, and the error is checked before the push.
