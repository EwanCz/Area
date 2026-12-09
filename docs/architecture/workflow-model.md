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

`POST /api/workflows` and `PUT /api/workflows/{id}` run these checks before anything is stored, and check the name of the workflow too: 1 to 100 characters (`workflows.MaxNameLength`), without the character U+0000. A workflow that breaks a rule answers `422` with the code `workflow.invalid` and one entry of `errors` per problem: `step` names the step and `field` its parameter, or `field` is `name`; both are absent for a rule about the whole workflow. `TestAnInvalidWorkflowIsRefusedWithEachRuleItBreaks` (`back/internal/api/workflows_test.go`) sends an empty name and a reaction without its required parameter, to both routes, and reads the two entries.

### Observe it

```bash
cd back && go test -run Validate -v ./internal/workflows/
```

`TestValidateAcceptsEveryValidShape` passes six valid shapes, among them a single reaction without a condition and a condition with an empty branch. `TestValidateRefusesEachBrokenRule` passes fifteen broken workflows, each refused with exactly one problem, which names its step when the rule is about one. `TestValidateReferences` accepts eight workflows with valid references and refuses eleven: ten with one problem naming the step, the parameter and the reference, and a reference to a step of unknown type with the unknown type alone.
