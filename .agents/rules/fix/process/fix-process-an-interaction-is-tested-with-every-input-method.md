---
trigger: glob
globs: "front/**"
description: Every interactive screen or custom surface is tested with each input method it accepts (mouse, keyboard, touch), in automated tests and in the running client
---

# RULE: An interaction is tested with every input method it accepts

Why: keyboard navigation and pointer events go through different code paths; a wrapper that blocks pointer events or captures mousedown (such as a canvas or overlay) breaks mouse users while keyboard tests stay green.

## Rule

1. **Test every interactive screen with each input method its platform supports**: mouse (`user.click`) and keyboard (`Tab`, arrows, `Enter`, `Escape`) on the web; touch and accessibility focus on mobile.
2. **Never rely on one input method to prove another works**, especially inside a third-party surface (canvas, menu, dialog, drag container) that intercepts `pointer-events`, `mousedown` or `focus`.
3. **Exercise every distinct control of the surface with the pointer** (not only the first button), both in the test suite and in a real browser or device, and verify no side effect (such as canvas panning) fires on click.

## Example

- ❌ **Before (wrong)**: the builder's Vitest suite and Chrome check used only the keyboard; React Flow left `pointer-events: none` (and no `nopan`) on non-draggable nodes, so no trigger could be clicked with a mouse and button presses started panning.
- ✅ **After (right)**: one test drives the flow by keyboard and another clicks every canvas button with the mouse (`user.click`), both verified in Chrome.
