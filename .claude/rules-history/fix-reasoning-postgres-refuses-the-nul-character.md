# fix-reasoning-postgres-refuses-the-nul-character

## Context

The structure check of a workflow (`workflows.Validate`) was written to refuse every invalid workflow before it is saved, so the routes could answer 422 instead of failing at the insert.

## Mistake

A review stored a workflow whose parameter held `\u0000`: `Validate` returned no problem, then `Store.Create` failed with `ERROR: unsupported Unicode escape sequence (SQLSTATE 22P05)`, and GORM's logger printed the whole statement with the parameter values. A name holding 0x00 fails the same way (`invalid byte sequence for encoding "UTF8": 0x00`).

## Root cause

The check covered the rules of the subject and of the nodes, but not what the database itself refuses. A JSON string may legally hold U+0000; PostgreSQL text and jsonb may not.

## Rule

See `.claude/rules/fix/reasoning/fix-reasoning-postgres-refuses-the-nul-character.md`.
