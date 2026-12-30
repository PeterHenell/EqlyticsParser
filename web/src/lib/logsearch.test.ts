import { describe, expect, it } from 'vitest'
import { dirname, highlight } from './logsearch'

describe('highlight', () => {
  it('marks every term in any case', () => {
    expect(highlight('You looted a Fire Opal', ['opal', 'fire'])).toEqual([
      { text: 'You looted a ', hit: false },
      { text: 'Fire', hit: true },
      { text: ' ', hit: false },
      { text: 'Opal', hit: true },
    ])
  })
  it('takes terms literally and prefers the longest', () => {
    expect(highlight('opals (x)', ['opal', 'opals', '(x)']).filter((p) => p.hit).map((p) => p.text)).toEqual(['opals', '(x)'])
  })
  it('leaves text alone without terms', () => {
    expect(highlight('a', [])).toEqual([{ text: 'a', hit: false }])
  })
})

it('dirname takes either slash', () => {
  expect(dirname('C:\\EQ\\Logs\\eqlog_A_b.txt')).toBe('C:\\EQ\\Logs')
  expect(dirname('/eq/eqlog_A_b.txt')).toBe('/eq')
})
