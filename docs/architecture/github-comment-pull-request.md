# The reaction "comment on a pull request"

`github.comment_pull_request` (`back/internal/connectors/internal/github/comment.go`) is a REAction of the MVP workflow: it posts a comment on a pull request, as the user who owns the workflow. The App it acts through needs the repository permission *Pull requests: Read and write* and must be installed on the repository ([setting up the App](setting-up-github-and-gmail.md#1-register-the-github-app)).

## Parameters and key

| Parameter | Type | Checked when the workflow is saved | Checked when it runs |
|---|---|---|---|
| `repository` | string, `owner/name` | the same rule as the trigger ([GitHub webhooks](github-webhooks.md#the-trigger-of-an-opened-pull-request)), unless the value holds a `{{ }}` reference | always, on the resolved value |
| `number` | number | a whole number from 1 to 2147483647, given as a JSON number or as decimal text; 0, 1.5 and 2147483648 are refused; a reference is left to the run | always |
| `text` | string, Markdown | text holding more than spaces; it may hold references | always |

It publishes one key, `comment_url`: the `html_url` GitHub gives the comment, the page a person opens. The MVP workflow wires it as `"repository": "{{ trigger.repository }}"`, `"number": "{{ trigger.number }}"` and `"text": "Thanks @{{ trigger.author }}"`; that workflow passes `workflows.Validate`, and the literal repository `EwanCz/..` is refused at save time.

The worker executes recorded `run-workflow` jobs through `Engine.Run` (`back/cmd/worker/jobs.go`), which substitutes the references above before calling `Execute`, and its `process-event` job turns a webhook event into those runs ([workflow model](workflow-model.md#in-the-worker)). Not yet tried on a real GitHub App: a comment posted on a real pull request.

## What it sends

One request, `POST https://api.github.com/repos/<owner>/<name>/issues/<number>/comments`, with the body `{"body": "<text>"}`, the user's token as `Authorization: Bearer`, `Accept: application/vnd.github+json` and `X-GitHub-Api-Version: 2022-11-28`. The text goes in the body only, never in the address; the token never appears in an error. Every pull request is an issue for GitHub, so this endpoint is the one that comments on a pull request; it takes an issue number too, and the reaction does not tell them apart. It does not ask for the state of the pull request first: GitHub's documentation lists no refusal for a closed one, so a pull request closed in the meantime still gets its comment (not yet checked live).

The call is bounded by the limits of the shared HTTP client the engine gives the node (5 s to connect, 15 s for the whole call by default, [calls to third parties](overview.md#calls-to-third-parties)); past one, the node fails with `github: commenting on <owner>/<name>#<number>: no complete answer within 15s (HTTP_REQUEST_TIMEOUT)`. Only `201` with an `html_url` counts as posted.

## When it fails

The run fails, and its error names the pull request and GitHub's status, its `message`, then the likely cause:

| GitHub answers | The error ends with |
|---|---|
| `401` | `the token of the user was refused: reconnect GitHub` |
| `403` with `Retry-After` or `X-RateLimit-Remaining: 0`, or `429` | `rate limit reached, try again later` |
| any other `403` | `the GitHub App lacks a permission on the repository, or GitHub refuses this action there (a locked conversation, for example)` |
| `404` | `not found, or the GitHub App is not installed on the repository` |
| `201` without `html_url` | `github answered 201 without the address of the comment` |

For example: `github: commenting on octo-org/hello#12: github answered 404 (Not Found): not found, or the GitHub App is not installed on the repository`. A `401` or a `403` never marks the connection broken: only the token store does that, on the refresh errors that prove it. When the token cannot be obtained, GitHub is not called.

## A run executed twice posts twice

The reaction never retries, and GitHub's endpoint takes no idempotency key ([ADR 0003](../decisions/0003-store-each-event-once-and-run-each-reaction-once.md)): a run executed twice posts the same comment twice. A timeout does not prove the comment was not posted either. Posting quickly on many pull requests can hit GitHub's secondary rate limit; the error then says `rate limit reached`, and `APIError.RateLimited` is set for the worker that will decide whether to wait.

## Observe it

From `back/`:

- `go test -count=1 -v -run Comment ./internal/connectors/internal/github/` runs the reaction against a fake GitHub API: the request above with its headers and body, `comment_url` equal to the fake's `html_url`, one request only, each failure of the table with its text and without the token, a fake that never answers, one whose body never ends, and one answering just under and just over the limit, given up on or accepted by the limit of a shortened client (`TestCommentGivesUpAfterTheRequestLimitOfTheSharedClient`, `TestCommentGivesUpOnABodyThatNeverEnds`, `TestCommentAcceptsAnAnswerJustUnderTheLimitAndRefusesOneJustOver`), no request when the token fails, the values refused and accepted, and a run through `engine.Run` that publishes `comment_url` or fails with the reason. Every test passes (`ok`).
- `go test -count=1 -v -run TestAWorkflowCommentsOnTheOpenedPullRequest ./internal/connectors/` checks that the registry holds the reaction with its three required parameters and the key `comment_url`, and that the MVP wiring above is saved while `EwanCz/..` is refused.
- With the stack running, `curl -s localhost:8080/api/about.json` lists `github.comment_pull_request` under `github`, with `"kind": "reaction"`, the parameters `repository` (string), `number` (number) and `text` (string), all required, and the key `comment_url`.
