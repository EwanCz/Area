import type { WorkflowDefinition, WorkflowInput, WorkflowStep } from '../../api/generated/areaApi.schemas'

/** The condition of a draft: a step with its two branches, each a list. */
export type DraftCondition = WorkflowStep & { then: WorkflowStep[]; else: WorkflowStep[] }

/**
 * A workflow being built. Unlike the definition the server takes, it may have
 * no trigger yet, and its lists are always there.
 */
export interface Draft {
  name: string
  trigger?: WorkflowStep
  reactions: WorkflowStep[]
  condition?: DraftCondition
}

/** A list of reactions: the chain before the condition, or one of its branches. */
export type Place = 'chain' | 'then' | 'else'

/** Where a step sits in the draft. */
export type Spot = { place: 'trigger' } | { place: 'condition' } | { place: Place; index: number }

export interface Located {
  step: WorkflowStep
  spot: Spot
}

export const emptyDraft: Draft = { name: '', reactions: [] }

export const fromDefinition = (name: string, definition: WorkflowDefinition): Draft => {
  const { condition } = definition
  return {
    name,
    trigger: definition.trigger,
    reactions: definition.reactions ?? [],
    condition: condition && { ...condition, then: condition.then ?? [], else: condition.else ?? [] },
  }
}

/** What the server takes, or undefined while the draft has no trigger. */
export const toInput = (draft: Draft): WorkflowInput | undefined => {
  if (draft.trigger === undefined) {
    return undefined
  }
  const definition: WorkflowDefinition = { trigger: draft.trigger, reactions: draft.reactions }
  if (draft.condition !== undefined) {
    definition.condition = draft.condition
  }
  return { name: draft.name, definition }
}

/**
 * Every step, in the order the engine walks them: the trigger, the chain, the
 * condition, then the "then" branch and the "else" branch.
 */
export function walk(draft: Draft): Located[] {
  const steps: Located[] = []
  if (draft.trigger !== undefined) {
    steps.push({ step: draft.trigger, spot: { place: 'trigger' } })
  }
  const list = (place: Place, items: WorkflowStep[]) =>
    items.forEach((step, index) => steps.push({ step, spot: { place, index } }))
  list('chain', draft.reactions)
  if (draft.condition !== undefined) {
    steps.push({ step: draft.condition, spot: { place: 'condition' } })
    list('then', draft.condition.then)
    list('else', draft.condition.else)
  }
  return steps
}

export const TRIGGER_ID = 'trigger'

/**
 * The id of a new step: `node_<n>`, n one more than the highest in use, so a
 * new step never takes the id of a step that comes before it.
 */
export function nextId(draft: Draft): string {
  let highest = 0
  for (const { step } of walk(draft)) {
    const match = /^node_(\d+)$/.exec(step.id)
    if (match !== null) {
      highest = Math.max(highest, Number(match[1]))
    }
  }
  return `node_${String(highest + 1)}`
}

/** `id` of a new step: `nextId` of the draft it goes in, so the caller can select it. */
export type Action =
  | { type: 'rename'; name: string }
  | { type: 'setTrigger'; nodeType: string }
  | { type: 'add'; place: Place; index: number; id: string; nodeType: string }
  | { type: 'addCondition'; id: string; nodeType: string }
  | { type: 'remove'; id: string }
  /** `value` undefined takes the parameter out. */
  | { type: 'setParam'; id: string; name: string; value: unknown }

const listOf = (draft: Draft, place: Place): WorkflowStep[] =>
  place === 'chain' ? draft.reactions : (draft.condition?.[place] ?? [])

const withList = (draft: Draft, place: Place, items: WorkflowStep[]): Draft => {
  if (place === 'chain') {
    return { ...draft, reactions: items }
  }
  return draft.condition === undefined ? draft : { ...draft, condition: { ...draft.condition, [place]: items } }
}

const withParam = (step: WorkflowStep, name: string, value: unknown): WorkflowStep => {
  const { [name]: _old, ...params } = step.params ?? {}
  return { ...step, params: value === undefined ? params : { ...params, [name]: value } }
}

/** Applies one change of the user to the draft; the model never holds two conditions. */
export function reduce(draft: Draft, action: Action): Draft {
  switch (action.type) {
    case 'rename':
      return { ...draft, name: action.name }
    case 'setTrigger':
      return { ...draft, trigger: { id: TRIGGER_ID, type: action.nodeType, params: {} } }
    case 'add': {
      const items = [...listOf(draft, action.place)]
      items.splice(action.index, 0, { id: action.id, type: action.nodeType, params: {} })
      return withList(draft, action.place, items)
    }
    case 'addCondition':
      if (draft.condition !== undefined) {
        return draft
      }
      return { ...draft, condition: { id: action.id, type: action.nodeType, params: {}, then: [], else: [] } }
    case 'remove': {
      if (draft.trigger?.id === action.id) {
        const { trigger: _removed, ...rest } = draft
        return rest
      }
      if (draft.condition?.id === action.id) {
        // Its branches end with it: they cannot be reached without it.
        const { condition: _removed, ...rest } = draft
        return rest
      }
      const places: Place[] = ['chain', 'then', 'else']
      return places.reduce(
        (next, place) => withList(next, place, listOf(next, place).filter((s) => s.id !== action.id)),
        draft,
      )
    }
    case 'setParam': {
      const { id, name, value } = action
      const located = walk(draft).find((l) => l.step.id === id)
      if (located === undefined) {
        return draft
      }
      const { spot } = located
      if (spot.place === 'trigger') {
        return { ...draft, trigger: withParam(located.step, name, value) }
      }
      if (spot.place === 'condition' && draft.condition !== undefined) {
        return { ...draft, condition: { ...draft.condition, ...withParam(draft.condition, name, value) } }
      }
      if ('index' in spot) {
        const items = listOf(draft, spot.place).map((s) => (s.id === id ? withParam(s, name, value) : s))
        return withList(draft, spot.place, items)
      }
      return draft
    }
  }
}

/** The draft without the parameters `drop` names, such as the secret ones. */
export const withoutParams = (draft: Draft, drop: (nodeType: string, name: string) => boolean): Draft =>
  walk(draft).reduce(
    (next, { step }) =>
      Object.keys(step.params ?? {})
        .filter((name) => drop(step.type, name))
        .reduce((without, name) => reduce(without, { type: 'setParam', id: step.id, name, value: undefined }), next),
    draft,
  )
