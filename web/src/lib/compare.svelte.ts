import { href } from './router.svelte'

/** An encounter picked for comparison. */
export interface Pick {
  log_id: string
  id: number
}

const same = (a: Pick, b: Pick) => a.log_id === b.log_id && a.id === b.id

// The encounters ticked in the list (to compare two, or merge several),
// kept while moving between Analytics pages.
class CompareState {
  picks = $state<Pick[]>([])
  has(p: Pick) {
    return this.picks.some((q) => same(p, q))
  }
  /** Ticks or unticks p. */
  toggle(p: Pick) {
    if (this.has(p)) this.picks = this.picks.filter((q) => !same(p, q))
    else this.picks = [...this.picks, { log_id: p.log_id, id: p.id }]
  }
  clear() {
    this.picks = []
  }
}

export const compare = new CompareState()

/** Link to the compare page for a and b (either may be missing). */
export function compareHref(a?: Pick, b?: Pick): string {
  const parts: (string | number)[] = ['analytics', 'compare']
  if (a) parts.push(a.log_id, a.id)
  if (b) parts.push(b.log_id, b.id)
  return href(...parts)
}
