---
trigger: glob
globs: "back/**, services/**"
description: "Security and robustness checks for the application server: input, authorization, injection, OAuth, webhooks, concurrency, denial of service, secrets"
---

# RULE: Security and robustness of the server

The server receives requests from **untrusted** clients and webhooks from the internet.

- **Input**: every body, query parameter and header is validated **before** use; sizes are bounded; an unknown field or a malformed body is refused with a 4xx, never a panic.
- **Authorization**: every route that takes a resource id checks that the caller owns it (or is an admin); the caller comes from its credential, never from a client-sent id.
- **Injection**: SQL through parameters only; no user input in a shell command, a template rendered as HTML, or a URL the server fetches without an allow list (SSRF).
- **OAuth and sessions**: `state` checked and single-use, PKCE where the provider supports it, redirect URIs from an exact allow list, tokens stored encrypted or at least never logged.
- **Webhooks**: signature verified on the raw body before anything runs; a replayed delivery does not run twice.
- **Concurrency**: data shared between handlers and workers is protected or handed over through the queue; a job picked by two workers is impossible or harmless.
- **Denial of service**: a caller cannot make the server allocate, store or run proportionally to a value it controls; third-party calls have timeouts.
- **Secrets**: no key, token or password in the code, the repository, the logs or the Docker images; every variable in `.env.example`.
