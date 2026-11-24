---
description: A branch that destroys state triggers on the precise error codes that prove the condition, never on an error type
paths: ["back/**", "services/**"]
trigger: always_on
---

# RULE: An error type is not a diagnosis

## Rule

Before writing a branch that **destroys state** (revoking a token, disabling a workflow, clearing a queue, resetting a session):

1. **Narrow the trigger to precise codes**, never to the type. List the codes that prove the condition (`invalid_grant` from the token endpoint, an HTTP 401 after a refresh…); **everything else is transient by default**. The default is always "keep the state": being wrong in that direction costs a retry, in the other a user who must reconnect a service for nothing.
2. **Read the default behavior of the destructive call** in the docs or headers before writing it (what does `close()` do to pending operations? which handlers receive `operation_aborted`?), and make the choices explicit at the call site.
3. **Check what the layer below already does** before adding handling on top.
4. **Never assert an API behavior in a doc comment without having checked it.**

## Example

- ❌ **Before (wrong)**: `if err != nil { revokeConnection(userID, service) }` in the token refresh — a transient timeout or a 503 of the provider disconnects the user's service.
- ✅ **After (right)**: revoke only on `invalid_grant` (the provider says the grant is gone); retry later on timeouts and 5xx.
