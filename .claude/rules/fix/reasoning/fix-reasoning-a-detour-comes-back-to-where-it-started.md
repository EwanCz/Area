---
description: "A screen that sends the user through an existing flow gets them back: each entry of a shared flow is walked to its end, and takes its end from the entry"
paths: ["front/**"]
trigger: always_on
---

# RULE: A detour comes back to where it started — each entry of a shared flow is walked to its end

Why: a flow written for one entry ends where that entry wanted to go, and a second entry inherits that end without anyone choosing it.

## Rule

1. **Before a screen sends the user into a flow that already exists** (connecting a service through OAuth, logging in, a confirmation dialog), write where that flow ends, and check that it is where this user is going. Walk it to its last screen, not only to its first.
2. **The flow takes its end from the entry**: a return path carried through the flow (in the OAuth `state`, a route parameter, the navigation stack), checked against an allow list, never a fixed destination. Each entry has a test of where it ends.
3. **What the user had entered before the detour survives it**: a half-built workflow is still there when the user comes back from connecting a service.
4. **A request made before what it needs exists is kept**, and goes out once it does: the action list asked before the service was connected is loaded once it is, without the user asking again.

## Example

- ❌ **Before (wrong)**: "Connect GitHub" in the workflow builder reuses the settings page flow; after OAuth the user lands on the settings page, and the workflow they were building is lost.
- ✅ **After (right)**: the builder starts the flow with its own return path; after OAuth the user is back in the builder, the draft intact, and the GitHub actions now listed.
