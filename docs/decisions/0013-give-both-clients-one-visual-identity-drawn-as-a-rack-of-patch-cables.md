# 0013 – Give both clients one visual identity, drawn as a rack of patch-cabled modules

- **Status:** Proposed
- **Date:** 2026-12-19
- **Defended by:** Esteban
- **Linear:** ARE-201

## Context

The web client and the Android client must look like one product, and neither has a visual identity. Facts read on 2026-12-19 at commit `ba0fa61` of `main`:

- **The web theme is the neutral one of shadcn/ui, light only, and no font is named.** `git grep -n 'light only' ba0fa61 -- front/web/src/index.css` prints line 6, and `git grep -q 'font-family' ba0fa61 -- front/web/src/index.css front/web/index.html` exits 1 (no match).
- **The frame of every logged-in page has no way back to the workflow list.** `git grep -n 'AREA' ba0fa61 -- front/web/src/session/AppShell.tsx` prints line 35, `<span className="text-lg font-bold tracking-tight">AREA</span>`: plain text. `git grep -q -e '<Link' -e '<nav' -e 'NavLink' ba0fa61 -- front/web/src/session/AppShell.tsx` exits 1: the frame holds no link and no navigation.
- **The Android client has no design.** `git ls-tree -r --name-only ba0fa61 front/mobile` prints only `front/mobile/.gitkeep`.
- **A list row can show the services of its workflow.** `GET /api/workflows` answers a `WorkflowPage` whose `items` are `Workflow` objects, and a `Workflow` requires its `definition` (`back/openapi.yaml`, lines 1027 and 1100 to 1107).

The brief, from the member who owns the Android client: a tone for developers, original, not the look every generated interface shares; a dark theme from the start; the same identity on web and Android, each with the gestures of its platform. Both clients must meet WCAG AA, in two languages.

## Why this deserved a record

The identity decides the palette, the fonts, the shapes of the builder canvas, the logo and the shell of both clients. It is cheap to change before any screen uses it and costly after: every restyled screen would be restyled again. It affects the web members (shell, builder layout), the Android member (theme) and the accessibility audit (contrast of the palette).

## Options considered

Each option was drawn as pictures of the same screens (web workflow list, web builder, Android list and run), in a light and a dark theme, and compared on a private working canvas. Only the kept option is committed (`images/`); the others are described here by their idea. The cons marked "my reading" are the author's, not the team's.

**How the choice was made.** A first round drew four directions: Patch (services as sockets joined by a cable), Greenbar (line-printer paper), Signage (transit signs) and Wayfinding (Signage reworked as a transit map, in a green and a blue palette). The member judged the result still too close to the look of a generated interface, after an outside review of the pictures named its tells: a near-black dark theme with one bright green accent, a subtitle that explains the page, square status icons, two-letter initials in place of logos and a builder canvas with nothing around its nodes. A second round drew three other concepts with those faults fixed. The team then voted for the third, the rack.

### Option 0 – Keep the neutral theme and add a link home

- Pros: no work; the web members already know shadcn/ui.
- Cons: it fixes only the missing link, leaves the look the brief rejects, and gives the Android client nothing to start from.

### Option A – Signalétique (a metro map)

A workflow is a coloured line, one colour per workflow out of five; the service logos sit on its stops; the `else` branch is a dashed line ending on a terminus bar. Overpass and Overpass Mono, on warm grey paper (`#F5F5F2`) and a neutral slate dark theme (`#121315`).

- Pros: the line is easy to read in a list, and a row is told from its neighbours by its colour.
- Cons (my reading): it draws the builder from left to right, which revises the column layout of today's builder, and it needs five line colours that each hold their contrast on three backgrounds.

### Option B – Blueprint (a git graph)

One-pixel rules, 2 px corners, a dot grid under the editor, a drawing's title block, statuses written as CI badges (`pass`, `fail 403`). Archivo Narrow and Sometype Mono, on a pale vellum (`#F3F6FB`) and a blue cyanotype dark theme (`#0A2A5A`).

- Pros: the closest to a developer's tools, and its vertical lanes keep today's column layout.
- Cons (my reading): small monospace labels are one of the commonest marks of a generated interface, and the picture relied on a command bar the API does not offer.

### Option C – A rack of modules joined by patch cables

