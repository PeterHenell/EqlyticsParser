// Series colors for the DPS chart: the dark-mode steps of a validated
// categorical palette (dataviz reference palette; adjacent-pair CVD and
// normal-vision checks pass on a dark surface). Assigned in fixed order and
// kept per actor, so a color follows the player, not the rank.
export const seriesColors = [
  '#338ced', // blue
  '#e76624', // orange
  '#00a888', // aqua
  '#d28e05', // yellow
  '#e24d8b', // magenta
  '#0aac23', // green
  '#9887ef', // violet
  '#eb6263', // red
]

export const raidColor = '#d4d4d8'

// Total damage so far: a quiet filled area behind the DPS lines, read
// against its own right-hand axis.
export const totalColor = '#8b8b94'
export const totalFill = 'rgba(139, 139, 148, 0.14)'

/** Stable actor -> color assignment for one encounter. */
export class ColorMap {
  private map = new Map<string, string>()
  private key = ''

  /** Start over when the encounter changes. */
  reset(key: string) {
    if (key !== this.key) {
      this.key = key
      this.map.clear()
    }
  }

  get(actor: string): string | undefined {
    return this.map.get(actor)
  }

  /** Assigns the next free slot to new actors; returns undefined past eight. */
  assign(actor: string): string | undefined {
    let c = this.map.get(actor)
    if (c) return c
    const used = new Set(this.map.values())
    c = seriesColors.find((x) => !used.has(x))
    if (c) this.map.set(actor, c)
    return c
  }

  /** Frees colors of actors no longer shown. */
  keep(actors: string[]) {
    for (const a of [...this.map.keys()]) if (!actors.includes(a)) this.map.delete(a)
  }
}
