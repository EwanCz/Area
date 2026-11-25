# Front end – technology selection

- **Status:** Draft
- **Date:** 2026-11-25
- **Authors / defended by:** Tristan Fragnaud
- **Decision record:** not written yet

## Need

The web client is the only place where workflows are built. It must let a user register, log in (local account and OIDC), connect services through OAuth2, build a workflow (a trigger, one or more reactions, at most one condition with two branches that never merge), and follow its runs. Business rules stay on the application server: the client shows what the server validates, it never decides.

The constraints that shape the choice:

- **No full-stack framework**: client and server stay split, so each side is owned against the API description.
- **WCAG AA**: the web client is audited, so keyboard focus, ARIA roles and contrast must hold on every screen.
- **Two languages, end to end**: from registration to the creation of an AREA, including the server's error messages and the labels of the services.
- **An Android client exists too**: it lists, enables, disables and monitors workflows. Its technology changes how much the web choice can be reused.
- **Docker Compose**: the web client is built into static files and served by a container of the stack.
- **API description**: `back/openapi.yaml` is written by hand before the handlers, and the back end generates its Go server code from it with [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen). The client generates its typed API client from the same file.

Each need below says why AREA has it, what each option does, and its status:

- **Proposed**: the author's pick, to be confirmed by the team.
- **Team decision**: two options remain, the team chooses between them.
- **Open**: nothing chosen yet, a proof of concept must decide.

## Criteria

| Criterion | Why it matters here | How it was measured |
|---|---|---|
| Security | The client renders data from third-party services (email subjects, issue titles), so it must not turn them into HTML; its dependencies must be audited | Documentation read; `npm audit` must run in the CI once the project exists |
| Fit with the requirements | Builder, WCAG AA, two languages, no full-stack framework | Documentation read; proofs of concept not done yet |
| Team knowledge and learning curve | Several members work on the client against the same contract | Not measured yet: must be asked to the team |
| Ecosystem and maintenance | The project lasts several months and the libraries must stay maintained | Documentation and repositories read |
| Testing and tooling | The end-to-end flow must be shown live and in the CI | Documentation read |
| Reuse by the Android client | Sharing the API client and the translations halves the work | Depends on the mobile choice (see §17) |

## Comparison by need

### 1. UI library

The builder changes state on every click (a node added, a parameter filled in, a branch of the condition), so the screen must be redrawn from the state instead of editing the DOM by hand.

| Option | What it does | Strengths | Weaknesses |
|---|---|---|---|
| **React** | Components are functions returning JSX; React updates the DOM when their state changes | Largest ecosystem (forms, accessible components, editors); React Native exists for Android | More boilerplate; routing and data fetching are separate choices |
| **Vue** | Components with templates and automatic reactivity | Gentler learning curve; official router and store | Smaller ecosystem; no mature equivalent of React Native |
| **Svelte** | A compiler that turns components into minimal JavaScript | Little code, fast | Smaller ecosystem of accessible components and editors |
| **Angular** | A complete framework (dependency injection, routing, forms, HTTP) | Everything included and imposed | Heavy and steep to learn for a client of this size |

**Decision (proposed):** React.

### 2. Build tool

Browsers read neither TypeScript nor JSX, so a tool must compile them, serve them in development with hot reload, and produce the static `dist/` folder that the Docker image serves.

