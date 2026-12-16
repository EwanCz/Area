# fix-process-an-interaction-is-tested-with-every-input-method

## Context

The workflow builder renders its steps and add buttons inside a React Flow canvas with `nodesDraggable={false}`, `nodesConnectable={false}` and `elementsSelectable={false}`, so only what the domain model allows can be built.

## Mistake

Every automated test and manual Chrome verification drove the builder with the keyboard only (`Tab`, arrows, `Enter`). In the browser with a mouse, clicking "Choose a trigger" or any other canvas button did nothing: clicks fell through to the canvas background. After enabling `pointerEvents: 'all'` on the nodes, clicking buttons inside non-draggable step nodes still triggered `d3-zoom` panning (`mousedowned`), failing Vitest with two unhandled errors.

## Root cause

React Flow applies `pointer-events: none` to a node that is neither selectable nor draggable and has no click handler, and omits `nopan` on non-draggable nodes. Keyboard focus and `Enter` bypass both `pointer-events` and `mousedown`, so keyboard-only tests stayed green while pointer interaction was broken.

## Rule

See `.claude/rules/fix/process/fix-process-an-interaction-is-tested-with-every-input-method.md`.
