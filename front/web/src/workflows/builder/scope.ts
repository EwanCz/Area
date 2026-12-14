import type { WorkflowStep } from '../../api/generated/areaApi.schemas'
import { walk } from '../walk'
import type { Draft } from './draft'

/** The steps whose keys a parameter may reference, each with the keys it publishes. */
export interface Source {
  step: WorkflowStep
  keys: string[]
}

/**
 * The steps that come before `id` on its path, as the server checks the
 * references when it saves (`back/internal/workflows/validate.go`): the
 * trigger, the reactions of the chain before it, the condition for a step of a
 * branch, then the steps before it in its own branch. A branch never sees the
 * other one, and no step sees itself. The server stays the judge; this only
 * offers the user the keys it will accept. A step whose type the catalogue
 * does not know publishes no key here.
 */
export function sourcesOf(draft: Draft, id: string, keysOf: (type: string) => string[]): Source[] {
  const located = walk(draft)
  const target = located.find((l) => l.step.id === id)
  if (target === undefined) {
    return []
  }
  const { spot } = target
  const before = located.filter(({ step, spot: other }) => {
    if (step.id === id) {
      return false
    }
    switch (other.place) {
      case 'trigger':
        return true
      case 'chain':
        // The whole chain comes before the condition and the branches.
        return spot.place === 'chain' ? other.index < spot.index : spot.place !== 'trigger'
      case 'condition':
        return spot.place === 'then' || spot.place === 'else'
      case 'then':
      case 'else':
        return spot.place === other.place && other.index < spot.index
    }
  })
  return before.map(({ step }) => ({ step, keys: keysOf(step.type) })).filter((s) => s.keys.length > 0)
}

/** The text of a reference to `key` of step `id`, as the server reads it. */
export const reference = (id: string, key: string) => `{{ ${id}.${key} }}`
