// Analytics API (internal/analytics, /api/analytics/*).

export interface Filter {
  character: string
  server: string
  from: string
  to: string
  enemy: string
  min_duration: number
}

export const emptyFilter = (): Filter => ({ character: '', server: '', from: '', to: '', enemy: '', min_duration: 0 })

export interface CharacterSummary {
  character: string
  server: string
  first: string
  last: string
  encounters: number
  seconds: number
  damage: number
}

export interface EncounterRow {
  log_id: string
  id: number
  character: string
  server: string
  start: string
  duration_s: number
  primary_enemy: string
  /** The name the user gave the encounter, if any. */
  name?: string
  /** A renamed, merged or trimmed copy; sources are the "log_id:id" it was made from. */
  is_copy?: boolean
  sources?: string[]
  enemies: number
  damage_dealt: number
  damage_taken: number
  healing: number
  overheal: number
  kills: number
  dps: number
}

export interface Fight {
  id: number
  enemy: string
  start: string
  duration_s: number
  damage_dealt: number
  damage_taken: number
  killed: boolean
}

export interface ActorDamage {
  actor: string
  is_player: boolean
  total: number
  rate: number
  hits: number
  crits: number
  misses: number
  max_hit: number
  /** Damage done only: misses by outcome (miss, dodge, parry, resist, ...). */
  outcomes?: Record<string, number>
  crit_total?: number
}

export interface ActorHealing {
  actor: string
  is_player: boolean
  effective: number
  overheal: number
  rate: number
  casts: number
}

export interface SpellRow {
  actor: string
  spell: string
  /** Damage only: Melee, Spell: fire, Damage over time, Damage shield, Proc. */
  type?: string
  total: number
  overheal?: number
  count: number
  crits: number
  crit_total?: number
  misses: number
  max: number
  min?: number
}

/** One actor's damage of one type, summed over its skills. */
export interface DamageTypeRow {
  actor: string
  type: string
  total: number
  hits: number
  crits: number
  crit_total: number
  misses: number
  max: number
}

export interface Timeline {
  start: string
  step_s: number
  raid: number[]
  healing: number[]
  taken: number[]
  actors: string[]
  points: number[][]
}

export interface EncounterDetail {
  encounter: EncounterRow
  fights: Fight[]
  damage: ActorDamage[]
  taken: ActorDamage[]
  healing: ActorHealing[]
  heals_received: ActorHealing[]
  damage_spells: SpellRow[]
  damage_types: DamageTypeRow[]
  heal_spells: SpellRow[]
  timeline: Timeline
  /** The SQL behind each section, with this encounter's values filled in. */
  queries?: Partial<Record<'fights' | 'damage' | 'taken' | 'healing' | 'heals_received' | 'damage_skills' | 'damage_types' | 'heal_spells' | 'timeline', string>>
}

/** Second by second damage of an encounter, to pick the part to keep when trimming. */
export interface Activity {
  span_s: number
  /** The stretches its duration counts (more than one for a merge). */
  segments: { from_s: number; to_s: number }[]
  /** Only seconds with damage; s counts from the encounter's start. */
  seconds: { s: number; direct: number; dot: number }[]
  /** Second of the last attack; later there is only damage over time. -1 when none. */
  last_attack_s: number
}

export interface Actor {
  name: string
  damage: number
  healing: number
  encounters: number
}

export interface TrendPoint {
  log_id: string
  id: number
  start: string
  primary_enemy: string
  name?: string
  duration_s: number
  damage: number
  dps: number
  healing: number
  hps: number
  damage_share: number
}

export interface Coverage {
  lines: number
  unparsed: number
  by_type: { type: string; count: number }[]
  by_date: { date: string; lines: number; unparsed: number }[]
  shapes: { shape: string; count: number; example: string }[]
  queries?: Partial<Record<'by_type' | 'by_date' | 'shapes', string>>
}

export interface LootedItem {
  item: string
  count: number
  first: string
  last: string
  kept: number
  sold: number
  sold_value: number
  best_price: number
}

/** One looted item. fate: looted (nothing more logged), inventory, bank, sold, destroyed. */
export interface LootEvent {
  log_id: string
  line_no: number
  ts: string
  item: string
  qty: number
  looter: string
  from?: string
  fate: string
  copper: number
}

