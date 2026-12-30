// Shapes of the Go server's JSON (internal/live/snapshot.go, internal/server).

export interface Row {
  actor: string
  total: number
  overheal?: number
  rate: number
  rolling?: number
  is_player: boolean
}

export interface SpellRow {
  actor: string
  spell: string
  total: number
  overheal: number
}

export interface EnemyState {
  name: string
  damage: number
  killed: boolean
  active: boolean
}

export interface Series {
  start: string
  step_s: number
  raid: number[]
  actors: string[] | null
  points: number[][] | null
}

export interface Current {
  id: number
  active: boolean
  start: string
  duration_s: number
  primary_enemy: string
  enemies: EnemyState[] | null
  kills: number
  total_damage: number
  total_healing: number
  total_overheal: number
  damage: Row[] | null
  taken: Row[] | null
  healing: Row[] | null
  spells: SpellRow[] | null
  series: Series | null
}

export interface SessionTotals {
  damage: Row[] | null
  healing: Row[] | null
  taken: Row[] | null
}

export interface EncounterSummary {
  id: number
  log_id: string
  start: string
  duration_s: number
  primary_enemy: string
  damage_dealt: number
  healing: number
  overheal: number
  kills: number
}

export interface FeedItem {
  ts: string
  kind: 'kill' | 'death' | 'pet_death'
  actor: string
  text: string
}

export interface ReplayStatus {
  source: string
  speed: number
  done: boolean
  clock: string
}

export interface Status {
  state: 'idle' | 'starting' | 'tailing' | 'error'
  error?: string
  log_path?: string
  character?: string
  server?: string
  data_dir?: string
  started_at?: string
  line_no: number
  lines_per_sec: number
  caught_up: boolean
  reparse?: boolean
  archive?: string
  replay?: ReplayStatus
}

export interface Snapshot {
  log_time: string
  lines: number
  unknown: number
  encounter: Current | null
  session: SessionTotals | null
  recent: EncounterSummary[] | null
  feed: FeedItem[] | null
  status: Status
}

export interface Config {
  log_path: string
  log_dir: string
  data_dir: string
  combat_gap_s: number
  parser: string
  roster_path: string
  auto_start: boolean
  archive_mb: number
  stay_on_log: boolean
  quit_on_close: boolean
}

export interface LogArchive {
  path: string
  size: number
  disk_size: number
  compressed: boolean
  archived_at: string
}

export interface ArchiveInfo {
  log_path: string
  log_size: number
  dir: string
  archives: LogArchive[]
  error?: string
}

export interface ParserInfo {
  id: string
  name: string
  description: string
  servers: string[] | null
}

export interface LogFile {
  path: string
  character: string
  server: string
  size: number
  modified: string
}

export interface UpdateStatus {
  current: string
  latest?: string
  available: boolean
  can_install: boolean
  reason?: string
  pending: boolean
  release_url?: string
  notes?: string
  checked_at?: string
  checking: boolean
  installing: boolean
  error?: string
}

export interface OverlayArea {
  monitor: string // '' = the main one
  x: number // shares of the monitor
  y: number
  w: number
  h: number
  scale: number
}

export interface AlertSettings {
  format: number
  show: boolean
  timers: OverlayArea
  splash: OverlayArea
  volume: number
  mute: boolean
  voice: string
}

export interface AlertStatus {
  settings: AlertSettings
  monitors: { name: string; primary: boolean; x: number; y: number; w: number; h: number }[]
  sounds: string[]
  speech: {
    engine: '' | 'piper' | 'desktop' | 'windows'
    voices: string[]
    download?: { state: 'available' | 'running' | 'failed'; bytes: number; done: number; error?: string }
  }
  error?: string
  overlay_error?: string
  sound_error?: string
  speech_error?: string
}
