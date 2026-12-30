import { describe, expect, it } from 'vitest'
import { dragArea } from './overlayarea'

describe('dragArea', () => {
  const a = { x: 0.2, y: 0.1, w: 0.5, h: 0.3 }
  it('moves inside the monitor', () => {
    expect(dragArea(a, 0.1, 0.1, false)).toEqual({ x: 0.3, y: 0.2, w: 0.5, h: 0.3 })
    expect(dragArea(a, 5, -5, false)).toEqual({ x: 0.5, y: 0, w: 0.5, h: 0.3 })
  })
  it('resizes between a minimum and the edge', () => {
    expect(dragArea(a, 5, -5, true)).toEqual({ x: 0.2, y: 0.1, w: 0.8, h: 0.05 })
  })
})
