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
| Security | The server takes untrusted input, stores passwords and the OAuth2 tokens of the users' services, and runs third-party libraries: the language must not add whole classes of bugs, the framework should give the usual web protections, and dependencies must be verifiable and auditable | Five sub-criteria, each read in the official documentation of the option ([Security, in detail](#security-in-detail)); measured on the chosen stack with `govulncheck` and the Go checksum database. The throwaway spikes were not audited |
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

### Security, in detail

Security weighs on three things the server does: it reads input from untrusted clients and from webhooks sent over the internet, it stores secrets (password hashes, and the OAuth2 tokens that act for a user at GitHub or Google), and it runs code written by others (its dependencies). Each row below is one of those risks, and each cell says what the option gives out of the box, from its documentation.

| Sub-criterion | Symfony | .NET | Rails | Go | Rust / Axum |
|---|---|---|---|---|---|
| Memory safety | managed (PHP) | managed (CLR) | managed (Ruby) | managed (garbage collector) | ownership checked at compile time, no garbage collector |
| Password hashing at hand | `PasswordHasher`, whose `auto` mode picks the best algorithm available, "currently bcrypt" ([Symfony docs](https://symfony.com/doc/current/security/passwords.html)) | Identity's `PasswordHasher`, PBKDF2 ([ASP.NET Core docs](https://learn.microsoft.com/en-us/aspnet/core/security/data-protection/consumer-apis/password-hashing)) | `has_secure_password`, bcrypt ([Rails API](https://api.rubyonrails.org/classes/ActiveModel/SecurePassword/ClassMethods.html)) | `golang.org/x/crypto/argon2` and `bcrypt`, maintained by the Go team, outside the standard library | crates such as `argon2` (RustCrypto), outside the standard library |
| Web protections by default | "secure session cookies and CSRF protection are provided by default" ([Symfony security](https://symfony.com/doc/current/security.html)) | antiforgery tokens, built on Data Protection ([ASP.NET Core antiforgery](https://learn.microsoft.com/aspnet/core/security/anti-request-forgery)) | CSRF token in forms; Active Record protects against SQL injection in most uses, string-built conditions excepted ([Rails security guide](https://guides.rubyonrails.org/security.html), [OWASP Rails cheat sheet](https://cheatsheetseries.owasp.org/cheatsheets/Ruby_on_Rails_Cheat_Sheet.html)) | none set up by default: the standard library offers `http.CrossOriginProtection` (read with `go doc net/http.CrossOriginProtection`), and the rest is the application's choice | none set up by default: middlewares from the Tower ecosystem |
| Integrity of dependencies | `composer.lock` pins versions | NuGet lock file, opt-in | `Gemfile.lock` pins versions | `go.sum` pins hashes, and since Go 1.13 the `go` command checks every download against a public transparency log, the checksum database `sum.golang.org` ([Go blog](https://go.dev/blog/module-mirror-launch)) | `Cargo.lock` pins versions |
| Known vulnerabilities in dependencies | `composer audit` | `dotnet list package --vulnerable` | `bundler-audit` | `govulncheck`, which reports only the vulnerabilities in functions the code actually calls ([Go blog](https://go.dev/blog/vuln)); it cannot see calls made through `reflect` ([govulncheck docs](https://pkg.go.dev/golang.org/x/vuln/cmd/govulncheck)) | `cargo audit`, against the RustSec advisory database ([RustSec](https://github.com/RustSec/advisory-db)) |

What it changes in the decision:

- **Security does not rule out an option**: none of them adds the memory bugs of C or C++, and each has a dependency auditor.
- **Rust is the strongest on memory**, without a garbage collector, but its learning curve was judged too long for this project (spike).
- **Symfony, Rails and .NET give more web protections out of the box** (CSRF tokens, sessions). Go gives fewer: what it leaves to the application has to be written and tested, and it is in AREA's code today:
  - passwords are hashed with argon2id (`back/internal/users/password.go`);
  - the session cookie is `HttpOnly`, `Secure` and `SameSite=Lax` (`back/cmd/api/internal/routes/sessions/sessions.go`);
  - the OAuth2 tokens are encrypted with AES-GCM before they are stored (`back/internal/connections/cipher.go`, [ADR 0010](../decisions/0010-encrypt-the-tokens-of-the-connected-services.md)).

  `http.CrossOriginProtection` is not used yet: the API relies on the `SameSite=Lax` cookie and on JSON request bodies.
- **Go is the only option that checks every dependency it downloads against a public log** by default, and whose auditor filters by reachability. So a CI failure on a vulnerability means code we call, not a library we merely import.

**Measured on the chosen stack** (2026-12-14, on `main`):

```bash
cd back && go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...
# No vulnerabilities found.
go env GOSUMDB
# sum.golang.org
```

The CI runs the same `govulncheck` on every pull request that touches the back end, and once a week on `main` ([ci.md](ci.md)).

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
3. **Security and tooling**: static typing, memory managed, every dependency checked against the checksum database, and `govulncheck`, `go vet` and the race detector come with the toolchain ([Security, in detail](#security-in-detail)).

**What we give up:** .NET was close (static typing, quick start, background services built in), and nobody in the team has shipped Go before either: the spike reached one route, not a worker or an OAuth flow. Go is also more verbose than Rails for plain CRUD, and it leaves to the application the web protections Symfony, Rails and .NET set up by default (CSRF, password hashing).

## Consequences

- The back end is one Go module in `back/`, with the modules and modes of ADR 0001.
- The HTTP server is generated from `back/openapi.yaml` with `oapi-codegen` (ADR 0002); the router follows from what it supports.
- Every route of the API is served under `/api` (`/api/health`, and the routes to come), as the server URL of `back/openapi.yaml` declares; that URL is relative (`/api`), which OpenAPI allows, so the contract names no host and holds on every environment. The prefix lets one entry point serve the web client and the API on the same origin: the development proxy of the web client sends `/api` to the Go server (`frontend.md`), and the reverse proxy or Ingress does the same in production, so the API needs no CORS setting and the session cookie stays on one origin. Observe it: `make server && back/bin/api`, then `curl -i localhost:8080/api/health` answers `200` and `curl -i localhost:8080/health` answers `404`; tests `TestGetHealth` and `TestUndescribedRoute` in `back/cmd/api/internal/server_test.go`.
- The job queue is River (see [Job queue](#job-queue) and [ADR 0006](../decisions/0006-queue-jobs-in-postgresql-with-river.md)). The database access is covered in [persistence](persistence.md).
- The CI runs `go vet`, `go test -race`, golangci-lint and `govulncheck` on the back end (`docs/technology/ci.md`).

## Job queue

- **Status:** Decided
- **Date:** 2026-12-01
- **Defended by:** Noah

ENG-ASYNC needs a job queue between the API and the worker: the API stores an event, enqueues a job and answers, and the worker runs it later. A job must not be lost when the worker or the queue server stops. [ADR 0003](../decisions/0003-store-each-event-once-and-run-each-reaction-once.md) also requires that an event and its job are never written apart.

### Options considered

| Option | Version tried | Jobs stored in | Description |
|---|---|---|---|
| River | 0.51.2, PostgreSQL 16.15 | PostgreSQL | Go library (MPL-2.0). Jobs are rows in the database, so they can be inserted in the same transaction as the application data. Job arguments are typed structs. |
| Asynq | 0.26.0, Redis 7.4.12 | Redis | Go library (MIT). Fast to start with. Job types are strings and payloads are bytes, serialized by hand. |
| RabbitMQ | 3.13.7, `amqp091-go` 1.17.0 | RabbitMQ | General-purpose message broker with a Go client. It carries messages: with this client, timeouts and retries are ours to write or configure. |

### Tests

Each option ran the same scenarios in Docker, from a throwaway Go program that is not kept in the repository. The business row was written with GORM. Each figure comes from one run on one machine. Throughput was not measured.

| Scenario | River | Asynq | RabbitMQ |
|---|---|---|---|
| 20 transactions rolled back: jobs left | 0 | 20, all executed | 20, all executed |
| 5 jobs enqueued with the worker stopped, run after it starts | 5/5 | 5/5 | 5/5 |
| Queue server killed after 200 enqueues: jobs kept | 200 | 0 with the default configuration, 200 with `--appendonly yes` | 200 (durable queue, persistent messages, publisher confirms) |
| Worker killed during a job: job run again | Not after 60 s with the defaults (1 h delay in River's source); about 20 s after the kill with a 10 s job timeout and a 15 s rescue delay | About 86 s after the kill | About 1 s after the restart |
| Third party that never answers, 3 s timeout | Cancelled at 3 s, then retried | Cancelled at 3 s, then retry scheduled | Cancelled at 3 s by our own code; the message was then dropped |
| Capacity set by an environment variable (2, then 8) | Followed | Followed | Followed |
| Scheduling a job every 2 s with 3 processes | One job per tick; 19 s gap after the leader was killed | 3 schedulers queued 30 jobs in 20 s instead of about 10 | Not tested |

### Against the criteria

| Criterion | River | Asynq | RabbitMQ |
|---|---|---|---|
| Security | Uses PostgreSQL, which refused a wrong password | The default Redis image answered with no password | The default image accepted `guest`/`guest` from another container |
| Event and job written together | One transaction | Needs an `outbox` table and a relay (ADR 0003) | Needs an `outbox` table and a relay |
| Infrastructure | No new service | One Redis to run, persist and monitor | One RabbitMQ to run, persist and monitor |
| Fit with GORM | Works with the GORM transaction, with and without `PrepareStmt` | No shared transaction | No shared transaction |
| Setup | Library and database migrations | Library and Redis | Broker, client, and consumer code to write |
| Inspecting jobs | SQL on `river_job` | Redis commands | `rabbitmqctl` |

`govulncheck` on the test program, which held the three clients, reported no vulnerability called by the code.

### Choice

**River.** Three reasons decided it:

1. **No lost or orphan job**: the event and its job are committed or rolled back together, so there is no outbox to write.
2. **No new service**: PostgreSQL is already the database ([persistence](persistence.md)), so there is no other server to secure, persist and monitor.
3. **Scheduling**: River elects one leader to insert periodic jobs, so several workers did not duplicate them.

Redis with Asynq looks simpler to start, but it needs the outbox and its relay, and a persistence setting without which the test lost every queued job.

**What we give up:**

- Jobs share the database's resources with the application; the effect under load was not measured.
- A job whose worker was killed waits 1 hour by default. We set the rescue delay (`RescueStuckJobsAfter`) to 6 min, longer than the 5 min job timeout ([ADR 0006](../decisions/0006-queue-jobs-in-postgresql-with-river.md)).
- River's periodic schedule is kept in memory and starts over when the leader changes, so the list of due polls must be read from the database.

**Consequences:**

- River's migrations must be applied to the database.
- The API must enqueue with the `riverdatabasesql` driver, inside the GORM transaction; the worker must use `riverpgxv5`. A job inserted this way was picked up in the test.

## Browsable interface: Swagger UI

The subject asks the server to serve its OpenAPI description "together with a browsable interface".

### Options considered

| Option | Cost |
|---|---|
| A page loading Swagger UI from a CDN ([Swagger UI installation](https://swagger.io/docs/open-source-tools/swagger-ui/usage/installation/)) | no dependency, but the browser needs internet and runs a script fetched at run time |
| `swagger-ui-dist` copied into the repository and embedded with `go:embed` | works offline, but about 3 MB of minified JavaScript committed and updated by hand |
| [`swaggest/swgui`](https://github.com/swaggest/swgui), a Go module that embeds `swagger-ui-dist` and gives an `http.Handler` | one Go dependency, updated by Dependabot with the other Go modules |

Redoc was the other renderer considered; the team chose Swagger UI on 2026-12-14. Its **Try it out** calls a route from the page, which the acceptance of this work asks for.

### Choice

`swaggest/swgui` v1.8.9, package `v5emb`, which embeds Swagger UI 5.32.8 (`SWAGGER_UI_VERSION_V5` in its `Makefile`). The API serves the page at `/docs/`, on the same address as `/api` so the session cookie reaches the routes the page calls, and the description at `GET /api/openapi.yaml`, `back/openapi.yaml` embedded in the binary (`back/openapi.go`).

- **What we give up:** Swagger UI trails its npm release (5.36.0 on 2026-11-23) until `swgui` publishes a new version; a missing file under `/docs/` answers a plain-text `404`, not a problem document, since the page is not part of the API.

## Revisions

- 2026-11-25 – First version, from the five spikes; Go chosen.
- 2026-12-01 – Job queue added: River, against Asynq and RabbitMQ.
- 2026-12-02 – Every route under `/api`, chosen by the team to match the web client's proxy; a Linear id removed from the page.
- 2026-12-02 – The CI line states what the CI now runs.
- 2026-12-02 – The server URL of `openapi.yaml` is relative (`/api`) instead of `http://localhost:8080/api`.
- 2026-12-07 – Link to ADR 0006; GORM is no longer described as proposed.
- 2026-12-14 – Browsable interface: Swagger UI through `swaggest/swgui`, against a CDN page and a copied `swagger-ui-dist`.
- 2026-12-14 – Security detailed in five sub-criteria, each from the option's documentation, with a measurement on the chosen stack (after the Plan review: "security must be part of the criteria").
