// Number and time formatting for the live view.

/** Compact number: 950, 12.3k, 4.56M. */
export function compact(n: number): string {
  const a = Math.abs(n)
  if (a < 1000) return Math.round(n).toString()
  if (a < 1e6) return trim(n / 1e3, a < 1e4 ? 2 : a < 1e5 ? 1 : 0) + 'k'
  if (a < 1e9) return trim(n / 1e6, a < 1e7 ? 2 : a < 1e8 ? 1 : 0) + 'M'
  return trim(n / 1e9, 2) + 'B'
}

function trim(n: number, digits: number): string {
  const s = n.toFixed(digits)
  return s.includes('.') ? s.replace(/\.?0+$/, '') : s
}

/** Thousands separators: 1,234,567. */
export function grouped(n: number): string {
  return Math.round(n).toLocaleString('en-US')
}

/** Money in copper as the game writes it: 3p 5g 2s 7c. */
export function coins(copper: number): string {
  let rest = Math.round(Math.abs(copper))
  const parts: string[] = []
  for (const [unit, size] of [['p', 1000], ['g', 100], ['s', 10], ['c', 1]] as const) {
    const n = Math.floor(rest / size)
    rest -= n * size
    if (n > 0) parts.push(grouped(n) + unit)
  }
  return (copper < 0 ? '-' : '') + (parts.join(' ') || '0c')
}

/** Seconds as m:ss or h:mm:ss. */
export function duration(s: number): string {
  s = Math.max(0, Math.floor(s))
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  const sec = (s % 60).toString().padStart(2, '0')
  return h > 0 ? `${h}:${m.toString().padStart(2, '0')}:${sec}` : `${m}:${sec}`
}

/**
 * Log timestamps are the game's local wall clock sent as UTC ("floating"
 * time), so show them in UTC to get the clock the player saw.
 */
export function clock(iso: string): string {
  const d = new Date(iso)
  if (isNaN(d.getTime())) return ''
  const p = (n: number) => n.toString().padStart(2, '0')
  return `${p(d.getUTCHours())}:${p(d.getUTCMinutes())}:${p(d.getUTCSeconds())}`
}

/** Share of total as a percentage string (one decimal under 10%). */
export function pct(part: number, total: number): string {
  if (total <= 0) return '0%'
  const v = (part / total) * 100
  return (v < 10 ? v.toFixed(1) : Math.round(v).toString()) + '%'
}

/** Like pct, but a dash when there is nothing to divide by (no attempts). */
export function ratio(part: number, total: number): string {
  return total > 0 ? pct(part, total) : '—'
}

/** File size: 106 MB. */
export function bytes(n: number): string {
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${Math.round(n / 1024)} KB`
  return `${Math.round(n / 1024 / 1024)} MB`
}

/** Last path element, for either slash style. */
export function basename(p: string): string {
  return p.split(/[\\/]/).pop() ?? p
}

/** Trailing moving average over `window` points (melee rounds are bursty). */
export function smooth(xs: number[], window: number): number[] {
  if (window <= 1) return xs
  const out = new Array<number>(xs.length)
  let sum = 0
  for (let i = 0; i < xs.length; i++) {
    sum += xs[i]
    if (i >= window) sum -= xs[i - window]
    out[i] = sum / Math.min(i + 1, window)
  }
  return out
}

/** Running total of per-second rates in buckets of `step` seconds. */
export function cumulative(perSecond: number[], step: number): number[] {
  const out = new Array<number>(perSecond.length)
  let sum = 0
  for (let i = 0; i < perSecond.length; i++) {
    sum += perSecond[i] * step
    out[i] = sum
  }
  return out
}

/** Escapes text for HTML strings (chart tooltips). */
export function escapeHtml(s: string): string {
  return s.replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]!)
}
