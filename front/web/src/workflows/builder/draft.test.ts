import { describe, expect, it } from 'vitest'
import { walk } from '../walk'
import { emptyDraft, nextId, reduce, toInput, type Action, type Draft } from './draft'

type Step = Action | Omit<Extract<Action, { type: 'add' }>, 'id'> | Omit<Extract<Action, { type: 'addCondition' }>, 'id'>
/** Applies the actions in turn; a new step takes the next free id, as the menus give it. */
const apply = (...actions: Step[]) =>
  actions.reduce<Draft>(
    (draft, action) =>
      reduce(draft, (action.type === 'add' || action.type === 'addCondition') && !('id' in action) ? { ...action, id: nextId(draft) } : (action as Action)),
    emptyDraft,
  )
const ids = (draft: Draft) => walk(draft).map((l) => l.step.id)

describe('draft', () => {
  it('has nothing to send while it has no trigger', () => {
    expect(toInput(apply({ type: 'add', place: 'chain', index: 0, nodeType: 'gmail.send_email' }))).toBeUndefined()
  })

  it('builds the MVP workflow in the order the user adds its steps', () => {
    const draft = apply(
      { type: 'rename', name: 'PR to main' },
      { type: 'setTrigger', nodeType: 'github.pull_request_opened' },
      { type: 'addCondition', nodeType: 'core.condition' },
      { type: 'add', place: 'then', index: 0, nodeType: 'gmail.send_email' },
      { type: 'add', place: 'then', index: 1, nodeType: 'github.comment_pull_request' },
    )
    expect(toInput(draft)).toEqual({
      name: 'PR to main',
      definition: {
        trigger: { id: 'trigger', type: 'github.pull_request_opened', params: {} },
        reactions: [],
        condition: {
          id: 'node_1',
          type: 'core.condition',
          params: {},
          then: [
            { id: 'node_2', type: 'gmail.send_email', params: {} },
            { id: 'node_3', type: 'github.comment_pull_request', params: {} },
          ],
          else: [],
        },
      },
    })
  })

  it('inserts at the start, in the middle and at the end of a branch', () => {
    const draft = apply(
      { type: 'setTrigger', nodeType: 't.t' },
      { type: 'addCondition', nodeType: 'core.condition' },
      { type: 'add', place: 'else', index: 0, nodeType: 'r.end' },
      { type: 'add', place: 'else', index: 0, nodeType: 'r.start' },
      { type: 'add', place: 'else', index: 1, nodeType: 'r.middle' },
    )
    expect(draft.condition?.else.map((s) => s.type)).toEqual(['r.start', 'r.middle', 'r.end'])
    expect(draft.condition?.then).toEqual([])
  })

  it('never holds a second condition', () => {
    const once = apply({ type: 'setTrigger', nodeType: 't.t' }, { type: 'addCondition', nodeType: 'core.condition' })
    expect(reduce(once, { type: 'addCondition', id: 'node_2', nodeType: 'core.condition' })).toBe(once)
  })

  it('takes the branches out with their condition', () => {
    const draft = apply(
      { type: 'setTrigger', nodeType: 't.t' },
      { type: 'add', place: 'chain', index: 0, nodeType: 'r.a' },
      { type: 'addCondition', nodeType: 'core.condition' },
      { type: 'add', place: 'then', index: 0, nodeType: 'r.b' },
    )
    expect(ids(reduce(draft, { type: 'remove', id: 'node_2' }))).toEqual(['trigger', 'node_1'])
  })

  it('takes a reaction out of the list that holds it only', () => {
    const draft = apply(
      { type: 'setTrigger', nodeType: 't.t' },
      { type: 'add', place: 'chain', index: 0, nodeType: 'r.a' },
      { type: 'addCondition', nodeType: 'core.condition' },
      { type: 'add', place: 'then', index: 0, nodeType: 'r.b' },
      { type: 'add', place: 'else', index: 0, nodeType: 'r.c' },
    )
    expect(ids(reduce(draft, { type: 'remove', id: 'node_3' }))).toEqual(['trigger', 'node_1', 'node_2', 'node_4'])
  })

  it('gives a new step an id after the highest, so it never takes the id of a step before it', () => {
    expect(nextId(emptyDraft)).toBe('node_1')
    const draft = apply(
      { type: 'setTrigger', nodeType: 't.t' },
      { type: 'add', place: 'chain', index: 0, nodeType: 'r.a' },
      { type: 'add', place: 'chain', index: 1, nodeType: 'r.b' },
    )
    // node_1 gone, node_2 left: the next is node_3, not node_1 again.
    expect(nextId(reduce(draft, { type: 'remove', id: 'node_1' }))).toBe('node_3')
    // An id that is not node_<n> does not count.
    expect(nextId({ ...emptyDraft, reactions: [{ id: 'node_9x', type: 'r.a' }] })).toBe('node_1')
  })

  it('sets a parameter and takes it out when it is emptied', () => {
    const draft = apply(
      { type: 'setTrigger', nodeType: 't.t' },
      { type: 'addCondition', nodeType: 'core.condition' },
      { type: 'add', place: 'then', index: 0, nodeType: 'r.b' },
      { type: 'setParam', id: 'node_2', name: 'to', value: 'me@example.com' },
      { type: 'setParam', id: 'node_1', name: 'right', value: 0 },
    )
    expect(draft.condition?.then[0]?.params).toEqual({ to: 'me@example.com' })
    // 0 is a value, not an empty field.
    expect(draft.condition?.params).toEqual({ right: 0 })
    expect(reduce(draft, { type: 'setParam', id: 'node_2', name: 'to', value: undefined }).condition?.then[0]?.params).toEqual({})
  })

  it('changes the type of the trigger without its old parameters', () => {
    const draft = apply(
      { type: 'setTrigger', nodeType: 'a.a' },
      { type: 'setParam', id: 'trigger', name: 'repository', value: 'o/r' },
      { type: 'setTrigger', nodeType: 'b.b' },
    )
    expect(draft.trigger).toEqual({ id: 'trigger', type: 'b.b', params: {} })
  })
})
