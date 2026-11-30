# SYS-K8S – Container orchestration

- **Owner:** Ewan
- **Domain:** systems
- **Points:** 3
- **Milestone:** FINAL

> "Run the product on an orchestrated cluster and survive the loss of one application instance."

## Why we chose it

Docker Compose runs the product on one machine: if the API process dies, the product is down until someone restarts it. The architecture was designed for more (ADR 0001: an API that keeps no state, so it can run as several replicas), and this feature is where that design is proven. It is also the systems domain, away from the application code most of the project is about.

What we want to learn: how an orchestrator keeps several replicas serving while one is deleted, why the API must keep no state between requests, how configuration and secrets reach containers without being baked into images, and how to find what is broken with the cluster's own command line.

## Acceptance criteria

None is implemented yet. "How to observe it" is the planned demonstration.

| Criterion (from the subject) | How to observe it | Proof |
|---|---|---|
| The Kubernetes manifests for the whole product are versioned in a dedicated directory, covering deployments, services, entry point, configuration and secrets. | Not yet implemented. Planned: a `k8s/` directory with one folder per component. | Not yet |
| The product runs on a local or managed cluster during the defense, and the evaluator reaches the web client through its entry point. | Not yet implemented. Planned: a documented command creates a local cluster and applies the manifests; the web client opens through the Ingress address. | Not yet |
| The server runs with multiple replicas and keeps answering when the evaluator deletes one. | Not yet implemented. Planned: a loop calls the API while `kubectl delete pod` removes one replica; no request fails. | Not yet |
| Configuration and secrets come from cluster objects, not from images or container files. This requirement carries its own minimal probes and secret wiring, and never requires SYS-HEALTH or SYS-SECRETS. | Not yet implemented. Planned: ConfigMap and Secret objects read as environment variables; inspecting the images shows neither. | Not yet |
| The group diagnoses a deliberately broken component with the cluster command line. | Not yet implemented. Planned: a runbook (`kubectl get`, `describe`, `logs`, `events`) rehearsed blind by every member. | Not yet |
