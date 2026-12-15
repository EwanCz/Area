import { describe, expect, it } from 'vitest'
import { textOf, valueOf } from './params'

describe('valueOf', () => {
  it('takes an emptied field out', () => {
    for (const type of ['string', 'number', 'boolean', 'any'] as const) {
      expect(valueOf(type, '')).toBeUndefined()
    }
  })

  it('sends a number typed for a parameter that takes one as a number', () => {
    expect(valueOf('number', '42')).toBe(42)
    expect(valueOf('number', '0')).toBe(0)
    expect(valueOf('number', '-1.5')).toBe(-1.5)
    expect(valueOf('any', '42')).toBe(42)
    // A text parameter keeps its digits as text.
    expect(valueOf('string', '42')).toBe('42')
  })

  it('sends true and false typed for a parameter that takes a boolean as booleans', () => {
    expect(valueOf('boolean', 'true')).toBe(true)
    expect(valueOf('boolean', 'false')).toBe(false)
    expect(valueOf('any', 'false')).toBe(false)
    expect(valueOf('string', 'true')).toBe('true')
  })

  it('sends a reference, and anything that is not a value of the type, as text', () => {
    expect(valueOf('number', '{{ trigger.number }}')).toBe('{{ trigger.number }}')
    expect(valueOf('any', '{{ trigger.base_branch }}')).toBe('{{ trigger.base_branch }}')
    expect(valueOf('number', '4 apples')).toBe('4 apples')
    expect(valueOf('number', ' ')).toBe(' ')
    expect(valueOf('boolean', 'yes')).toBe('yes')
    expect(valueOf('any', 'main')).toBe('main')
    // A type the client does not know is sent as typed.
    expect(valueOf(undefined, '42')).toBe('42')
  })
})

describe('textOf', () => {
  it('shows a stored value in its field', () => {
    expect(textOf(undefined)).toBe('')
    expect(textOf('main')).toBe('main')
    expect(textOf(0)).toBe('0')
    expect(textOf(false)).toBe('false')
    expect(textOf(['a'])).toBe('["a"]')
  })
})