Every step is a module with two screws and a recessed logo; modules are joined by cables between jacks, and a cable carries a label (`out push, in post`); a status is a lamp and a word on a small dark glass; buttons are keys with a darker bottom edge. Chivo and Chivo Mono, on brushed aluminium (`#D6D6D0`) and a matte black dark theme (`#161615`).

- Pros: the most distinctive of the three, built from a metaphor the product really has (one output wired to one input), and the one chosen by the team's vote.
- Cons: the most to build (modules, jacks, cables, rails). Its dark theme, a near-black ground with a single warm accent, is a common look; it is kept because the accent is reserved for one meaning (below). How it behaves on a phone is not measured.

## Decision

**Take option C as the visual identity of the web and the Android clients, in a light and a dark theme, with Chivo and Chivo Mono.** The main reason: a workflow is one trigger, a list of reactions and one optional condition with a `then` list and an `else` list, and its definition cannot express a merge or a nesting ([workflow model](../architecture/workflow-model.md)). A stack of modules, one cable from each output to the next input and one module with two outputs draws exactly that, so the list, the builder, the run detail and the navigation use the same few parts, learned once.

### The vocabulary

| Element | Drawn as |
|---|---|
| A workflow | a patch: modules joined by cables |
| The trigger | a module with an output jack only |
| A reaction | a module with an input jack and an output jack |
| The condition | a module with one input and two output jacks, labelled `then` and `else` |
| The `then` branch | the cable that leaves the left jack, labelled `then`, going straight down to its modules when populated or ending loose beside a blank plate ("Nothing runs" with a capped jack) when empty |
| The `else` branch | the cable that leaves the right jack, labelled `else`, going to its modules when populated or ending loose beside a blank plate ("Nothing runs" with a capped jack) when empty (one branch may be empty, not both) |
| A cable | a near-white core with a dark outline in the light theme, a near-black core with a light outline in the dark one; its label reads `out <event>, in <step>`. **A cable is never orange** |
| A service on a module | its logo, in `ink`, in a recessed square; the pictures use the GitHub, Discord and Gmail marks of simple-icons 16.41.0, whose licence is CC0 for the code while the marks remain their owners' trademarks (read their brand guidelines before use in the product) |
| A workflow in a list | a mini patch between two logos: a dashed grey cable when disabled or blocked, a red core when the last run failed |
| A run on Android | modules stacked and joined by vertical cables; the cable under the failed step ends on a red loose plug; the steps that did not run are dimmed, with a dotted cable |
| The navigation | keys: the current page is sunk, with a lit green lamp on it |
| A switch | a rocker in a recessed slot: on, the knob sits right and a lamp is lit; off, the knob sits left and the lamp is an empty ring; blocked, the slot is dashed and the reason is written next to it |
| The logo | two jacks joined by an S-shaped cable, then the word `AREA` (Chivo bold, letter-spacing 0.04 em); on both clients it is a link to the workflow list |
| The edges of a screen | a perforated rail on each side of the list and of the canvas, as on a rack; it is decoration and carries no information |

The current page is also marked for assistive technology (`aria-current`), never by the sunk key alone.

### Statuses never rely on colour alone

A status is a readout on a small dark glass: a lamp, then the word. The glass keeps its own colours in both themes (`lcd` and the four `lcd-*` roles).

| Status | Drawn as |
|---|---|
| Succeeded | a green lamp, then `succeeded` |
| Failed | a red lamp, then `failed 403` (the code of the problem when there is one) |
| Running | an amber lamp, then `running` |
| Queued | an empty ring, then `queued` |

**Orange means one thing: a run is in progress.** `alt` is that colour, and nothing else uses it: not the cables, not the logo. In the pictures it shows inside a readout (`lcd-alt`); `alt` itself is for a running lamp or text drawn directly on a panel.

### The colours

`front/design/tokens.json` holds them, one set per theme:

