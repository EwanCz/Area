# 0007 – Store passwords as argon2id hashes, and ask only for a length

- **Status:** Proposed
- **Date:** 2026-12-08
- **Defended by:** Tristan
- **Linear:** ARE-83

## Context

Local sign-up (`POST /api/users`) stores a password that every later login must check. The subject requires that it never be stored or logged in clear. A stolen database must not hand over the passwords. The hash format also binds the login code that will verify it, and the rules a password must meet are shown by both clients. Both choices must be made before the first account exists.

## Options considered

### Option A – argon2id (`golang.org/x/crypto/argon2`)

- Pros: OWASP's first recommendation (Password Storage Cheat Sheet). It is memory-hard, so guessing on a GPU costs memory as well as time. It has no limit on the password length.
- Cons: the library gives only the key derivation. About 30 lines write the salt and the parameters into a PHC string, and a login must parse them back.

### Option B – bcrypt (`golang.org/x/crypto/bcrypt`)

- Pros: one call to hash and one to verify, and the format carries the salt and the cost.
- Cons: it is not memory-hard. Everything after 72 bytes is ignored without an error, so 64 two-byte characters (128 bytes) would be cut silently.

## Decision

Option A, with OWASP's minimum parameters: 19 MiB of memory (`argonMemoryKiB`, 19 456 KiB), 2 passes, 1 thread, a 16-byte random salt and a 32-byte key.

`users.HashPassword` writes them into a PHC string, `$argon2id$v=19$m=19456,t=2,p=1$<salt>$<key>`. A login therefore recomputes the hash with the parameters the account was stored with, even after they are raised.

A password is **8 to 64 characters**, counted as characters, not bytes. It is kept exactly as sent, spaces included, and no other rule applies. NIST SP 800-63B advises against composition rules, because they push users toward predictable passwords such as `Password1!`. The cap of 64 bounds the work an attacker can ask for.

## Consequences

- Every sign-up costs 19 MiB for the length of one hash. Five sign-ups in a row through the API took 21 to 24 ms each, hash included (Intel i7-1355U, a Docker container, 2026-12-08). The sign-up rate limit of SEC-AUTH must bound how many can run at once.
- The login parses the PHC string with `users.VerifyPassword` and compares the keys in constant time (`crypto/subtle`). The parameters are read from the string, never from the current constants.
- The clients show the rule as "8 to 64 characters", and the server alone decides: `openapi.yaml` gives the bounds as `minLength` and `maxLength` of `SignUp.password`.
- GORM's logger prints the statement of a failed or slow query without its values (`ParameterizedQueries`), so a hash or an email never reaches the logs through it.

## How to observe it

| Claim | Command | Expected |
|---|---|---|
| The stored hash is argon2id of the password with these parameters | `cd back && go test -run TestHashPasswordIsArgon2idOfThePasswordWithOWASPParameters -v ./internal/users/` | `PASS` |
| Two hashes of one password differ | `cd back && go test -run TestHashPasswordSaltsEachHash -v ./internal/users/` | `PASS` |
| 7 and 65 characters are refused; 8, 64 and 64 two-byte characters are accepted | `cd back && go test -run TestValidateSignUpBounds -v ./internal/users/` | `PASS` |
| Only the hash is stored | `TEST_DATABASE_URL=… go test -run TestSignUpStoresAnUnconfirmedAccountAndOnlyTheHash -v ./internal/users/`, from `back/` | `PASS` |
| A hash stored with other parameters still verifies | `cd back && go test -run TestVerifyPasswordReadsTheParametersFromTheHash -v ./internal/users/` | `PASS` |
| Query values never reach the logs | `TEST_DATABASE_URL=… go test -run TestOpenLogsQueriesWithoutTheirValues -v ./internal/database/`, from `back/` | `PASS` |

## Revisions
