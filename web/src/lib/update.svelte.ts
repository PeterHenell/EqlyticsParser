import { api } from './api'
import { desktop } from './desktop'
import type { UpdateStatus } from './types'

/**
 * Update state. The server checks GitHub hourly; the UI reads its result
 * every minute (it is local), and the user can check now or install from Settings or
 * the header.
 */
class Updates {
  st = $state<UpdateStatus | null>(null)
  /** '' | 'installing' (download + swap) | 'restarting' (waiting for the new server) */
  phase = $state<'' | 'installing' | 'restarting'>('')
  error = $state('')
  private timer: ReturnType<typeof setInterval> | null = null

  start() {
    if (this.timer) return
    this.refresh()
    this.timer = setInterval(() => this.refresh(), 60 * 1000)
  }

  async refresh() {
    try {
      this.st = await api.updateStatus()
    } catch {
      /* server offline; the header shows that */
    }
  }

  async check() {
    this.error = ''
    if (this.st) this.st = { ...this.st, checking: true }
    try {
      this.st = await api.checkUpdate()
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e)
      await this.refresh()
    }
  }

  async install() {
    const target = this.st?.latest
    if (!target) return
    if (!confirm(`Install Eqlytics ${target}? The app saves your data, restarts, and ${desktop ? 'opens again' : 'this page reloads'} by itself.`)) return
    this.error = ''
    this.phase = 'installing'
    try {
      await api.installUpdate()
    } catch (e) {
      this.phase = ''
      this.error = e instanceof Error ? e.message : String(e)
      await this.refresh()
      return
    }
    this.phase = 'restarting'
    // Wait for the new server to answer with the new version, then reload
    // so the page runs the new UI too.
    const deadline = Date.now() + 60_000
    while (Date.now() < deadline) {
      await new Promise((r) => setTimeout(r, 1000))
      try {
        const v = await api.version()
        if (v.version.startsWith(target)) {
          location.reload()
          return
        }
      } catch {
        /* still restarting */
      }
    }
    this.phase = ''
    this.error = `Eqlytics did not come back after updating to ${target}. Start it again by hand.`
  }
}

export const updates = new Updates()
