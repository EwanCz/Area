---
trigger: glob
globs: "back/**, services/**"
description: A branch that destroys state triggers on the precise error codes that prove the condition, never on an error type
---

# RULE: An error type is not a diagnosis

## Rule

Before writing a branch that **destroys state** (revoking a token, disabling a workflow, clearing a queue, resetting a session):

1. **Narrow the trigger to precise codes**, never to the type. List the codes that prove the condition (`invalid_grant` from the token endpoint, an HTTP 401 after a refresh…); **everything else is transient by default**. The default is always "keep the state": being wrong in that direction costs a retry, in the other a user who must reconnect a service for nothing.
2. **Read the default behavior of the destructive call** in the docs before writing it (what does canceling a context do to the calls in flight? which error does a closed connection or a revoked token return?), and make the choices explicit at the call site.
3. **Check what the layer below already does** before adding handling on top.
4. **Never assert an API behavior in a doc comment without having checked it.**

## Example

- ❌ **Before (wrong)**: `if err != nil { revokeConnection(userID, service) }` in the token refresh — a transient timeout or a 503 of the provider disconnects the user's service.
- ✅ **After (right)**: revoke only on `invalid_grant` (the provider says the grant is gone); retry later on timeouts and 5xx.
