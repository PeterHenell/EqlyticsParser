import { describe, expect, it } from 'vitest'
import type { Activity } from './analytics'
import { bars, kept, moveEnd, parseTime, suggestedRange, trimmedName } from './trim'

const a: Activity = {
  span_s: 10,
  segments: [{ from_s: 0, to_s: 10 }],
  seconds: [
    { s: 0, direct: 100, dot: 0 },
    { s: 4, direct: 100, dot: 10 },
    { s: 9, direct: 0, dot: 10 },
  ],
  last_attack_s: 4,
}

describe('trim', () => {
  it('names the copy, without repeating the prefix', () => {
    expect(trimmedName('a dummy', 120)).toBe('Trimmed a dummy')
    expect(trimmedName('Trimmed a dummy', 120)).toBe('Trimmed a dummy')
    expect(trimmedName('abcdef', 10)).toBe('Trimmed ab')
  })
  it('suggests ending at the last attack', () => {
    expect(suggestedRange(a)).toEqual({ from: 0, to: 5 })
    expect(suggestedRange({ ...a, last_attack_s: -1 })).toEqual({ from: 0, to: 10 })
  })
  it('keeps the ends in order and inside the encounter', () => {
    expect(moveEnd({ from: 2, to: 5 }, 'from', 9, 10)).toEqual({ from: 4, to: 5 })
    expect(moveEnd({ from: 2, to: 5 }, 'from', -3, 10)).toEqual({ from: 0, to: 5 })
    expect(moveEnd({ from: 2, to: 5 }, 'to', 0, 10)).toEqual({ from: 2, to: 3 })
    expect(moveEnd({ from: 2, to: 5 }, 'to', 99, 10)).toEqual({ from: 2, to: 10 })
  })
  it('sums the kept part and leaves out gaps of a merge', () => {
    expect(kept(a, { from: 0, to: 5 })).toEqual({ duration: 5, damage: 210, dps: 42 })
    const m = { ...a, segments: [{ from_s: 0, to_s: 2 }, { from_s: 8, to_s: 10 }] }
    expect(kept(m, { from: 1, to: 10 }).duration).toBe(3)
  })
  it('groups seconds into bars', () => {
    expect(bars(a, 5)).toEqual({ step: 2, direct: [50, 0, 50, 0, 0], dot: [0, 0, 5, 0, 5] })
  })
  it('reads times', () => {
    expect(parseTime('75')).toBe(75)
    expect(parseTime(' 1:15 ')).toBe(75)
    expect(parseTime('1:02:03')).toBe(3723)
    expect(parseTime('1:')).toBeNull()
    expect(parseTime('abc')).toBeNull()
  })
})
