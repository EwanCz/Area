---
description: A test helper opens a database or a client with the settings the server uses, the logger included
paths: ["back/**"]
---

# RULE: A test helper opens a dependency like the server does

Why: a helper with the library's defaults tests another configuration than the one that runs, and its logs print what the server's never do.

## Rule

1. **Before writing or simplifying a helper that opens a dependency** (a database, an HTTP client, a queue), read how the server opens it and give the helper the same settings: logger, timeouts, pool, options.
2. **Call the server's constructor when the imports allow it.** When they cannot (an import cycle), copy the settings, name the original in a comment, and add a test of the setting the copy must keep.
3. **A setting that hides data** (values out of the logs, a redacted header) **gets a test in the helper's package too.**

## Example

- ❌ **Before (wrong)**: `dbtest.MigratedDB` opened GORM with `&gorm.Config{}`; the test logs of a failed INSERT printed an email and an argon2id hash, while `database.Open` logs placeholders.
- ✅ **After (right)**: `dbtest` opens GORM with the `queryLog` of `database` (copied, the tests of `database` import `dbtest`), and `TestMigratedDBLogsQueriesWithoutTheirValues` fails without `ParameterizedQueries`.
