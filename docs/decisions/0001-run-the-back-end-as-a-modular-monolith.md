# 0001 – Run the back end as a modular monolith

- **Status:** Accepted
- **Date:** 2026-11-25
- **Defended by:** Esteban & Ewan
- **Linear:** ARE-57

## Context

The back end is written in Go. How it splits into processes and containers is ours to decide, and the simplest construction that works is preferred to reinventing the wheel or writing more code than needed.

Three selected catalog features constrain the shape of the back end, whatever the architecture:

- **ENG-ASYNC** requires that "Workflow execution continues outside the request that triggered it", that "A worker separate from the application server can be stopped, work queued, then restarted without losing that work", and that "Worker capacity can be changed through configuration rather than source modification". A single process therefore cannot satisfy it.
- **SYS-K8S** requires that the server runs with multiple replicas and keeps answering when one is deleted, so the API cannot keep state in memory.
- **ENG-EXT** requires that "Node types register at start up, isolated from workflow execution logic, with no dynamic loading of third party code", and that adding a node type does not change the engine.

The team has four members and a few weeks. The same code must run under Docker Compose and on Kubernetes, and every member must be able to explain it and diagnose it live at the defense.

## Why this deserved a record

It fixes how many processes the back end runs, which binaries exist and how they talk, and every later back-end decision builds on it: the queue, the scheduler, how a reaction is not repeated. Reversing it means splitting or merging deployables, the Compose file and the Kubernetes manifests once they exist. Every member works inside it, whatever part they own.

## Options considered

### Option A – A modular monolith run as separate processes

One Go module, organised in modules (`auth`, `workflows`, `engine`, `connectors`, `admin`…) that talk only through interfaces. The module builds three binaries, `back/cmd/api`, `back/cmd/worker` and `back/cmd/scheduler`, each of which wires only the modules its role needs; the three are packaged in one Docker image, and each container starts one of them. Each runs as its own process and container:

- **API**: serves the HTTP API described in `back/openapi.yaml`, stateless, N replicas. This includes the routes that receive webhooks (`/webhooks/<service>`): they verify the signature, store the event, put a job in the queue and answer at once;
- **worker**: takes jobs from the queue and runs workflows and polls through the engine and the connectors, M replicas set by configuration;
- **scheduler**: a clock that puts due jobs in the queue: polling checks and timer triggers. No service of the product has a webhook subscription that expires (GitHub App webhooks do not, and Gmail is polled), so no renewal is built until a service needs one. The worker runs them. The scheduler runs either as its own process with one replica or inside the worker with a single active instance; this follows the queue choice, and in the second case `back/cmd/scheduler` goes away.

The entry point (reverse proxy or Ingress) holds none of our code: it forwards client requests and webhooks unchanged to an API replica.

The queue is an existing broker or job queue outside these processes. Its choice is a separate decision.

How it meets the criteria:

- ENG-ASYNC: the worker is a separate process; stopping it leaves jobs in the queue and the API answering.
- SYS-K8S: the API keeps no state, so any replica can serve any request.
- ENG-EXT: connectors implement one interface and register at start up in the binaries that run them; the engine only asks the registry for the code of a node type.

Pros:

- Calls between modules are plain Go calls, checked by the compiler, with no internal API to version.
- One database, so a workflow and the job that runs it can be written in one transaction, if the queue lives in the database.
- The API and the worker are scaled separately, each by configuration.
- Few containers: API, worker, scheduler, queue, database, entry point, web client.
- Two or three processes to follow when diagnosing live at the defense.
- A module can later become a service, since nothing depends on its internals.

Cons:

- Module boundaries hold only if they are enforced.
- One shared database: a heavy query from one module slows the others.
- Everything is deployed together.
- A panic not recovered kills the whole worker process, with the jobs it was running.
- The whole back end stays in Go.

What the team must respect if this option is chosen:

