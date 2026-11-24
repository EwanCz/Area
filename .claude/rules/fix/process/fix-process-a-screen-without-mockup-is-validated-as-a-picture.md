---
description: A screen the mockup does not draw is shown to the user as a picture, and chosen, before its code; each control takes its look and its input behavior from a precedent that behaves the same
paths: ["front/**"]
trigger: always_on
---

# RULE: A screen the mockup does not draw is validated as a picture before it is coded

Why: a layout described in words or ASCII is approved without being seen; the user judges the screen only once it runs, after the code and its tests are written.

## Rule

1. **Before coding a screen or a component the mockup does not draw** (web or mobile), show the user a picture of it in the real style: the fonts, the colors, the spacing and the components of the client, drawn in the conversation (an inline widget or an HTML preview), with two or three options when the look is open. Code only the option the user picks. An ASCII sketch in a plan is not that picture.
2. **Each control takes its look from a precedent that does the same thing.** Before reusing the look of an existing element, read what that element does: a button that opens a dialog is a button, not a text field. A control the user types into looks editable; a control the user activates looks pressable. Never give a new kind of control the look of another kind because the component is already written.
3. **Where a screen sits is part of the picture**: a page, a side panel, a modal, a bottom sheet on mobile. Ask, or show the options, when it could be several.
4. **A new kind of control takes its behavior from its precedent too**: keyboard focus, Tab order, Enter and Escape, what a tap does on mobile. "It is how the other forms do it" is never the reason by itself: write in the plan, for each shared input rule, whether it applies to the new control and why. Both clients must stay usable at WCAG AA, so focus and labels are part of the behavior.

## Example

- ❌ **Before (wrong)**: the "connect a service" step drew its fields as plain list items because the settings page had a list, and the plan showed an ASCII sketch. On screen, the fields did not look editable and the step was not where the user expected it.
- ✅ **After (right)**: two pictures of the step are drawn in the conversation, a modal with labelled inputs and a full page with a stepper; the user picks one, then it is coded.
