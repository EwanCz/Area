# Back end – technology selection

- **Status:** Decided
- **Date:** 2026-11-25
- **Authors / defended by:** Ewan (PHP Symfony, C# .NET), Esteban (Ruby on Rails), Noah (Go), Tristan (Rust with Axum)

## Need

The back end is the application server: it holds every business rule, exposes the HTTP API described in OpenAPI, and runs the workflows. What the product and the selected catalog features ask of it:

- **An API described in OpenAPI**, served with a browsable interface; the description is the contract with the web and mobile clients.
- **Hooks that run without any client open**: webhooks received from third-party services, polling of the others, and the reactions they start.
- **ENG-ASYNC**: a worker separate from the API, a job queue, timeouts on third-party calls, worker capacity set by configuration.
- **SYS-K8S**: several stateless API replicas on Kubernetes, with the same images as under Docker Compose.
- **ENG-EXT**: node types registered at start-up, with no dynamic loading of third-party code.
- **Security**: it receives requests from untrusted clients and webhooks from the internet, and stores the OAuth2 tokens of the users' services.

## Options considered

Each option was tried in a timeboxed spike: one HTTP route, called with `curl`, by a member who had never shipped anything with it.

| Option | Tried by | Timebox | Why it is a candidate |
|---|---|---|---|
| PHP with Symfony | Ewan | 40 min | A mature full-featured framework, with a security component and a job component |
| C# with .NET | Ewan | 20 min | A statically typed, compiled stack with a large standard library |
| Ruby on Rails | Esteban | 60 min | Conventions and generators that make a CRUD API quick to write |
| Go (standard library) | Noah | 61 min | A compiled, statically typed language with concurrency built in and a single binary to deploy |
| Rust with Axum | Tristan | 40 min | A compiled language with memory safety checked at compile time, and fast |

## Criteria

| Criterion | Why it matters here | How it was measured |
|---|---|---|
| Security | The server takes untrusted input and holds OAuth2 tokens: the language must not add whole classes of bugs, and dependencies must be auditable | Language properties and the dependency audit tool of each ecosystem, from their documentation; no audit was run in the spikes |
| Fit with the requirements | API replicas, a separate worker, hooks, OpenAPI as the contract | Documentation read; how the spike route was written |
| Team knowledge and learning curve | Five members, a few weeks, nobody had shipped with any option | Time spent per activity in each spike |
| Ecosystem and maintenance | Libraries needed: HTTP router, PostgreSQL driver, job queue, OAuth2 client, OpenAPI tooling | Documentation read |
| Testing and tooling | The behaviour must be shown in tests and in the CI | Documentation read |
| Deployment | The same image under Docker Compose and Kubernetes, started in several modes (API, worker, scheduler) | Documentation read |

## Comparison

### What the spikes measured

Minutes spent by activity, as written in each spike report (– means not reported):

| Activity | Symfony | .NET | Rails | Go | Rust / Axum |
|---|---|---|---|---|---|
| Setting up the dependencies | 10 | 10 | 30 | 15 | 20 |
| Reading the docs, understanding the stack | 15 | 5 | 20 | 45 | 10 |
| Writing the code | 5 | 5 | 5 | 5 | 5 |
| Debugging | 10 | – | 10 (dependency versions) | under 1 | 5 |
| Research on the web and mobile case | – | – | – | 10 to 15 | – |
| Route working at the end of the timebox | yes | yes | yes | yes | yes |

What each spike author noted:

- **Symfony**: "Setup took very long, probably overkill"; "Too heavy for the benefit we get out of it" for a simple API.
- **.NET**: takes a while to get comfortable with the language, then "fairly quick to get started and performant"; "a solid/relevant option", not the author's first choice.
- **Rails**: getting the right versions of Ruby and Rails took most of the time; "Fast to dev once in hand, but the type checking is weak", and the syntax is unusual.
- **Go**: "No one, it was really easy to understand" as the biggest sink; "a lot of libraries useful to web and mobile case".
- **Rust / Axum**: "a very complex language with a lot of concepts to learn"; "Seems really fast and strong but seems very long to master"; not worth the time for this project.

The time spent reading the docs is not comparable on its own: the Go spike also read about architecture and the web and mobile case, which the others did not report.

### Against the criteria

| Criterion | Symfony | .NET | Rails | Go | Rust / Axum |
|---|---|---|---|---|---|
| Security | Dynamically typed (type declarations optional); `composer audit` for dependencies | Statically typed, memory managed; NuGet reports vulnerable packages (`dotnet list package --vulnerable`) | Dynamically typed; `bundler-audit` for dependencies | Statically typed, memory managed; `govulncheck` (Go team) reports vulnerabilities in the functions the code actually calls | Statically typed, memory safety checked at compile time; `cargo audit` (RustSec) |
| Fit with the requirements | Full framework, more than an API needs (spike note) | Fits; background services built in | Fits; jobs through Active Job | Fits; API, worker and scheduler as modes of one binary (ADR 0001); `oapi-codegen` generates the server from `openapi.yaml` (ADR 0002) | Fits; async runtime needed (Tokio) |
| Team knowledge (spikes) | Setup long, heavy | Quick start, language to learn | Setup long (versions), syntax unusual | Easy to understand | Steep learning curve |
| Ecosystem | Large | Large | Large | Large for HTTP services: router, PostgreSQL drivers, job queues, `golang.org/x/oauth2` | Growing, smaller for web |
| Testing and tooling | PHPUnit | xUnit and others | Minitest, RSpec | `go test`, race detector, `go vet` in the toolchain | `cargo test` |
| Deployment | PHP runtime and a web server in the image | .NET runtime in the image, or ahead-of-time compilation | Ruby runtime in the image | One static binary, small image | One binary, small image; long compile times |

## Practical evidence

Each spike built one HTTP route and called it with `curl`; all five worked within their timebox. The spikes were throwaway code: this page records what they showed, and the code is not kept in the repository.

- **Symfony** (Ewan): route written; setup and debugging took most of the 40 minutes.
- **.NET** (Ewan): route written and working in 20 minutes.
- **Rails** (Esteban): route working; 30 minutes on dependencies, 10 debugging dependency versions.
- **Go** (Noah): route working; under a minute of debugging.
- **Rust / Axum** (Tristan): route working; 20 minutes on dependencies.

## Choice

**Go.** Three reasons decided it:

1. **The learning curve**: the spike found it easy to understand, with almost no debugging, while Rust was judged too long to master and Symfony and Rails cost most of their timebox in setup.
2. **The fit with the architecture**: the modular monolith of ADR 0001 is one binary started as API, worker and scheduler, which Go builds as a single static binary, and goroutines run the worker's concurrent jobs without another runtime. ADR 0002 generates the server from `openapi.yaml` with `oapi-codegen`.
3. **Security and tooling**: static typing, memory managed, and `govulncheck`, `go vet` and the race detector come with the toolchain.

**What we give up:** .NET was close (static typing, quick start, background services built in), and nobody in the team has shipped Go before either: the spike reached one route, not a worker or an OAuth flow. Go is also more verbose than Rails for plain CRUD.

## Consequences

- The back end is one Go module in `back/`, with the modules and modes of ADR 0001.
- The HTTP server is generated from `back/openapi.yaml` with `oapi-codegen` (ADR 0002); the router follows from what it supports.
- Every route of the API is served under `/api` (`/api/health`, and the routes to come), as the server URL of `back/openapi.yaml` declares; that URL is relative (`/api`), which OpenAPI allows, so the contract names no host and holds on every environment. The prefix lets one entry point serve the web client and the API on the same origin: the development proxy of the web client sends `/api` to the Go server (`frontend.md`), and the reverse proxy or Ingress does the same in production, so the API needs no CORS setting and the session cookie stays on one origin. Observe it: `make server && back/bin/api`, then `curl -i localhost:8080/api/health` answers `200` and `curl -i localhost:8080/health` answers `404`; tests `TestGetHealth` and `TestUndescribedRoute` in `back/internal/api/server_test.go`.
- Still to choose, in their own pages: the job queue (its own decision record) and the database access (`persistence.md`).
- The CI runs `go vet`, `go test -race`, golangci-lint and `govulncheck` on the back end (`docs/technology/ci.md`).

## Revisions

- 2026-11-25 – First version, from the five spikes; Go chosen.
- 2026-12-02 – Every route under `/api`, chosen by the team to match the web client's proxy; a Linear id removed from the page.
- 2026-12-02 – The CI line states what the CI now runs.
- 2026-12-02 – The server URL of `openapi.yaml` is relative (`/api`) instead of `http://localhost:8080/api`.
