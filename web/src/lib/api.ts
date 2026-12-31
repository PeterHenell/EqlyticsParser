import type { AlertSettings, AlertStatus, ArchiveInfo, Config, LogFile, ParserInfo, Status, UpdateStatus } from './types'

export async function call<T>(method: string, path: string, body?: unknown, extra: Record<string, string> = {}): Promise<T> {
  const res = await fetch(path, {
    method,
    headers: { ...(body === undefined ? {} : { 'Content-Type': 'application/json' }), ...extra },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  const text = await res.text()
  if (!res.ok) {
    let msg = text
    try {
      msg = JSON.parse(text).error ?? text
    } catch {
      /* plain text error */
    }
    throw new Error(msg.trim() || res.statusText)
  }
  return JSON.parse(text) as T
}

export const api = {
  status: () => call<Status>('GET', '/api/status'),
  config: () => call<Config>('GET', '/api/config'),
  saveConfig: (c: Config) => call<Config>('PUT', '/api/config', c),
  version: () => call<{ version: string }>('GET', '/api/version'),
  parsers: () => call<ParserInfo[]>('GET', '/api/parsers'),
  logs: (dir = '') =>
    call<{ dir: string; logs: LogFile[] }>('GET', '/api/logs' + (dir ? '?dir=' + encodeURIComponent(dir) : '')),
  start: (log_path?: string) => call<Status>('POST', '/api/tail/start', log_path ? { log_path } : {}),
  reparse: (log_path?: string) =>
    call<Status>('POST', '/api/tail/reparse', log_path ? { log_path } : {}, { 'X-Eqlytics-Reparse': '1' }),
  archives: () => call<ArchiveInfo>('GET', '/api/archives'),
  archive: () => call<ArchiveInfo>('POST', '/api/archive', undefined, { 'X-Eqlytics-Archive': '1' }),
  stop: () => call<Status>('POST', '/api/tail/stop'),
  quit: () => call<{ stopping: boolean }>('POST', '/api/shutdown', undefined, { 'X-Eqlytics-Quit': '1' }),
  openURL: (url: string) => call<{ opened: boolean }>('POST', '/api/open', { url }),
  updateStatus: () => call<UpdateStatus>('GET', '/api/update'),
  checkUpdate: () => call<UpdateStatus>('POST', '/api/update/check'),
  installUpdate: () =>
    call<{ version: string; restarting: boolean }>('POST', '/api/update/install', undefined, { 'X-Eqlytics-Update': '1' }),
  overlays: () => call<AlertStatus>('GET', '/api/overlays'),
  saveOverlays: (s: AlertSettings) => call<AlertStatus>('PUT', '/api/overlays', s),
  testOverlay: (what: { what: string; name?: string; text?: string }) => call<AlertStatus>('POST', '/api/overlays/test', what),
  downloadVoice: () => call<AlertStatus>('POST', '/api/speech/download'),
  replay: (log_path: string, speed: number) => call<Status>('POST', '/api/replay/start', { log_path, speed }),
}
