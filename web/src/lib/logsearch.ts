// Log search API (internal/logsearch, /api/log/*).

export interface LogLine {
  /** File name: the log itself or one of its archives. */
  file: string
  /** Where the line starts in that file's text; with file it identifies the line. */
  offset: number
  ts?: string
  text: string
}

export interface SearchResult {
  /** The words and quoted phrases every match contains, in lower case. */
  terms: string[]
  total: number
  /** Newest first. */
  matches: LogLine[]
  files: number
  bytes: number
  ms: number
}

async function get<T>(path: string, params: Record<string, string | number>, signal?: AbortSignal): Promise<T> {
  const q = new URLSearchParams()
  for (const [k, v] of Object.entries(params)) q.set(k, String(v))
  const res = await fetch(`/api/log/${path}?${q}`, { signal })
  const text = await res.text()
  if (!res.ok) {
    let msg = text
    try {
      msg = JSON.parse(text).error ?? text
    } catch {
      /* plain text */
    }
    throw new Error(msg.trim() || res.statusText)
  }
  return JSON.parse(text) as T
}

export const logSearch = {
  search: (log: string, q: string, limit: number, signal?: AbortSignal) => get<SearchResult>('search', { log, q, limit }, signal),
  context: (log: string, line: LogLine) =>
    get<{ lines: LogLine[]; index: number }>('context', { log, file: line.file, offset: line.offset }),
}

/** Splits text into parts, marking the ones that match a term (any case). */
export function highlight(text: string, terms: string[]): { text: string; hit: boolean }[] {
  const escaped = terms.filter(Boolean).map((t) => t.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'))
  if (!escaped.length) return [{ text, hit: false }]
  // Longest first, so "opals" is not cut short by "opal".
  escaped.sort((a, b) => b.length - a.length)
  return text
    .split(new RegExp(`(${escaped.join('|')})`, 'gi'))
    .map((t, i) => ({ text: t, hit: i % 2 === 1 }))
    .filter((p) => p.text !== '')
}

/** The folder of a path, for either slash style. */
export function dirname(p: string): string {
  return p.replace(/[\\/][^\\/]*$/, '')
}
