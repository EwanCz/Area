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
| GitHub | Decided | Outgoing webhooks, HMAC-signed (`X-Hub-Signature-256`) | Action: a pull request is opened, implemented as `github.pull_request_opened` ([how it works](../architecture/github-webhooks.md#the-trigger-of-an-opened-pull-request)); an issue is opened, implemented as `github.issue_opened` ([how it works](../architecture/github-issue-opened.md)). Reaction: comment on a pull request, implemented as `github.comment_pull_request` ([how it works](../architecture/github-comment-pull-request.md)); create an issue, implemented as `github.create_issue` ([how it works](../architecture/github-create-issue.md)). |
| Gmail | Decided | Polling of a search with a date cursor, no push ([ADR 0012](../decisions/0012-poll-gmail-with-a-search-and-a-date-cursor.md)) | Action: a new email matches a search (`gmail.email_received`, registered: [how it works](../architecture/gmail-email-received.md)). Reaction: send an email, implemented as `gmail.send_email` ([how it works](../architecture/gmail-send-email.md)). |
| Discord | Decided | — (REAction only, through the webhook of an OAuth2 `webhook.incoming` consent, which the user creates in the channel of their choice; [how a user connects it](../architecture/connecting-a-service.md#discord-a-webhook-in-one-channel)) | Reaction: post a message in a channel, implemented as `discord.post_message` ([how it works](../architecture/discord-post-message.md)). |
| Linear | Decided (services 4 and 5) | Outgoing webhooks, HMAC-SHA256-signed, 3 retries | Action: an issue moves to a state; a comment is added; an issue is assigned. Reaction: create an issue; comment on an issue; update an issue's state. |
| Jira | Decided (services 4 and 5) | Outgoing webhooks, HMAC-SHA256-signed, JQL-scoped, 5 retries | Action: an issue is created; an issue transitions to a status; a comment is added; a version is released. Reaction: create an issue; comment on an issue; transition an issue. |

What we want to learn: how to design an interface that stays stable while what implements it keeps changing, how to register implementations explicitly at start-up instead of loading code at run time, and how to prove an extension point works with a commit that touches nothing else.

## Acceptance criteria

The interface and the registry exist, and eight nodes are registered: the condition `core.condition`, and the first nodes of third-party services, the GitHub triggers `github.pull_request_opened` and `github.issue_opened` ([how it works](../architecture/github-issue-opened.md)), the GitHub REActions `github.comment_pull_request` ([how it works](../architecture/github-comment-pull-request.md)) and `github.create_issue` ([how it works](../architecture/github-create-issue.md)), the Gmail trigger `gmail.email_received` ([how it works](../architecture/gmail-email-received.md)) and REAction `gmail.send_email`, and the Discord REAction `discord.post_message` ([how it works](../architecture/discord-post-message.md)). The last three criteria are still planned. For those, "How to observe it" is the planned demonstration.

| Acceptance criterion | How to observe it | Proof |
|---|---|---|
| Node implementations respect a common, documented interface covering validation and execution. | `node.Node` (`back/internal/node/node.go`) has `Definition`, `Validate` and `Execute`; `HOWTOCONTRIBUTE.md`, "Adding a workflow node", describes it. `cd back && go test -v -run KeepsTheContract ./internal/node/ ./internal/connectors/` passes the conformance test on the test node and on every registered node. | `TestFakeReactionKeepsTheContract`, `TestEveryRegisteredNodeKeepsTheContract` |
| Node types register at start up, isolated from workflow execution logic, with no dynamic loading of third party code. | `back/internal/connectors/connectors.go` is the only file that lists services and node types; `back/bin/api` and `back/bin/worker` build the registry from it when they start and exit 1, logging `node registry`, on a duplicate id or a broken node. The registry keeps each service with its name, description and auth mode. `git grep -E 'plugin\.Open' -- back` finds nothing. The engine (`back/internal/engine`) only asks the registry, as the save-time validation does: `git grep -n "internal/connectors" -- back/internal/engine` finds nothing. No string or name of the engine or of `back/internal/workflows` holds the id of a service: the test reads the ids from `connectors` (the registry, the OAuth2 clients, the webhook receivers and the revokers: `core`, `github`, `gmail` today), so a new service is covered without changing it. A node type that only a test defines (`probe.echo`) passes the save-time validation and runs through the real engine; a missing parameter, a value of the wrong type or an unknown reference is refused on save, naming its step and parameter. `cd back && go test -v -run 'NameNoService|OnlyATestDefines' ./internal/connectors/ ./internal/engine/` passes all three tests. | `TestNewRegistryRefusesToStart`, `TestRegistryFindsAndListsTheNodes`, `TestRegistryKeepsTheServices`, `TestTheEngineAndTheValidatorNameNoService`, `TestANodeTypeOnlyATestDefinesIsSavedAndRun`, `TestANodeTypeOnlyATestDefinesIsRefusedOnSaveWithItsStepAndField` |
| Adding the last node type did not change the engine: its commit touches only the new node and its registration. | Not yet implemented. Planned: `git show --stat` on that commit, referenced from this page. | Not yet |
| HOWTOCONTRIBUTE.md contains a reproducible procedure, and a trivial node type is added from it during the defense. | Not yet implemented. Planned: the procedure with a worked example, rehearsed by a member who did not write the engine. | Not yet |
| A new Action or REAction appears in about.json without a second hard coded catalogue nor a change to the payload shape. | Not yet implemented. Planned: add a node, restart, see it in `about.json` and in both clients with no client change. | Not yet |
