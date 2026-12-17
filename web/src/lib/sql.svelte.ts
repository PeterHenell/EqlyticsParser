// State of the SQL tab, kept while switching tabs and across reloads.
import { href } from './router.svelte'

const KEY = 'eqlytics.sql'

export const defaultQuery = `SELECT source_owner AS actor, sum(amount) AS damage, count(*) AS hits
FROM events
WHERE event_type IN ('melee','spell_damage','proc','damage_shield','dot') AND source_is_player
GROUP BY 1 ORDER BY 2 DESC LIMIT 20`

function load(): string {
  try {
    return localStorage.getItem(KEY) || defaultQuery
  } catch {
    return defaultQuery
  }
}

class SqlState {
  #query = $state(load())
  get query() {
    return this.#query
  }
  set query(q: string) {
    this.#query = q
    try {
      localStorage.setItem(KEY, q)
    } catch {
      /* storage full or blocked: keep it for this session only */
    }
  }
}

export const sqlState = new SqlState()

/** Link that opens the SQL tab with q filled in and run. */
export const sqlHref = (q: string) => href('sql', q)

/** Quotes s as an SQL string literal. */
export const sqlString = (s: string) => `'${s.replaceAll("'", "''")}'`

/** Narrows a section query with an actor column to one actor. */
export const forActor = (q: string, actor: string) => `SELECT * FROM (\n${q}\n) WHERE actor = ${sqlString(actor)}\nORDER BY total DESC`
