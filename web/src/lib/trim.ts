import type { Activity } from './analytics'

// Picking the part of an encounter to keep: seconds from (included) to to
// (not included), counted from the encounter's start.

export interface Range {
  from: number
  to: number
}

const prefix = 'Trimmed '

/** Default name of a trimmed copy (analytics.TrimmedName). */
export function trimmedName(title: string, maxLength: number): string {
  const name = title.startsWith(prefix) ? title : prefix + title
  return [...name].slice(0, maxLength).join('')
}

/** What to keep at first: up to the last attack when only damage over time follows it. */
export function suggestedRange(a: Activity): Range {
  return { from: 0, to: a.last_attack_s >= 0 ? Math.min(a.last_attack_s + 1, a.span_s) : a.span_s }
}

/** Moves one end of r to second v, keeping at least one second within the span. */
export function moveEnd(r: Range, end: 'from' | 'to', v: number, span: number): Range {
  v = Math.round(v)
  return end === 'from' ? { from: Math.max(0, Math.min(v, r.to - 1)), to: r.to } : { from: r.from, to: Math.min(span, Math.max(v, r.from + 1)) }
}

/** Duration, damage and DPS of the kept part, as the trimmed copy will have them. */
export function kept(a: Activity, r: Range): { duration: number; damage: number; dps: number } {
  let secs = 0
  for (const g of a.segments) secs += Math.max(0, Math.min(g.to_s, r.to) - Math.max(g.from_s, r.from))
  secs = Math.max(1, secs)
  let damage = 0
  for (const x of a.seconds) if (x.s >= r.from && x.s < r.to) damage += x.direct + x.dot
  return { duration: secs, damage, dps: damage / secs }
}

/** Bars for the chart: damage per second in at most n equal steps. */
export function bars(a: Activity, n: number): { step: number; direct: number[]; dot: number[] } {
  const step = Math.max(1, Math.ceil(a.span_s / n))
  const len = Math.ceil(a.span_s / step)
  const direct = new Array<number>(len).fill(0)
  const dot = new Array<number>(len).fill(0)
  for (const x of a.seconds) {
    const i = Math.floor(x.s / step)
    if (i < 0 || i >= len) continue
    direct[i] += x.direct / step
    dot[i] += x.dot / step
  }
  return { step, direct, dot }
}

/** Reads "75", "1:15" or "1:02:03" as seconds; null when it is none of these. */
export function parseTime(s: string): number | null {
  const m = s.trim().match(/^(?:(?:(\d+):)?(\d+):)?(\d+)$/)
  return m ? Number(m[1] ?? 0) * 3600 + Number(m[2] ?? 0) * 60 + Number(m[3]) : null
}
