# ENG-EXT – Extensible connectors

- **Owner:** Esteban
- **Domain:** software engineering
- **Points:** 2
- **Milestone:** MVP (interface, registry, `about.json`), FINAL (procedure and proof commit)

> "A new integration should not require rewriting the engine."

## Why we chose it

The product grows by services: we plan five, and each brings its own actions and reactions. If each one touched the engine, the API payloads and a second list in the clients, the last services would cost more than the first and break what already works. The discovery endpoint the common base requires (`about.json`) also needs one source for the catalogue.

| Service | Status | Webhook system | Planned action / reaction |
|---|---|---|---|
| GitHub | Decided | Outgoing webhooks, HMAC-signed (`X-Hub-Signature-256`) | Action: a pull request is opened, an issue is opened. Reaction: comment on a pull request, create an issue. |
| Gmail | Decided | Push notifications via Pub/Sub, backed by a poll of `history.list` | Action: a new email matches a search. Reaction: send an email. |
| Discord | Decided | — (REAction only, via the bot API) | Reaction: post a message in a channel. |
| Linear | Decided (services 4 and 5) | Outgoing webhooks, HMAC-SHA256-signed, 3 retries | Action: an issue moves to a state; a comment is added; an issue is assigned. Reaction: create an issue; comment on an issue; update an issue's state. |
| Jira | Decided (services 4 and 5) | Outgoing webhooks, HMAC-SHA256-signed, JQL-scoped, 5 retries | Action: an issue is created; an issue transitions to a status; a comment is added; a version is released. Reaction: create an issue; comment on an issue; transition an issue. |

What we want to learn: how to design an interface that stays stable while what implements it keeps changing, how to register implementations explicitly at start-up instead of loading code at run time, and how to prove an extension point works with a commit that touches nothing else.

## Acceptance criteria

None is implemented yet. "How to observe it" is the planned demonstration.

| Acceptance criterion | How to observe it | Proof |
|---|---|---|
| Node implementations respect a common, documented interface covering validation and execution. | Not yet implemented. Planned: the interface in the back end, described in `HOWTOCONTRIBUTE.md`, and a conformance test every node passes. | Not yet |
| Node types register at start up, isolated from workflow execution logic, with no dynamic loading of third party code. | Not yet implemented. Planned: one registration file listing every node type; the engine only asks the registry. | Not yet |
| Adding the last node type did not change the engine: its commit touches only the new node and its registration. | Not yet implemented. Planned: `git show --stat` on that commit, referenced from this page. | Not yet |
| HOWTOCONTRIBUTE.md contains a reproducible procedure, and a trivial node type is added from it during the defense. | Not yet implemented. Planned: the procedure with a worked example, rehearsed by a member who did not write the engine. | Not yet |
| A new Action or REAction appears in about.json without a second hard coded catalogue nor a change to the payload shape. | Not yet implemented. Planned: add a node, restart, see it in `about.json` and in both clients with no client change. | Not yet |
