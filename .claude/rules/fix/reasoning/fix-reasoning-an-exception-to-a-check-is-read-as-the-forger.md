---
description: Every exception to an authentication or validation check is walked through as someone who forges the source address, repeats, and never reads the answers
paths: ["back/**", "services/**"]
trigger: always_on
---

# RULE: An exception to a check is walked through as the forger before it is written

## Rule

Before writing an exception to an authentication or validation check (a webhook accepted without its signature, a callback accepted without its `state`, an endpoint left public "for the mobile app", a rate limit skipped for some callers, a request answered again):

1. **Play the forger, step by step**: someone who knows the URL, forges any header they like (`X-Forwarded-For`, `Origin`, a user id), sends the excepted request as often as they like, and never reads the answers. Write what each step makes the server create, store, run or send.
2. **Repeat the step**: an exception that is harmless once is often a denial of service or a cost when repeated every second (a workflow run, an email sent, a row stored, a third-party API call billed).
3. **If the forger can make the server run or keep anything**, the exception needs a proof first (a signature, a one-time `state`, a session), or it must trigger nothing.
4. **A value the client sends is never the proof of who it is**: the caller comes from its credential, the client IP only from the header the project's own proxy sets.

### A counter kept per value the sender chooses is walked as the forger too

1. **Before keeping a counter per value a sender writes** (an IP, a user name, an event type), write what one forger adds to everything built from those counters: the memory, the database rows, the log lines.
2. **Bound what one sender can create**, and expire it: a rate-limit key per forged IP that never expires is itself a memory leak.

## Example

- ❌ **Before (wrong)**: "a webhook from GitHub may skip the signature check while we test it" → anyone who knows the URL triggers any workflow, and repeats it every second.
- ✅ **After (right)**: every webhook is checked against its signature, tests included (the test signs its payload with the test secret); an unsigned request triggers nothing and is answered 401.
- ❌ **Before (wrong)**: login attempts counted per `X-Forwarded-For` value → the attacker sends a new fake IP on each request and is never limited, and every fake IP leaves a counter behind.
- ✅ **After (right)**: the IP is read from the header the Ingress sets, counted per account too, and every counter expires after its window.
