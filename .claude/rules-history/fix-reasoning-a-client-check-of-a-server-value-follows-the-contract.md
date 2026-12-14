# fix-reasoning-a-client-check-of-a-server-value-follows-the-contract

## Context

The web client translates the `code` of every problem document the server answers. `ErrorMessage` guarded the lookup with `^[A-Za-z0-9_]+$`, so a server-sent string could not walk the translation tree.

## Mistake

The guard was written before `back/openapi.yaml` listed the codes. The contract then fixed them as dotted (`auth.invalid_credentials`, `user.username_taken`), and the guard refused every one of them: each server error showed "error 409" instead of its translated message. The tests used invented codes (`INVALID_CREDENTIALS`), so they stayed green.

## Root cause

The format of a server value was assumed instead of read from the contract, and the tests fed values of the assumed format rather than of the contract.

## Rule

See `.claude/rules/fix/reasoning/fix-reasoning-a-client-check-of-a-server-value-follows-the-contract.md`.
