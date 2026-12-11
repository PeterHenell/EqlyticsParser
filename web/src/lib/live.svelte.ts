import type { Snapshot } from './types'

/**
 * The live snapshot stream (/api/live). EventSource reconnects by itself;
 * `connected` drops to false while it does.
 */
class Live {
  snap = $state<Snapshot | null>(null)
  connected = $state(false)
  private es: EventSource | null = null

  connect() {
    if (this.es) return
    const es = new EventSource('/api/live')
    es.addEventListener('open', () => (this.connected = true))
    es.addEventListener('error', () => (this.connected = false))
    es.addEventListener('snapshot', (e) => {
      this.connected = true
      this.snap = JSON.parse((e as MessageEvent<string>).data)
    })
    this.es = es
  }
}

export const live = new Live()
