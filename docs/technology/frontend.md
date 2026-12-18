# Front end – technology selection

- **Status:** Draft
- **Date:** 2026-11-25
- **Authors / defended by:** Tristan Fragnaud

## Need

The web client is the only place where workflows are built. It must let a user register, log in (local account and OIDC), connect services through OAuth2, build a workflow (a trigger, one or more reactions, at most one condition with two branches that never merge), and follow its runs. Business rules stay on the application server: the client shows what the server validates, it never decides.

The constraints that shape the choice:

- **No full-stack framework**: client and server stay split, so each side is owned against the API description.
- **WCAG AA**: the web client is audited, so keyboard focus, ARIA roles and contrast must hold on every screen.
- **Two languages, end to end**: from registration to the creation of an AREA, including the server's error messages and the labels of the services.
- **An Android client exists too**: it lists, enables, disables and monitors workflows. Its technology changes how much the web choice can be reused.
- **Docker Compose**: the web client is built into static files and served by a container of the stack.
- **API description**: `back/openapi.yaml` is written by hand before the handlers, and the back end generates its Go server code from it with [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen). The client generates its typed API client from the same file.

Each need below says why AREA has it, what each option does, and the option proposed. Every decision is **proposed**: the author's pick, to be confirmed by the team.

## Criteria

