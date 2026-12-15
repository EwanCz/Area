# The trigger "an issue is opened"

`github.issue_opened` (`back/internal/connectors/internal/github/issue_opened.go`) starts a workflow when someone opens an issue in a repository the user chose. It works as the trigger of [an opened pull request](github-webhooks.md#the-trigger-of-an-opened-pull-request): the same webhook, the same signature check, the same way of finding the workflows that watch the repository. This page says what differs. The App it needs must be subscribed to the *Issues* event and have the repository permission *Issues: Read-only* at least ([setting up the App](setting-up-github-and-gmail.md#1-register-the-github-app)); a workflow that also creates an issue needs *Read and write*.

## Parameter and keys

It takes one parameter, `repository`, checked as for the pull request trigger: `owner/name`, an owner of 1 to 39 letters, digits and hyphens that starts with a letter or a digit, then a name of 1 to 100 letters, digits, `.`, `_` and `-`, other than `.` and `..`. A workflow whose trigger holds anything else, a `{{ }}` reference included, is refused when it is saved.

It publishes six keys, which later steps read as `{{ trigger.<key> }}`:

| Key | Type | Read from |
|---|---|---|
| `repository` | string | `repository.full_name` |
| `number` | number | `issue.number` |
| `title` | string | `issue.title`, copied as is, even when empty |
| `author` | string | `issue.user.login` |
| `url` | string | `issue.html_url`, the page of the issue |
| `labels` | string | the `name` of each of `issue.labels`, joined with `, `; empty when the issue has none |

`labels` is one text, not a list: a key holds a string, a number or a boolean, so `Labelled {{ trigger.labels }}` reads `Labelled bug, help wanted`, and a condition can test `{{ trigger.labels }}` `contains` `bug`. The limit: `contains` compares text, so `bug` also matches a label named `debug`, and a label whose own name holds `, ` cannot be told from two labels.

## What starts it, what does not

`Parse` (`webhook.go`) reads the event `issues` only when its `action` is `opened`; the body must be JSON like every webhook of the App.

| Delivery | Answer | Stored |
|---|---|---|
| `issues` with `action: opened` | `200` | one event of type `github.issue_opened` |
| `issues` with another action (`edited`, `closed`, `reopened`, `deleted`, `transferred`, `labeled`, `unlabeled`, `assigned`, `locked`, `pinned`, `milestoned`…) | `200` | nothing |
| `issues` `opened` whose `issue` holds a `pull_request` member: a pull request seen as an issue | `200` | nothing |
| `issues` `opened` without a positive `issue.id`, `issue.number`, `installation.id` or `repository.id`, or without `repository.full_name`, `issue.user.login` or `issue.html_url` | `400` | nothing |
| the same signed body again, under any `X-GitHub-Delivery` | `200` | nothing: it is the same event |

An issue edited or closed was counted when it was opened, so the trigger fires once per issue. GitHub's documentation does not say whether the `issues` event is ever sent for a pull request; the trigger ignores one that carries `pull_request` in any case, since a pull request has its own trigger and would otherwise start both.

The id of the occurrence is `issue:<issue.id>`, read in the signed body. An event is identified by the installation and this id alone, whatever its type, and GitHub numbers issues and pull requests apart: a pull request and an issue can share the number 1001, and without the prefix the second to arrive would be dropped as a duplicate of the first ([what identifies an event](github-webhooks.md#what-identifies-an-event)).

The event also holds `repository.id` as its `resource`, not as a key: an enabled workflow watches it, checked with the user's token exactly as for the pull request trigger ([what an enabled workflow watches](github-webhooks.md#what-an-enabled-workflow-watches)). The two triggers call the same `watchRepository` and `recheckRepository`.

## Observe it

Not yet tried on a real GitHub App: the payloads below are the one GitHub documents for an opened issue (`testdata/issues_opened.json`) and variations of it. The delivery commands were run on 2026-12-15 against the API built from this branch and a PostgreSQL 18 whose migrations were applied, not through Docker Compose.

From `back/`:

- `go test -count=1 -v -run 'TestParseReadsTheFixtureOfAnOpenedIssue|TestTheLabels|TestParseCopiesTheTitle' ./internal/connectors/internal/github/` reads the fixture and checks the six keys with the values of the file (issue 1 of `Codertocat/Hello-World`, label `bug`), labels from none to 100, a nameless label skipped, and an empty or 10,000-character title copied. Every test prints `PASS`.
- `go test -count=1 -v -run 'TestParseIgnores|TestParseRefusesAnIssue' ./internal/connectors/internal/github/` checks the table above: 11 other actions and an empty one ignored, a pull request seen as an issue ignored (a `pull_request` member set to `null` is read as an issue), and 15 payloads and 3 bodies refused.
- `go test -count=1 -v -run 'TestAnIssueAndAPullRequest|TestParseGivesTheSameIDToAnIssue' ./internal/connectors/internal/github/` checks the ids: `issue:444500041` whatever the delivery header, and a pull request and an issue of the same number are given two ids.
- `TEST_DATABASE_URL=… go test -count=1 -v -run 'TestAnOpenedIssueIsStored|TestAPullRequestAndAnIssue|TestWebhookAnswers' ./cmd/api/internal/routes/webhooks/` (a PostgreSQL at `TEST_DATABASE_URL`): the event stored with its six keys, a pull request and an issue of id 1001 delivered twice each stored as two events and two jobs, and an issue with a wrong signature (`401`), with U+0000 in its title (`400`), edited or seen as a pull request (`200`, nothing stored).
- `go test -count=1 -v -run 'Issue' ./internal/connectors/` checks that the registry holds the trigger with its required `repository` and its six keys, that a workflow referencing each key is saved and `{{ trigger.body }}`, `{{ trigger.base_branch }}` and `{{ trigger.draft }}` are refused on their step.
- With the stack running and `GITHUB_WEBHOOK_SECRET` set, from the root of the repository, deliver the fixture signed with your secret; it answers `200` and the event holds the six keys. The same delivery again, under another `X-GitHub-Delivery`, answers `200` and the log says `duplicate=true`:

  ```bash
  secret=$(grep '^GITHUB_WEBHOOK_SECRET=' .env | cut -d= -f2-)
  fixture=back/internal/connectors/internal/github/testdata/issues_opened.json
  signature=$(openssl dgst -sha256 -hmac "$secret" < "$fixture" | awk '{print $NF}')
  curl -i -X POST http://localhost:8080/api/webhooks/github -H 'X-GitHub-Event: issues' \
    -H "X-Hub-Signature-256: sha256=$signature" --data-binary @"$fixture"
  docker compose exec db psql -U area -d area -Atc "select type, provider_id, data from events where type = 'github.issue_opened';"
  # github.issue_opened|issue:444500041|{"url": "https://github.com/Codertocat/Hello-World/issues/1", "title": "Spelling error in the README file", "author": "Codertocat", "labels": "bug", "number": 1, "repository": "Codertocat/Hello-World"}
  docker compose logs api | grep 'webhook received'
  # … delivery=issue:444500041 type=github.issue_opened duplicate=false
  # … delivery=issue:444500041 type=github.issue_opened duplicate=true
  ```

  The same body with `"action": "edited"`, or with a `pull_request` member added to `issue`, answers `200` and adds no row; without `html_url` it answers `400`.
- `curl -s localhost:8080/api/about.json` lists the trigger under `github`: `"kind": "action"`, `"detection": "webhook"`, the parameter `repository` and the keys `author`, `labels`, `number`, `repository`, `title`, `url`.
