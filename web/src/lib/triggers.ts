import { call } from './api'

export interface Pattern {
  match: string
  plain?: boolean
  case_sensitive?: boolean
}
export interface Splash {
  text: string
  color?: string
  size?: number
  seconds?: number
}
export interface Sound {
  name?: string
  file?: string
  volume?: number
}
export interface Speech {
  text: string
  interrupt?: boolean
}
export interface Actions {
  splash?: Splash
  sound?: Sound
  speech?: Speech
}
export interface Timer {
  name?: string
  kind: 'countdown' | 'repeat' | 'stopwatch'
  seconds?: number
  again: 'restart' | 'restart_all' | 'ignore' | 'another'
  color?: string
  warn_at?: number
  warn?: Actions
  end?: Actions
  end_early?: Pattern[]
}
export interface Trigger extends Pattern, Actions {
  id: string
  name: string
  comment?: string
  on: boolean
  timer?: Timer
}
export interface Folder {
  id?: string
  name?: string
  comment?: string
  on: boolean
  folders?: Folder[]
  triggers?: Trigger[]
}
export type Switches = Record<string, Record<string, boolean>>

export interface Library {
  root: Folder
  switches: Switches
  characters: string[] | null
  current: string
  sounds: string[]
  files: string[]
  error?: string
  imported?: { folder: string; added: number; updated: number; notes?: string[] }
  saved?: string
}

export interface TriggerEvent {
  at: string
  trigger: string
  trigger_name: string
  splash?: Splash
  sound?: Sound
  speech?: Speech
  timer?: { name: string; start: string; end?: string }
  stopped?: { name: string }
}
export interface TriggerStatus {
  character: string
  running: number
  problems: { trigger: string; name: string; reason: string }[] | null
  error?: string
  recent: TriggerEvent[] | null
}
export interface LineResult {
  matches: boolean
  captured: { name: string; text: string }[]
  events: TriggerEvent[] | null
}
export interface LogResult {
  total: number
  hits: { at: string; line: string; events: TriggerEvent[] }[]
  lines: number
  files: number
  problems: { reason: string }[] | null
  ms: number
}

const post = <T>(path: string, body: unknown) => call<T>('POST', '/api/triggers/' + path, body)

async function upload(path: string, file: File, query: Record<string, string>): Promise<Library> {
  const q = new URLSearchParams({ name: file.name, ...query })
  const res = await fetch(`/api/triggers/${path}?${q}`, { method: 'POST', body: file })
  const answer = await res.json()
  if (!res.ok) throw new Error(answer.error ?? res.statusText)
  return answer as Library
}

export const triggersApi = {
  library: () => call<Library>('GET', '/api/triggers'),
  status: () => call<TriggerStatus>('GET', '/api/triggers/status'),
  save: (trigger: Trigger, parent: string, character: string) => post<Library>('save', { trigger, parent, character }),
  folder: (f: { id?: string; parent?: string; name: string; comment?: string }) => post<Library>('folder', f),
  move: (ids: string[], into: string) => post<Library>('move', { ids, into }),
  remove: (id: string) => post<Library>('delete', { id }),
  toggle: (character: string, id: string, on: boolean) => post<Library>('switch', { character, id, on }),
  copySwitches: (from: string, to: string) => post<Library>('copy-switches', { from, to }),
  importPack: (file: File, into: string) => upload('import', file, { into }),
  addStarter: (character: string) => post<Library>('starter', { character }),
  addSound: (file: File) => upload('sound', file, {}),
  exportPack: (id: string) => post<{ path: string }>('export', { id }),
  line: (trigger: Trigger, line: string, character: string) => post<LineResult>('line', { trigger, line, character }),
  preview: (trigger: Trigger, line: string, character: string) => post<LineResult>('preview', { trigger, line, character }),
  test: (trigger: Trigger) => post<LogResult>('test', { trigger }),
}

/** A visible line of the tree. */
export interface Row {
  id: string
  name: string
  depth: number
  parent: string
  folder?: Folder
  trigger?: Trigger
  /** The folder above that is off, which switches this one off too. */
  offBy?: string
  on: boolean
}

export const isOn = (sw: Switches, character: string, item: { id?: string; on: boolean }) =>
  sw[character]?.[item.id ?? ''] ?? item.on

/** The tree as lines: folders in `open` show what is inside; a filter shows what matches and the folders above it. */
export function rows(root: Folder, sw: Switches, character: string, open: Set<string>, filter = ''): Row[] {
  const words = filter.toLowerCase().split(/\s+/).filter(Boolean)
  const hit = (...texts: (string | undefined)[]) => {
    const text = texts.join('\n').toLowerCase()
    return words.every((w) => text.includes(w))
  }
  const out: Row[] = []
  const walk = (f: Folder, depth: number, offBy: string | undefined, all: boolean): boolean => {
    let any = false
    for (const sub of f.folders ?? []) {
      const at = out.length
      const on = isOn(sw, character, sub)
      const named = words.length > 0 && hit(sub.name)
      out.push({ id: sub.id!, name: sub.name ?? '', depth, parent: f.id ?? '', folder: sub, offBy, on })
      const inside = words.length > 0 || open.has(sub.id!) ? walk(sub, depth + 1, offBy ?? (on ? undefined : sub.name), all || named) : false
      if (words.length && !all && !named && !inside) out.length = at
      else any = true
    }
    for (const t of f.triggers ?? []) {
      if (words.length && !all && !hit(t.name, t.match)) continue
      any = true
      out.push({ id: t.id, name: t.name, depth, parent: f.id ?? '', trigger: t, offBy, on: isOn(sw, character, t) })
    }
    return any
  }
  walk(root, 0, undefined, false)
  return out
}