| Criterion | Why it matters here | How it was measured |
|---|---|---|
| Security | The client renders data from third-party services (email subjects, issue titles), so it must not turn them into HTML; its dependencies must be audited | Documentation read; `npm audit` runs in the CI ([`ci.md`](ci.md#web-dependencies-npm-audit)) |
| Fit with the requirements | Builder, WCAG AA, two languages, no full-stack framework | Documentation read; workflow editor built (§10) |
| Team knowledge and learning curve | Several members work on the client against the same contract | Not measured yet: must be asked to the team |
| Ecosystem and maintenance | The project lasts several months and the libraries must stay maintained | Documentation and repositories read |
| Testing and tooling | The end-to-end flow must be shown live and in the CI | Documentation read |
| Reuse by the Android client | Sharing the API client and the translations halves the work | Depends on the mobile choice (see §15) |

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

**Decision (proposed):** orval.

### 6. Server data

Every screen loads data (workflows, services, runs) and must show loading, errors and a cache, and the run history must refresh while the server runs workflows in the background.

| Option | What it does | Strengths | Weaknesses |
|---|---|---|---|
| **TanStack Query** | A request cache with states, invalidation, mutations and polling | The most complete; `refetchInterval` refreshes the run history without a WebSocket; orval generates its hooks | More concepts (query keys, invalidation) |
| **SWR** | The same idea, more minimal | Simple to learn; polling with `refreshInterval`; orval can generate its hooks | Mutations and invalidation less rich |
| **RTK Query** | The same role, inside Redux | Good if Redux is already there | Imposes Redux |
| `fetch` + `useEffect` | — | No dependency | Loading, errors and duplicate requests rewritten in every component |

**Decision (proposed):** SWR, with its hooks generated by orval.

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
| **Custom component** (vertical list and a fork) | Nodes stacked, the condition opening two columns | Matches the model exactly; easy to make keyboard and screen-reader accessible | Everything is written by the team, zoom and edges included; the visual result the team wants costs the most work here |
| **React Flow (xyflow)** | A graph canvas: nodes, edges, zoom, drag and drop | The visual result the team wants; custom nodes are plain React components; labels of its own controls are configurable (`ariaLabelConfig`) | Built for free graphs: merges and nesting must be forbidden; a canvas is harder to make accessible |
| **dnd-kit** (a complement) | Accessible drag and drop (keyboard, announcements) | Reordering reactions from the keyboard | A complement, not an editor |
| **Rete.js** | A node-graph editor | Rich | Same issue as React Flow, heavier |

The key-path suggestions need an accessible picker in every option.

**Decision (decided):** React Flow (`@xyflow/react` 13.1.0, MIT), used as a drawing surface only. Its two weaknesses are closed by how it is used, so it keeps the guarantees the custom component offered:

- **Only what the model allows is drawn.** The user never drags a node or draws an edge (`nodesDraggable`, `nodesConnectable` and `elementsSelectable` are `false`): the positions are computed from the draft (`front/web/src/workflows/builder/layout.ts`), and a step is added through "+" buttons whose menu offers the condition only at the end of the chain, once. A merge or a nested condition cannot be built.
- **The keyboard and screen readers use plain elements.** React Flow's own node focus is off (`nodesFocusable`, `edgesFocusable`); every node holds real `<button>`s, laid out in the order the server walks the workflow, so Tab follows the workflow. The parameters are a standard form in a side panel, and the key paths are inserted from a menu (Radix `DropdownMenu`), not a combobox. The labels of the zoom controls are translated through `ariaLabelConfig`.

Observe it: `npx vitest run src/workflows/builder/BuilderPage.test.tsx -t "keyboard only"` builds the MVP workflow with Tab, the arrow keys and Enter, and checks the body of the `POST /workflows` it sends. Making the canvas draggable would be a revision of this decision, since the layout rules (`then` on the left, `else` on the right, no overlap: `layout.test.ts`) would no longer hold.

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

### 15. Android client

The Android client is required. It must meet WCAG AA and the two languages too, and its technology decides what the web client can share.

| Option | Strengths | Weaknesses |
|---|---|---|
| **React Native (Expo)** | Reuses the generated API client, the data library, react-i18next and the translation files | Accessibility less fine-grained than native; a JavaScript layer |
| **Kotlin + Jetpack Compose** | Native, Android's own accessibility | Nothing shared; client generated with openapi-generator; translations duplicated |
| **Flutter** | One UI code base, fast | Dart; nothing shared with the web client |

**Decision (proposed):** React Native, which reuses the orval client, SWR, react-i18next and the translation files of the web client. The prototype below measured three of its four go/no-go criteria; for the fourth, TalkBack read the screen and its details are left to the accessibility audit. The choice stays proposed until that audit is done.

**What the prototype measured (2026-12-16).** The prototype of ARE-178 is one screen in `front/mobile/` (Expo 58.1.3, React Native 0.88.2, React 19.3.0). It takes the server address, logs in, asks who the session is, lists the workflows, switches one, and prints every answer in a probe log. It ran on one phone, a Fairphone 6 with /e/OS (Android 16), over USB. Four criteria were set before it was built:

| Criterion | Result |
|---|---|
| 1. The session cookie holds | Met over HTTPS, on the deployment: kept, sent back, survives the app process being killed, refused after the logout. Over `http`, with `Secure`, it is not sent back |
| 2. An APK builds in Docker, without EAS | Met for the build; the Compose service is not written |
| 3. TalkBack reads the list screen | It reads the screen; the details (labels, reading order, states) are left to the accessibility audit |
| 4. The orval client works unchanged | Met |

**1. The session cookie.**

- **Over `http` with the real server, the cookie is not sent back.** The app was pointed at `http://localhost:8080`, which the phone reaches through `adb reverse tcp:8080 tcp:8080`. The login succeeds, and `GET /api/users/me` answers `401 auth.session_required` right after it. The cookie of [decision 0008](../decisions/0008-keep-sessions-in-the-database-behind-an-httponly-cookie.md) carries `Secure`, which asks the client to send it over HTTPS only.
- **Without `Secure`, it holds.** In an isolated copy of the server where `Secure: true` of `back/cmd/api/internal/routes/sessions/sessions.go` is `false` (the only difference between the two runs), the same sequence gives `200`. After the app process is killed (`adb shell am force-stop dev.area.mobile`) and the app reopened, the check made at launch, `GET /api/users/me`, still gives `200`. After **Log out** and another kill and reopening, it gives `401`.
- **Over HTTPS, it holds.** The app was pointed at `https://area.eperoz.fr`, the deployment of the README. Its certificate is issued by Let's Encrypt, so Android trusts it with nothing installed on the phone. The login succeeds and `GET /api/users/me` answers `200` right after it. After the app process is killed (`adb shell am force-stop dev.area.mobile`; no process is left, and the reopened app has a new one) the check made at launch, `LAUNCH GET /api/users/me`, still gives `200`. After **Log out**, another kill and reopening, it gives `401 auth.session_required`. This is the cookie of `sessions.go`, with `Secure`; the `Set-Cookie` header of the deployment itself was not read, because the login was made by the app.
- **Not measured: a session of 7 days on the phone.** The answer of the login gives an `expiresAt` 7 days after the login, as the `Max-Age=604800` of the cookie does; whether the phone keeps the cookie that long was not tested.
- **Limits.** One phone and one Android version. The React Native documentation warns that "Cookie based authentication is currently unstable" ([Networking](https://reactnative.dev/docs/network)); it did not show here, on Android, in these steps.
- **Prototype only.** `front/mobile/app.json` allows clear text traffic (`usesCleartextTraffic`) so that `http://localhost` works; the app that ships must not.

How to observe it:

1. Start the stack as the README says, create an account, run `adb reverse tcp:8080 tcp:8080`, and install the APK (point 2 below).
2. Open the app, enter `http://localhost:8080`, touch **Save address and check**, enter the account, touch **Log in**, then **Who am I**.
3. Read the answers with `adb logcat -d -s ReactNativeJS:V | grep PROBE`: the `GET /api/users/me` line ends with `401`.
4. For the variant, change `Secure: true` to `Secure: false` in `sessions.go`, run `docker compose up -d --build api`, and repeat step 2. After `adb shell am force-stop dev.area.mobile` and reopening the app, the line `LAUNCH GET /api/users/me` ends with `200`. Put the line back afterwards, and never commit it.
5. For HTTPS, no local stack, no `adb reverse` and no change of the server: create an account on `https://area.eperoz.fr`, open the app, enter that address, touch **Save address and check**, enter the account, touch **Log in**, then **Who am I**. Run `adb shell am force-stop dev.area.mobile`, reopen the app, and read `adb logcat -d -s ReactNativeJS:V | grep PROBE`: the line `LAUNCH GET /api/users/me` ends with `200`. Touch **Log out**, kill and reopen again: it ends with `401`. The probe writes `200` for any successful answer, not the real status (`describe` in `App.tsx`). For `GET /api/users/me` the contract gives `200` as its only success, so that line is exact; the `POST /api/sessions` and `DELETE /api/sessions/current` lines say `200` where the contract gives `201` and `204`. The `401` lines are real statuses.

**2. The APK.** Gradle ended with `BUILD SUCCESSFUL in 7m 9s` with the Android SDK layer cached, for a release APK of about 21 MB (20,981,400 bytes in the build measured), arm64 only, signed with the debug key of the Expo template, which installs and runs on the phone. The JDK is 17 and the SDK pieces are `platforms;android-37`, `build-tools;37.0.0`, `ndk;27.1.12297006` and `cmake;3.30.5` (see `front/mobile/Dockerfile`). Three limits:

- A first attempt with no limit made the computer run out of memory. The build that works limits the container (`--memory 5g --memory-swap 7g --cpuset-cpus 0-3`) and Gradle (`--no-parallel`, Kotlin compiler in the Gradle process). A second attempt lost its Gradle daemon during the R8 step; the options above avoid it, and the cause was not established.
- The Dockerfile accepts the Android SDK license for the image (`sdkmanager --licenses`) and downloads the command line tools from an address with no version or checksum, so that step is not pinned.
- The machine used has no BuildKit, so Gradle downloads its dependencies again at each build, and the Compose service that builds the APK is not written (ARE-115).

How to observe it, from `front/mobile/`:

```sh
docker build --memory 5g --memory-swap 7g --cpuset-cpus 0-3 --target build -t area-mobile-poc:apk-build .
docker create --name area-apk area-mobile-poc:apk-build
docker cp area-apk:/app/android/app/build/outputs/apk/release/app-release.apk .
docker rm area-apk
adb install -r app-release.apk
```

The build ends with `BUILD SUCCESSFUL`, and `adb install` prints `Success`.

**3. TalkBack.** TalkBack (`app.talkbackfoss`) was turned on and read the screen on the phone, as observed by the author of the prototype. The details were not checked: the voice installed (eSpeak) was too poor to compare what it said with the screen, and the prototype is not the screen that ships. They are left to the accessibility audit of the real screens (`docs/accessibility/audit.md`), which can read what the app exposes to TalkBack from the accessibility tree (`adb shell uiautomator dump`: the `text`, `content-desc` and `checked` of each node) and listen with an intelligible voice.

**4. The orval client.** The 10 files orval generates from `back/openapi.yaml` are the same, byte for byte, as those of the web client. The only code added is `front/mobile/src/api/fetcher.ts`, 43 lines, which puts the server address before each path (`servers: [{url: /api}]` is relative) and throws an error carrying the problem document on a response outside 2xx. Login, `GET /api/users/me`, the list and `PATCH /api/workflows/{id}` went through it on the phone.

How to observe it:

```sh
diff -r front/web/src/api/generated front/mobile/src/api/generated   # prints nothing
cd front/mobile && npm install && npm run typecheck                    # exits 0, TypeScript 6.0.3
```

**5. SWR polling.** The design polls the list every 5 seconds, and a run every second while its status is `queued` or `running`, and stops when it is `succeeded` or `failed`. SWR 2.5.1, the version of the prototype and of the web client, was run in Node with a simulated browser (React 19.3.1, jsdom 31.0.1, Node v26.15.0). What it does on a phone is **not measured**.

- **A function that returns 0 stops the polling.** With a status that goes `queued`, `running`, `running`, `succeeded`, there were 4 requests in one second and none after the last one. The function is called with `undefined` before the first answer, then with the latest data after each request.
- **A re-render does not restart it.** After the stop, re-rendering with the same function, with a new function and with a new options object made 0 new requests.
- **The function must not return 0 while the data is `undefined`.** One returning 50 gave 12 requests in 600 ms; one returning 0 for `undefined` and 50 afterwards gave 1: the polling never started. The function returns the interval while the data is `undefined`.
- **At one second, SWR's deduplication halves the rate.** With `refreshInterval: 1000` and the default `dedupingInterval` (2000 ms), the requests went at +2, 2006, 4011 and 6015 ms, one every two seconds. With `dedupingInterval: 0` they went at +3, 1005, 2007, 3008 and 4011 ms. The run screen needs a `dedupingInterval` under 1000 ms; the 5 seconds of the list are not affected.
- **Not measured: the app in the background.** In SWR 2.5.1 the default `isVisible` (`config-context-ext53wcz.mjs`) returns `true` unless `document.visibilityState` is `hidden`, so outside a browser, where there is no `document`, it returns `true`. Read from that code, nothing stops the polling when the app goes to the background, and the app must tell SWR when it does (the `isVisible` option) and when it comes back (`initFocus`, [SWR on React Native](https://swr.vercel.app/docs/advanced/react-native)). To measure on a phone, with the real list screen.

How to observe it, from the root of the repository (the script loads React, SWR and jsdom from `front/web/node_modules`):

```sh
cd front/web && npm install && cd ../..
node front/mobile/measurements/swr-polling.cjs
```

It prints, within a few milliseconds:

```text
1. A function returning 0 stops the polling
   requests in 1000 ms: 4 (statuses queued, running, running, succeeded)
   data given to the function, in order: undefined | running | running | succeeded
2. Three re-renders after the stop (same function, new function, new options): new requests = 0
3. function returning 50 for undefined and for running: requests in 600 ms = 12
3. function returning 0 for undefined, 50 afterwards: requests in 600 ms = 1
4. refreshInterval 1000, default dedupingInterval: requests in 6500 ms = 4 at +ms 2, 2006, 4011, 6015
4. refreshInterval 1000, dedupingInterval 0: requests in 4500 ms = 5 at +ms 3, 1005, 2007, 3008, 4011
```

### 16. Linter

The compiler checks types, not the defects that matter most here: third-party data rendered as HTML, a promise nobody awaits (an enable button that fails silently), a clickable `<div>` a keyboard cannot reach, a sentence left in English in the JSX. A linter catches them on every commit and in the CI, before review.

| Option | What it does | Strengths | Weaknesses |
|---|---|---|---|
| **ESLint + typescript-eslint** (with `eslint-plugin-react`, `react-hooks`, `jsx-a11y`, `i18next`) | The JavaScript linter, extended by plugins; type-aware rules run the TypeScript compiler | The reference: every rule of the other two is a port of one of its plugins; any plugin exists | Slow and heavy; its plugins lag behind its releases (see below) |
| **Biome** | Linter and formatter in one Rust binary, with its own type inference | One tool, one config file, fast; replaces Prettier too | Its type-aware rules are in `nursery` (unstable); its inference misses some cases |
| **Oxlint** (with `oxlint-tsgolint` for type-aware rules) | Linter in Rust re-implementing the ESLint rules; type-aware rules run on `typescript-go` | Same rule names as ESLint and its plugins; very fast; [type-aware mode stable since July 2026](https://oxc.rs/blog/2026-07-22-type-aware-linting-stable); can load ESLint plugins written in JavaScript (`jsPlugins`) | Younger; not every ESLint plugin is ported; formatting is a separate tool |

**Benchmark.** A throwaway React 19 + TypeScript project (not part of the repository) holds 20 files, each with one defect the web client can really make, plus 3 clean files that must produce no finding. Each linter ran with its recommended preset plus the rules matching the 20 defects, where they exist. Machine: Intel i7-1355U, 12 threads, Node 26.13.1. Versions: ESLint 9.39.5, typescript-eslint 8.74.0, eslint-plugin-react 7.37.5, eslint-plugin-react-hooks 7.1.1, eslint-plugin-jsx-a11y 6.10.2, eslint-plugin-i18next 6.1.5, Biome 2.6.9, Oxlint 1.96.0, oxlint-tsgolint 7.0.2009, TypeScript 6.0.3.

| # | Defect | Why it matters for AREA | ESLint | Biome | Oxlint |
|---|---|---|---|---|---|
| 1 | `dangerouslySetInnerHTML` with an email body | XSS through third-party data | ✅ | ✅ | ✅ |
| 2 | Promise not awaited (`enableWorkflow(id);`) | An API failure is swallowed | ✅ | ✅ (`nursery`) | ✅ |
| 3 | `async` function passed to `onClick` | Same, inside a handler | ✅ | ❌ | ✅ |
| 4 | Missing `useEffect` dependency | Stale data on screen | ✅ | ✅ | ✅ |
| 5 | Hook called after an early `return` | Crash on re-render | ✅ | ✅ | ✅ |
| 6 | `<img>` without `alt` | WCAG AA | ✅ | ✅ | ✅ |
| 7 | Clickable `<div>` without keyboard handler | WCAG AA | ✅ | ✅ | ✅ |
| 8 | `<label>` not tied to its input | WCAG AA | ✅ | ✅ | ✅ |
| 9 | List item without `key` | Wrong node updated in the builder | ✅ | ✅ | ✅ |
| 10 | `target="_blank"` without `rel` | Tab-nabbing | ✅ | ✅ | ✅ |
| 11 | Explicit `any` | Generated API types bypassed | ✅ | ✅ | ✅ |
| 12 | Unused variable | Dead code | ✅ | ✅ | ✅ |
| 13 | `eval` on a user expression | Code execution | ✅ (`no-eval` added, not in the preset) | ✅ | ✅ |
| 14 | `==` instead of `===` | Coercion bugs | ✅ | ✅ | ✅ |
| 15 | `switch` on the node kind missing `condition` | A node kind added later is forgotten | ✅ | ✅ (`nursery`) | ✅ |
| 16 | English sentence written in the JSX | Second language broken | ✅ | ✅ | ✅ |
| 17 | `??` on a value that is never null | Dead branch hiding a wrong type | ✅ | ✅ | ✅ |
| 18 | Member access on the `any` of `res.json()` | Unchecked server response | ✅ | ❌ | ✅ |
| 19 | `autoFocus` | WCAG AA | ✅ | ✅ | ✅ |
| 20 | `console.log` of an OAuth token | Secret in the browser console | ✅ | ✅ | ✅ |
| | **Detected** | | **20/20** | **18/20** | **20/20** |
| | **Findings on the 3 clean files** | | 0 | 0 | 0 |

ESLint's `strictTypeChecked` preset also flagged a number in a template string (`` `HTTP ${res.status}` ``) twice in clean code: a style rule to configure, not a defect.

Speed on the same project copied 50 times (1,250 files, 13,350 lines, larger than the web client is expected to get), median of 5 runs after a warm-up. Each run reported the expected number of findings (50 × the findings of one copy), so every file was linted.

| Run | Wall time | Peak memory |
|---|---|---|
| ESLint, type-aware | 10.86 s | ~1.2 GB |
| ESLint, type-aware, `--cache`, nothing changed | 0.79 s | ~265 MB |
| ESLint, syntax rules only | 5.63 s | ~660 MB |
| Biome, `types` domain on | 0.20 s | ~135 MB |
| Oxlint, `--type-aware` | 0.28 s | ~180 MB |
| Oxlint, syntax rules only | 0.07 s | ~138 MB |

| | ESLint | Biome | Oxlint |
|---|---|---|---|
| npm packages installed (React and TypeScript included) | 283 | 7 | 9 |
| `npm audit` | 0 vulnerabilities | 0 | 0 |
| Config lines for the benchmark | 28 | 18 | 30 |
| TypeScript versions accepted | `>=4.8.4 <6.1.0` (typescript-eslint peer range): TypeScript 7 refused | Does not use `tsc` | `tsgolint` embeds TypeScript 7 |
| Latest major usable | No: `npm i eslint@10 eslint-plugin-jsx-a11y` fails with `ERESOLVE` (jsx-a11y and react accept ESLint ≤ 9), and npm marks ESLint 9.39.5 as no longer supported | Yes | Yes |

**Decision (proposed):** Oxlint with type-aware rules. It caught all 20 defects with no false positive, like ESLint, about 40 times faster (0.28 s vs 10.86 s) with 9 packages instead of 283, and it does not pin the project to TypeScript 6 or to an unsupported ESLint. Biome is the lighter all-in-one tool but missed two defects the client will meet (a promise passed to `onClick`, the `any` of `res.json()`), and its type-aware rules are still unstable. A plugin Oxlint lacks can be loaded through `jsPlugins` before falling back to ESLint. Formatting is a separate choice (Prettier or `oxfmt`).

## Practical evidence

The linter (§16) was measured on a throwaway benchmark and the workflow editor (§10) is built; the Android client (§15) has a prototype that measured part of its criteria; every other cell above still comes from documentation. The template asks for options tried, not only read about: before the rest of this page moves to **Decided**, these must be built and linked here.

- **Workflow editor**: built. The builder (`front/web/src/workflows/builder/`) builds the MVP workflow, a trigger, a condition and two reactions, from the keyboard only, in a Vitest test (§10) and in a headless Chrome run against the Compose stack: the workflow saved (`201`) is read back identical through `GET /workflows/{id}`.
- **Typed API client**: orval run on `back/openapi.yaml`, generating the types and the SWR hooks of one endpoint.
- **Server data**: SWR on the run history, with polling and a mutation that enables a workflow.
- **Android client**: built as a prototype (§15), a screen that logs in, lists the workflows and switches one through the same orval client as the web client. react-i18next and the translation files were not tried on it.

## Choice

| Need | Choice | Status |
|---|---|---|
| UI library | React | Proposed |
| Build tool | Vite | Proposed |
| Language | TypeScript (`strict`) | Proposed |
| Routing | React Router, without framework mode | Proposed |
| Typed API client | orval | Proposed |
| Server data | SWR | Proposed |
| Builder state | `useReducer` + Context | Proposed |
| Forms | React Hook Form | Proposed |
| Validation | Zod | Proposed |
| Workflow editor | React Flow, as a drawing surface (§10) | Decided |
| Styling and components | Tailwind + shadcn/ui | Proposed |
| Internationalisation | react-i18next | Proposed |
| Unit tests | Vitest | Proposed |
| End-to-end tests | Playwright | Proposed |
| Android client | React Native | Proposed |
| Linter | Oxlint, type-aware | Proposed |

**What we give up:**

- React leaves many choices to the team (routing, data, forms), so the client is a set of libraries to keep consistent rather than one framework.
- With `useReducer` + Context, persisting the builder's draft across the OAuth redirect is code the team writes and tests itself.
- SWR has fewer mutation and invalidation tools than TanStack Query, so refreshing the lists after enabling or deleting a workflow is done with its `mutate` function, by hand.
- React Flow is one more dependency, with its own store (Zustand) and stylesheet (`@xyflow/react/dist/style.css`). The builder page is loaded on demand, so the other pages do not pay for it: `npm run build` gives a `BuilderPage` chunk of 319.94 kB (109.34 kB gzipped) and 16.03 kB of CSS, apart from the main bundle (593.40 kB, 190.00 kB gzipped).
- Its tests need two browser APIs jsdom lacks, `ResizeObserver` and `DOMMatrixReadOnly`, stubbed in `front/web/src/test/setup.ts`; whether the canvas fits on screen is only seen in a real browser.
- The canvas features the builder turns off (dragging, drawing edges) are paid for in the bundle without being used.
- Oxlint has fewer plugins than ESLint: a rule found only in an ESLint plugin is loaded through `jsPlugins`, or goes without.
- The Android client needs the Android SDK, JDK 17 and about 7 minutes of Gradle to build an APK (§15, 4 cores and 5 GB), so a change reaches the phone only after a rebuild; a development build that reloads the code is not tried.
- The Android client keeps the session cookie of [decision 0008](../decisions/0008-keep-sessions-in-the-database-behind-an-httponly-cookie.md), which is `Secure`: the phone needs an HTTPS address of the server, which the deployment at `https://area.eperoz.fr` has (ARE-180); the local stack answers in plain `http` on `127.0.0.1`, where the cookie is not sent back, so the screens are developed against the deployment; and a release build allows clear text only in the prototype.

## Revisions

- 2026-11-25 – First draft: options compared from documentation, proofs of concept still to build.
- 2026-12-02 – Linter added (§16): ESLint, Biome and Oxlint benchmarked on 20 seeded defects and 1,250 files.
- 2026-12-09 – Forms, validation and components in use on the sign-up and login screens: React Hook Form 7.93.0 with Zod 4.6.7, imported from `zod/mini` (the production bundle is 495 kB instead of 559 kB with the full `zod`), and the shadcn/ui `Button`, `Input` and `Label` on its neutral theme. Two values of that theme failed WCAG AA 1.4.11 against white and are darkened in `front/web/src/index.css`: the outline of an input (1.26:1, now 3.36:1) and the focus ring (1.54:1, now 3.71:1).
- 2026-12-14 – Workflow editor (§10) decided: React Flow instead of a custom component, at the team's request for the canvas look; dragging and drawing edges stay off, so the model's limits and keyboard access hold. Bundle sizes measured.
- 2026-12-16 – Android client (§15): a prototype in `front/mobile/`, run on a Fairphone 6, shows that the orval client works unchanged and that an APK builds in Docker without EAS. The session cookie is not sent back over `http` while it is `Secure`, and holds without `Secure`; HTTPS and TalkBack are not measured yet, so the choice stays Proposed.
- 2026-12-16 – Android client (§15), later the same day: TalkBack read the screen on the phone, and its details are left to the accessibility audit. SWR 2.5.1 polling measured in Node (§15, point 5): a function returning 0 stops it, it must not return 0 while the data is `undefined`, and the default deduplication halves a one-second poll. The app in the background is not measured. The choice stays Proposed until the HTTPS test and the audit are done.
- 2026-12-16 – Android client (§15), HTTPS: on the deployment `https://area.eperoz.fr` the real `Secure` cookie is kept, sent back, survives the app process being killed and is refused after the logout (point 1). The local stack stays in plain `http`, where the cookie is not sent back. The choice stays Proposed until the accessibility audit is done.
