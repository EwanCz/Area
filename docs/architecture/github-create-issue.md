# The reaction "create an issue"

`github.create_issue` (`back/internal/connectors/internal/github/create_issue.go`) is a REAction that opens an issue in a repository, as the user who owns the workflow: for example from an email that reports a bug, or from an issue opened in another repository. The App it acts through needs the repository permission *Issues: Read and write* and must be installed on the repository ([setting up the App](setting-up-github-and-gmail.md#1-register-the-github-app)).

## Parameters and keys

| Parameter | Type | Checked when the workflow is saved | Checked when it runs |
|---|---|---|---|
| `repository` | string, `owner/name` | the same rule as the trigger ([GitHub webhooks](github-webhooks.md#the-trigger-of-an-opened-pull-request)), unless the value holds a `{{ }}` reference | always, on the resolved value |
| `title` | string, required | text holding more than spaces, at most 256 characters; a reference is left to the run | always |
| `body` | string, optional, Markdown | at most 65536 characters; may be left out or empty; a reference is left to the run | always |

Characters are counted as characters, not bytes: 256 `é` or 256 `😀` pass as a title, 257 do not. A text written with a reference is not counted when the workflow is saved, since its value is known only when the run starts; it is checked then, and a refused value fails the step before GitHub is called.

The limits 256 and 65536 are those of GitHub's validation messages (`Title is too long (maximum is 256 characters)`, `Body is too long (maximum is 65536 characters)`). GitHub's REST documentation states no limit for either, and **they were not tried against the real API**: a limit that differs makes the node refuse a text GitHub accepts, or GitHub refuse one the node accepts (the run then fails with the `422` of the table below).

It publishes two keys, which later steps read as `{{ <step id>.<key> }}`:

| Key | Type | Read from |
|---|---|---|
| `url` | string | `html_url` of the answer, the page of the new issue |
| `number` | number | `number` of the answer |

A workflow that opens a follow-up issue for each opened issue wires it as `"repository": "{{ trigger.repository }}"`, `"title": "Follow-up of #{{ trigger.number }}: {{ trigger.title }}"` and `"body": "{{ trigger.url }} ({{ trigger.labels }}) by {{ trigger.author }}"` after the trigger [an issue is opened](github-issue-opened.md).

## What it sends

One request, `POST https://api.github.com/repos/<owner>/<name>/issues`, with the body `{"title": "<title>", "body": "<body>"}` (no `body` member when the body is left out or empty), the user's token as `Authorization: Bearer`, `Accept: application/vnd.github+json` and `X-GitHub-Api-Version: 2022-11-28`. The texts go in the body only, never in the address; the token never appears in an error. It sends no label, assignee or milestone. Only `201` with an `html_url` and a positive `number` counts as created.

The call is bounded by the limits of the shared HTTP client the engine gives the node (5 s to connect, 15 s for the whole call by default, [calls to third parties](overview.md#calls-to-third-parties)).

## When it fails

The run fails, and its error names the repository and GitHub's status, its `message`, then the likely cause:

| GitHub answers | The error ends with |
|---|---|
| `401` | `the token of the user was refused: reconnect GitHub` |
| `403` with `Retry-After` or `X-RateLimit-Remaining: 0`, or `429` | `rate limit reached, try again later` |
| any other `403` | `the GitHub App lacks a permission on the repository, or GitHub refuses this action there (a locked conversation, for example)` |
| `404` | `not found, or the GitHub App is not installed on the repository` |
| `410` | `gone: the repository has its issues disabled, or the issue was deleted` |
| `422` | nothing: `github answered 422 (Validation Failed)` |
| `201` without `html_url` or `number` | `github answered 201 without the address or the number of the issue` |

For example: `github: creating an issue in octo-org/hello: github answered 404 (Not Found): not found, or the GitHub App is not installed on the repository`. A `401` or a `403` never marks the connection broken: only the token store does that, on the refresh errors that prove it. When the token cannot be obtained, GitHub is not called.

## A run executed twice creates two issues

The reaction never retries, and GitHub's endpoint takes no idempotency key ([ADR 0003](../decisions/0003-store-each-event-once-and-run-each-reaction-once.md)): a run executed twice opens the same issue twice, and a timeout does not prove the issue was not created. GitHub's documentation of the endpoint says it answers `422` when it "has been spammed": creating many issues quickly can fail that way, and the error then holds GitHub's message. A `403` or `429` that carries a rate limit sets `APIError.RateLimited`, for the worker that will decide whether to wait.

## Observe it

Not yet tried on a real GitHub App: every answer of GitHub below comes from a fake server written from GitHub's documentation. From `back/`:

- `go test -count=1 -v -run 'TestCreateIssuePostsTheIssueAsTheUser|TestCreateIssueWithoutTheBodyParameter' ./internal/connectors/internal/github/` runs the reaction against a fake GitHub API: the request above with its headers and body, with a Markdown body, with no body and with an empty one, `url` and `number` equal to what the fake answered, one request only.
- `go test -count=1 -v -run 'TestCreateIssueFailsWithAClearReason|TestCreateIssueCallsNobody' ./internal/connectors/internal/github/` checks each row of the table (13 cases, one per answer, without the token in the error), and that GitHub is not called when the token fails or is missing.
- `go test -count=1 -v -run 'TestCreateIssueAccepts|TestCreateIssueRefuses' ./internal/connectors/internal/github/` checks the bounds: a title of 1 character and of 256 characters (`a`, `é` or `😀`) accepted, one of 257 characters (`a` or `😀`) refused; a body of 65536 characters (`a` or `😀`) accepted and one of 65537 refused; a title of spaces, an empty title and a title or body that is not text refused. Each refused value is refused by `Validate` and by `Execute`, and GitHub gets no request.
- `go test -count=1 -v -run 'TestAnIssueIsCreatedFromAnOpenedIssueInAWorkflow|TestAnIssueTitleHoldingU0000' ./internal/connectors/internal/github/` runs the reaction through the real engine after the trigger: the keys of the trigger substituted in the title and the body, `url` and `number` published, a `403` failing the run with its reason, a title that exceeds 256 characters only once its references are substituted failing the step with GitHub not called, and a title holding U+0000 refused when the workflow is saved.
- `go test -count=1 -v -run 'TestAWorkflowCreatesAnIssueFromAnOpenedIssue|TestEveryRegisteredNodeKeepsTheContract/github.create_issue' ./internal/connectors/` checks that the registry holds the reaction with its parameters and keys, and that the wiring above is saved while an undeclared key, an empty title, a title of 257 characters and a body of 65537 are refused on their step.
- With the stack running, `curl -s localhost:8080/api/about.json` lists `github.create_issue` under `github`, with `"kind": "reaction"`, the parameters `repository` (string, required), `title` (string, required) and `body` (string, not required), and the keys `number` and `url`.
