# 0005 – Declare node parameters and keys in Go

- **Status:** Accepted
- **Date:** 2026-12-07
- **Defended by:** Esteban
- **Linear:** ARE-29

## Context

Every trigger, reaction and condition implements one interface (ENG-EXT), so the engine and the save-time validation never know a node type. Each node type must say what the user fills in the builder (its parameters) and what it publishes for the nodes after it (its keys, read as `{{ trigger.author }}`). Three readers use that declaration: the save-time validation (a missing parameter, an undeclared key is refused), `about.json` (the builder and the mobile client draw their forms from it), and the conformance test every node passes. The format must be chosen before the first node is written.

## Why this deserved a record

Every node type of every service declares itself in this format, and three parts of the product read it: the save-time validation, `about.json` and the conformance test. Changing it once nodes exist means rewriting the declaration of each node and the three readers. Every member who writes a connector uses it.

## Options considered

### Option A – Go declarations

Each node returns a `node.Definition` with `[]node.Param` (name, type, required, secret, description) and `[]string` keys.

- Pros: checked by the compiler, then by `node.Check` at start-up; no library; read by `about.json` without a conversion step.
- Cons: three parameter types only (string, number, boolean); a richer form (a list, a choice among values) needs a new type and a revision of this record.

### Option B – A JSON Schema per node

Each node embeds a JSON Schema of its parameters.

- Pros: very expressive; the web builder could render it with a form library.
- Cons: one more library on both sides; a schema is text, so a mistake in it shows only when a test or a user reaches it; the keys would still need their own declaration.

## Decision

Option A. The MVP nodes (a pull request opened, an email sent, a comment posted) need only text, numbers and booleans, and a declaration the compiler and `node.Check` verify catches a broken node before any user meets it.

## Consequences

- A node type is described once, in Go, in `back/internal/node` terms; `about.json` must be generated from it, never written by hand (not written yet).
- At save time a string fits every parameter type, since it may still be a `{{ … }}` reference, known only when the run starts; a number, a boolean, a list or an object must fit the declared type (revision of 2026-12-12).
- A richer parameter type is added to `node.ParamType` and to `node.Check`, and this record gets a revision.

## How to observe it

| Claim | Command | Expected |
|---|---|---|
| A broken declaration is refused | `cd back && go test -run TestCheckRefusesEachBrokenRule -v ./internal/node/` | one `PASS` per rule (eleven cases) |
| A missing or undeclared parameter, or a value of the wrong type, is refused | `cd back && go test -run TestCheckParams -v ./internal/node/` | four `PASS`: `TestCheckParams`, `TestCheckParamsTypes` (32 cases: each type against a string, a reference, two numbers, two booleans, a list and an object), `TestCheckParamsAcceptsAnOptionalParameterLeftOutOrNull`, `TestCheckParamsSaysWhichTypeItWants` |

## Revisions

- 2026-12-09 – `node.ParamType` gets a fourth type, `any`, accepting a string, a number or a boolean, for the operands of the condition ([0009](0009-compare-strictly-typed-values-in-the-condition.md)). `go test -run TestCheckAcceptsEachParameterType -v ./internal/node/` (from `back/`) passes for `string`, `number`, `boolean` and `any`.
- 2026-12-09 – Added why it deserved a record; no change to the decision.
- 2026-12-12 – `node.CheckParams` checks the type of a value that cannot be a reference: a number, a boolean, a list or an object given to a parameter of another type is refused on save (`is a boolean, must be a number`), instead of failing when the run starts. A string still fits every type. A list or an object fits none, since no parameter type accepts one.
- 2026-12-14 – `node.Param` gets `Options`, the only values a string parameter accepts, so the builder offers a choice instead of free text: `GET /api/about.json` serves them as `options` (absent for free text), and `node.CheckParams` refuses any other value, a reference included. `core.condition` lists its ten operators there, which its description listed before. From `back/`, `go test -run 'Options|TestGenerateServices' -v ./internal/node/ ./cmd/api/internal/routes/about/` passes, `TestGenerateServicesMirrorsTheRegistry` failing when `about.json` leaves `options` out, and `go test -run TestDefinition ./internal/connectors/core/` checks the ten operators.
- 2026-12-15 – `node.Param` gets `Picker`, what the builder offers to fill a string parameter besides typing it: `GET /api/about.json` serves it as `picker` (absent when the builder offers nothing; the only value is `github.repositories`, on the `repository` of the GitHub nodes), so a client names no service, and `node.Check` refuses it on a parameter that is not a string. It restricts no value. The contract is `AboutParam.picker` in `back/openapi.yaml`; the case is [picking a GitHub repository](../architecture/github-repository-picker.md#which-parameters-get-it).
