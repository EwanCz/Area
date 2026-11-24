---
description: An assertion describes the intended behavior, never the observed output; a test double keeps the risky properties of the real dependency; every test is proven able to fail
paths: ["**/*_test.go", "**/*.test.*", "**/*.spec.*", "**/test/**", "**/tests/**", "**/integration_test/**"]
trigger: always_on
---

# RULE: An assertion describes the INTENDED behavior, and a test is proven able to fail

Why: an assertion copied from the output turns the current behavior into the specification, wrong behavior included; and a test double tamer than the real dependency hides a whole class of bugs from the suite.

## Rule

1. **An assertion states what the product requires, not what the code returned.** Before asserting a value, answer "why is this value the right one?". "That's what it outputs" is not an answer.
2. **Assert a value, not a shape**: `NotEmpty`, `Greater(len, 0)` pass for wrong values too. When the expected value is known, assert equality with its source.
3. **The expected value comes from the requirement**, never from the constant the code under test reads: a value computed from that constant follows it when it is wrong.
4. **A test double keeps the risky properties of the real dependency**: a third-party API times out, rate-limits, errors and delivers a webhook twice; a clock moves. A double more deterministic than reality is a choice to justify. Never change a shared double for one case: inject a local one.
5. **Watch every test fail on the faulty code** (the red proof), then keep it. A test added on already-fixed code proves nothing. A fix that turns an existing test red: ask whether the test guarded the bug, and say so in the PR.

### Traps where a test cannot fail

1. **A later check refuses the same input**: assert what only the check under test produces (its status, its reason), not the refusal both share.
2. **The faulty code reaches the same end state**: assert after each input, or one input per test. A call between the input and the assertion may reset the state read.
3. **A timer jumped in one step** proves the end state, not the pace: walk short steps and count; test a restarted timer after it expired.
4. **A goroutine or worker not started yet**: wait for an observable sign it reached the state under test before acting.
5. **A color shared by two states**: check the other states do not hold it, and write the opposite test.

## Example

- ❌ `assert.Equal(t, 37, len(body))` — 37 is what the code produced; nobody knows why it is right.
- ✅ `assert.Equal(t, workflow, decode(encode(workflow)))`, plus a test under a fake provider that delivers the same webhook twice, asserting that the workflow runs once.
- ❌ `TestRejectsUnsignedWebhook` sends no signature and asserts 4xx; the handler also refuses it later (unknown workflow), so the test stays green without the signature check.
- ✅ A valid payload for an existing workflow with a wrong signature, asserting the 401 and the reason the signature check writes.
