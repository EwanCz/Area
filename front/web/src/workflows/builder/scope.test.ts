import { describe, expect, it } from 'vitest'
import type { Draft } from './draft'
import { reference, sourcesOf } from './scope'

const step = (id: string, type = 'r.r') => ({ id, type })
// trigger → node_1 → node_2 → condition node_3 → then [node_4, node_5] / else [node_6]
const draft: Draft = {
  name: 'w',
  trigger: step('trigger', 't.t'),
  reactions: [step('node_1'), step('node_2')],
  condition: { ...step('node_3', 'c.c'), then: [step('node_4'), step('node_5')], else: [step('node_6')] },
}
const keys: Record<string, string[]> = { 't.t': ['title'], 'r.r': ['id'], 'c.c': ['result'] }
const seen = (id: string) => sourcesOf(draft, id, (type) => keys[type] ?? []).map((s) => s.step.id)

describe('sourcesOf', () => {
  it('gives the trigger nothing to read', () => {
    expect(seen('trigger')).toEqual([])
  })

  it('gives a reaction of the chain the steps before it only', () => {
    expect(seen('node_1')).toEqual(['trigger'])
    expect(seen('node_2')).toEqual(['trigger', 'node_1'])
  })

  it('gives the condition the chain, not itself', () => {
    expect(seen('node_3')).toEqual(['trigger', 'node_1', 'node_2'])
  })

  it('gives a step of a branch the condition and the steps before it in its own branch, never the other branch', () => {
    expect(seen('node_4')).toEqual(['trigger', 'node_1', 'node_2', 'node_3'])
    expect(seen('node_5')).toEqual(['trigger', 'node_1', 'node_2', 'node_3', 'node_4'])
    expect(seen('node_6')).toEqual(['trigger', 'node_1', 'node_2', 'node_3'])
  })

  it('leaves out a step whose node publishes nothing, and a step it does not know', () => {
    expect(sourcesOf(draft, 'node_2', (type) => (type === 't.t' ? ['title'] : []))).toEqual([
      { step: draft.trigger, keys: ['title'] },
    ])
    expect(sourcesOf(draft, 'node_9', () => ['x'])).toEqual([])
  })

  it('writes a reference as the server reads it', () => {
    expect(reference('trigger', 'title')).toBe('{{ trigger.title }}')
  })
})
