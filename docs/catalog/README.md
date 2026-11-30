# Selected catalogue features

The subject asks each group to pick additional features from a catalogue, "against your group's weaknesses rather than for comfort, and/or across several domains", and requires the selection to weigh at least D ≥ 2 × M points: 8 for our four members. Each feature has a category, and its category is its weight in points (1 = small, 2 = medium, 3 = large).

A feature counts only when every one of its acceptance criteria can be observed. Each page below copies the criteria word for word from `subject/area-additional_features.pdf` and says how to observe each one; a criterion not met yet says so.

## The selection

| Feature | Domain | Points | Owner | Milestone | Page |
|---|---|---|---|---|---|
| ENG-ASYNC – Asynchronous execution | software engineering | 3 | Noah | MVP | [eng-async.md](eng-async.md) |
| ENG-EXT – Extensible connectors | software engineering | 2 | Esteban | MVP (interface, registry, `about.json`), FINAL (procedure, proof commit) | [eng-ext.md](eng-ext.md) |
| ENG-ADR – Architecture decision records | software engineering | 1 | Esteban | MVP (records), FINAL (defense) | [eng-adr.md](eng-adr.md) |
| ENG-ADMIN – Administration area | software engineering | 2 | Tristan | FINAL | [eng-admin.md](eng-admin.md) |
| SYS-K8S – Container orchestration | systems | 3 | Ewan | FINAL | [sys-k8s.md](sys-k8s.md) |
| SYS-HEALTH – Health checks | systems | 1 | Ewan | FINAL | [sys-health.md](sys-health.md) |
| SEC-AUTH – Authentication hardening | security | 2 | Tristan | FINAL | [sec-auth.md](sec-auth.md) |
| **Total** | 3 domains | **14** (8 required) | | | |

The MVP requires "observable progress on at least one third of the selected catalogue points", so at least 5 of 14. The features planned for the MVP weigh 6: ENG-ASYNC (3), ENG-EXT (2) and ENG-ADR (1), the three the MVP workflow cannot run without or that already have records.

## What an owner does

The owner answers for the feature until the defense: they make sure every criterion is observable, keep its page up to date, and defend it in front of the evaluator. Other members may build some of its sub-issues; each sub-issue in Linear is assigned to the person building it, by default the owner.

## Where the work is tracked

Each feature is a parent issue in Linear (project "Area"), titled `[CATALOG] <ID> – <topic>`, and broken down into sub-issues, one per piece of behaviour, with their milestone, due date and dependencies.
