---
description: A library may report a failure without returning an error; read every return path of a constructor or parser before trusting the error check around it
paths: ["back/**", "services/**"]
trigger: always_on
---

# RULE: A library may fail without an error — read every return path before trusting the check around it

Why: a URL validator that only checks the error of `url.Parse` accepts `http://:0`, `javascript:…` or a host-less path: the parser succeeds on them, and the first request made with the result fails or goes somewhere unexpected.

## Rule

1. **Before writing a check or a wrapper around a library constructor or parser**, read its source or docs for the pinned version, and list each way it reports a problem: an error returned, a zero value, an empty field, a `nil` pointer, a `false` flag, a partial result.
2. **Every way it reports a failure is turned into the project's error at that wrapper**: the error checked, and the result checked right after (`u.Scheme`, `u.Host` against an allow list). An error check alone covers only the failures the library reports as errors.
3. **The test of the check feeds one input for each way of failing**: a value the library returns an error for and a value it accepts but the project must refuse. The red proof removes the result check: the second test must fail.
4. **A validator built on such a wrapper inherits its blind spots**: when a new validator reuses an existing wrapper, read that wrapper with point 1 instead of trusting its doc comment.

## Example

- ❌ **Before (wrong)**: the redirect URI check of the OAuth flow returns an error only when `url.Parse` does; `javascript:alert(1)` parses fine and is accepted.
- ✅ **After (right)**: the check also compares the parsed scheme and host with the allow list; a test for an unparsable URI and one for `javascript:alert(1)` both refuse, and the second fails without the allow list check.
