import { describe, expect, it } from 'vitest'
import type { RunStep, WorkflowDefinition } from '../api/generated/areaApi.schemas'
import { rowsOf } from './steps'

const definition: WorkflowDefinition = {
  trigger: { id: 'trigger', type: 't.fired' },
  reactions: [{ id: 'node_1', type: 'r.act' }],
  condition: {
    id: 'cond',
    type: 'core.condition',
    then: [{ id: 'node_2', type: 'r.act' }],
    else: [{ id: 'node_3', type: 'r.act' }],
  },
}
const ok = (id: string, keys: Record<string, unknown> = {}): RunStep => ({ id, type: 'r.act', status: 'succeeded', keys })
const kinds = (steps: RunStep[], of = definition) => rowsOf(of, steps).map((r) => [r.id, r.branch, r.outcome.kind])

describe('rowsOf', () => {
  it('walks the nodes in the order the engine runs them, branches last', () => {
    expect(kinds([ok('trigger'), ok('node_1'), ok('cond', { result: true }), ok('node_2')])).toEqual([
      ['trigger', undefined, 'succeeded'],
      ['node_1', undefined, 'succeeded'],
      ['cond', undefined, 'chose'],
      ['node_2', 'then', 'succeeded'],
      ['node_3', 'else', 'notTaken'],
    ])
  })

  it('marks every node of a run with no step as not run, branches included', () => {
    expect(kinds([])).toEqual([
      ['trigger', undefined, 'notRun'],
      ['node_1', undefined, 'notRun'],
      ['cond', undefined, 'notRun'],
      ['node_2', 'then', 'notRun'],
      ['node_3', 'else', 'notRun'],
    ])
  })

  it('leaves both branches not run when the condition failed to choose', () => {
    const failed: RunStep = { id: 'cond', type: 'core.condition', status: 'failed', error: 'no boolean' }
    expect(kinds([ok('trigger'), ok('node_1'), failed]).slice(2)).toEqual([
      ['cond', undefined, 'failed'],
      ['node_2', 'then', 'notRun'],
      ['node_3', 'else', 'notRun'],
    ])
  })

  it('keeps the error and the parameters of the step that failed', () => {
    const failed: RunStep = { id: 'node_1', type: 'r.act', status: 'failed', error: 'boom', errorCode: 'r.boom', params: { to: 'eve' } }
    expect(rowsOf(definition, [ok('trigger'), failed])[1].outcome).toEqual({ kind: 'failed', error: 'boom', errorCode: 'r.boom', params: { to: 'eve' } })
  })

  it('still shows a step the definition no longer holds, after the others, with the type it ran as', () => {
    const replaced: WorkflowDefinition = { trigger: { id: 'trigger', type: 't.fired' } }
    const rows = rowsOf(replaced, [ok('trigger'), { id: 'old_node', type: 'r.old', status: 'succeeded' }])
    expect(rows.map((r) => [r.id, r.type, r.outcome.kind])).toEqual([
      ['trigger', 'r.act', 'succeeded'],
      ['old_node', 'r.old', 'succeeded'],
    ])
  })
})