- Modules talk only through their interfaces. Connector implementations are not importable outside the connectors module (Go `internal/` packages), and code review refuses an import that bypasses the registry.
- The API keeps no state in memory between requests.
- Every job recovers from a panic and fails alone, and every call to a third party has a timeout.
- A job can run twice after a worker crash, so a reaction must not repeat its effect on the same occurrence.
- A webhook handler never runs a reaction inside the request: it verifies, stores the event, enqueues, and answers.
- The scheduler acts from one instance only, so that a trigger is not queued twice.
- Each module owns its tables in the shared database.

### Option B – Microservices

Several programs serving the API, the authentication, the core, etc., plus one microservice per **Service** of the catalogue.

How it meets the criteria:

- ENG-ASYNC: the core is a separate process;
- SYS-K8S: It keeps no state (only in db), so any replica can serve any request.
- ENG-EXT: Each service must respect a configuration specific to what we made them execute

Pros:

- Easily scalable thanks to Kubernetes and a strong separation
- The workload can be easily split
- An error can be traced to a specific part of the system easily
- Each part can be scaled for its own load
- Not limited to a single language

Cons:

- For this product, every call between two parts becomes a network call with its own contract to version and its own failure to handle, and the expected load needs no such split.
- One image, one deployment and one configuration per service: longer to develop and deploy for a team of four in a few weeks.
- A run crosses several processes and their logs, which every member must follow live at the defense.

What the team must respect if this option is chosen:

- A Kubernetes system to orchestrate the whole environment
- A clear and strict documentation of how each layer communicates
- Every transfer logged in a database

## Decision

The team chose **option A**: one Go module, organised in modules, built into three binaries run as an API (N replicas), a worker (M replicas) and a scheduler (one instance). It meets ENG-ASYNC, SYS-K8S and ENG-EXT with the fewest moving parts: calls between modules stay plain Go calls checked by the compiler, there is no internal API to version, and a team of four can explain and diagnose two or three processes live at the defense. Option B would add a network call, a deployment and a contract for every service, for scaling needs the project does not have.

## Consequences

Easier:

- One Go module to build, test and lint; three short `main` packages, each starting only what its role needs, so the API cannot start a queue consumer by mistake.
- One Docker image holding the three binaries, built once per commit: the API, the worker and the scheduler always run the same version of the shared code.
- A workflow and the job that runs it can be written in one transaction, if the queue lives in the database.
- The API and the worker scale separately, each by configuration.

Harder:

- Module boundaries hold only if they are enforced: nothing stops an import that crosses them except the rules below and code review.
- The modules share one database, so a heavy query from one slows the others.
- A panic that is not recovered stops the whole worker process, with the jobs it was running.

What the team must now respect: the list under option A, "What the team must respect if this option is chosen".

Still to decide, in their own records: the queue (Redis with Asynq, PostgreSQL with River, RabbitMQ or NATS), where the scheduler runs, how a reaction is made idempotent, how an event becomes runs (one job per event fanned out by the worker, or one job per workflow from the API), and how long events are kept.

## Revisions

- 2026-11-24 – First draft: context and option A, proposed to the team.
- 2026-11-24 – Added option B (microservices).
- 2026-11-25 – Option A: where webhooks arrive and who handles them; what the scheduler puts in the queue.
- 2026-11-25 – Accepted: the team chose option A, the modular monolith; file renamed after the decision.
- 2026-11-28 – Three binaries (`back/cmd/api`, `back/cmd/worker`, `back/cmd/scheduler`) packaged in one image, instead of one binary started in three modes: each `main` wires only what its role needs, and the single image keeps the three on the same version. Team size corrected to four.
- 2026-11-30 – Context reworded as the product's requirements; no change to the decision.
- 2026-12-09 – Added why it deserved a record; option B's cons reworded as the reasons that hold for this project, and its spelling fixed; no change to the decision.
- 2026-12-14 – Renewals of webhook subscriptions removed from the worker and the scheduler: no service of the product has a subscription that expires, so enabling a workflow records what it watches instead ([GitHub webhooks](../architecture/github-webhooks.md#what-an-enabled-workflow-watches)); no change to the decision.
