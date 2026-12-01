# <Front end | Back end | Persistence> – technology selection

- **Status:** Draft | Decided
- **Date:** YYYY-MM-DD
- **Authors / defended by:** <member(s)>

## Need

What this part of AREA must do, in a few sentences: the requirements that constrain the choice (for the front end: web builder, WCAG AA, two languages, Android client, no full-stack framework; for the back end: OpenAPI served with a browsable interface, hooks running without a client, Docker Compose; for persistence: workflows, delegated credentials, job state).

## Options considered

At least three real options, each tried, not only read about.

| Option | Version tried | Why it is a candidate |
|---|---|---|
| <A> | | |
| <B> | | |
| <C> | | |

## Criteria

Each criterion says why it matters for AREA. Security is mandatory.

| Criterion | Why it matters here | How it was measured |
|---|---|---|
| Security | <e.g. known vulnerability classes, secure defaults, maintained advisories> | <e.g. `govulncheck`, `npm audit`, docs read> |
| Fit with the requirements | | |
| Team knowledge and learning curve | | |
| Ecosystem and maintenance | | |
| Testing and tooling | | |
| <criterion specific to this part> | | |

## Comparison

| Criterion | <A> | <B> | <C> |
|---|---|---|---|
| Security | | | |
| … | | | |

Every cell states a fact or a measurement, with its source (a link, a command and its output, the PoC).

## Practical evidence

For each option, the exploratory code written and what it showed:

- **<A>**: `<path or branch of the PoC>` — what was built (e.g. a login screen with an OAuth redirect, a REST endpoint served with its OpenAPI page), what worked, what did not, how long it took.
- **<B>**: …
- **<C>**: …

## Choice

<The option chosen, in one paragraph, and the two or three reasons that decided it.>

**What we give up:** <the main weakness of the choice, and how we will live with it.>

## Consequences

<What the choice commits the team to: libraries to use, rules to follow, work it adds. Technology choices get no decision record in `docs/decisions/`: the comparison, the choice and its consequences all live in this page.>

## Revisions

- YYYY-MM-DD – <what changed and why> (link).
