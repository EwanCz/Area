# 0003 – Use GORM as the ORM of the application server

- **Status:** Proposed
- **Date:** 2026-11-25
- **Defended by:** Noah
- **Linear:** ARE-XX (to fill)

## Context

The Go application server stores users, connected services, delegated OAuth2 credentials, workflows and runs. We want an ORM so that:

- we do not write raw SQL by hand;
- the tables and their relations are readable in Go code (structs), not only in the database;
- a migration takes fewer than 3 commands;
- queries are built through ORM functions with bound parameters, which closes the SQL injection door by default;
- we go faster than with raw SQL, at a comparable performance for our load (a workflow engine polling hooks, not a high-throughput system).

The main criterion is **readability by every member of the team**, including those who do not own the back end.

## Options considered

### Option A – GORM

- **Pros:**
  - Models are plain Go structs with tags; relations (`HasMany`, `BelongsTo`) are declared on them, so the schema is readable in one place.
  - Queries are chained methods (`db.Where("owner_id = ?", id).Find(&workflows)`); values are always bound parameters.
  - Largest community of the Go ORMs: most examples, answers and tutorials, which helps members new to Go.
  - `AutoMigrate` creates and alters tables from the structs with no command at all (convenient for the MVP and for the Docker Compose start).
- **Cons:**
  - Much behavior is implicit (hooks, soft delete with `DeletedAt`, zero values ignored by `Updates` with a struct), which surprises readers; generated SQL is not obvious without `Debug()`.
  - `AutoMigrate` never drops or renames columns and keeps no history: a reviewed, versioned migration tool is still needed before production.
  - `Where("... " + input)` with string concatenation is possible and re-opens injection; code review must refuse it.
  - Reflection-based, so slower than hand-written SQL; not measured on our queries yet.

### Option B – Bun

- **Pros:**
  - A query builder close to SQL (`db.NewSelect().Model(&w).Where("owner_id = ?", id).Scan(ctx)`): what the database runs is easy to predict.
  - Ships `bun/migrate`: versioned Go or SQL migration files with create/migrate/rollback commands, so history and rollback come built in.
  - Lighter than GORM, with less hidden behavior.
- **Cons:**
  - Smaller community and fewer examples; Noone in the team can read it without learning it.
  - Readable only to someone who already thinks in SQL, which goes against our main criterion.
  - The migration command line has to be wired by us in the server binary.


## Decision

We propose **GORM**. It best serves the main criterion, readability for every member, and removes raw SQL for ordinary queries. Its weak points (no migration history, implicit behavior) are handled by the rules below rather than by a heavier tool. The decision stays Proposed until the PoC above is done and the team agrees.

## Consequences

- **Easier:** models in plain Go structs; the first start of the stack needs no migration command.
- **Harder:** the generated SQL must be checked (`Debug()` in development) on every non-trivial query.

## Revisions

None.
