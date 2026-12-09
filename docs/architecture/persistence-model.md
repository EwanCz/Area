# Persistence model

The back end stores its data in one PostgreSQL database ([persistence choice](../technology/persistence.md)). Tables are created only by the migrations of `back/migrations/`, applied by the `migrate` service before the back end starts ([ADR 0004](../decisions/0004-apply-the-migrations-once-before-the-back-end-starts.md)). Each module owns its tables ([ADR 0001](../decisions/0001-run-the-back-end-as-a-modular-monolith.md)).

## `workflows`

Owned by `back/internal/workflows`. One row per workflow, its shape in one JSON column, as n8n keeps a workflow ([n8n database structure](https://docs.n8n.io/hosting/databases/structure)).

| Column | Type | Holds |
|---|---|---|
| `id` | `uuid` | primary key, drawn by `gen_random_uuid()` |
| `user_id` | `uuid` | the owner; **not yet a foreign key**: the migration that creates the users table must add it |
| `name` | `text` | 1 to 100 characters, refused by the table otherwise (`CHECK`) |
| `enabled` | `boolean` | `false` for a new workflow, until its user enables it |
| `definition` | `jsonb` | the shape of the workflow, below |
| `created_at`, `updated_at` | `timestamptz` | filled by GORM from the back end's clock when `Store.Create` inserts the row; `now()` is only the default of a row inserted without them |

An index on `user_id` serves "the workflows of a user". `Store.Get` reads a workflow by its id **and** its owner, so another user's workflow answers `ErrNotFound` like a missing one.

### The definition

A trigger, the reactions that follow it, then at most one condition whose two branches end the workflow. The shape alone rules out a chain that forks, a second condition field and branches that merge; the other rules, such as which kind of node each step may hold, are checked by `workflows.Validate` ([workflow model](workflow-model.md)). Each step has an `id`, which later steps reference as `{{ <id>.<key> }}`, the `type` of a registered node, and its `params`. The MVP workflow:

```json
{
  "trigger": {"id": "trigger", "type": "github.pull_request_opened", "params": {"repository": "EwanCz/Area"}},
  "reactions": [],
  "condition": {
    "id": "node_1", "type": "core.equals", "params": {"left": "{{ trigger.base_branch }}", "right": "main"},
    "then": [
      {"id": "node_2", "type": "gmail.send_email", "params": {"to": "me@example.com", "subject": "{{ trigger.title }}"}},
      {"id": "node_3", "type": "github.comment", "params": {"number": "{{ trigger.number }}", "text": "Thanks {{ trigger.author }}"}}
    ],
    "else": []
  }
}
```

The node types in this example are planned, not yet registered. The references between steps are checked by `workflows.Validate` ([workflow model](workflow-model.md#references-between-steps)).

### Observe it

- `docker compose up -d --build --wait`, then `docker compose exec db psql -U area -d area -c '\d workflows'` lists the seven columns above.
- `TEST_DATABASE_URL=… go test -v ./internal/workflows/` (from `back/`): a workflow with a trigger, five reactions and a condition with two branches is read back unchanged (`TestCreateThenGetReturnsTheSameWorkflow`), another user's workflow is not found (`TestGetAnswersNotFoundForAnotherUserAsForNothing`), and names of 0 and 101 characters are refused while 1 and 100 are accepted (`TestNameIsOneToOneHundredCharacters`).

## `events`

Owned by `back/internal/events`. One row per occurrence a service reported.

| Column | Type | Holds |
|---|---|---|
| `id` | `uuid` | primary key, drawn by `gen_random_uuid()` |
| `service` | `text` | the service id, e.g. `github` |
| `subscription` | `text` | where the service reports from; for GitHub, the id of the App installation, read in the signed body |
| `provider_id` | `text` | the id the service gives the occurrence; for GitHub, `pull_request.id`, read in the signed body |
| `type` | `text` | the type of the trigger it fires |
| `data` | `jsonb` | the values of the trigger's keys only, never the whole payload; for a pull request: `repository`, `number`, `title`, `author`, `base_branch` |
| `received_at` | `timestamptz` | set by the database at insert |

`(service, subscription, provider_id)` is unique, so an occurrence received twice keeps one row and one job. The row and its `process-event` job are written in one transaction. An event belongs to no user. Events are not deleted yet; [ADR 0003](../decisions/0003-store-each-event-once-and-run-each-reaction-once.md) plans 30 days.

### Observe it

- `docker compose up -d --build --wait`, then `docker compose exec db psql -U area -d area -c '\d events'` lists the seven columns above and the unique constraint.
- `TEST_DATABASE_URL=… go test -v ./internal/events/` (from `back/`): `TestSaveStoresTheEventAndQueuesItsJob`, `TestSaveIgnoresTheSameOccurrence`, `TestSaveCreatesOneEventForConcurrentDeliveries` and `TestSaveKeepsNoEventWhenItsJobCannotBeQueued` pass.