export interface MoneyEvent {
  log_id: string
  line_no: number
  ts: string
  kind: string
  copper: number
}

/** The loot page. All money is in copper. */
export interface Loot {
  totals: {
    items: number
    different_items: number
    sold: number
    sold_value: number
    money_looted: number
    merchants: number
    other: number
  }
  items: LootedItem[]
  recent: LootEvent[]
  money_recent: MoneyEvent[]
  money_top: MoneyEvent[]
  money_days: { date: string; looted: number; sold_loot: number; merchants: number; other: number }[]
  has_loot: boolean
  queries: Partial<Record<'totals' | 'money_total' | 'items' | 'recent' | 'money_recent' | 'money_top' | 'money_days', string>>
}

export interface ConsoleResult {
  columns: string[]
  rows: unknown[][]
  truncated: boolean
  ms: number
}

/** Error with the HTTP status, so 409 (no data folder) can be told apart. */
export class ApiError extends Error {
  constructor(
    message: string,
    public status: number,
  ) {
    super(message)
  }
}

async function get<T>(path: string, params: Record<string, string | number> = {}): Promise<T> {
  const q = new URLSearchParams()
  for (const [k, v] of Object.entries(params)) if (v !== '' && v !== 0) q.set(k, String(v))
  const qs = q.toString()
  return parse<T>(await fetch('/api/analytics/' + path + (qs ? '?' + qs : '')))
}

async function parse<T>(res: Response): Promise<T> {
  const text = await res.text()
  if (!res.ok) {
    let msg = text
    try {
      msg = JSON.parse(text).error ?? text
    } catch {
      /* plain text */
    }
    throw new ApiError(msg.trim() || res.statusText, res.status)
  }
  return JSON.parse(text) as T
}

/** An encounter's display title: the user's name for it, else the main enemy. */
export const encounterTitle = (e: { name?: string; primary_enemy: string }) => e.name || e.primary_enemy || '(no enemy)'

/** Longest custom encounter name, in characters (analytics.MaxNameLen). */
export const maxNameLength = 120

async function send<T>(method: string, path: string, body: unknown): Promise<T> {
  return parse<T>(
    await fetch('/api/analytics/' + path, { method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }),
  )
}

const fp = (f: Filter) => ({ ...f }) as unknown as Record<string, string | number>

export const analytics = {
  overview: () => get<CharacterSummary[]>('overview'),
  encounters: (f: Filter, limit = 5000) => get<{ total: number; rows: EncounterRow[]; sql?: string }>('encounters', { ...fp(f), limit }),
  encounter: (log_id: string, id: number) => get<EncounterDetail>('encounter', { log_id, id }),
  actors: (f: Filter) => get<Actor[]>('actors', fp(f)),
  trend: (f: Filter, actor: string) => get<TrendPoint[]>('trend', { ...fp(f), actor }),
  loot: (f: Filter, search: string, everyone: boolean) =>
    get<Loot>('loot', { character: f.character, server: f.server, from: f.from, to: f.to, search, everyone: everyone ? 1 : 0 }),
  coverage: (f: Filter) => get<Coverage>('coverage', fp(f)),
  /**
   * Names an encounter. The parsed rows are not changed: a copy is written
   * under the name, so the returned row can have a new log_id and id
   * (the original stays). A copy is renamed in place.
   */
  rename: (log_id: string, id: number, name: string) => send<EncounterRow>('PUT', 'encounter/name', { log_id, id, name }),
  /** Copies several encounters into one new, named encounter. */
  merge: (encounters: { log_id: string; id: number }[], name: string) => send<EncounterRow>('POST', 'encounters/merge', { encounters, name }),
  activity: (log_id: string, id: number) => get<Activity>('encounter/activity', { log_id, id }),
  /** Copies seconds from_s (included) to to_s (not included) into a new, named encounter. */
  trim: (log_id: string, id: number, from_s: number, to_s: number, name: string) =>
    send<EncounterRow>('POST', 'encounter/trim', { log_id, id, from_s, to_s, name }),
  sql: async (sql: string) =>
    parse<ConsoleResult>(
      await fetch('/api/analytics/sql', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ sql }),
      }),
    ),
}
