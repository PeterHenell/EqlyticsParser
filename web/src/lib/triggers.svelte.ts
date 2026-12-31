// The Triggers page's state, kept while switching tabs.
import { triggersApi, type Library, type Trigger, type TriggerStatus } from './triggers'

const openKey = 'eqlytics.triggers.open'

function loadOpen(): Set<string> {
  try {
    return new Set(JSON.parse(localStorage.getItem(openKey) ?? '[]') as string[])
  } catch {
    return new Set()
  }
}

class TriggerState {
  lib = $state.raw<Library | null>(null)
  status = $state.raw<TriggerStatus | null>(null)
  error = $state('')
  notice = $state('')
  /** '' follows the character who plays. */
  picked = $state('')
  open = $state.raw(loadOpen())
  filter = $state('')
  /** A trigger to edit that is not saved yet, with the line it was made from. */
  start = $state.raw<{ trigger: Trigger; line: string } | null>(null)
  /** Whether the editor holds changes. */
  dirty = $state(false)

  get character(): string {
    return this.picked || this.lib?.current || this.lib?.characters?.[0] || ''
  }

  setOpen(id: string, on: boolean) {
    const next = new Set(this.open)
    if (on) next.add(id)
    else next.delete(id)
    this.open = next
    localStorage.setItem(openKey, JSON.stringify([...next]))
  }

  /** Runs a change and shows its result; reports whether it worked. */
  async run(f: () => Promise<Library>, notice = ''): Promise<Library | null> {
    this.error = this.notice = ''
    try {
      this.lib = await f()
      this.notice = notice
      return this.lib
    } catch (e) {
      this.error = (e as Error).message
      return null
    }
  }

  async refresh() {
    try {
      const [lib, status] = await Promise.all([triggersApi.library(), triggersApi.status()])
      this.lib = lib
      this.status = status
    } catch {
      /* the header shows that Eqlytics is gone */
    }
  }

  /** Asks before unsaved changes are lost. */
  leave(): boolean {
    if (this.dirty && !confirm('This trigger has changes that are not saved. Drop them?')) return false
    this.dirty = false
    return true
  }
}

export const triggers = new TriggerState()
