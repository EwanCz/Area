# SEC-AUTH – Authentication hardening

- **Owner:** Tristan
- **Domain:** security
- **Points:** 2
- **Milestone:** FINAL

> "Nobody must abuse our login callback, and a bot must not try passwords all night without resistance or evidence."

## Why we chose it

The common base already asks for local login, login through an identity provider (OIDC) and delegated access to services (OAuth2), so the product exposes login callbacks and stores access to its users' other accounts. This feature asks the team to show those flows resist abuse, which is the security domain of the selection.

What we want to learn: how the known attacks on OAuth and OIDC work (an open redirect, an injected or replayed callback, an intercepted authorization code) and what defeats each, on the web and on Android; how to rate limit login without letting an attacker lock out a real user; and how to present each claim as reproducible security evidence: attack scenario, reproduction, observed evidence, protection, verification and limits.

## Acceptance criteria

None is implemented yet. "How to observe it" is the planned demonstration; the evidence note will live in `docs/security/`.

| Acceptance criterion | How to observe it | Proof |
|---|---|---|
| Accepted redirect targets follow an exact allow list, documented with who controls it, and a close but invalid target is rejected. | Not yet implemented. Planned: requests with near-miss targets (trailing slash, other subdomain, other scheme) answer `400`. | Not yet |
| An unsolicited or replayed callback is rejected, and the group explains what distinguishes the second attempt. | Not yet implemented. Planned: a callback with no login started, then a valid callback sent twice, are both refused. | Not yet |
| Authorization code interception is mitigated, and the group explains the mechanism and its limits rather than naming it. | Not yet implemented. Planned: a captured code exchanged without its verifier is refused. | Not yet |
| The same protections are demonstrated on the mobile login, not only in the browser. | Not yet implemented. Planned: the same demonstrations on the Android client. | Not yet |
| Registration and authentication are rate limited with documented limits. | Not yet implemented. Planned: a table of the limits in the docs. | Not yet |
| Exceeding a limit returns the dedicated HTTP status and a retry signal, observed by replaying the attack loop used before the limit existed. | Not yet implemented. Planned: the same attack script, run before the limit (every attempt processed) and after (`429` with `Retry-After`). The "before" run must be recorded before the limit is added. | Not yet |
| A legitimate user is never locked out permanently, and the recovery behavior is stated. | Not yet implemented. Planned: after the window, the real user logs in; the recovery paths are written down. | Not yet |
| Limited attempts are recorded with address and time but never with passwords, and at least two indicators of such an attack are documented. | Not yet implemented. Planned: log lines with address and time after the attack script; a test proves the password never appears. | Not yet |
