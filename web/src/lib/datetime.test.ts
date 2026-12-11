import { describe, expect, it } from 'vitest'
import { dateTime, longDateTime } from './datetime'

describe('datetime', () => {
  it('formats floating log time as written', () => {
    expect(dateTime('2023-08-15T21:41:03Z')).toBe('2023-08-15 21:41')
    expect(longDateTime('2023-08-15T21:41:03Z')).toBe('Tue 15 Aug 2023, 21:41')
    expect(dateTime('nope')).toBe('')
  })
})
