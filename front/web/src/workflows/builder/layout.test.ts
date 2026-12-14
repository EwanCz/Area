import { describe, expect, it } from 'vitest'
import type { Draft } from './draft'
import { layout, type BuilderNode } from './layout'

const labels = { then: 'If true', else: 'Otherwise' }
const step = (id: string, type = 'r.r') => ({ id, type })
const ids = (draft: Draft) => layout(draft, labels).nodes.map((n) => n.id)

const overlap = (a: BuilderNode, b: BuilderNode) =>
  a.position.x < b.position.x + (b.width ?? 0) &&
  b.position.x < a.position.x + (a.width ?? 0) &&
  a.position.y < b.position.y + (b.height ?? 0) &&
  b.position.y < a.position.y + (a.height ?? 0)

const noOverlap = (nodes: BuilderNode[]) => {
  for (const [i, a] of nodes.entries()) {
    for (const b of nodes.slice(i + 1)) {
      expect(overlap(a, b), `${a.id} overlaps ${b.id}`).toBe(false)
    }
  }
}

const mvp: Draft = {
  name: 'w',
  trigger: step('trigger', 't.t'),
  reactions: [],
  condition: { ...step('node_1', 'c.c'), then: [step('node_2'), step('node_3')], else: [] },
}

describe('layout', () => {
  it('offers the trigger, then a step, on an empty draft', () => {
    expect(ids({ name: '', reactions: [] })).toEqual(['pick', 'append:chain'])
  })

  it('puts the trigger first and a button to add a step after it', () => {
    const { nodes, edges } = layout({ trigger: step('trigger'), reactions: [] }, labels)
    expect(nodes.map((n) => n.id)).toEqual(['trigger', 'append:chain'])
    expect(edges.map((e) => e.id)).toEqual(['trigger->append:chain'])
  })

  it('orders the nodes as the engine walks the steps, each "+" before the step it adds in front of', () => {
    expect(ids(mvp)).toEqual([
      'trigger',
      'insert:chain:0',
      'node_1',
      'insert:then:0',
      'node_2',
      'insert:then:1',
      'node_3',
      'append:then',
      'append:else',
    ])
  })

  it('puts the "then" branch on the left of the condition and the "else" branch on its right, without overlap', () => {
    const { nodes } = layout(mvp, labels)
    const x = (id: string) => nodes.find((n) => n.id === id)?.position.x ?? NaN
    const y = (id: string) => nodes.find((n) => n.id === id)?.position.y ?? NaN
    expect(x('node_2')).toBeLessThan(x('node_1'))
    expect(x('append:else')).toBeGreaterThan(x('node_1'))
    // An empty branch starts at the height of the first step of the other one.
    expect(y('append:else')).toBe(y('node_2'))
    expect(y('node_3')).toBeGreaterThan(y('node_2'))
    noOverlap(nodes)
  })

  it('names each branch on the edge that leaves the condition only', () => {
    const { edges } = layout(mvp, labels)
    expect(edges.map((e) => [e.id, e.label])).toEqual([
      ['trigger->node_1', undefined],
      ['node_1->node_2', 'If true'],
      ['node_2->node_3', undefined],
      ['node_3->append:then', undefined],
      ['node_1->append:else', 'Otherwise'],
    ])
  })

  it('keeps a chain of reactions in one column, without overlap', () => {
    const { nodes } = layout({ trigger: step('trigger'), reactions: [step('node_1'), step('node_2')] }, labels)
    expect(nodes.map((n) => n.id)).toEqual(['trigger', 'insert:chain:0', 'node_1', 'insert:chain:1', 'node_2', 'append:chain'])
    noOverlap(nodes)
  })
})
