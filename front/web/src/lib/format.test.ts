import { describe, expect, it } from 'vitest'
import { formatDateTime, formatSeconds } from './format'

// The tests run in UTC (vite.config.ts).
describe('formatDateTime', () => {
  it('writes a date and an hour in the language asked', () => {
    expect(formatDateTime('2026-12-13T13:40:05Z', 'en')).toBe('Dec 13, 2026, 1:40 PM')
    expect(formatDateTime('2026-12-13T13:40:05Z', 'fr')).toBe('13 déc. 2026, 13:40')
  })

  it('writes the date alone when the options say so', () => {
    expect(formatDateTime('2026-12-11T10:00:00Z', 'en', { dateStyle: 'long' })).toBe('December 11, 2026')
  })
})

describe('formatSeconds', () => {
  it('rounds to the nearest second', () => {
    expect(formatSeconds('2026-12-13T13:40:00Z', '2026-12-13T13:40:01.499Z', 'en')).toBe('1 sec')
    expect(formatSeconds('2026-12-13T13:40:00Z', '2026-12-13T13:40:01.5Z', 'fr')).toBe('2\u202fs')
  })

  it('never writes a negative time, when the clocks disagree', () => {
    expect(formatSeconds('2026-12-13T13:40:02Z', '2026-12-13T13:40:00Z', 'en')).toBe('0 sec')
  })
})
