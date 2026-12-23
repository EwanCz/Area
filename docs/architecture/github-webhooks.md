# GitHub webhooks

GitHub pushes events to `POST /api/webhooks/github`. The API answers `404` there until `GITHUB_WEBHOOK_SECRET` is set in `.env`. A GitHub App has one webhook URL, so each developer registers their own.

GitHub cannot call `localhost`, so in development it reaches your machine through a tunnel. We use [ngrok](https://ngrok.com), for development only:

- its free plan gives each account one domain that [stays the same](https://ngrok.com/docs/pricing-limits/free-plan-limits), so the URL of your App is set once;
- it is a tunnel, so the signature must be checked against the bytes GitHub sent. [smee.io](https://smee.io), which GitHub's documentation proposes, was set aside because its client decodes the JSON and writes it again before forwarding it (`JSON.stringify` in `smee-client` 5.0.0).

It needs an account, and while it runs, everything the API serves is reachable from the internet: stop it when you are done.

To receive real deliveries on your machine (tried on 2026-12-09 with a real App: opening a pull request answered `200` and stored one event):

1. Create an ngrok account, install the agent, then `ngrok config add-authtoken <your token>`.
2. Start the tunnel to the port of the API (`API_PORT`, 8080 by default): `ngrok http 8080`. It prints your domain.
3. In GitHub, *Settings → Developer settings → GitHub Apps → New GitHub App*: set the webhook URL to `https://<your domain>/api/webhooks/github`, set a webhook secret (`openssl rand -hex 32`), give the repository permission *Pull requests: Read and write* that the GitHub nodes need ([setting up the App](setting-up-github-and-gmail.md#1-register-the-github-app)) and subscribe to the *Pull request* and *Push* events.
4. Put the same secret in `GITHUB_WEBHOOK_SECRET`, then `docker compose up -d --build --wait`.
5. Install the App on a test repository and open a pull request. `docker compose logs api` shows `webhook received service=github delivery=<id> type=github.pull_request_opened duplicate=false`, and `docker compose exec db psql -U area -d area -c 'select service, type from events;'` (user and database from `.env.example`) lists one `github` row of type `github.pull_request_opened`.

GitHub does not send a failed delivery again by itself. You can redeliver one of the past 3 days in the App's settings, *Advanced → Recent deliveries*.

To check the route without GitHub, send a signed ping from the root of the repository; it answers `200`, and `401` with any other signature:

```bash
secret=$(grep '^GITHUB_WEBHOOK_SECRET=' .env | cut -d= -f2-)
signature=$(printf '{}' | openssl dgst -sha256 -hmac "$secret" | awk '{print $NF}')
curl -i -X POST http://localhost:8080/api/webhooks/github \
  -H 'X-GitHub-Event: ping' -H "X-Hub-Signature-256: sha256=$signature" --data-binary '{}'
```

## What identifies an event

An event is identified by the installation of the App and, for a pull request, `pull_request.id`, read in the signed body (a push has its own, [below](#the-trigger-of-a-push-on-a-branch)). GitHub signs the body only, not `X-GitHub-Delivery`, so a header-based id would let someone who captured a signed delivery send it again under a new GUID and get a second event. A redelivery from the App's settings carries the same body, so it is recognized too.

Observe it, from `back/`, with a PostgreSQL reachable at `TEST_DATABASE_URL`: `go test ./cmd/api/internal/routes/webhooks/ -run TestADeliveryReceivedTwiceIsStoredAndQueuedOnce` sends the same signed body twice with two different `X-GitHub-Delivery` values and expects one event and one job (it fails with `events = 2, jobs = 2` when the id is read from the header), and `go test ./internal/connectors/internal/github/ -run TestParseGivesTheSameIDWhateverTheDeliveryHeader` the id read from the body.

## The trigger of an opened pull request

`github.pull_request_opened` (`back/internal/connectors/internal/github/pull_request_opened.go`) is the trigger of the MVP workflow. It takes one parameter, `repository`, typed as `owner/name`: an owner of 1 to 39 letters, digits and hyphens that starts with a letter or a digit, then a name of 1 to 100 letters, digits, `.`, `_` and `-`, other than `.` and `..`. A workflow whose trigger holds anything else, a number or a `{{ }}` reference included, is refused when it is saved. The builder lists the repositories the user reaches and writes the chosen `owner/name` in the field ([picking a repository](github-repository-picker.md)); typing it stays possible.

`Parse` turns a delivery into an event only for the event `pull_request` with `action: opened`. Every other action (`closed`, `edited`, `synchronize`, `reopened`, `ready_for_review`, `converted_to_draft`…) is answered `200` and stored nowhere. A draft is opened too, so it starts the trigger; GitHub sends `ready_for_review` when it leaves draft, which is ignored, so a pull request counts once. The event publishes seven keys, the ones the trigger declares, which later steps read as `{{ trigger.<key> }}`:

| Key | Type | Read from |
|---|---|---|
| `repository` | string | `repository.full_name` |
| `number` | number | `number` |
| `title` | string | `pull_request.title` |
| `author` | string | `pull_request.user.login` |
| `base_branch` | string | `pull_request.base.ref` |
| `url` | string | `pull_request.html_url`, the page of the pull request |
| `draft` | boolean | `pull_request.draft`; a workflow that must skip drafts tests it in its condition, `{{ trigger.draft }}` `equals` `false` |

A payload without `pull_request.html_url` is refused with `400`, like one without the other members, and so is one without a positive `repository.id`. The event also holds `repository.id` as its `resource` (not as a key): it is what an enabled workflow watches, below.

The worker turns each event into runs (`processWorker`, `back/cmd/worker/process.go`): it takes the event's `process-event` job, finds with `workflows.Store.Watching` the enabled workflows whose trigger has the event's type and that watch its `resource` ([below](#what-an-enabled-workflow-watches)), and records one `queued` run with its `run-workflow` job for each. The repository name typed in the trigger is never compared. GitHub sends nothing, and nothing is logged, when the App is not installed on the repository or lacks the *Pull requests* permission.

Observe it, from `back/`:

- `go test -v -run 'Fixture|EveryOtherAction|KeysOfItsTrigger' ./internal/connectors/internal/github/` reads `testdata/pull_request_opened.json`, the payload GitHub documents for an opened pull request: the seven keys with the values of the file, a draft with `draft` true, six other actions ignored, and the keys of the event equal to those of the trigger; `go test -v -run 'TestParseRefusesWhatItCannotRead/no_html_url' ./internal/connectors/internal/github/` refuses a payload without `html_url`.
- `go test -v -run 'Validate' ./internal/connectors/internal/github/` checks owners of 39 and names of 100 characters accepted, 40 and 101 refused; `go test -v -run OpenedPullRequest ./internal/connectors/` checks that the registry holds the trigger and that a workflow referencing `{{ trigger.url }}` is valid while `{{ trigger.body }}` is refused.
- With the stack running and `GITHUB_WEBHOOK_SECRET` set, from the root of the repository, deliver the fixture signed with your secret; it answers `200`, and the event holds the seven keys:

  ```bash
  secret=$(grep '^GITHUB_WEBHOOK_SECRET=' .env | cut -d= -f2-)
  fixture=back/internal/connectors/internal/github/testdata/pull_request_opened.json
  signature=$(openssl dgst -sha256 -hmac "$secret" < "$fixture" | awk '{print $NF}')
  curl -i -X POST http://localhost:8080/api/webhooks/github -H 'X-GitHub-Event: pull_request' \
    -H "X-Hub-Signature-256: sha256=$signature" --data-binary @"$fixture"
  docker compose exec db psql -U area -d area -Atc "select type, data from events;"
  # github.pull_request_opened|{"url": "https://github.com/Codertocat/Hello-World/pull/2", "draft": false, "title": "Update the README with new information.", "author": "Codertocat", "number": 2, "repository": "Codertocat/Hello-World", "base_branch": "master"}
  ```
- With the stack running, the worker takes the event's job after the answer. Create a workflow `github.pull_request_opened` (`repository` `Codertocat/Hello-World`) → `github.comment_pull_request` with `POST /api/workflows`. Enabling it needs a GitHub App and a connected account ([below](#what-an-enabled-workflow-watches)); without them, record what the check would, the installation and repository ids of the fixture: `docker compose exec db psql -U area -d area -c "update workflows set enabled = true where id = '<id>'; insert into workflow_watches (workflow_id, service, subscription, resource) values ('<id>', 'github', '1', '186853002')"`. Deliver the fixture as above. With no GitHub connection the owner's access cannot be checked again ([on each event](#on-each-event)): `GET /api/workflows/<id>/runs` answers `{"items":[],"total":0}`, `select kind, state, attempt from river_job` shows `process-event|retryable|2` a few seconds later, and `docker compose logs worker` shows `could not check the workflow's access, the job will run again … workflow blocked: github: connection.missing` and `event processed … watching=1 queued=0 failed=1`. Not yet tried on a real App: with an account connected that sees the repository, a pull request opened on it must list one run in `GET /api/workflows/<id>/runs`.
- `curl -s localhost:8080/api/about.json` lists the trigger under `github`, with `"kind": "action"`, `"detection": "webhook"`, the parameter `repository` and the seven keys.

## The trigger of a push on a branch

`github.push` (`back/internal/connectors/internal/github/push.go`) starts a workflow when someone pushes to a branch of a repository. One push is one run, whatever the number of commits it holds. It takes two parameters:

| Parameter | Required | Meaning |
|---|---|---|
| `repository` | yes | `owner/name`, as for the [pull request trigger](#the-trigger-of-an-opened-pull-request), with the same picker |
| `branch` | no | the exact name of the branch, up to 255 characters (`maxBranchRunes`); empty or missing means every branch |

The branch is compared exactly, as the event spells it: `Main` is not `main`, `release` is not `release/1.0`, and `release/*` is a branch named so, not a pattern. A name with `/` or a non-ASCII character matches as it is. A pattern is not offered in this version.

`Parse` turns a delivery into an event for the event `push`. Three pushes start nothing, and are answered `200`: one that deletes a branch (`deleted: true`), one of a tag (a `ref` that is not `refs/heads/...`), and, like for every event, one that no workflow watches. A push with no new commit, such as a branch created on an existing commit, does start the trigger: `commit_count` is 0 and `head_message` is the message of `head_commit`, empty when GitHub sends none. The event publishes seven keys, which later steps read as `{{ trigger.<key> }}`:

| Key | Type | Read from |
|---|---|---|
| `repository` | string | `repository.full_name` |
| `branch` | string | `ref` without `refs/heads/` |
| `pusher` | string | `pusher.name` |
| `commit_count` | number | the number of commits GitHub lists in `commits`; it caps that list, so `compare_url` is what shows the whole push |
| `head_message` | string | `head_commit.message`, cut at 1,000 characters (`maxMessageRunes`, **provisional**: the bound the Gmail texts have too, to revise with the first real use) and cleaned of U+0000 |
| `head_sha` | string | `after`, the commit the branch now points at |
| `compare_url` | string | `compare` |

A payload without `ref`, `before`, `after`, `compare`, `installation.id`, a positive `repository.id`, `repository.full_name` or `pusher.name` is refused with `400`.

GitHub gives a push no id, so the id of the occurrence is the repository id, the `ref`, `before` and `after`, for example `186853002:refs/heads/main:9049f12…@0d1a26e…`. A redelivery has the same body and so the same id: one event, one run. A push that moves the branch back to a commit it had before is another push, since it moves from another commit. An id of a pull request is a number, so the two never meet.

Observe it, from `back/`; each command passes on this branch:

- `go test -v -run 'TestParseReadsThePushOfTheFixture|TestThePushEventPublishesTheKeysOfItsTrigger' ./internal/connectors/internal/github/` reads `testdata/push.json`, the shape GitHub documents for a push (a reconstruction, not a delivery captured from a real App): the seven keys with the values of the file, and the keys of the event equal to those of the trigger.
- `go test -v -run 'TestParseIgnoresTheDeletionOfABranchAndATag|TestParseFiresOnAPushWithNoCommit' ./internal/connectors/internal/github/`: a deleted branch and a tag are ignored, a push with no commit fires with `commit_count` 0 and an empty `head_message`.
- `go test -v -run 'TestParseCutsAVeryLongCommitMessage|TestParseCleansU0000OfTheCommitMessage' ./internal/connectors/internal/github/`: a message of 999, 1,000 and 1,001 characters keeps 999, 1,000 and 1,000.
- `go test -v -run 'TestPushMatchesTheBranchExactly|TestPushValidate' ./internal/connectors/internal/github/`: an empty branch matches every branch, `Main`, `release` and `release/*` do not match `main` and `release/1.0`, and a branch of 255 characters is accepted where 256 is refused.
- `go test -v -run 'TestAPushIsIdentifiedByWhatTheSignedBodySays' ./internal/connectors/internal/github/`: the id does not change with `X-GitHub-Delivery`, and changes with the branch, the commit it moves from, the commit it moves to and the repository.
- `go test -v -run 'TestPushWatchesTheRepositoryTheUserSees' ./internal/connectors/internal/github/` and `TestOnlyTheRepositoryOfTheGitHubNodesHasAPicker` in `./cmd/api/internal/routes/about/`: the trigger watches and rechecks the repository like the other GitHub trigger, and the picker is offered on its `repository`.

Not yet tried: a push to a repository with a real App, and the permission *Contents: Read-only* it needs.

## What an enabled workflow watches

A GitHub App has one webhook for every installation, so nothing is subscribed per repository: enabling a workflow records the repository it watches instead, after checking with the user's token that the user may see it. An event starts a workflow only when its `repository.id` is the one recorded, never by the name typed in the trigger, so a user cannot receive the pull requests of another user's private repository by typing its name.

`PATCH /api/workflows/{id}` with `{"enabled": true}` calls `Watch` of the trigger (`back/internal/connectors/internal/github/watch.go`) with the user's token, then records the answer in [`workflow_watches`](persistence-model.md#workflow_watches) in the same transaction as `enabled`. `Watch` reads two listings, 100 items per page (`pageSize`) and at most 10 pages each (`maxPages`):

1. `GET /user/installations`: the installations of the App the user can reach, until one whose `account.login` is the owner of the repository, compared without regard to case.
2. `GET /user/installations/{installation_id}/repositories`: the repositories of that installation the user has explicit permission to access, until one whose `full_name` is the repository.

It returns the installation id and the repository id. Only the repository id is matched, so reinstalling the App, which changes the installation id, does not stop the workflows. A `PUT` on an enabled workflow checks its new trigger the same way and records it in the same request. Disabling deletes the record and needs no connection; deleting the workflow deletes it too.

| The check finds | Answer | Code |
|---|---|---|
| no working GitHub connection (missing or broken) | `409`, GitHub is not called | `connection.required` |
| no installation on the owner, a repository the user cannot see or that the installation was not given, or none among the first 1,000 | `422`, the same `detail` for each, so a private repository's existence is never revealed | `workflow.source_unreachable` |
| an error of GitHub (`401`, `403`, `5xx`, rate limit), a call over `HTTP_REQUEST_TIMEOUT` (15 s), or the whole check over 20 s (`watchBudget`) | `502`, logged | `service.unavailable` |

Limits:

- A user who loses access after enabling keeps the workflow enabled, but gets no run: see [on each event](#on-each-event) below.
- An account whose App gives access to more than 1,000 installations or 1,000 repositories of one installation cannot watch those past the 1,000th.
- The App permission the listings need: GitHub's [permissions page](https://docs.github.com/en/rest/authentication/permissions-required-for-github-apps) lists `GET /user/installations/{installation_id}/repositories` under *Metadata: read*, for user access tokens, which every GitHub App has; `GET /user/installations` is listed among the [endpoints available to a user access token](https://docs.github.com/en/rest/authentication/endpoints-available-for-github-app-user-access-tokens) with no permission. Not yet tried on a real App.

### On each event

Before an event starts a workflow, the worker checks again, with the owner's token, that the owner still sees the repository: `Recheck` (`watch.go`, the `node.Rechecker` of the trigger) reads `GET /user/installations/{installation_id}/repositories` for the installation the event came from, at most 10 pages of 100 (`maxPages`, `pageSize`), until the repository whose id is the event's. It compares ids, never names, so a renamed repository keeps its workflows, and it takes the event's installation, so a reinstalled App does too. It costs one call per 100 repositories of the installation before the one watched, 10 at most, per owner and event: an owner of several workflows on the repository is checked once.

| The check finds | The workflow |
|---|---|
| the repository | gets its run |
| not the repository among the first 1,000, an installation the user cannot reach or that is gone (`404`), or an event without a numeric installation id | is skipped, logged `workflow skipped: its user may no longer see what it watches`, with no run; it stays enabled |
| an error of GitHub (`401`, `403`, `429`, `5xx`), a call over `HTTP_REQUEST_TIMEOUT` (15 s), the check over 20 s (`recheckBudget`), or no working GitHub connection | gets no run yet: the job fails once the other workflows were tried, and River runs it again ([in the worker](workflow-model.md#in-the-worker)) |

Observe it, from `back/`, with a PostgreSQL reachable at `TEST_DATABASE_URL`:

- `go test -v -run 'TestWatch|TestLookups' ./internal/connectors/internal/github/` runs `Watch` against a fake GitHub that pages as GitHub documents and answers only the user's token: the repository found on the second page of the second installation, owner and name typed in another case (`TestWatchFindsTheRepositoryAmongThoseTheUserSees`); another user's private repository, an owner without the App, a repository not given to the installation answering the same text (`TestWatchAnswersTheSameWhenTheAppIsMissingOrTheRepositoryHidden`); the 100th, 101st and 1,000th repository found, the 1,001st repository and installation refused after 11 and 10 calls (`TestWatchReadsTenPagesOfEachListingAtMost`); GitHub's `401`, `403` rate limited, `429`, `502` and a timeout returned as errors, not refusals.
- `go test -v -run 'Enabling|Replacing|AnotherUserCannotEnable|WatchesNothing' ./cmd/api/internal/routes/workflows/` checks the route with a fake trigger: two workflows on one resource recorded and both kept, disabling with a broken connection answering `200` and deleting the record, deleting the workflow deleting it; `409` without or with a broken connection and the service never called, `422` with the step and field refused, `502` for a failing or a slow service, each leaving the workflow disabled with nothing recorded; another user's workflow answering `404` without calling the service; a `PUT` rebinding an enabled workflow, a refused `PUT` changing nothing.
- `go test -v -run 'TestRecheck|TestLookups' ./internal/connectors/internal/github/` runs `Recheck` against the same fake GitHub: a repository renamed since, found by its id in 1 call (`TestRecheckFindsARenamedRepositoryByItsID`); a repository no longer visible and an installation the user cannot reach refused (`TestRecheckRefusesARepositoryTheUserNoLongerSees`), and so is an installation id that is not a positive number, before any call; an installation without repositories refused after 1 call, none among exactly 100 after 2, the 100th and 101st found after 1 and 2 calls, the 1,000th found and the 1,001st refused after 10, none among exactly 1,000 refused after 10 (`TestRecheckReadsTenPagesAtMost`); GitHub's `401`, `403`, `403` rate limited, `429`, `502`, a timeout and an error of the token returned as errors, not refusals.
- `go test -v -run 'Watching|Enable|Disable|Rebinds|WrittenSince' ./internal/workflows/` checks the store: every enabled workflow of a resource found, including after a reinstall, and none of another resource, service or trigger type, nor a disabled one.
