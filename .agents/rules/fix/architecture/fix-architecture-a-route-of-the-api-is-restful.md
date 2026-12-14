---
trigger: glob
globs: "back/**, services/**"
description: "Every HTTP route of the application server is RESTful: resources as plural nouns, the method as the action, the caller from its credential, and the route written in openapi.yaml first"
---

# RULE: Every HTTP route of the application server is RESTful

## Rule

1. **A path names resources, never an action**: plural nouns (`/workflows`), then the id or `me`, then a sub-resource (`/workflows/{id}/runs`). No verb in a path: no `/createWorkflow`, `/toggle`, `/enable`, `/run-now`.
2. **An attribute of a resource is not a resource.** A status, a name or a flag belongs to the resource it describes: it is read in its representation, or changed with `PATCH` (`PATCH /workflows/{id}` with `{"enabled": false}`). Never `/workflow-statuses`.
3. **The method is the action**, with its status:

   | Method | Does | Answers |
   |---|---|---|
   | `GET` | reads; a list is paginated | 200 |
   | `POST` | creates a resource whose id the server chooses | 201 and `Location` of the new resource |
   | `PUT` | replaces the resource at a known path, created if absent; sending it twice gives the same result | 200, or 201 when it created it, or 204 with no body |
   | `PATCH` | changes some members only | 200 |
   | `DELETE` | removes; removing what is gone succeeds | 204 |

4. **The caller is named by its credential, never by its id in the path**: `/users/me` for the account of the session. A path that takes the caller's own id lets one credential reach another's resource (IDOR); every route that takes a resource id checks that the caller owns it, or is an admin.
5. **No envelope**: the status says success or failure, never `{"success": true}`. An error is a problem document of RFC 9457 whose `detail` says what was refused.
6. **The route is written in `back/openapi.yaml` before the handler**: method, path, request, every response including errors. The subject makes this file the contract between clients and server, and `TestContract` fails when documented responses and the server disagree (`TestContract` walks `openapi.yaml` and `documentedCases`, so it does not catch an undocumented route registered directly on the mux).
7. **Before writing a route, write its line**: method, path, who calls it, answer and errors, and check it against points 1 to 6. A plan that adds a route shows that table.
8. **Fixed paths imposed by the subject keep their shape** (`/about.json`), and are the only exceptions.

## Example

- ❌ **Before (wrong)**: `POST /workflows/{id}/enable` and `POST /workflows/{id}/disable`, then `GET /users/42/workflows` with 42 compared to nothing.
- ✅ **After (right)**: `PATCH /workflows/{id}` with `{"enabled": true}`, owner checked; `GET /workflows` lists the caller's own workflows, the caller taken from the session.