| Option | What it does | Strengths | Weaknesses |
|---|---|---|---|
| **Vite** | A development server on native ES modules, and a bundler for production | Near-instant start; dev proxy that sends `/api` to the Go server, so dev runs on one origin | Development and production go through different internal paths |
| **Rsbuild / Rspack** | A webpack-compatible bundler written in Rust | Fast, reuses webpack plugins | Less used, less documentation |
| **Webpack** | The historical bundler | Configurable for any case | Slow, heavy configuration |
| Create React App | — | — | [Deprecated by the React team in February 2025](https://react.dev/blog/2025/02/14/sunsetting-create-react-app) |

**Decision (proposed):** Vite.

### 3. Language

The back end is typed (Go) and the API client is generated from its description, so the client must be typed too for a renamed field to break the build instead of the screen.

| Option | Strengths | Weaknesses |
|---|---|---|
| **TypeScript (`strict`)** | Contract errors appear at compile time; the generated types are usable | A compilation step, a learning cost |
| **JavaScript (with JSDoc)** | No compilation | The generated types become almost useless |

**Decision (proposed):** TypeScript with `strict` on.

### 4. Routing

The client has several screens (login, workflow list, builder, services, run history), routes reserved to a logged-in user, and a return URL the server redirects to after a service's OAuth consent, all without reloading the page.

| Option | What it does | Strengths | Weaknesses |
|---|---|---|---|
| **React Router** (declarative or data mode) | Maps a URL to a component | The most known, well documented | Its [framework mode](https://reactrouter.com/start/modes) is a full-stack framework and must not be used; URL parameters are weakly typed |
| **TanStack Router** | The same, with fully typed routes and query parameters | Query parameters validated and typed | Newer, more concepts |
| **Wouter** | A minimal router | Very simple | No loaders; protected routes written by hand |

**Decision (proposed):** React Router, without its framework mode.

### 5. Typed API client

The client calls many endpoints. Writing each request and type by hand copies every Go DTO into TypeScript, and the copies drift. A generator reads the API description, so a field renamed on the server shows as a compile error in the client.

Every option below reads `back/openapi.yaml` directly, the file oapi-codegen also reads on the server side.

| Option | What it does | Strengths | Weaknesses |
|---|---|---|---|
| **orval** | Generates types, request functions, TanStack Query or SWR hooks and MSW mocks | [Reads an OpenAPI file](https://orval.dev/docs/reference/configuration/input/); the most produced by a single tool | Large generated code; ties the client to TanStack Query or SWR |
| **openapi-typescript + openapi-fetch** | Generates types only; a small typed `fetch` uses them | [Reads OpenAPI 3.0 and 3.1](https://openapi-ts.dev/); very light, no generated runtime code | Hooks for TanStack Query or SWR written by hand (or with `openapi-react-query`) |
| **@hey-api/openapi-ts** | Generates types, an SDK and plugins (TanStack Query, Zod) | Modern, modular | Younger, its output changed between versions |
| **openapi-generator** (`typescript-fetch`) | The multi-language historical generator | Also generates a Kotlin client for Android | Java tool (run through Docker); verbose TypeScript |

Server and client are generated from the same file, so a field renamed in `back/openapi.yaml` breaks the Go build and the TypeScript build together. The generated client must stay in sync with the file: the CI must regenerate it and fail when the result differs from the committed one.

**Decision (team decision):** orval, or openapi-typescript with openapi-fetch.

### 6. Server data

Every screen loads data (workflows, services, runs) and must show loading, errors and a cache, and the run history must refresh while the server runs workflows in the background.

| Option | What it does | Strengths | Weaknesses |
|---|---|---|---|
| **TanStack Query** | A request cache with states, invalidation, mutations and polling | The most complete; `refetchInterval` refreshes the run history without a WebSocket; orval generates its hooks | More concepts (query keys, invalidation) |
| **SWR** | The same idea, more minimal | Simple to learn; polling with `refreshInterval`; orval can generate its hooks | Mutations and invalidation less rich |
| **RTK Query** | The same role, inside Redux | Good if Redux is already there | Imposes Redux |
| `fetch` + `useEffect` | — | No dependency | Loading, errors and duplicate requests rewritten in every component |

**Decision (team decision):** TanStack Query or SWR.

### 7. Builder state

A workflow being built does not exist on the server yet, and its state is shared by several components (the list of nodes, the parameter panel, the key-path suggestions). It must also survive the redirect to a service's OAuth consent page.

| Option | What it does | Strengths | Weaknesses |
|---|---|---|---|
| **`useReducer` + Context** | Built into React | No dependency; enough for one screen | Persistence written by hand; a context change re-renders all its readers |
| **Zustand** | A small global store read through hooks | Light; its `persist` middleware saves to `sessionStorage` | One more dependency |
| **Redux Toolkit** | A central store with actions and reducers | Debugging tools, strict structure | Too heavy for one stateful screen |
| **Jotai** | State split into independent atoms | Fine-grained re-renders | Harder to organise |

**Decision (proposed):** `useReducer` + Context. The draft must then be saved by hand before the OAuth redirect (to `sessionStorage`, or as a draft on the server) and restored on the return route.

### 8. Forms

The client has fixed forms (registration, login) and forms whose fields depend on the action or reaction chosen, which are only known when the server describes them.

| Option | What it does | Strengths | Weaknesses |
|---|---|---|---|
| **React Hook Form** | Handles values, errors and submission without re-rendering on every keystroke | Fast; resolvers for Zod and others; handles dynamic fields | An API (`register`, `Controller`) to learn |
| **TanStack Form** | The same role, with deep typing | Consistent with TanStack Query | Younger, fewer resources |
| **Formik** | The former standard | Known | Controlled inputs: the form re-renders on every keystroke |
| Native forms | `<form>` and React state | Nothing to learn | Per-field errors and dynamic fields rewritten by hand |

**Decision (proposed):** React Hook Form.

### 9. Client-side validation

The client shows an error under a field before sending, for the user's comfort only: the server stays the authority and validates the workflow when it is saved.

| Option | What it does | Strengths | Weaknesses |
|---|---|---|---|
| **Zod** | Schemas written in TypeScript, from which the type is inferred | Widely used; strong type inference; React Hook Form resolver | Dynamic parameters need a Zod schema built from the server's description |
| **Valibot** | The same idea, as separate functions | Much smaller bundle | Less used |
| **Yup** | An older schema library | Known | Weaker type inference |
| **Ajv** | Validates against JSON Schema | No translation if the server describes parameters in JSON Schema | Error messages to translate by hand; useless for fixed forms |

**Decision (proposed):** Zod. The format in which the discovery endpoint describes the parameters of an action or reaction must be agreed with the back end, since the client builds its Zod schemas from it.

### 10. Workflow editor

This is the core of the web client. It must build a chain of a trigger, reactions and at most one condition with two branches, with no nesting and no merge, and insert key paths such as `{{ trigger.subject }}` limited to the keys the previous nodes declare.

| Option | What it does | Strengths | Weaknesses |
|---|---|---|---|
| **Custom component** (vertical list and a fork) | Nodes stacked, the condition opening two columns | Matches the model exactly; easy to make keyboard and screen-reader accessible | Everything is written by the team (the structure is simple) |
| **React Flow (xyflow)** | A graph canvas: nodes, edges, zoom, drag and drop | Visual result | Built for free graphs: merges and nesting must be forbidden; a canvas is harder to make accessible |
| **dnd-kit** (a complement) | Accessible drag and drop (keyboard, announcements) | Reordering reactions from the keyboard | A complement, not an editor |
| **Rete.js** | A node-graph editor | Rich | Same issue as React Flow, heavier |

The key-path suggestions need an accessible combobox in every option.

**Decision (open):** a proof of concept must compare the custom component with React Flow, on keyboard use and on the effort to forbid what the model does not allow.

### 11. Styling and components

The hardest part of WCAG AA lies in interactive components (dialogs, menus, comboboxes, tabs): focus trapping, keyboard navigation, ARIA. The team should not write those from scratch.

| Option | What it does | Strengths | Weaknesses |
|---|---|---|---|
| **Tailwind + shadcn/ui** | Utility classes, and components copied into the project, built on Radix primitives | Radix handles focus, keyboard and ARIA; the copied code can be changed freely | Colour contrast still to check; updates applied by hand; long class lists in JSX |
| **React Aria Components** | Unstyled components from Adobe | Reference accessibility, including the combobox | All styling to write |
| **Mantine** | A complete styled library with hooks | Very productive, decent accessibility | Going beyond its theme costs more |
| **MUI** | Complete Material Design | Huge catalogue | Heavy; the product looks like Google's |
| **Chakra UI** | Components styled through props | Good accessibility | Recent v3 rewrite |

**Decision (proposed):** Tailwind + shadcn/ui. Its colour contrasts must be checked in the accessibility audit.

### 12. Internationalisation

Two languages are required end to end, so every text of the client goes through translation files, and the server must send error codes and translatable labels rather than finished sentences.

| Option | What it does | Strengths | Weaknesses |
|---|---|---|---|
| **react-i18next** | JSON translation files, a `t()` hook, plurals, lazy loading | The most used; works unchanged in React Native | A forgotten key goes unnoticed without a check |
| **Lingui** | Messages written in the code, extracted at build time (ICU format) | Extraction finds missing translations | One more build step |
| **react-intl (FormatJS)** | The ICU MessageFormat standard | Complete date and number formatting | Verbose API |

**Decision (proposed):** react-i18next. A test must compare the keys of the two languages, so a missing translation fails the CI.

### 13. Unit and component tests

The client's logic (the builder's reducer, the schemas built from the server's description) must be tested by tests that fail when it breaks.

| Option | What it does | Strengths | Weaknesses |
|---|---|---|---|
| **Vitest** | A test runner that reuses the Vite configuration | Fast; Jest-compatible API; no extra configuration with Vite | — |
| **Jest** | The former standard | Many resources | Painful configuration with Vite and ES modules |

Testing Library (tests components by role and label) and MSW (intercepts network requests to fake the API) are complements, not decided yet.

**Decision (proposed):** Vitest.

### 14. End-to-end tests

The flow from registration to the creation of an AREA must be shown live and in the CI, in both languages, on common browsers.

| Option | What it does | Strengths | Weaknesses |
|---|---|---|---|
| **Playwright** | Drives Chromium, Firefox and WebKit | [Three engines](https://playwright.dev/docs/browsers); traces and videos, usable as the fallback recording of the demo | — |
| **Cypress** | End-to-end tests inside the browser | Pleasant debugging interface | WebKit only behind an experimental flag; several origins in one test (an OAuth redirect) are harder |

An automatic WCAG check (`@axe-core/playwright`) can run in the same tests; not decided yet.

**Decision (proposed):** Playwright.

### 15. Lint and formatting

Several members write the same client, and the CI must refuse code that breaks the conventions.

| Option | Strengths | Weaknesses |
|---|---|---|
| **ESLint + Prettier** | The standard; plugins for React hooks and accessibility (`eslint-plugin-jsx-a11y`) | Two tools, heavier configuration, slower |
| **Biome** | One tool written in Rust, lint and format, very fast | Fewer rules; accessibility rules only partly covered |

**Decision (team decision):** Biome, or ESLint + Prettier.

### 16. Serving in production

The whole stack runs with Docker Compose. In development the Vite proxy puts the client and the API on one origin; production must do the same, so there is no CORS and the OAuth redirect URIs stay the same.

| Option | Strengths | Weaknesses |
|---|---|---|
| **nginx** (serves `dist/`, forwards `/api`) | Standard, fast | Verbose configuration |
| **Caddy** | Short configuration, automatic HTTPS | Less known |
| **The Go server serves `dist/`** (`embed`) | One container | Ties the client's deployment to the server's, while the subject wants them split |

**Decision (proposed):** nginx, in its own container.

### 17. Android client

The Android client is required. It must meet WCAG AA and the two languages too, and its technology decides what the web client can share.

| Option | Strengths | Weaknesses |
|---|---|---|
| **React Native (Expo)** | Reuses the generated API client, the data library, react-i18next and the translation files | Accessibility less fine-grained than native; a JavaScript layer |
| **Kotlin + Jetpack Compose** | Native, Android's own accessibility | Nothing shared; client generated with openapi-generator; translations duplicated |
| **Flutter** | One UI code base, fast | Dart; nothing shared with the web client |

**Decision (team decision):** to decide with the team.

## Practical evidence

No proof of concept has been written yet, so every cell above comes from documentation. The template asks for options tried, not only read about: before this page moves to **Decided**, these must be built and linked here.

- **Workflow editor**: the custom component and React Flow, each building a trigger, two reactions and a condition, used from the keyboard only.
- **Typed API client**: orval and openapi-typescript run on `back/openapi.yaml`, with the code each one generates for the same endpoint compared.
- **Server data**: TanStack Query and SWR on the run history, with polling and a mutation that enables a workflow.
- **Lint**: Biome and ESLint + Prettier on the same code, with the accessibility rules each one reports.

## Choice

| Need | Choice | Status |
|---|---|---|
| UI library | React | Proposed |
| Build tool | Vite | Proposed |
| Language | TypeScript (`strict`) | Proposed |
| Routing | React Router, without framework mode | Proposed |
| Typed API client | orval, or openapi-typescript + openapi-fetch | Team decision |
| Server data | TanStack Query, or SWR | Team decision |
| Builder state | `useReducer` + Context | Proposed |
| Forms | React Hook Form | Proposed |
| Validation | Zod | Proposed |
| Workflow editor | — | Open |
| Styling and components | Tailwind + shadcn/ui | Proposed |
| Internationalisation | react-i18next | Proposed |
| Unit tests | Vitest | Proposed |
| End-to-end tests | Playwright | Proposed |
| Lint and formatting | Biome, or ESLint + Prettier | Team decision |
| Serving in production | nginx | Proposed |
| Android client | — | Team decision |

**What we give up:** React leaves many choices to the team (routing, data, forms), so the client is a set of libraries to keep consistent rather than one framework. With `useReducer` + Context, persisting the builder's draft across the OAuth redirect is code the team writes and tests itself.

## Revisions

- 2026-11-25 – First draft: options compared from documentation, proofs of concept still to build.