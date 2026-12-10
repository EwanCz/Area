## Context

Audit of the workflow routes, PR #190 (2026-12-10).

## Mistake

`POST /api/workflows` answered a refused workflow with one error per broken reference, each repeating the step id the client chose: 769 MB for a request of 48 KB.

## Root cause

The 64 KiB limit on the body was taken as a limit on the work and the answer, while their size was the product of two values the client controls.

## Rule

`.claude/rules/fix/reasoning/fix-reasoning-a-list-built-from-input-is-bounded.md`
