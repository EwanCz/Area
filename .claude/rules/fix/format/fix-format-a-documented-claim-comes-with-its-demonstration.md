---
description: Every claim written in the docs (a catalog criterion, a security protection, a limit, a guarantee) comes with the command, test or steps that demonstrate it live
trigger: always_on
---

# RULE: A documented claim comes with its demonstration

Why: the subject counts a document as evidence only when its claims can be demonstrated or reproduced live; a claim nobody can show earns nothing and costs trust in the rest of the page.

## Rule

1. **Every claim a page makes about the product** (a catalog criterion met, a protection, a limit, a timeout, a guarantee) **is followed by how to observe it**: a command with its expected output, a test name, a script, or numbered steps in a client. Pages concerned: `docs/catalog/`, `docs/security/`, `docs/architecture/`, `docs/formats/`, the README.
2. **The demonstration is run before the claim is written**, on the current code, and its real output is what the page states. A demonstration written from memory or from the issue is a prediction.
3. **A demonstration needs no undocumented setup**: the accounts, variables, seed data or third-party app it needs are written next to it, or in the README.
4. **A claim that cannot be demonstrated yet is written as planned**, with "must" or "not yet", never in the present tense as if it worked.
5. **When the code changes a demonstrated behavior, the demonstration is rerun** and the page updated in the same pull request (the `document-feature` skill lists how to find them).

## Example

- ❌ **Before (wrong)**: `docs/catalog/sec-auth.md`: "Login is rate limited."
- ✅ **After (right)**: "Login is rate limited to 5 attempts per minute per IP and per account. Observe it: `scripts/attack-login.sh user@example.com` → the 6th attempt answers `429` with `Retry-After: 60`. Test: `TestLoginRateLimit`."
