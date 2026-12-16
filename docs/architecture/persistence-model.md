# Persistence model

The back end stores its data in one PostgreSQL database ([persistence choice](../technology/persistence.md)). Tables are created only by the migrations of `back/migrations/`, applied by the `migrate` service before the back end starts ([ADR 0004](../decisions/0004-apply-the-migrations-once-before-the-back-end-starts.md)). Each module owns its tables ([ADR 0001](../decisions/0001-run-the-back-end-as-a-modular-monolith.md)).

## `users`

Owned by `back/internal/users`. One row per local account, created by `POST /api/users` ([`openapi.yaml`](../../back/openapi.yaml)).

| Column | Type | Holds |
|---|---|---|
| `id` | `uuid` | primary key, drawn by `gen_random_uuid()` |
| `username` | `text` | 3 to 32 characters (`CHECK`), unique whatever its case (unique index on `lower(username)`) |
| `email` | `text` | 3 to 254 characters (`CHECK`), unique whatever its case (unique index on `lower(email)`) |
| `password_hash` | `text` | the argon2id hash of the password as a PHC string, never the password ([ADR 0007](../decisions/0007-store-passwords-as-argon2id-hashes.md)) |
| `confirmed_at` | `timestamptz` | `NULL` until the user confirms the account with the link of its email; a new account is unconfirmed |
| `created_at`, `updated_at` | `timestamptz` | filled by GORM when `Store.SignUp` inserts the row |

`Store.SignUp` removes the spaces around the username and the email, then checks the three fields before it inserts anything. A username is letters `A-Z` and `a-z`, digits and `_ . -`; an email is one bare address. The unique indexes, not a read before the insert, decide that a username or an email is taken, so two sign-ups racing for the same name cannot both pass: the second gets `ErrUsernameTaken` or `ErrEmailTaken`, which the API answers `409`.

### Observe it

- `docker compose exec db psql -U area -d area -c '\d users'` lists the seven columns and the two unique indexes `users_username_key` and `users_email_key`.
- After `curl -X POST localhost:8080/api/users -H 'Content-Type: application/json' -d '{"username":"tristan","email":"tristan@example.com","password":"correct horse"}'` (answer `201`), `docker compose exec db psql -U area -d area -c 'SELECT username, left(password_hash, 31), confirmed_at FROM users'` shows `tristan | $argon2id$v=19$m=19456,t=2,p=1$ |` with an empty `confirmed_at`.
- `TEST_DATABASE_URL=… go test -v ./internal/users/` (from `back/`): a new account is unconfirmed and stores only the hash (`TestSignUpStoresAnUnconfirmedAccountAndOnlyTheHash`); `BOB` after `bob`, and an email in another case, are refused (`TestSignUpRefusesATakenUsernameOrEmailWhateverItsCase`); an invalid field stores nothing (`TestSignUpRefusesAnInvalidFieldBeforeStoringAnything`).

## `account_confirmations`

