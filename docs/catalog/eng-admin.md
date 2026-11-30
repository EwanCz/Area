# ENG-ADMIN – Administration area

- **Owner:** Tristan
- **Domain:** software engineering
- **Points:** 2
- **Milestone:** FINAL

> "Support must administer the product without opening the database or stealing user credentials."

## Why we chose it

The product stores, for every user, delegated access to their accounts on other services. Whoever supports it needs to disable an account or a misbehaving service, and see what a user built, without reading those tokens and without opening the database. Every change they make must be traceable.

What we want to learn: role-based access checked on the server for every request, read models that expose only an allowed list of fields so a secret can never leak through a new column, and an audit log written in the same transaction as the change it records. Its screens build on the web client, so they are also practice in reusing the front end for a second kind of user.

## Acceptance criteria

None is implemented yet. "How to observe it" is the planned demonstration.

| Criterion (from the subject) | How to observe it | Proof |
|---|---|---|
| An administrator role protects an administration area, and a normal user is refused. | Not yet implemented. Planned: the admin routes answer `403` to a normal user; the admin pages are hidden and blocked for them. | Not yet |
| Administrators can inspect and disable users and services: a disabled user can no longer authenticate, and AREA depending on a disabled service stop triggering. | Not yet implemented. Planned: disable a user, their login fails; disable a service, its workflows stop running. | Not yet |
| Administrators can inspect user AREA without learning third party tokens. | Not yet implemented. Planned: a test on the admin responses with a connected service and a secret parameter; neither appears. | Not yet |
| State changing administrative actions are audited with actor and time. | Not yet implemented. Planned: after each admin action, an audit entry with the admin, the action, the target and the time. | Not yet |
| The administration area links to execution records rather than duplicating them when SYS-OBS is also selected. | Not applicable: SYS-OBS is not selected. | – |
