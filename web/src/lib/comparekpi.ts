// KPIs for comparing two encounters side by side.
import type { EncounterDetail, SpellRow } from './analytics'
import { compact, duration, grouped, pct } from './format'

/** Which way is an improvement: 'up' (more is better), 'down', or neither. */
export type Better = 'up' | 'down' | null

export interface Kpi {
  label: string
  /** Raw values for the difference (null: not applicable on that side). */
  a: number | null
  b: number | null
  /** Display text per side. */
  ta: string
  tb: string
  better: Better
  title?: string
}

interface Sums {
  total: number
  hits: number
  misses: number
  crits: number
  critTotal: number
  max: number
}

const none: Sums = { total: 0, hits: 0, misses: 0, crits: 0, critTotal: 0, max: 0 }

function sumDamage(rows: EncounterDetail['damage']): Sums {
  return rows.reduce(
    (s, a) => ({
      total: s.total + a.total,
      hits: s.hits + a.hits,
      misses: s.misses + a.misses,
      crits: s.crits + a.crits,
      critTotal: s.critTotal + (a.crit_total ?? 0),
      max: Math.max(s.max, a.max_hit),
    }),
    none,
  )
}

const frac = (part: number, total: number) => (total > 0 ? part / total : null)
const rate = (v: number, secs: number) => v / Math.max(1, secs)

type Num = (d: EncounterDetail) => number | null
type Fmt = (v: number | null, d: EncounterDetail) => string

function kpi(label: string, a: EncounterDetail, b: EncounterDetail, value: Num, fmt: Fmt, better: Better, title?: string): Kpi {
  const va = value(a)
  const vb = value(b)
  return { label, a: va, b: vb, ta: fmt(va, a), tb: fmt(vb, b), better, title }
}

const num: Fmt = (v) => (v === null ? '—' : compact(v))
const int: Fmt = (v) => (v === null ? '—' : grouped(v))
const share: Fmt = (v) => (v === null ? '—' : pct(v, 1))

/** KPIs of the whole encounter (everyone's damage and healing). */
export function encounterKpis(a: EncounterDetail, b: EncounterDetail): Kpi[] {
  const sa = sumDamage(a.damage)
  const sb = sumDamage(b.damage)
  const s = (d: EncounterDetail) => (d === a ? sa : sb)
  return [
    kpi('Duration', a, b, (d) => d.encounter.duration_s, (v) => duration(v ?? 0), null),
    kpi('Raid DPS', a, b, (d) => d.encounter.dps, num, 'up'),
    kpi('Damage', a, b, (d) => d.encounter.damage_dealt, num, 'up'),
    kpi('Hits', a, b, (d) => s(d).hits, int, 'up'),
    kpi('Misses', a, b, (d) => s(d).misses, int, 'down', 'Misses, dodges, parries, blocks, ripostes, absorbs and resisted spells'),
    kpi('Hit %', a, b, (d) => frac(s(d).hits, s(d).hits + s(d).misses), share, 'up', 'Hits out of hits and misses'),
    kpi('Crits', a, b, (d) => s(d).crits, int, 'up'),
    kpi('Crit %', a, b, (d) => frac(s(d).crits, s(d).hits), share, 'up', 'Hits that were critical'),
    kpi('Crit damage', a, b, (d) => frac(s(d).critTotal, s(d).total), share, 'up', 'Share of damage from critical hits'),
    kpi('Avg hit', a, b, (d) => (s(d).hits ? s(d).total / s(d).hits : null), num, 'up'),
    kpi('Max hit', a, b, (d) => s(d).max, num, 'up'),
    kpi('Healing', a, b, (d) => d.encounter.healing, num, 'up'),
    kpi('HPS', a, b, (d) => rate(d.encounter.healing, d.encounter.duration_s), num, 'up'),
    kpi('Overheal', a, b, (d) => frac(d.encounter.overheal, d.encounter.healing + d.encounter.overheal), share, 'down', 'Share of healing cast that overhealed'),
    kpi('Damage taken', a, b, (d) => d.encounter.damage_taken, num, 'down'),
    kpi('Kills', a, b, (d) => d.encounter.kills, int, 'up'),
  ]
}

