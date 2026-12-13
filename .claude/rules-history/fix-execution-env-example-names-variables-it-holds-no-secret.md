# fix-execution-env-example-names-variables-it-holds-no-secret

## Context

The `docker stack` job of `checks.yaml` built the stack with `docker compose --env-file .env.example build`, so that a variable `compose.yaml` requires and `.env.example` lacks would fail the pull request.

## Mistake

The job read `.env.example` as working values. A later change made `TOKEN_ENCRYPTION_KEY` required (`${TOKEN_ENCRYPTION_KEY:?…}`) while `.env.example` keeps it empty, as every secret; the job failed before building anything (`required variable TOKEN_ENCRYPTION_KEY is missing a value`).

## Root cause

The comment of the step said `.env.example` "holds every variable", conflating holding a name with holding a value. Secrets are empty in it by design.

## Rule

See `.claude/rules/fix/execution/fix-execution-env-example-names-variables-it-holds-no-secret.md`.
