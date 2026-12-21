#!/usr/bin/env node
// Computes the WCAG 2.x contrast ratio of every colour pair the clients use, in the light and the dark theme,
// and exits with 1 when a pair is under its minimum.
//
//   node front/design/check-contrast.mjs [path/to/tokens.json]
//
// Exit codes: 0 every pair passes, 1 a pair is under its minimum, 2 the tokens or the calculation are not usable.
import { readFileSync } from 'node:fs'

const path = process.argv[2] ?? new URL('./tokens.json', import.meta.url)
let tokens
try {
  tokens = JSON.parse(readFileSync(path, 'utf8'))
} catch (err) {
  console.error(`cannot read or parse tokens at ${path}: ${err instanceof Error ? err.message : String(err)}`)
  process.exit(2)
}
if (tokens === null || typeof tokens !== 'object' || Array.isArray(tokens)) {
  console.error(`tokens at ${path} must be a JSON object`)
  process.exit(2)
}
if (tokens.color === null || typeof tokens.color !== 'object' || Array.isArray(tokens.color)) {
  console.error(`tokens at ${path} must define a color object`)
  process.exit(2)
}

const channel = (value) => {
  const c = value / 255
  return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
}

const luminance = (hex) => {
  const n = parseInt(hex.slice(1), 16)
  return 0.2126 * channel((n >> 16) & 255) + 0.7152 * channel((n >> 8) & 255) + 0.0722 * channel(n & 255)
}

const ratio = (a, b) => {
  const [lighter, darker] = [luminance(a), luminance(b)].sort((x, y) => y - x)
  return (lighter + 0.05) / (darker + 0.05)
}

// The better of white and black, as the text colour written on a fill.
const labelOn = (fill) => (ratio(fill, '#FFFFFF') >= ratio(fill, '#000000') ? '#FFFFFF' : '#000000')

// The calculation is checked on two known results before it judges the tokens: black on white is 21:1, and
// #777777 on white is the textbook 4.48:1, just under the 4.5:1 minimum of body text.
const known = [ratio('#000000', '#FFFFFF'), ratio('#777777', '#FFFFFF')]
if (Math.abs(known[0] - 21) > 0.01 || known[1] < 4.47 || known[1] > 4.49) {
  console.error(`the contrast calculation is wrong: black on white ${known[0]}, #777777 on white ${known[1]}`)
  process.exit(2)
}

// [colour, backgrounds it is drawn on, minimum ratio, what it is used for]
const rules = [
  ['ink', ['ground', 'surface', 'band'], 7, 'text'],
  ['ink-2', ['ground', 'surface', 'band'], 4.5, 'secondary text'],
  ['main', ['ground', 'surface'], 4.5, 'the main line, a main fill'],
  ['main', ['band'], 3, 'the main line on a band'],
  ['alt', ['ground', 'surface'], 4.5, 'a run in progress'],
  // Lamp/non-text only (light alt on band is 4.2:1, below the 4.5:1 text minimum).
  ['alt', ['band'], 3, 'a running lamp on a band (not text)'],
  ['line-2', ['ground', 'surface', 'band'], 3, 'borders of controls'],
  ['failure', ['ground', 'surface', 'band'], 4.5, 'errors and failed runs'],
  ['on-main', ['main'], 4.5, 'text on a main fill'],
  ['ok', ['ground', 'surface', 'band'], 3, 'a lit LED'],
  ['ink', ['cable'], 3, 'the outline of a cable against its core'],
  ['lcd-ink', ['lcd'], 7, 'text on a readout'],
  ['lcd-alt', ['lcd'], 4.5, 'a run in progress on a readout'],
  ['lcd-failure', ['lcd'], 4.5, 'a failure on a readout'],
  ['lcd-ok', ['lcd'], 4.5, 'a success on a readout'],
]
// The text colour written on these fills (white or black, whichever reads better) must also reach 4.5.
const filledWith = ['alt', 'failure', 'ink']

const hexOf = (theme, role) => {
  const value = tokens.color?.[theme]?.[role]
  if (typeof value !== 'string' || !/^#[0-9A-Fa-f]{6}$/.test(value)) {
    console.error(`color.${theme}.${role} is not a #RRGGBB colour: ${JSON.stringify(value)}`)
    process.exit(2)
  }
  return value
}

const requiredRoles = [
  'ground', 'surface', 'band', 'line', 'line-2', 'ink', 'ink-2',
  'main', 'on-main', 'alt', 'failure', 'ok', 'relief', 'cable',
  'lcd', 'lcd-ink', 'lcd-alt', 'lcd-failure', 'lcd-ok',
]

// Every required role (including ones no contrast pair uses, such as line and relief) and any extra role in
// the file must be a #RRGGBB colour in both themes.
for (const theme of ['light', 'dark']) {
  const palette = tokens.color[theme]
  if (palette === null || typeof palette !== 'object' || Array.isArray(palette)) {
    console.error(`color.${theme} must be an object`)
    process.exit(2)
  }
  for (const role of new Set([...requiredRoles, ...Object.keys(palette)])) hexOf(theme, role)
}

let checked = 0
let failed = 0
for (const theme of ['light', 'dark']) {
  console.log(theme)
  const report = (label, got, minimum, use) => {
    const ok = got >= minimum
    checked += 1
    if (!ok) failed += 1
    console.log(`  ${label.padEnd(24)} ${got.toFixed(1).padStart(5)}:1  min ${String(minimum).padEnd(4)} ${ok ? 'ok  ' : 'FAIL'} ${use}`)
  }
  for (const [role, backgrounds, minimum, use] of rules) {
    for (const background of backgrounds) {
      report(`${role} on ${background}`, ratio(hexOf(theme, role), hexOf(theme, background)), minimum, use)
    }
  }
  for (const role of filledWith) {
    const fill = hexOf(theme, role)
    report(`label on ${role}`, ratio(labelOn(fill), fill), 4.5, 'text on this fill')
  }
}
console.log(`${checked} checks, ${failed} failed`)
process.exit(failed === 0 ? 0 : 1)
