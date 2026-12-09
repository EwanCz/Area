# 0007 – Compare strictly typed values in the condition

- **Status:** Accepted
- **Date:** 2026-12-09
- **Defended by:** Noah
- **Linear:** ARE-91

## Context

The engine runs the condition like any other node, reads the boolean it publishes under `result`, and continues in the `then` or the `else` branch only. The ticket leaves open which operators the condition offers, which types it compares, and what happens when it cannot compare. The choice decides which branch a run takes, so a silent wrong answer sends a user's workflow down the wrong branch with nothing on screen to show it.

## Options considered

### Operators

- **Very small set** (`equals`, `contains`): least code, no numeric comparison.
- **Small set** (`equals`, `not_equals`, `contains`, `greater_than`, `less_than`): covers the use cases we have.
- **Extended set**: the small set plus `starts_with`, `ends_with`, `greater_or_equal`, `less_or_equal` and `is_empty`: more to write, document and test, but the user does not have to combine conditions that the model cannot chain.

### Types that do not match

- **Error**: the condition node fails, so the run is `failed` with a message naming the operator and the types.
- **`false`**: the run goes down `else`, and nothing says why.
- **Conversion** (`"5"` read as a number): convenient for text coming from services, but each service would need its conversion rules documented.

### Value absent at run time

- **The node fails**: a key declared but not published for this occurrence is an error of the run.
- **Read as empty**: the condition is evaluated, which can hide a trigger that published less than it declares.

## Decision

The **extended set** of operators, **strict typing** and a **failure** whenever the condition cannot compare, whether the types differ or a value is absent. The condition never guesses a branch.

| Operator | Compares | Types accepted |
|---|---|---|
| `equals`, `not_equals` | left and right | string, number or boolean, both of the same type |
| `contains`, `starts_with`, `ends_with` | left with right | string |
| `greater_than`, `less_than`, `greater_or_equal`, `less_or_equal` | left with right | number |
| `is_empty` | left only | string |

## Consequences

- A wrong comparison is visible: the run is `failed` and says why, instead of taking a branch by accident.
- A user who gets text from a service and wants to compare it as a number cannot do it yet; a conversion would be a new decision and a revision of this record.
- Every operator is tested with a matching pair of types, a mismatched pair and an absent value.
- The condition node declares `left` and `right` with a new parameter type, `any`, which accepts a string, a number or a boolean (revision of [0005](0005-declare-node-parameters-and-keys-in-go.md)). One node serves every comparison, and the engine checks the types when the run starts, because a value may still be a `{{ … }}` reference until then. The alternatives were one node per type (three nodes in the builder) and a `type` parameter with text values (a conversion, which the strict typing refuses).
- `node.ParamType` and `node.Check` accept the type `any` (`TestCheckAcceptsEachParameterType`).

## How to observe it

| Claim | Command (from `back/`) | Expected |
|---|---|---|
| A matching pair gives true or false, a mismatched pair, an absent operand and an unknown operator fail | `go test -count=1 -v -run 'TestExecute' ./internal/connectors/core/` | three `--- PASS` lines (`TestExecuteComparesAccordingToTheOperator`, `TestExecuteRefusesTypesTheOperatorDoesNotAccept`, `TestExecuteFailsWhenAnOperandIsAbsent`), then `ok` |
| Save time refuses an unknown operator and a missing `right` except for `is_empty` | `go test -count=1 -v -run 'TestValidate' ./internal/connectors/core/` | `--- PASS: TestValidate` |
| A failing condition fails the run and takes no branch | `go test -count=1 -v -run 'TestConditionFailsNoBranch|TestConditionResultMissingOrNotBool' ./internal/engine/` | two `--- PASS` lines |
| The parameter type `any` is accepted, an unknown type is not | `go test -count=1 -v -run 'TestCheckAcceptsEachParameterType|TestCheckRefusesEachBrokenRule' ./internal/node/` | `--- PASS` for the four types and for the broken definitions |

## Revisions

- 2026-12-09 – first version.
- 2026-12-09 – the condition declares its operands with the parameter type `any`.
