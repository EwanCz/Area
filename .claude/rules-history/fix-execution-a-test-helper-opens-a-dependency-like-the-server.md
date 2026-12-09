# fix-execution-a-test-helper-opens-a-dependency-like-the-server

## Context

The sign-up (POST /users) added `dbtest.MigratedDB`, a helper giving each test a migrated database. A cleanup pass moved the store and API tests to it, away from opening the database the way the server does.

## Mistake

The helper opened GORM with `&gorm.Config{}`, so GORM's default logger printed the values of every failed query. Running the tests showed the email and the argon2id hash of the test accounts in the output, while `database.Open` had been changed to log the statements alone (`ParameterizedQueries`).

## Root cause

The helper was written from the library's defaults instead of from the server's constructor, and nothing tested the logger of the test database.

## Rule

See `.claude/rules/fix/execution/fix-execution-a-test-helper-opens-a-dependency-like-the-server.md`.
