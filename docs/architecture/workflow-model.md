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

## References between steps

A parameter passes data from an earlier step with `{{ <step id>.<key> }}`, for example `{{ trigger.subject }}`, anywhere in a text and in nested values. `workflows.Validate` refuses a reference unless:

| Rule | Refused example |
|---|---|
| What is between `{{` and `}}` is a step id, a dot and a key, spaces around allowed | `{{ trigger. }}`, `{{ trigger }}`, `{{ trigger.author.login }}` |
| The step comes before on the same path: the chain, then the condition, then the reactions before it in its own branch | a reaction reading a later one, a branch reading the other branch, the condition reading itself |
| The step's node declares the key (`Keys` of its definition; a condition publishes `result`) | `{{ trigger.body }}` when the trigger publishes `author` and `subject` |

A problem names the step, the parameter and the reference. Text with single braces or a `{{` never closed is plain text. A reference to a step whose type is unknown is not reported again: the unknown type already is. Replacing a reference with its value is the engine's job when the workflow runs, not written yet; it must substitute data only and never evaluate code.

No route saves a workflow yet. The routes will answer `422` with these problems.

## Running a workflow

Not written yet. The engine must run a workflow from the data its trigger published:

1. The trigger's data becomes the keys of the step `trigger`.
2. Each step runs in order. The registry gives the node's code, which receives its resolved parameters and the user's credentials, and its published keys are kept under the step's id (`node_2`).
3. At the condition, the engine reads the `result` the node publishes and continues in `then` when it is `true`, in `else` otherwise. The branch ends the workflow.
4. A node that fails ends the run as `failed`; the steps after it do not run.

The condition compares strictly typed values and fails the run when it cannot compare, as [decision 0007](../decisions/0007-compare-strictly-typed-values-in-the-condition.md) states. Replacing references and queuing the job are other pieces of work.

### Observe it

```bash
cd back && go test -run Validate -v ./internal/workflows/
```

`TestValidateAcceptsEveryValidShape` passes six valid shapes, among them a single reaction without a condition and a condition with an empty branch. `TestValidateRefusesEachBrokenRule` passes fifteen broken workflows, each refused with exactly one problem, which names its step when the rule is about one. `TestValidateReferences` accepts eight workflows with valid references and refuses eleven: ten with one problem naming the step, the parameter and the reference, and a reference to a step of unknown type with the unknown type alone.
