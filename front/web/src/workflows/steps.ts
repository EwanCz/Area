import type { RunStep, WorkflowDefinition, WorkflowStep } from '../api/generated/areaApi.schemas'

export type Branch = 'then' | 'else'

export type Outcome =
  | { kind: 'succeeded' }
  /** The condition ran and chose this branch. */
  | { kind: 'chose'; branch: Branch }
  | { kind: 'failed'; error: string | undefined; params: Record<string, unknown> | undefined }
  /** On the branch the condition did not choose. */
  | { kind: 'notTaken' }
  /** Not reached: the run stopped before it. */
  | { kind: 'notRun' }

export interface Row {
  id: string
  type: string
  branch: Branch | undefined
  outcome: Outcome
}

/**
 * One row per node of the workflow, in the order the engine walks them
 * (trigger, reactions, condition, then its two branches), each with what the
 * run did with it. The steps the run recorded are what ran: a step the
 * definition no longer holds (the workflow was replaced since) still gets its
 * row, after the others.
 */
export function rowsOf(definition: WorkflowDefinition, steps: RunStep[]): Row[] {
  const recorded = new Map(steps.map((s) => [s.id, s]))
  const condition = definition.condition
  const decided = condition === undefined ? undefined : recorded.get(condition.id)?.keys?.result
  const chosen: Branch | undefined = typeof decided === 'boolean' ? (decided ? 'then' : 'else') : undefined

  const row = (node: WorkflowStep, branch?: Branch): Row => {
    const step = recorded.get(node.id)
    recorded.delete(node.id)
    if (step === undefined) {
      const outcome: Outcome = branch !== undefined && chosen !== undefined && branch !== chosen ? { kind: 'notTaken' } : { kind: 'notRun' }
      return { id: node.id, type: node.type, branch, outcome }
    }
    return { id: step.id, type: step.type, branch, outcome: outcomeOf(step, node === condition ? chosen : undefined) }
  }

  const rows = [row(definition.trigger), ...(definition.reactions ?? []).map((n) => row(n))]
  if (condition !== undefined) {
    rows.push(
      row(condition),
      ...(condition.then ?? []).map((n) => row(n, 'then')),
      ...(condition.else ?? []).map((n) => row(n, 'else')),
    )
  }
  // What is left ran under a definition the workflow no longer has.
  for (const step of recorded.values()) {
    rows.push({ id: step.id, type: step.type, branch: undefined, outcome: outcomeOf(step, undefined) })
  }
  return rows
}

const outcomeOf = (step: RunStep, chose: Branch | undefined): Outcome => {
  if (step.status === 'failed') {
    return { kind: 'failed', error: step.error, params: step.params }
  }
  return chose === undefined ? { kind: 'succeeded' } : { kind: 'chose', branch: chose }
}
