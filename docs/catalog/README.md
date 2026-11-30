# Selected catalogue features

On top of the common base, AREA delivers seven additional features picked from the AREA feature catalogue: against the team's weaknesses rather than for comfort, and across three domains. The selection must weigh at least two points per member, 8 for our four. Each feature weighs its category in points (1 = small, 2 = medium, 3 = large).

A feature counts only when every one of its acceptance criteria can be observed. Each page below lists the criteria word for word from the catalogue and says how to observe each one; a criterion not met yet says so.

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

By the MVP, at least a third of the selected points must show observable progress: 5 of 14. The features planned for the MVP weigh 6: ENG-ASYNC (3), ENG-EXT (2) and ENG-ADR (1), the three the MVP workflow cannot run without or that already have records.

## Possible addition: AI-NODE

The team may add **AI-NODE – Autonomous AI node** (artificial intelligence, 3 points): a workflow node that calls a language model, behind an abstraction with a real implementation and a deterministic one, with bounded cost and declared input and output shapes. It would bring a fourth domain and raise the selection to 17 points. Nothing is planned for it yet. The selection can still change at the MVP milestone, after which it is frozen, so the decision has to be taken by then.

## What an owner does

The owner answers for the feature until the defense: they make sure every criterion is observable, keep its page up to date, and present and demonstrate it at the final review. Other members may build some of its sub-issues; each sub-issue in Linear is assigned to the person building it, by default the owner.

## Where the work is tracked

Each feature is a parent issue in Linear (project "Area"), titled `[CATALOG] <ID> – <topic>`, and broken down into sub-issues, one per piece of behaviour, with their milestone, due date and dependencies.
