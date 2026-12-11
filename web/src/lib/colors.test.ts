import { describe, expect, it } from 'vitest'
import { ColorMap, seriesColors } from './colors'

describe('ColorMap', () => {
  it('keeps an actor color when ranks change', () => {
    const m = new ColorMap()
    m.reset('enc1')
    const a = m.assign('Anamorf')
    const b = m.assign('Bonerol')
    expect(m.assign('Bonerol')).toBe(b)
    expect(m.assign('Anamorf')).toBe(a)
    expect(a).not.toBe(b)
  })
  it('reuses freed slots and resets per encounter', () => {
    const m = new ColorMap()
    m.reset('enc1')
    m.assign('A')
    m.assign('B')
    m.keep(['B'])
    expect(m.assign('C')).toBe(seriesColors[0])
    m.reset('enc2')
    expect(m.get('B')).toBeUndefined()
  })
  it('gives no color past eight actors', () => {
    const m = new ColorMap()
    for (let i = 0; i < 8; i++) expect(m.assign('p' + i)).toBeDefined()
    expect(m.assign('p8')).toBeUndefined()
  })
})
