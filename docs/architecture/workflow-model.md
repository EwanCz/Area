# Workflow model

A workflow is a trigger, then reactions run one after the other, then at most one condition that sends the run down one of its two branches. Its JSON shape is described in the [persistence model](persistence-model.md#the-definition); this page states which workflows are valid.

## Structure checked at save time

`workflows.Validate` (`back/internal/workflows/validate.go`) checks a workflow before it is saved and returns every rule it breaks, each with the id of the step (empty for a rule about the whole workflow, or for a step without id) and, when the rule is about one, the parameter. Once the routes call it on every save, the engine never meets an invalid workflow.

Some rules of the subject cannot be broken at all, because the shape of the definition has no way to express the mistake: it has one `trigger`, a `reactions` list, and one optional `condition` with a `then` and an `else` list. So a chain that forks, a second `condition` field, a branch that continues after the condition or two branches that merge cannot be written. A second trigger or a nested condition can be written, as a step whose type is a trigger or a condition node: the kind rule below refuses it.

The other rules are checked:

| Rule | Refused example |
|---|---|
| Every step has an id of lowercase letters, digits and `_`, used by no other step, branches included | two steps named `node_4`, one in each branch |
| Every step's type is a node of the registry | a step of type `github.removed` after that node was taken out |
| Each place holds a node of its kind: the trigger an action, the condition a condition, every other step a reaction | a condition inside a branch (nesting), a trigger in the chain |
| No parameter holds the character U+0000, which PostgreSQL refuses in `jsonb` | a recipient `"a\u0000b"` |
| Every step's parameters pass its node's own check: required ones present and not empty, no undeclared one | a Gmail reaction without its recipient |
| The workflow holds at least one reaction, in the chain or in a branch | a trigger alone |
| One branch of the condition may be empty, not both | a condition with nothing in `then` nor in `else` |

Two decisions of the team are in this table. **An empty branch is valid**, so "if the pull request targets `main`, mail me; otherwise nothing" can be written; a condition with both branches empty does nothing, so it is refused. **A workflow needs a reaction**, because the subject defines an AREA as an action wired to a reaction.

References between steps (`{{ node_2.subject }}`) are not checked here yet: a reference to an undeclared key, or to a step of the other branch, is not refused.

No route saves a workflow yet. The routes will answer `422` with these problems.

### Observe it

```bash
cd back && go test -run Validate -v ./internal/workflows/
```

`TestValidateAcceptsEveryValidShape` passes six valid shapes, among them a single reaction without a condition and a condition with an empty branch. `TestValidateRefusesEachBrokenRule` passes fifteen broken workflows, each refused with exactly one problem, which names its step when the rule is about one.
