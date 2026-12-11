# A version range in the CI is not its newest patch

## Context

The back-end job installs Go with `go-version: "1.26.x"`, commented "at its newest patch".

## Mistake

On 2026-12-11 the job ran Go 1.26.11 and failed at govulncheck on `GO-2026-7049`, `GO-2026-7051` and `GO-2026-7052`, fixed in 1.26.12.

## Root cause

`check-latest` of `actions/setup-go` is `false` by default: a version of the range already on the runner is kept.

## Rule

See `.claude/rules/fix/execution/fix-execution-a-version-range-in-the-ci-is-not-its-newest-patch.md`.
