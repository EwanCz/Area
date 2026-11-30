# ENG-EXT – Extensible connectors

- **Owner:** Esteban
- **Domain:** software engineering
- **Points:** 2
- **Milestone:** MVP (interface, registry, `about.json`), FINAL (procedure and proof commit)

> "A new integration should not require rewriting the engine."

## Why we chose it

The product grows by services: we plan five, and each brings its own actions and reactions. If each one touched the engine, the API payloads and a second list in the clients, the last services would cost more than the first and break what already works. The discovery endpoint the common base requires (`about.json`) also needs one source for the catalogue.

What we want to learn: how to design an interface that stays stable while what implements it keeps changing, how to register implementations explicitly at start-up instead of loading code at run time, and how to prove an extension point works with a commit that touches nothing else.

## Acceptance criteria

None is implemented yet. "How to observe it" is the planned demonstration.

| Criterion (from the subject) | How to observe it | Proof |
|---|---|---|
| Node implementations respect a common, documented interface covering validation and execution. | Not yet implemented. Planned: the interface in the back end, described in `HOWTOCONTRIBUTE.md`, and a conformance test every node passes. | Not yet |
| Node types register at start up, isolated from workflow execution logic, with no dynamic loading of third party code. | Not yet implemented. Planned: one registration file listing every node type; the engine only asks the registry. | Not yet |
| Adding the last node type did not change the engine: its commit touches only the new node and its registration. | Not yet implemented. Planned: `git show --stat` on that commit, referenced from this page. | Not yet |
| HOWTOCONTRIBUTE.md contains a reproducible procedure, and a trivial node type is added from it during the defense. | Not yet implemented. Planned: the procedure with a worked example, rehearsed by a member who did not write the engine. | Not yet |
| A new Action or REAction appears in about.json without a second hard coded catalogue nor a change to the payload shape. | Not yet implemented. Planned: add a node, restart, see it in `about.json` and in both clients with no client change. | Not yet |