/** One player's KPIs in each encounter (pets count for their owner). */
export function actorKpis(a: EncounterDetail, b: EncounterDetail, actor: string): Kpi[] {
  const dmg = (d: EncounterDetail) => d.damage.find((x) => x.actor === actor)
  const heal = (d: EncounterDetail) => d.healing.find((x) => x.actor === actor)
  const taken = (d: EncounterDetail) => d.taken.find((x) => x.actor === actor)
  const s = (d: EncounterDetail): Sums => {
    const x = dmg(d)
    return x ? { total: x.total, hits: x.hits, misses: x.misses, crits: x.crits, critTotal: x.crit_total ?? 0, max: x.max_hit } : none
  }
  const raid = (d: EncounterDetail) => d.damage.reduce((t, x) => t + x.total, 0)
  return [
    kpi('DPS', a, b, (d) => rate(s(d).total, d.encounter.duration_s), num, 'up'),
    kpi('Damage', a, b, (d) => s(d).total, num, 'up'),
    kpi('Share of damage', a, b, (d) => frac(s(d).total, raid(d)), share, 'up'),
    kpi('Hits', a, b, (d) => s(d).hits, int, 'up'),
    kpi('Misses', a, b, (d) => s(d).misses, int, 'down', 'Misses, dodges, parries, blocks, ripostes, absorbs and resisted spells'),
    kpi('Hit %', a, b, (d) => frac(s(d).hits, s(d).hits + s(d).misses), share, 'up', 'Hits out of hits and misses'),
    kpi('Crits', a, b, (d) => s(d).crits, int, 'up'),
    kpi('Crit %', a, b, (d) => frac(s(d).crits, s(d).hits), share, 'up', 'Hits that were critical'),
    kpi('Crit damage', a, b, (d) => frac(s(d).critTotal, s(d).total), share, 'up', 'Share of damage from critical hits'),
    kpi('Avg hit', a, b, (d) => (s(d).hits ? s(d).total / s(d).hits : null), num, 'up'),
    kpi('Max hit', a, b, (d) => s(d).max, num, 'up'),
    kpi('Healing', a, b, (d) => heal(d)?.effective ?? 0, num, 'up'),
    kpi('HPS', a, b, (d) => rate(heal(d)?.effective ?? 0, d.encounter.duration_s), num, 'up'),
    kpi('Overheal', a, b, (d) => frac(heal(d)?.overheal ?? 0, (heal(d)?.effective ?? 0) + (heal(d)?.overheal ?? 0)), share, 'down', 'Share of healing cast that overhealed'),
    kpi('Damage taken', a, b, (d) => taken(d)?.total ?? 0, num, 'down'),
  ]
}

/** Players with damage or healing in either encounter, biggest first. */
export function compareActors(a: EncounterDetail, b: EncounterDetail): string[] {
  const m = new Map<string, number>()
  for (const d of [a, b]) {
    for (const x of d.damage) if (x.is_player && x.actor) m.set(x.actor, (m.get(x.actor) ?? 0) + x.total)
    for (const x of d.healing) if (x.is_player && x.actor) m.set(x.actor, (m.get(x.actor) ?? 0) + x.effective)
  }
  return [...m.entries()].sort((x, y) => y[1] - x[1] || x[0].localeCompare(y[0])).map(([k]) => k)
}

/** The player to show first: "You" (the log's owner) when there, else the biggest. */
export function defaultActor(actors: string[]): string {
  return actors.includes('You') ? 'You' : (actors[0] ?? '')
}

/** One skill's numbers in each encounter, for the skill comparison table. */
export interface SkillPair {
  spell: string
  type: string
  a?: SpellRow
  b?: SpellRow
  dpsA: number
  dpsB: number
}

export function skillPairs(a: EncounterDetail, b: EncounterDetail, actor: string): SkillPair[] {
  const m = new Map<string, SkillPair>()
  const add = (d: EncounterDetail, side: 'a' | 'b') => {
    for (const s of d.damage_spells) {
      if (s.actor !== actor) continue
      const p = m.get(s.spell) ?? { spell: s.spell, type: s.type ?? '', dpsA: 0, dpsB: 0 }
      p[side] = s
      if (side === 'a') p.dpsA = rate(s.total, d.encounter.duration_s)
      else p.dpsB = rate(s.total, d.encounter.duration_s)
      p.type ||= s.type ?? ''
      m.set(s.spell, p)
    }
  }
  add(a, 'a')
  add(b, 'b')
  return [...m.values()].sort((x, y) => (y.a?.total ?? 0) + (y.b?.total ?? 0) - (x.a?.total ?? 0) - (x.b?.total ?? 0))
}

/** B relative to A, e.g. "+12%"; '' when it can't be said. */
export function delta(a: number | null, b: number | null): { text: string; sign: number } {
  if (a === null || b === null) return { text: '', sign: 0 }
  if (a === b) return { text: '=', sign: 0 }
  if (a === 0) return { text: 'new', sign: b > 0 ? 1 : -1 }
  const v = ((b - a) / Math.abs(a)) * 100
  const r = Math.abs(v) < 10 ? v.toFixed(1) : Math.round(v).toString()
  return { text: (v > 0 ? '+' : '') + r + '%', sign: Math.sign(v) }
}

