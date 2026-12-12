# 0010 – Encrypt the tokens of the connected services in the database

- **Status:** Accepted
- **Date:** 2026-12-11
- **Defended by:** Ewan
- **Linear:** ARE-89

## Context

The table `connections` keeps the OAuth2 tokens the product acts for its users with. Whoever reads one can act on that user's GitHub or Gmail account, so they are the most sensitive data of the product. Unlike a password, a token cannot be hashed: the worker must send it as it is. SEC-CRYPTO is not a selected feature, and no real token is stored yet, so nothing has to be converted.

## Options considered

### Option A – In clear

- Pros: no key to keep.
- Cons: a dump, a backup or read access to the database gives every account.

### Option B – Encrypted by the back end (AES-256-GCM, Go standard library)

- Pros: a copy of the database alone gives nothing, and no dependency is added. GCM also detects a value that was changed or moved.
- Cons: one more required variable, and a lost key loses every token.

### Option C – Encrypted by PostgreSQL (`pgcrypto`)

- Pros: no code in the back end.
- Cons: the key travels in every query, so it can end in the logs of PostgreSQL.

## Decision

Option B, in `connections.Cipher`. The key is `TOKEN_ENCRYPTION_KEY`, 32 bytes in base64, required by `api` and `worker`. Each token is stored as the base64 of a random nonce and the ciphertext, in the existing `text` columns. The user, the service and the column are authenticated with it.

## Consequences

- Tokens must be written and read through `connections.Store` and `connections.Tokens` only.
- Whoever holds both the database and the key, such as someone who controls the server, still reads the tokens.
- The key cannot be replaced without the users connecting their services again: nothing stores which key encrypted a token.

## How to observe it

From `back/`:

| Claim | Command | Expected result |
|---|---|---|
| The table holds no token in clear; a token is refused in another place or under another key | `TEST_DATABASE_URL=… go test -count=1 -v -run 'TestTheTableHolds\|TestATokenOpens' ./internal/connections/` | `TestTheTableHoldsNoTokenInClear` and `TestATokenOpensOnlyInItsPlaceAndWithItsKey` pass |
| The back end refuses to start without a key | `TEST_DATABASE_URL=… go test -count=1 -v -run WithoutTheKey ./cmd/api/ ./cmd/worker/` | `TestAPIRefusesToStartWithoutTheKeyOfTheTokens` and `TestWorkerRefusesToStartWithoutTheKeyOfTheTokens` pass |

## Revisions
