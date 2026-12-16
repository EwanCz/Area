import type { WorkflowDefinition, WorkflowStep } from '../api/generated/areaApi.schemas'

/** The condition of a workflow: a step with its two branches, each a list. */
export type StepsCondition = WorkflowStep & { then: WorkflowStep[]; else: WorkflowStep[] }

/** The steps of a workflow, its lists always there; the trigger may be missing while it is built. */
export interface Steps {
  trigger?: WorkflowStep
  reactions: WorkflowStep[]
  condition?: StepsCondition
}

/** A list of reactions: the chain before the condition, or one of its branches. */
export type Place = 'chain' | 'then' | 'else'

/** Where a step sits in the workflow. */
export type Spot = { place: 'trigger' } | { place: 'condition' } | { place: Place; index: number }

export interface Located {
  step: WorkflowStep
  spot: Spot
}

/** The steps of a definition, the lists it leaves out made empty. */
export const stepsOf = (definition: WorkflowDefinition): Steps => {
  const { condition } = definition
  return {
    trigger: definition.trigger,
    reactions: definition.reactions ?? [],
    condition: condition && { ...condition, then: condition.then ?? [], else: condition.else ?? [] },
  }
}

/**
 * Every step, in the order the engine walks them: the trigger, the chain, the
 * condition, then the "then" branch and the "else" branch.
 */
export function walk(workflow: Steps): Located[] {
  const steps: Located[] = []
  if (workflow.trigger !== undefined) {
    steps.push({ step: workflow.trigger, spot: { place: 'trigger' } })
  }
  const list = (place: Place, items: WorkflowStep[]) =>
    items.forEach((step, index) => steps.push({ step, spot: { place, index } }))
  list('chain', workflow.reactions)
  if (workflow.condition !== undefined) {
    steps.push({ step: workflow.condition, spot: { place: 'condition' } })
    list('then', workflow.condition.then)
    list('else', workflow.condition.else)
  }
  return steps
}
