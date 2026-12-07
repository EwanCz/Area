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
| `created_at`, `updated_at` | `timestamptz` | set by the database at insert |

An index on `user_id` serves "the workflows of a user". `Store.Get` reads a workflow by its id **and** its owner, so another user's workflow answers `ErrNotFound` like a missing one.

### The definition

A trigger, the reactions that follow it, then at most one condition whose two branches end the workflow. The shape alone rules out a second trigger, a second or nested condition, and branches that merge. Each step has an `id`, which later steps reference as `{{ <id>.<key> }}`, the `type` of a registered node, and its `params`. The MVP workflow:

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

The node types in this example are planned, not yet registered. The structural rules beyond the shape and the key references are not checked yet.

### Observe it

- `docker compose up -d --build --wait`, then `docker compose exec db psql -U area -d area -c '\d workflows'` lists the seven columns above.
- `TEST_DATABASE_URL=… go test -v ./internal/workflows/` (from `back/`): a workflow with a trigger, five reactions and a condition with two branches is read back unchanged (`TestCreateThenGetReturnsTheSameWorkflow`), another user's workflow is not found (`TestGetAnswersNotFoundForAnotherUserAsForNothing`), and names of 0 and 101 characters are refused while 1 and 100 are accepted (`TestNameIsOneToOneHundredCharacters`).
