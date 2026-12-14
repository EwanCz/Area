import type { Edge, Node } from '@xyflow/react'
import type { WorkflowStep } from '../../api/generated/areaApi.schemas'
import type { Draft, Place, Spot } from './draft'

/** A step of the workflow. */
export type StepNodeData = { step: WorkflowStep; spot: Spot }
/** A button that adds a step at `index` of `place`: the "+" between two steps, or the one after the last. */
export type AddNodeData = { place: Place; index: number }

export type BuilderNode =
  | Node<StepNodeData, 'step'>
  | Node<AddNodeData, 'insert'>
  | Node<AddNodeData, 'append'>
  | Node<Record<string, never>, 'pick'>

// React Flow lets a node take the mouse only when it is selectable, draggable
// or has a click handler; these are none of them, yet hold buttons.
const clickable = { pointerEvents: 'all' } as const
const STEP = { width: 240, height: 72, style: clickable }
const APPEND = { width: 240, height: 44, style: clickable }
const INSERT = { width: 28, height: 28, style: clickable }
/** Between two rows; the "+" sits in its middle. */
const GAP = 64
/** Between the condition and its branches, which also hold the branch's name. */
const FORK = 112
/** How far each branch sits from the middle. */
const BRANCH_X = 160

const left = (x: number, width: number) => x - width / 2

/**
 * Where everything sits on the canvas, computed from the draft alone: the user
 * never places a node, so the canvas can only draw what the model allows (no
 * merge, no nesting); its name plays no part. The nodes come in the order the engine walks the steps,
 * each "+" just before the step it adds in front of: it is the order of the
 * page, so the Tab key follows the workflow.
 */
export function layout(
  steps: Pick<Draft, 'trigger' | 'reactions' | 'condition'>,
  branchLabels: Record<'then' | 'else', string>,
): { nodes: BuilderNode[]; edges: Edge[] } {
  const nodes: BuilderNode[] = []
  const edges: Edge[] = []
  const link = (source: string, target: string, label?: string) =>
    edges.push({ id: `${source}->${target}`, source, target, type: 'smoothstep', label, focusable: false, selectable: false })

  /** Lays out a column from `top`, after `from`; returns the y below its last node. */
  const column = (place: Place, items: WorkflowStep[], x: number, top: number, from: string, label?: string, end?: WorkflowStep) => {
    let y = top
    let previous = from
    const all = end === undefined ? items : [...items, end]
    all.forEach((step, index) => {
      // The "+" before a step adds in front of it; the first one of a branch sits on its fork.
      const forked = index === 0 && label !== undefined
      const gap = forked ? FORK : GAP
      nodes.push({
        id: `insert:${place}:${String(index)}`,
        type: 'insert',
        position: { x: left(x, INSERT.width), y: y - gap / 2 - INSERT.height / 2 + (forked ? gap / 4 : 0) },
        ...INSERT,
        data: { place, index },
      })
      const spot: Spot = step === end ? { place: 'condition' } : { place, index }
      nodes.push({ id: step.id, type: 'step', position: { x: left(x, STEP.width), y }, ...STEP, data: { step, spot } })
      link(previous, step.id, index === 0 ? label : undefined)
      previous = step.id
      y += STEP.height + GAP
    })
    if (end === undefined) {
      const id = `append:${place}`
      nodes.push({ id, type: 'append', position: { x: left(x, APPEND.width), y }, ...APPEND, data: { place, index: items.length } })
      link(previous, id, all.length === 0 ? label : undefined)
    }
    return y
  }

  let from: string
  if (steps.trigger === undefined) {
    from = 'pick'
    nodes.push({ id: from, type: 'pick', position: { x: left(0, STEP.width), y: 0 }, ...STEP, data: {} })
  } else {
    from = steps.trigger.id
    nodes.push({
      id: from,
      type: 'step',
      position: { x: left(0, STEP.width), y: 0 },
      ...STEP,
      data: { step: steps.trigger, spot: { place: 'trigger' } },
    })
  }

  const { condition } = steps
  const bottom = column('chain', steps.reactions, 0, STEP.height + GAP, from, undefined, condition)
  if (condition !== undefined) {
    const top = bottom - GAP + FORK
    column('then', condition.then, -BRANCH_X, top, condition.id, branchLabels.then)
    column('else', condition.else, BRANCH_X, top, condition.id, branchLabels.else)
  }
  return { nodes, edges }
}