| Role | Light | Dark | Used for |
|---|---|---|---|
| `ground` | `#D6D6D0` | `#161615` | page and canvas background |
| `surface` | `#E9E9E4` | `#232321` | module faces, panels, headers |
| `band` | `#CBCBC4` | `#2D2D2A` | table headers, recessed fields, pressed keys |
| `line` | `#AEAEA6` | `#3E3E3A` | dividers, the dot grid, the lower edge of a list row |
| `line-2` | `#5C5C56` | `#8E8E87` | borders of controls and modules, the `else` cable |
| `ink` | `#161615` | `#EDEDE8` | text, cable outlines |
| `ink-2` | `#42423D` | `#B3B3AC` | secondary text |
| `main` | `#1B1B1A` | `#EDEDE8` | the keys (primary buttons) |
| `on-main` | `#F1F1EC` | `#161615` | text on a `main` fill |
| `alt` | `#9E3A00` | `#FF7A2F` | a run in progress, and nothing else |
| `failure` | `#961A14` | `#FF8F86` | errors, a failed run |
| `ok` | `#177A34` | `#3FD27A` | a lit lamp |
| `relief` | `#000000` | `#9A9A93` | the dark bottom edge of a primary key |
| `cable` | `#F4F4EF` | `#161615` | the core of a cable |
| `lcd` | `#14140F` | `#14140F` | the glass of a readout |
| `lcd-ink`, `lcd-alt`, `lcd-failure`, `lcd-ok` | `#E8F0D0`, `#FFB35C`, `#FF9E94`, `#7FE0A0` | the same | text on that glass |