export interface Found {
  folder?: Folder
  trigger?: Trigger
  /** Ids of the folders above, from the top; '' is the top level. */
  above: string[]
}

export function find(root: Folder, id: string): Found | null {
  const walk = (f: Folder, above: string[]): Found | null => {
    if ((f.id ?? '') === id) return { folder: f, above }
    const inside = [...above, f.id ?? '']
    const t = f.triggers?.find((t) => t.id === id)
    if (t) return { trigger: t, above: inside }
    for (const s of f.folders ?? []) {
      const r = walk(s, inside)
      if (r) return r
    }
    return null
  }
  return walk(root, [])
}

/** Every folder with its path, for a list to pick from. */
export function folderList(root: Folder): { id: string; path: string }[] {
  const out = [{ id: '', path: 'Top level' }]
  const walk = (f: Folder, path: string) => {
    for (const s of f.folders ?? []) {
      const p = path ? `${path} / ${s.name}` : (s.name ?? '')
      out.push({ id: s.id!, path: p })
      walk(s, p)
    }
  }
  walk(root, '')
  return out
}

export function countTriggers(f: Folder): number {
  return (f.triggers?.length ?? 0) + (f.folders ?? []).reduce((n, s) => n + countTriggers(s), 0)
}

/** Reads 90, 1:30, 1:02:03, 1.5, 2m or 1h 30m as seconds; NaN when it is none of those. */
export function parseDuration(text: string): number {
  const t = text.trim().toLowerCase().replace(',', '.')
  if (/^\d+(\.\d+)?$/.test(t)) return Number(t)
  if (/^\d+(:[0-5]?\d){1,2}(\.\d+)?$/.test(t)) return t.split(':').reduce((s, p) => s * 60 + Number(p), 0)
  const m = t.match(/^(?:(\d+(?:\.\d+)?)\s*h)?\s*(?:(\d+(?:\.\d+)?)\s*m(?:in)?)?\s*(?:(\d+(?:\.\d+)?)\s*s(?:ec)?)?$/)
  if (!m || !(m[1] || m[2] || m[3])) return NaN
  return Number(m[1] ?? 0) * 3600 + Number(m[2] ?? 0) * 60 + Number(m[3] ?? 0)
}

export function formatDuration(s: number | undefined): string {
  if (!s) return ''
  if (s < 60) return String(s)
  const whole = Math.floor(s)
  const rest = Math.round((s - whole) * 10) / 10
  const two = (n: number) => String(n).padStart(2, '0')
  const h = Math.floor(whole / 3600)
  const m = Math.floor(whole / 60) % 60
  const text = h ? `${h}:${two(m)}:${two(whole % 60)}` : `${m}:${two(whole % 60)}`
  return rest ? text + String(rest).slice(1) : text
}

/** What a line event does, in words. */
export function describe(e: TriggerEvent): string {
  if (e.splash) return `shows “${e.splash.text}”`
  if (e.sound) return `plays ${e.sound.name || e.sound.file}`
  if (e.speech) return `says “${e.speech.text}”`
  if (e.timer?.end) return `starts “${e.timer.name}” for ${formatDuration(Math.round((Date.parse(e.timer.end) - Date.parse(e.timer.start)) / 100) / 10)}${Date.parse(e.timer.end) - Date.parse(e.timer.start) < 60000 ? ' s' : ''}`
  if (e.timer) return `starts the stopwatch “${e.timer.name}”`
  if (e.stopped) return `ends “${e.stopped.name}”`
  return ''
}

function cleanActions(a: Actions | undefined): Actions | undefined {
  const out: Actions = {}
  if (a?.splash?.text.trim()) out.splash = a.splash
  if (a?.sound?.name || a?.sound?.file) out.sound = a.sound
  if (a?.speech?.text.trim()) out.speech = a.speech
  return Object.keys(out).length ? out : undefined
}

/** Leaves out what was opened in the editor but not filled in. */
export function clean(t: Trigger): Trigger {
  const { splash: _a, sound: _b, speech: _c, timer, ...rest } = t
  const out: Trigger = { ...rest, name: t.name.trim(), ...cleanActions(t) }
  if (timer) {
    const { warn, end, end_early, warn_at, ...tm } = timer
    out.timer = tm
    const w = cleanActions(warn)
    if (w && warn_at) Object.assign(out.timer, { warn: w, warn_at })
    const e = cleanActions(end)
    if (e) out.timer.end = e
    const early = end_early?.filter((p) => p.match.trim())
    if (early?.length) out.timer.end_early = early
    if (timer.kind === 'stopwatch') for (const k of ['seconds', 'warn', 'warn_at', 'end'] as const) delete out.timer[k]
  }
  return out
}

export const blankTrigger = (): Trigger => ({ id: '', name: '', on: false, match: '' })

/** The text after a log line's time. */
export const lineBody = (line: string) => line.replace(/^\[[^\]]{20,30}\] /, '')

/** A trigger to start from for a line of the log. */
export function fromLine(line: string): Trigger {
  const match = lineBody(line)
  const name = match.length > 40 ? match.slice(0, 40).trimEnd() + '…' : match
  return { ...blankTrigger(), name, match, plain: true, splash: { text: name } }
}

export const charName = (key: string) => {
  const i = key.indexOf('_')
  return i < 0 ? key : `${key.slice(0, i)} (${key.slice(i + 1)})`
}
