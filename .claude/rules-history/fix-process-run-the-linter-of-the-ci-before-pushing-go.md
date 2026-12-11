## Context

Adding the test of the job queue on `feat/back-river-queue` (2026-12-07).

## Mistake

Pushed after `gofmt`, `go vet` and the tests, without golangci-lint because it was not installed. The CI failed on `errcheck` in `back/internal/maintest/maintest.go`.

## Root cause

A missing local binary was treated as a gate that only the CI could run.

## Rule

`.claude/rules/fix/process/fix-process-run-the-linter-of-the-ci-before-pushing-go.md`