**Contrast is computed, not eyeballed.** The minimums are 4.5:1 for text ([WCAG 2.2, 1.4.3](https://www.w3.org/TR/WCAG22/#contrast-minimum)) and 3:1 for the parts of a control and the lines ([1.4.11](https://www.w3.org/TR/WCAG22/#non-text-contrast)); `ink` and `lcd-ink` are held to 7:1 by the team's own choice. The thresholds are taken from the standard, not re-read for this record. Observe it:

```bash
node front/design/check-contrast.mjs; echo "exit: $?"
```

It prints one line per pair, in both themes, and ends with `60 checks, 0 failed` and `exit: 0`. The tightest margins, measured on 2026-12-19: `alt` on `ground` in the light theme, 4.7:1 against 4.5, then `ok` on `band`, 3.3:1 against 3, then `failure` on `band`, 5.2:1 against 4.5. The script checks itself first: black on white must give 21:1 and `#777777` on white 4.48:1, or it exits 2.

To see it refuse, copy `tokens.json`, set `color.light.ink-2` to `#A0A0A0`, and pass the copy as the argument: `60 checks, 3 failed`, `exit: 1`. A colour that is not `#RRGGBB`, in any role, ends with exit 2 and names the key.

The script covers the palette, not the rendered pages: `docs/accessibility/audit.md` still measures the screens. It is not run by the CI yet.

### The fonts

**Chivo** for the interface and titles (regular and bold, sentence case) and **Chivo Mono** for the readouts, code, key paths and typed values. They are the working choice, to be confirmed in the refinement round.

Facts read at the source on 2026-12-19:

- Both are under the SIL Open Font License 1.1: `ofl/chivo/OFL.txt` and `ofl/chivomono/OFL.txt` of [google/fonts](https://github.com/google/fonts) open with "Copyright 2019 The Chivo Project Authors" and "licensed under the SIL Open Font License, Version 1.1".
- Both exist as npm packages: `npm view @fontsource/chivo version license` prints `version = '5.3.1'` and `license = 'OFL-1.1'`; `npm view @expo-google-fonts/chivo version license` prints `version = '0.4.2'` and `license = 'MIT AND OFL-1.1'`; the `chivo-mono` packages print the same versions and licences. How the fonts reach each client is decided with the implementation.
- Each is one variable file with a weight axis from 100 to 900 (the pictures use 400, 500 and 700). That the Android client can use the variable file, or needs one static file per weight, is **not yet verified**.
- Both files hold the French letters and marks tested (`àâäçéèêëîïôöùûüÿœæ`, their capitals, `«»’€`):

  ```bash
  curl -fsS -o Chivo.ttf 'https://raw.githubusercontent.com/google/fonts/main/ofl/chivo/Chivo%5Bwght%5D.ttf'
  curl -fsS -o ChivoMono.ttf 'https://raw.githubusercontent.com/google/fonts/main/ofl/chivomono/ChivoMono%5Bwght%5D.ttf'
  python3 -I -c "
  from fontTools.ttLib import TTFont
  for f in ('Chivo.ttf', 'ChivoMono.ttf'):
      c = TTFont(f).getBestCmap()
      print(f, [ch for ch in 'àâäçéèêëîïôöùûüÿœæÀÂÄÇÉÈÊËÎÏÔÖÙÛÜŸŒÆ«»’€' if ord(ch) not in c])
  "
  ```

  It prints `[]` for each file (`fontTools` comes from `pip install fonttools`).

### Where this departs from the Expo skills

The `expo-design-system` skill installed on the mobile prototype branch (not yet on `main`) says to "Build the palette from platform semantic colors" with a tiny brand set (`grep -n 'Build the palette from platform semantic colors' .claude/skills/expo-design-system/SKILL.md` prints line 67), and not to wrap a platform `Switch` (line 330). This identity does both: a palette of 19 fixed roles, and a switch of its own. The project documents win over a skill, and the difference is reported here.

- **Why.** The two clients must share one palette, and the contrast script can only check fixed values; colours that follow the device's wallpaper cannot be measured in advance. The skills are written mostly for iOS; the Android client is the only one here.
- **What it costs.** The Android client owns what the native `Switch` gives for free: the `switch` role and the checked state for TalkBack, and a touch target of at least 48 dp. The picture draws the switch 60 by 32 px; its target size is **not yet verified**.

### Shapes and sizes (**provisional**, until the refinement round)

Keys are 42 px high (34 px for the small size), with a 4 px radius, a 1 px border and a 4 px bottom edge. A module is 76 px high with two screws. The focus ring is a 2 px gap in the ground colour and a 3 px ring in `ink` (`0 0 0 2px ground, 0 0 0 5px ink`). The Android bottom bar holds three keys 62 px high.

### The pictures of the kept direction

![The design tokens in the light and the dark theme: the main colours with their contrast, the type specimen, keys, text field, switches, readouts, navigation keys, jacks, cables and rail.](images/0013-tokens.png)

![The web client: the workflow list in the light theme, with a mini patch per workflow, and the builder in the dark theme, with modules joined by cables, the else cable ending beside a blank plate, and the properties panel.](images/0013-web.png)

![The Android client: the workflow list and the run detail, each in the light and the dark theme.](images/0013-mobile.png)

### What this record leaves open

- The refinement round: density, icons and motion.
- The official logos of the services, which replace the marks of the pictures, and how they reach the clients.
- How the tokens reach `front/web/src/index.css` and the Android theme (generated or copied, and checked so they cannot drift).
- Which theme applies by default (the system setting or the light one) and where the choice is kept. The pictures show a toggle in the header.
- The "+" keys that add a step to the builder: the pictures draw the properties panel and the zoom keys, not these.
- How the rack decoration (rails, screws, inset glass) performs on a phone. Nothing is measured; if it is heavy, the decoration goes and the vocabulary stays.

## Consequences

**Easier**

- Both clients take their colours from one file, and a palette change that breaks a ratio fails `check-contrast.mjs`.
- The frame of every page gets a link home and a visible navigation.
- Status and branch kinds never depend on colour alone, which the accessibility audit looks for.
- The identity is data and shapes, not a library: it holds whichever technology the Android client ends up in.

**Harder, and what must be respected**

- Nothing reads `front/design/tokens.json` yet. Restyling the web client and writing the Android theme are separate changes; each must take its values from the file. Tailwind and shadcn/ui stay the way the web applies them ([frontend technology, §11](../technology/frontend.md), Proposed).
- The builder picture is a column: the `then` cable goes straight down from the left jack of the condition and the `else` cable leaves from the right one. Today `front/web/src/workflows/builder/layout.ts` places the two branches at `-BRANCH_X` and `BRANCH_X` (lines 96 and 97: `then` on the left, `else` on the right), the rule [§10 of the frontend page](../technology/frontend.md) records and `layout.test.ts` tests. The picture keeps that rule. React Flow custom nodes are plain React components (§10), so a module can be a node; that a custom edge draws a two-stroke cable with plugs at both ends in version 13.1.0 is **not yet verified**.
- The cables, the glass and the rails are drawn in HTML and CSS in the pictures. On Android they become SVG and images, and their cost is not measured.
- The logo exists only in the pictures. A file for it comes with the first screen that shows it.
- A custom font adds weight to each client; the size is not measured yet.

## Revisions

None yet.