Owned by `back/internal/users`. At most one row per unconfirmed account: the link of its confirmation email ([Confirmation emails](../../README.md#confirmation-emails)).

| Column | Type | Holds |
|---|---|---|
| `user_id` | `uuid` | primary key, a foreign key to [`users`](#users); deleting a user deletes its row (`ON DELETE CASCADE`) |
| `requested_at` | `timestamptz` | when the last email was queued; a request less than `users.confirmationSpacing` (60 s) later queues nothing |
| `token_hash` | `bytea` | the SHA-256 of the token of the newest link, unique; the token itself is only in the email |
| `expires_at` | `timestamptz` | the database's `now()` plus `users.ConfirmationLifetime` (15 minutes) when the worker drew the token |

The row is written with `requested_at` alone when the email is queued, in the transaction of the sign-up or of `POST /api/confirmation-emails`; `token_hash` and `expires_at` follow when the worker draws the token, and a `CHECK` keeps them both set or both empty. Each new token overwrites the hash, so only the newest link works. Confirming deletes the row and sets `users.confirmed_at` in one statement, so a token works once even when two requests carry it at the same moment. Both the expiry and its check use the database's clock.

### Observe it

- `docker compose exec db psql -U area -d area -c '\d account_confirmations'` lists the four columns, the unique constraint `account_confirmations_token_hash_key` and the `CHECK`.
- After the sign-up of [Running the stack](../../README.md#running-the-stack), `docker compose exec db psql -U area -d area -c 'SELECT length(token_hash), expires_at - now() FROM account_confirmations'` shows `32` and about 15 minutes; after the `204` of the confirmation, the table is empty.
- `TEST_DATABASE_URL=… go test -v -run 'TestALinkConfirmsTheAccountOnceAndStoresOnlyTheHashOfItsToken|TestTwoConfirmationsWithTheSameTokenAtOnceConfirmOnce' ./internal/users/` (from `back/`): `PASS` for each.

## `sessions`

Owned by `back/internal/users`. One row per open session, created by `POST /api/sessions` and deleted by `DELETE /api/sessions/current` ([`openapi.yaml`](../../back/openapi.yaml)). Why the sessions live here and not in a signed token: [ADR 0008](../decisions/0008-keep-sessions-in-the-database-behind-an-httponly-cookie.md).

| Column | Type | Holds |
|---|---|---|
| `token_hash` | `bytea` | primary key, the SHA-256 of the session token; the token itself is only in the client's `area_session` cookie |
| `user_id` | `uuid` | the user, a foreign key to [`users`](#users); deleting a user deletes their sessions (`ON DELETE CASCADE`) |
| `created_at` | `timestamptz` | when the user logged in |
| `expires_at` | `timestamptz` | `created_at` plus `users.SessionLifetime` (7 days), whatever the activity |

`Store.Authenticate` reads the user of a token whose session has not expired, so an expired session is refused even before it is deleted. Each login deletes every expired session (index on `expires_at`), so the table holds about the live sessions without a job of its own. An index on `user_id` serves the cascade.

### Observe it

- `docker compose exec db psql -U area -d area -c '\d sessions'` lists the four columns, the foreign key and the two indexes.
- After a login (README), `docker compose exec db psql -U area -d area -c "SELECT encode(token_hash, 'hex'), expires_at - created_at FROM sessions"` shows 64 hexadecimal characters and `7 days`, while the cookie holds a 26-character token.
- `TEST_DATABASE_URL=… go test -v -run 'LogIn|Authenticate|DeletingAUser' ./internal/users/` (from `back/`): only the hash is stored (`TestLogInOpensASessionOfSevenDaysStoringOnlyTheTokenHash`); an unknown, expired or ended session is refused (`TestAuthenticateRefusesAnUnknownAnExpiredOrAnEndedSession`); a login deletes only the expired sessions (`TestLogInRemovesTheExpiredSessionsOnly`); deleting a user ends their sessions (`TestDeletingAUserEndsItsSessions`).

## `connections`

Owned by `back/internal/connections`. One row per user and service, holding the OAuth2 tokens the product acts for the user with. A row is inserted when the user [connects the service](connecting-a-service.md).

| Column | Type | Holds |
|---|---|---|
| `user_id` | `uuid` | the user, a foreign key to [`users`](#users); deleting a user deletes their connections (`ON DELETE CASCADE`) |
| `service` | `text` | the service id, e.g. `github`; the primary key is `(user_id, service)`, so a user has one connection per service |
| `access_token` | `text` | the token, encrypted ([below](#how-the-tokens-are-encrypted)) |
| `refresh_token` | `text` | encrypted too; `NULL` when the provider issued none |
| `webhook` | `text` | the webhook the provider created with the consent, as JSON, encrypted too; `NULL` for a service that creates none. Discord's `webhook.incoming` is the only one ([connecting a service](connecting-a-service.md#discord-a-webhook-in-one-channel)) |
| `expires_at` | `timestamptz` | when the access token expires, `NULL` when it does not |
| `scopes` | `text` | what the user granted |
| `broken_reason` | `text` | `NULL` while the connection works, otherwise a code clients translate |
| `created_at`, `updated_at` | `timestamptz` | filled by GORM when a row is inserted; `updated_at` again when it is refreshed or breaks |

The tokens and the webhook never leave the back end: `Connection` leaves them out of its JSON, and `Store.List` does not read them.

### How the tokens are encrypted

`connections.Cipher` encrypts both tokens and the webhook with AES-256-GCM and a random nonce, under `TOKEN_ENCRYPTION_KEY`, so a copy of the database without that key gives no access to anyone's account ([ADR 0010](../decisions/0010-encrypt-the-tokens-of-the-connected-services.md)). The user, the service and the column are authenticated with each token, so one copied to the row of another user is refused. `api` and `worker` refuse to start without a valid key.

With another key, a token cannot be read: the run fails with an error that names `TOKEN_ENCRYPTION_KEY`, the connection is not marked as broken, and everything works again once the right key is back. Disconnecting still deletes the row, but logs that the token was not revoked.

### Life of a connection

A connector never reads a token here: `node.Input.Token` asks `connections.Tokens.Token` (`back/internal/connections/tokens.go`) for a valid one. The webhook of a connection, if the provider created one, reaches a node the same way as `node.Input.Webhook`, served by `connections.Store.Webhook`: it reads the stored webhook and refreshes nothing, so it works whatever the state of the access token. Only a missing or broken connection refuses it.

| State | How a connection gets there | What a run gets |
|---|---|---|
| obtained | the user [connects the service](connecting-a-service.md) | the stored access token |
| expired | `expires_at` is less than `expiryMargin` (1 minute) away | a refreshed token |
| refreshed | the provider answered a new access token; it is saved, with its expiry and the new refresh token if the provider rotated it | the new access token |
| broken | `broken_reason` holds one of the codes below | fails with `connections.ErrBlocked`, before its first node if the connection was already broken; the provider is not asked again |
| revoked | the user disconnects the service: the row is deleted, then the token is revoked at the provider | fails with `connections.ErrBlocked` |

| `broken_reason` | Cause |
|---|---|
| `connection.refresh_refused` | the provider answered a refresh with the error `invalid_grant` or, for GitHub, `bad_refresh_token`: the user revoked the access, or the refresh token expired |
| `connection.expired` | the access token expired and the provider issued no refresh token; until that moment the token is used |
| `connection.token_refused` | the provider answered `401` to an access token that had not expired, in a call a user waits for (the builder listing the repositories of GitHub): the user revoked it; only a connection that still holds that token is marked |
| `connection.scopes_reduced` | the provider answered a refresh with fewer scopes than `scopes` held; the new tokens are kept, so that disconnecting revokes them |

Any other failure of a refresh breaks nothing: a provider that is unavailable, answers with another error or takes more than `HTTP_REQUEST_TIMEOUT` (15 s) to answer, or a service whose client id and secret are not set. The run fails and the next call tries again.

- **Two refreshes at once:** a refresh locks the row (`SELECT … FOR UPDATE`), so the second one waits, at most 10 s (`lockWait`), then reads the token the first one saved. A provider that rotates refresh tokens would refuse the second.
- **Disconnecting during a refresh:** the deletion waits for the lock, then deletes and revokes the new tokens. A refresh only ever runs an `UPDATE`, so it cannot bring the connection back.
- **The caller gives up during a refresh:** the new tokens are saved all the same, since the old refresh token may already be dead. A back end killed between the provider's answer and the save loses them: the next refresh is refused and the user must connect the service again.
- **A connection whose provider gives no expiry** is never refreshed. A user who revokes it at the provider is not noticed here.

`Store.Delete` deletes a connection and returns it in one statement, so of two simultaneous calls only one gets the token. `DELETE /api/connections/{service}` calls it, then revokes the token at the provider for at most `revokeTimeout` (5 s); a failure is logged, without the token, and the user is disconnected all the same. GitHub, Google and Discord are the providers it can revoke at (`connectors.Revokers`); Discord's deletes the webhook and revokes the tokens. Connecting a service again goes through `Store.Save`, which replaces the tokens and the webhook, clears `broken_reason` and returns the connection it replaced, so that a provider that can ([`connections.Discarder`](connecting-a-service.md)) frees what the old one left.

### Observe it

- `docker compose up -d --build --wait`, then `docker compose exec db psql -U area -d area -c '\d connections'` lists the ten columns, the primary key and the foreign key.
- `TEST_DATABASE_URL=… go test -v ./internal/connections/` (from `back/`): a user lists only their own connections (`TestListReturnsTheConnectionsOfItsUserSortedByService`), a delete returns the connection once (`TestDeleteReturnsTheConnectionItDeletedThenNothing`, `TestSimultaneousDeletesReturnTheConnectionOnce`) and never another user's (`TestDeleteLeavesTheConnectionOfAnotherUser`), and no token is encoded (`TestAConnectionIsEncodedWithoutItsTokens`).
- The same command shows the refresh: an expired token is refreshed and saved (`TestTokenOfAnExpiredConnectionIsRefreshedAndSaved`), eight simultaneous refreshes ask the provider once (`TestSimultaneousRefreshesAskTheProviderOnce`), each cause breaks the connection (`TestAConnectionThatCannotBeRefreshedIsMarkedBroken`), a temporary failure does not and shows no token (`TestATemporaryFailureBreaksNothingAndShowsNoToken`), a deletion wins over a refresh (`TestAConnectionDeletedDuringItsRefreshStaysDeleted`), the caller may give up (`TestARefreshIsSavedEvenWhenItsCallerGivesUp`), and a failed save logs no token (`TestAFailedSaveLogsNoToken`). It shows the encryption too: the table holds no token in clear (`TestTheTableHoldsNoTokenInClear`), and a token opens only in its place and with its key (`TestATokenOpensOnlyInItsPlaceAndWithItsKey`).
- `TEST_DATABASE_URL=… go test -v -run TestAReactionGetsARefreshedToken ./internal/engine/`: a reaction runs with a refreshed token, then fails with the reason once the user revoked the access.
- `TEST_DATABASE_URL=… go test -v ./cmd/api/internal/routes/connections/`: a disconnection revokes the token once (`TestDisconnectRevokesAndDeletesOnce`), and one whose revocation fails deletes the row and logs the failure (`TestARevocationThatFailsIsLoggedAndDisconnectsAnyway`).

## `authorizations`

Owned by `back/internal/connections`. One row per user and service the user is [connecting](connecting-a-service.md), from `POST /api/connections` until the provider sends them back. Starting again replaces the row; one that is never finished stays, unusable, until the user starts again.

| Column | Type | Holds |
|---|---|---|
| `user_id`, `service` | `uuid`, `text` | the primary key; `user_id` is a foreign key to [`users`](#users) (`ON DELETE CASCADE`) |
| `state_hash` | `bytea` | the SHA-256 of the `state` sent to the provider, which is not stored |
| `verifier` | `text` | the PKCE secret of the exchange, useless without the code of the provider |
| `expires_at` | `timestamptz` | 10 minutes after the start (`authorizationLifetime`) |

Observe it: `docker compose exec db psql -U area -d area -c '\d authorizations'` lists the five columns and the primary key.

## `workflows`

Owned by `back/internal/workflows`. One row per workflow, its shape in one JSON column, as n8n keeps a workflow ([n8n database structure](https://docs.n8n.io/hosting/databases/structure)).

| Column | Type | Holds |
|---|---|---|
| `id` | `uuid` | primary key, drawn by `gen_random_uuid()` |
| `user_id` | `uuid` | the owner, a foreign key to [`users`](#users); deleting a user deletes their workflows (`ON DELETE CASCADE`) |
| `name` | `text` | 1 to 100 characters, refused by the table otherwise (`CHECK`) |
| `enabled` | `boolean` | `false` for a new workflow, until its user enables it |
| `definition` | `jsonb` | the shape of the workflow, below |
| `created_at`, `updated_at` | `timestamptz` | filled by GORM from the back end's clock when `Store.Create` inserts the row; `now()` is only the default of a row inserted without them |

An index on `user_id` serves "the workflows of a user". Every operation of `workflows.Store` names the owner in its SQL, never only the id: `Get`, `Replace`, `Enable` and `Disable` answer `ErrNotFound` for another user's workflow as for a missing one, `Delete` deletes nothing and succeeds, and `List` returns the owner's workflows only, oldest first (`created_at`, then `id`), with how many the owner has in all.

### The definition

A trigger, the reactions that follow it, then at most one condition whose two branches end the workflow. The shape alone rules out a chain that forks, a second condition field and branches that merge; the other rules, such as which kind of node each step may hold, are checked by `workflows.Validate` ([workflow model](workflow-model.md)). Each step has an `id`, which later steps reference as `{{ <id>.<key> }}`, the `type` of a registered node, and its `params`. The MVP workflow:

```json
{
  "trigger": {"id": "trigger", "type": "github.pull_request_opened", "params": {"repository": "EwanCz/Area"}},
  "reactions": [],
  "condition": {
    "id": "node_1", "type": "core.condition", "params": {"left": "{{ trigger.base_branch }}", "operator": "equals", "right": "main"},
    "then": [
      {"id": "node_2", "type": "gmail.send_email", "params": {"to": "me@example.com", "subject": "{{ trigger.title }}"}},
      {"id": "node_3", "type": "github.comment_pull_request", "params": {"repository": "{{ trigger.repository }}", "number": "{{ trigger.number }}", "text": "Thanks @{{ trigger.author }}"}}
    ],
    "else": []
  }
}
```

`core.condition`, `github.pull_request_opened`, `github.comment_pull_request`, `gmail.send_email`, `gmail.email_received` and `discord.post_message` are registered. The references between steps are checked by `workflows.Validate` ([workflow model](workflow-model.md#references-between-steps)).

### Observe it

- `docker compose up -d --build --wait`, then `docker compose exec db psql -U area -d area -c '\d workflows'` lists the seven columns above.
- `TEST_DATABASE_URL=… go test -v ./internal/workflows/` (from `back/`): a workflow with a trigger, five reactions and a condition with two branches is read back unchanged (`TestCreateThenGetReturnsTheSameWorkflow`), another user's workflow is not found (`TestGetAnswersNotFoundForAnotherUserAsForNothing`), names of 0 and 101 characters are refused while 1 and 100 are accepted (`TestNameIsOneToOneHundredCharacters`), and a workflow whose user does not exist is refused (`TestCreateRefusesAWorkflowOfAUserWhoDoesNotExist`). `List` pages the owner's workflows and no one else's, from a user without workflow to an offset past the last one (`TestListPagesTheWorkflowsOfItsUserOldestFirst`); `Replace`, `Enable`, `Disable` and `Delete` change nothing of another user's workflow (`TestReplaceChangesOnlyTheWorkflowOfItsUser`, `TestEnableAndDisableChangeOnlyTheWorkflowOfItsUser`, `TestDeleteRemovesOnlyTheWorkflowOfItsUser`).

## `workflow_watches`

Owned by `back/internal/workflows`. One row per enabled workflow whose trigger watches something its user must be allowed to see: for `github.pull_request_opened`, a repository ([GitHub webhooks](github-webhooks.md#what-an-enabled-workflow-watches)). The columns hold what the connector of the trigger's service answered, as text, so the table and its store name no service.

| Column | Type | Holds |
|---|---|---|
| `workflow_id` | `uuid` | primary key and foreign key to [`workflows`](#workflows); deleting the workflow deletes the row (`ON DELETE CASCADE`) |
| `service` | `text` | the service of the trigger, e.g. `github` |
| `subscription` | `text` | where the service reports from, as `events.subscription` holds it; for GitHub, the App installation id. Recorded, never matched |
| `resource` | `text` | what the workflow watches, as `events.resource` holds it; for GitHub, the repository id |
| `created_at` | `timestamptz` | set by the database at insert |

`Enable` writes the row with `enabled`, and `Disable` deletes it with `enabled`, each in one transaction that locks the workflow; a `Replace` of an enabled workflow writes the new row with the new definition. The check that produced the row calls the service before that transaction, so `Enable` and `Replace` take the workflow as the check read it and answer `ErrChanged`, writing nothing, when its `updated_at` changed since; the route then checks once more. `Watching(service, resource, triggerType)` returns the enabled workflows of every user that watch `resource`, oldest first, for the `process-event` job; an index on `(service, resource)` serves it.

### Observe it

- `docker compose exec db psql -U area -d area -c '\d workflow_watches'` lists the five columns above and the indexes `workflow_watches_resource_idx` and `workflow_watches_subscription_idx` (the latter serves the polls, which look a key up by service and subscription).
- `TEST_DATABASE_URL=… go test -v -run 'Watching|Enable|Disable|Rebinds|DeletingAnEnabled|WrittenSince' ./internal/workflows/` (from `back/`): `Enable` then `Disable` adds then removes the row (`TestEnableRecordsWhatTheWorkflowWatchesAndDisableRemovesIt`); two users' workflows on one resource, and one recorded under another installation, are all found, while another resource, service or trigger type and a disabled workflow with a stale row are not (`TestWatchingFindsEveryWorkflowOfTheResourceAndNoOther`); `Enable` and `Replace` of a workflow written since it was read answer `ErrChanged` and write nothing (`TestAWriteAfterACheckRefusesAWorkflowWrittenSince`); a `Replace` rebinds an enabled workflow (`TestReplaceRebindsAnEnabledWorkflow`); deleting the workflow deletes the row (`TestDeletingAnEnabledWorkflowDeletesWhatItWatches`).

## `poll_cursors`

Owned by `back/internal/polls`. One row per key that an enabled workflow watches by polling, the `(service, subscription)` that [`workflow_watches`](#workflow_watches) records (for `gmail.email_received`, the Gmail account and the search: [Gmail, what an enabled workflow watches](gmail-email-received.md#what-an-enabled-workflow-watches)). The row says from when the poll of that key reads ([polling](polling.md), [decision 0011](../decisions/0011-poll-with-a-scheduler-process-and-a-date-cursor.md)).

| Column | Type | Holds |
|---|---|---|
| `service` | `text` | the service of the trigger; with `subscription`, the primary key |
| `subscription` | `text` | the key of the poll, as `workflow_watches` records it |
| `since` | `timestamptz` | the date the next poll reads from; it only moves forward |

Enabling a workflow whose trigger is polled creates the row at that moment (`now()`), unless another workflow already watches the key, so nothing older than the enabling starts it. Disabling a workflow, deleting it or changing what it watches deletes the row of the key it stopped watching when no other workflow watches it, in the same transaction. `polls.Track` and `polls.Release` do both, under an advisory lock of the key, so an enabling and a disabling at the same time never leave a watched key without a cursor. A poll moves `since` in the transaction that stores the events it found, never before.

### Observe it

- `TEST_DATABASE_URL=… go test -count=1 -v -run 'Cursor|NotPolled' ./internal/workflows/` (from `back/`): the row exists while a workflow watches the key and goes with the last one (`TestTheCursorOfAPolledKeyLivesAsLongAsAWorkflowWatchesIt`), follows a changed watch (`TestChangingWhatAPolledWorkflowWatchesMovesItsCursor`), and a webhook trigger creates none (`TestAWatchThatIsNotPolledCreatesNoCursor`).
- `go test -count=1 -v ./internal/polls/`: `since` never goes back (`TestAdvanceMovesACursorForwardOnly`); `Release` deletes the row of its key only, and only when nothing watches it (`TestReleaseDeletesOnlyTheCursorOfItsKeyAndOnlyWhenNothingWatchesIt`).
- `go test -count=1 -v -run TestDeleting ./internal/workflows/`: deleting an enabled workflow keeps the row while another one watches the key and deletes it with the last one (`TestDeletingAnEnabledPolledWorkflowKeepsTheCursorUntilTheLastOneIsGone`).

## `events`

Owned by `back/internal/events`. One row per occurrence a service reported.

| Column | Type | Holds |
|---|---|---|
| `id` | `uuid` | primary key, drawn by `gen_random_uuid()` |
| `service` | `text` | the service id, e.g. `github` |
| `subscription` | `text` | where the service reports from; for GitHub, the id of the App installation, read in the signed body |
| `resource` | `text` | what inside the subscription the occurrence concerns, compared with [`workflow_watches`](#workflow_watches); for GitHub, `repository.id`, read in the signed body; `''` for the events stored before the column existed. Not part of the identity of the occurrence |
| `provider_id` | `text` | the id the service gives the occurrence; for GitHub, `pull_request.id`, read in the signed body |
| `type` | `text` | the type of the trigger it fires |
| `data` | `jsonb` | the values of the trigger's keys only, never the whole payload; for a pull request: `repository`, `number`, `title`, `author`, `base_branch`, `url`, `draft` |
| `received_at` | `timestamptz` | set by the database at insert; indexed (`events_received_at_idx`), since the purge deletes by this column |

`(service, subscription, provider_id)` is unique, so an occurrence received twice keeps one row and one job. The row and its `process-event` job are written in one transaction. An event belongs to no user. The worker deletes an event once it was received more than `EVENT_RETENTION` ago (720 h, 30 days, **provisional**; see [Retention of events](workflow-model.md#retention-of-events)). The runs it started stay, with `runs.event_id` set to null, so the history stays readable.

### Observe it

- `docker compose up -d --build --wait`, then `docker compose exec db psql -U area -d area -c '\d events'` lists the eight columns above and the unique constraint.
- `TEST_DATABASE_URL=… go test -v ./internal/events/` (from `back/`): `TestSaveStoresTheEventAndQueuesItsJob`, `TestSaveIgnoresTheSameOccurrence`, `TestSaveCreatesOneEventForConcurrentDeliveries` and `TestSaveKeepsNoEventWhenItsJobCannotBeQueued` pass, and so do the purge tests, `TestDeleteBefore…` (the cutoff, the empty table, a backlog of one batch and of one batch plus one).

## `runs`

Owned by `back/internal/runs`. One row per run of a workflow, from the moment its trigger fired to its end. The worker creates them: `runs.Store.Create` from the `process-event` job of an event, then executes each with `Start`, `RecordStep` and `Finish` from the `run-workflow` job ([in the worker](workflow-model.md#in-the-worker)).

| Column | Type | Holds |
|---|---|---|
| `id` | `uuid` | primary key, drawn by `gen_random_uuid()` |
| `workflow_id` | `uuid` | the workflow, a foreign key to [`workflows`](#workflows); deleting a workflow deletes its runs (`ON DELETE CASCADE`) |
| `user_id` | `uuid` | the owner of the workflow, a foreign key to [`users`](#users) (`ON DELETE CASCADE`) |
| `event_id` | `uuid` | the event that started the run, a foreign key to [`events`](#events); `NULL` once that event is deleted (`ON DELETE SET NULL`) |
| `trigger_data` | `jsonb` | the values the trigger published, copied from the event, so the history stays readable once the event is gone |
| `status` | `text` | `queued`, `running`, `succeeded` or `failed` (`CHECK`); `Create` writes `queued` |
| `error` | `text` | why a failed run failed; `NULL` otherwise |
| `created_at` | `timestamptz` | set by the database at insert |
| `started_at` | `timestamptz` | when the worker took the run; `NULL` while it is `queued`, and for a run that ended without starting |
| `finished_at` | `timestamptz` | when the run ended; `NULL` until it is `succeeded` or `failed` |

`(event_id, workflow_id)` is unique, so an event starts each workflow once however many times its `process-event` job runs ([ADR 0003](../decisions/0003-store-each-event-once-and-run-each-reaction-once.md)); two runs without an event never collide, since PostgreSQL never finds two `NULL` equal. `Create` writes the row and its `run-workflow` job in one transaction, and the job holds `{"run_id": …}` only: the worker will read the rest from this table, so no trigger data travels through the queue. `Get` and `List` name the owner in their SQL, an index on `(workflow_id, created_at DESC, id DESC)` serves the history, newest first, and an index on `user_id` serves the cascade from `users`. Clients read the runs with `GET /api/workflows/{id}/runs` and `GET /api/runs/{id}`, each with its steps from [`run_steps`](#run_steps), and every workflow route shows the newest run of the workflow as `lastRun` ([`openapi.yaml`](../../back/openapi.yaml)). `Latest` reads it for a whole page of workflows in one query.

The worker calls, in this order:

- `Start` moves a `queued` run to `running`, sets `started_at`, and returns the run. A run already `running` is returned as it is, its first `started_at` kept, so the job of a worker that stopped halfway can run it again. A run that ended is left unchanged and `Start` answers `runs.ErrEnded`, so the worker cannot execute it again.
- `RecordedSteps` reads the steps an earlier attempt recorded, and `RecordStep` writes each step as soon as it ends ([`run_steps`](#run_steps)).
- `Finish` writes the status and the error of the run, and any step not recorded yet, in one transaction. It changes only a run that is `queued` or `running`, and writes no step otherwise, so a job that runs twice cannot rewrite what the first end recorded.

### Observe it

- `TEST_DATABASE_URL=… go test -v ./internal/runs/` (from `back/`): a run is recorded `queued` with one `run-workflow` job holding its id alone, still `available` and never attempted (`TestCreateRecordsAQueuedRunAndQueuesItsJobWithoutExecutingIt`); the same event starts a workflow once (`TestCreateStartsAWorkflowOncePerEvent`) and every workflow it matches once each (`TestCreateStartsEveryWorkflowOfAnEvent`); when the job cannot be queued no run is kept, and when the run cannot be written no job is (`TestCreateWritesNeitherTheRunNorTheJobAlone`); a run keeps its trigger data after its event is deleted and goes with its workflow (`TestARunOutlivesItsEventButNotItsWorkflow`); `List` pages from 0 runs to an offset past the last one, newest first (`TestListPagesTheRunsNewestFirst`), and shows nothing of another user (`TestListShowsNoRunOfAnotherUser`, `TestGetOnlyFindsTheRunsOfItsUser`).
- `TEST_DATABASE_URL=… go test -v -run 'Start|Latest' ./internal/runs/`: `Start` marks a queued run `running` once and keeps its first start time when called again (`TestStartMarksAQueuedRunRunningOnce`), leaves a run that ended as it is and answers `ErrEnded` (`TestStartLeavesAnEndedRunAsItIs`), and answers `ErrNotFound` for an unknown run (`TestStartAndFinishOfAnUnknownRun`); `Latest` gives the newest run of each workflow, the greater id first when two runs share their creation time, and nothing for a workflow that never ran nor for another user's (`TestLatestGivesTheNewestRunOfEachWorkflow`).
- `docker compose exec db psql -U area -d area -c '\d runs'` lists the ten columns, the three foreign keys, and four indexes: `runs_pkey`, `runs_event_id_workflow_id_key`, `runs_user_id_idx` and `runs_workflow_id_created_at_idx`.
- `TEST_DATABASE_URL=… go test -v ./cmd/api/internal/routes/runs/`: another user's run answers `404` `run.not_found` and the runs of their workflow `404` `workflow.not_found` (`TestAnotherUserSeesNeitherTheRunNorTheRunsOfTheWorkflow`); a workflow that never ran answers `{"items":[],"total":0}` (`TestListWorkflowRunsOfAWorkflowThatNeverRanIsEmpty`); a run that succeeded and one that failed at their second node show their steps, `startedAt` and `finishedAt` on both routes (`TestAnEndedRunShowsTheStepsItExecuted`).
- `TEST_DATABASE_URL=… go test -v -run TestEveryRouteShowsTheNewestRunOfAWorkflow ./cmd/api/internal/routes/workflows/`: the list, `GET`, `PUT` and `PATCH` of a workflow show its newest run as `lastRun`, first `queued` then `failed`, and a workflow that never ran has no `lastRun`.

## `run_steps`

Owned by `back/internal/runs`. One row per step a run executed: the trigger, then each node that ran, the failing one included. A node that never ran has no row: the nodes after a failing one, and those of the branch the condition did not take. Each row is written as soon as its step ends, so a running run shows the steps it finished.

| Column | Type | Holds |
|---|---|---|
| `run_id` | `uuid` | the run, a foreign key to [`runs`](#runs) (`ON DELETE CASCADE`) |
| `step_id` | `text` | the id of the step in the definition of the workflow (`node_1`) |
| `position` | `integer` | the order the run executed its steps in, from 0, the trigger (`CHECK >= 0`) |
| `type` | `text` | the node type, `<service>.<name>` |
| `status` | `text` | `succeeded` or `failed` (`CHECK`) |
| `params` | `jsonb` | the parameters the node received; `NULL` for the trigger |
| `keys` | `jsonb` | the values the step published; `NULL` for a failed step |
| `error` | `text` | why a failed step failed; `NULL` otherwise |

`(run_id, step_id)` is the primary key, so a step is unique on (run, node) as [ADR 0003](../decisions/0003-store-each-event-once-and-run-each-reaction-once.md) requires, and `(run_id, position)` is unique. `RecordStep` commits one row, in a transaction of its own, as soon as the step ended and before the next one runs; `Finish` adds the rows not recorded yet. Both write with `ON CONFLICT DO NOTHING`, so a step already recorded keeps its row. A job that runs again reads the rows with `RecordedSteps`, and the engine skips them ([in the worker](workflow-model.md#in-the-worker)).

No token is stored: a node gets its token through a function, never in its parameters. What a node published or answered can come from a third party, so `RecordStep` and `Finish` replace the character U+0000, which PostgreSQL refuses, by U+FFFD (`node.WithoutNUL`) in the steps and the errors. A value JSON cannot hold (a `NaN`) never reaches `Finish`: the engine fails the node that publishes it ([running a workflow](workflow-model.md#running-a-workflow)).

### Observe it

- `TEST_DATABASE_URL=… go test -v -run Finish ./internal/runs/` (from `back/`): a run that succeeded, one that failed at its second node, one refused before any node (its trigger alone), and one that failed without a step are recorded with their status, error and steps in order (`TestFinishRecordsTheStepsOfTheRun`, which also feeds U+0000); a second `Finish` changes nothing and writes no step (`TestFinishKeepsWhatTheFirstEndRecorded`); a step recorded before keeps its row (`TestFinishKeepsAStepAlreadyRecorded`).
- `TEST_DATABASE_URL=… go test -v -run TestRecordStep ./internal/runs/`: a run without a step reads none; three steps recorded one by one come back in order, a second record of a step keeps the first, a failed step comes back with its error (U+0000 replaced), the run's history shows them while it is not finished, and `Finish` then adds no row (`TestRecordStepCommitsEachStepAndRecordedStepsGivesThemBack`).
- `docker compose exec db psql -U area -d area -c '\d run_steps'` lists the eight columns, the primary key `run_steps_pkey` on `(run_id, step_id)`, the unique `run_steps_run_id_position_key`, and the foreign key to `runs`.
