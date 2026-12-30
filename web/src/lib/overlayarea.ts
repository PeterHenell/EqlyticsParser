export interface Box {
  x: number
  y: number
  w: number
  h: number
}

const min = 0.05
const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v))
// Whole tenths of a percent keep the settings file readable.
const round = (v: number) => Math.round(v * 1000) / 1000

/** The area after dragging it, or its corner, by a share of the monitor. */
export function dragArea(a: Box, dx: number, dy: number, resize: boolean): Box {
  if (resize) return { x: a.x, y: a.y, w: round(clamp(a.w + dx, min, 1 - a.x)), h: round(clamp(a.h + dy, min, 1 - a.y)) }
  return { x: round(clamp(a.x + dx, 0, 1 - a.w)), y: round(clamp(a.y + dy, 0, 1 - a.h)), w: a.w, h: a.h }
}
