<script lang="ts">
  import { api } from '../lib/api'
  import { live } from '../lib/live.svelte'
  import { basename, bytes } from '../lib/format'
  import type { ArchiveInfo, Config, LogFile, ParserInfo } from '../lib/types'
  import AlertSettings from './AlertSettings.svelte'
  import Panel from './Panel.svelte'
  import { desktop } from '../lib/desktop'
  import { updates } from '../lib/update.svelte'

  let cfg = $state<Config | null>(null)
  let logs = $state<LogFile[]>([])
  let logDir = $state('')
  let error = $state('')
  let notice = $state('')
  let busy = $state(false)
  let speed = $state(10)
  let confirmReparse = $state(false)
  let version = $state('')
  api.version().then((v) => (version = v.version)).catch(() => {})
  let parsers = $state<ParserInfo[]>([])
  api.parsers().then((p) => (parsers = p)).catch(() => {})
  // What "Auto" picks for the selected log: the parser listing its server.
  const autoParser = $derived.by(() => {
    const srv = logs.find((l) => l.path === cfg?.log_path)?.server?.toLowerCase() ?? ''
    return parsers.find((p) => p.servers?.some((s) => s.toLowerCase() === srv)) ?? parsers[0]
  })

  let archives = $state<ArchiveInfo | null>(null)
  const archivedSize = $derived(archives?.archives.reduce((n, a) => n + a.size, 0) ?? 0)
  const archivedDisk = $derived(archives?.archives.reduce((n, a) => n + a.disk_size, 0) ?? 0)
  const loadArchives = () => api.archives().then((a) => (archives = a)).catch(() => {})
  // The log grows and archives are compressed in the background.
  $effect(() => {
    const id = setInterval(loadArchives, 5000)
    return () => clearInterval(id)
  })

  const st = $derived(live.snap?.status)
  const running = $derived(st?.state === 'tailing' || st?.state === 'starting')

  // Eqlytics switched to another character's log: do not save the old one back.
  let followed = ''
  $effect(() => {
    const path = st?.replay ? '' : (st?.log_path ?? '')
    if (path && followed && path !== followed && cfg?.log_path === followed) cfg.log_path = path
    if (path) followed = path
  })

  async function load() {
    try {
      cfg = await api.config()
      loadArchives()
      await findLogs(cfg.log_dir)
    } catch (e) {
      error = (e as Error).message
    }
  }

  async function findLogs(dir: string) {
    try {
      const r = await api.logs(dir)
      logs = r.logs
      logDir = r.dir
    } catch (e) {
      logs = []
      error = (e as Error).message
    }
  }

  async function run(what: string, f: () => Promise<unknown>) {
    busy = true
    error = notice = ''
    try {
      await f()
      notice = what
    } catch (e) {
      error = (e as Error).message
    } finally {
      busy = false
    }
  }

  const save = () =>
    run('Settings saved', async () => {
      cfg = await api.saveConfig(cfg!)
      await loadArchives()
    })
  const archive = () =>
    run('Log archived', async () => {
      cfg = await api.saveConfig(cfg!)
      archives = await api.archive()
      await findLogs(logDir)
    })
  const start = () =>
    run('Following the log', async () => {
      cfg = await api.saveConfig(cfg!)
      await api.start()
      location.hash = '/live'
    })
  const replay = () =>
    run('Replay started', async () => {
      await api.replay(cfg!.log_path, speed)
      location.hash = '/live'
    })
  const stop = () => run('Stopped', () => api.stop())
  const reparse = () =>
    run('Reparsing the whole log', async () => {
      confirmReparse = false
      cfg = await api.saveConfig(cfg!)
      await api.reparse()
      location.hash = '/live'
    })

  load()
</script>

<div class="mx-auto max-w-3xl space-y-4">
  <h1 class="text-xl font-semibold tracking-tight text-zinc-100">Settings</h1>

  {#if error}<p class="rounded-md border border-rose-900 bg-rose-950/50 px-3 py-2 text-sm text-rose-200" role="alert">{error}</p>{/if}
  {#if notice && !error}<p class="text-sm text-emerald-300" role="status">{notice}</p>{/if}

  {#if cfg}
    <Panel title="Log file">
      <form class="space-y-3" onsubmit={(e) => { e.preventDefault(); findLogs(logDir) }}>
        <label class="block text-xs text-zinc-400" for="logdir">EverQuest Logs folder</label>
        <div class="flex gap-2">
          <input id="logdir" bind:value={logDir} placeholder="C:\Users\Public\Daybreak Game Company\Installed Games\EverQuest\Logs"
            class="flex-1 rounded-md border border-zinc-700 bg-zinc-950 px-3 py-1.5 text-sm" />
          <button class="rounded-md border border-zinc-700 px-3 py-1.5 text-sm hover:bg-zinc-800">Look</button>
        </div>
      </form>
      {#if logs.length > 0}
        <ul class="mt-3 max-h-64 overflow-auto rounded-md border border-zinc-800">
          {#each logs as l (l.path)}
            <li>
              <button
                class="flex w-full items-center gap-3 px-3 py-2 text-left text-sm hover:bg-zinc-800 {cfg.log_path === l.path ? 'bg-zinc-800' : ''}"
                onclick={() => (cfg!.log_path = l.path)}
              >
                <span class="text-zinc-100">{l.character}</span>
                <span class="text-zinc-400">{l.server}</span>
                <span class="ml-auto num text-xs text-zinc-500">{bytes(l.size)} · {new Date(l.modified).toLocaleString()}</span>
              </button>
            </li>
          {/each}
        </ul>
      {:else}
        <p class="mt-3 text-sm text-zinc-500">No eqlog_*.txt files found here. Turn on logging in game with /log on.</p>
      {/if}
      <label class="mt-4 block text-xs text-zinc-400" for="logpath">Log to follow</label>
      <input id="logpath" bind:value={cfg.log_path} class="mt-1 w-full rounded-md border border-zinc-700 bg-zinc-950 px-3 py-1.5 text-sm" />

      <div class="mt-4 flex flex-wrap items-center gap-2">
        <button disabled={busy || !cfg.log_path} onclick={start}
          class="rounded-md bg-amber-500 px-4 py-1.5 text-sm font-medium text-zinc-950 hover:bg-amber-400 disabled:opacity-40">Follow log</button>
        <span class="mx-2 h-5 w-px bg-zinc-800"></span>
        <button disabled={busy || !cfg.log_path} onclick={replay}
          class="rounded-md border border-violet-700 px-3 py-1.5 text-sm text-violet-200 hover:bg-violet-950 disabled:opacity-40">Replay</button>
        <label class="text-xs text-zinc-400" for="speed">at</label>
        <select id="speed" bind:value={speed} class="rounded-md border border-zinc-700 bg-zinc-950 px-2 py-1.5 text-sm">
          {#each [1, 2, 5, 10, 30, 100] as s (s)}<option value={s}>×{s}</option>{/each}
        </select>
        {#if running}
          <button disabled={busy} onclick={stop} class="ml-auto rounded-md border border-zinc-700 px-3 py-1.5 text-sm hover:bg-zinc-800">Stop</button>
        {/if}
      </div>
      <p class="mt-2 text-xs text-zinc-500">
        Following reads the whole log, then new lines as you play. A replay plays an old log back as if it were live and saves nothing.
      </p>
      {#if st && st.state !== 'idle'}
        <p class="mt-2 text-xs text-zinc-400">
          Now: {st.replay ? `replaying ${basename(st.replay.source)}` : `${st.reparse && !st.caught_up ? 'reparsing' : 'following'} ${st.archive || basename(st.log_path ?? '')}`}
          {#if st.error}<span class="text-rose-300">({st.error})</span>{/if}
        </p>
      {/if}
    </Panel>

    <Panel title="Storage and fights">
      <div class="grid gap-4 sm:grid-cols-2">
        <label class="block text-xs text-zinc-400 sm:col-span-2"
          >Log format (parser)
          <select bind:value={cfg.parser} class="mt-1 w-full rounded-md border border-zinc-700 bg-zinc-950 px-3 py-1.5 text-sm text-zinc-200">
            <option value="">Auto{autoParser ? ` (${autoParser.name})` : ''}</option>
            {#each parsers as p (p.id)}<option value={p.id}>{p.name}: {p.description}</option>{/each}
          </select>
          <span class="mt-1 block text-zinc-500">Custom servers log some lines differently. Auto picks by the server in the log file name. A change applies to lines read from now on.</span></label
        >
        <label class="block text-xs text-zinc-400"
          >Data folder (Parquet, for analytics; empty = do not store)
          <input bind:value={cfg.data_dir} class="mt-1 w-full rounded-md border border-zinc-700 bg-zinc-950 px-3 py-1.5 text-sm text-zinc-200" /></label
        >
        <label class="block text-xs text-zinc-400"
          >Fight ends after this many quiet seconds
          <input type="number" min="1" max="600" bind:value={cfg.combat_gap_s}
            class="mt-1 w-full rounded-md border border-zinc-700 bg-zinc-950 px-3 py-1.5 text-sm text-zinc-200" /></label
        >
        <label class="block text-xs text-zinc-400"
          >Guild roster file (optional)
          <input bind:value={cfg.roster_path} class="mt-1 w-full rounded-md border border-zinc-700 bg-zinc-950 px-3 py-1.5 text-sm text-zinc-200" /></label
        >
        <label class="flex items-center gap-2 self-end pb-2 text-sm text-zinc-300">
          <input type="checkbox" bind:checked={cfg.auto_start} class="accent-amber-500" /> Follow the log when Eqlytics starts</label
        >
        <label class="flex items-center gap-2 text-sm text-zinc-300 sm:col-span-2">
          <input type="checkbox" class="accent-amber-500" checked={!cfg.stay_on_log}
            onchange={(e) => (cfg!.stay_on_log = !e.currentTarget.checked)} />
          Switch to the character I am playing (another log in the folder grows while this one is quiet)</label
        >
        {#if desktop}
          <label class="flex items-center gap-2 text-sm text-zinc-300 sm:col-span-2">
            <input type="checkbox" class="accent-amber-500" checked={!cfg.quit_on_close}
              onchange={(e) => (cfg!.quit_on_close = !e.currentTarget.checked)} />
            Keep running in the tray when I close the window</label
          >
        {/if}
      </div>
      <button disabled={busy} onclick={save} class="mt-4 rounded-md border border-zinc-700 px-4 py-1.5 text-sm hover:bg-zinc-800 disabled:opacity-40">Save</button>
    </Panel>

    <AlertSettings />

    <Panel title="Keep the log small">
      <p class="text-sm text-zinc-400">
        Archiving moves the log into a compressed file in the <span class="text-zinc-300">archive</span> folder next to it, and the game
        starts a new, empty log. Your saved fights stay. It waits for a quiet moment, so it can take a few seconds.
      </p>
      {#if archives && archives.log_path === cfg.log_path}
        <p class="mt-3 text-sm text-zinc-300">
          The log is <span class="num text-zinc-100">{bytes(archives.log_size)}</span> now.
          {#if archives.archives.length > 0}
            {archives.archives.length === 1 ? '1 archive holds' : `${archives.archives.length} archives hold`}
            <span class="num text-zinc-100">{bytes(archivedSize)}</span> of log in
            <span class="num text-zinc-100">{bytes(archivedDisk)}</span> on disk.
          {/if}
        </p>
        {#if archives.archives.length > 0}
          <ul class="mt-2 max-h-40 overflow-auto rounded-md border border-zinc-800" title={archives.dir}>
            {#each [...archives.archives].reverse() as a (a.path)}
              <li class="flex items-center gap-3 px-3 py-1.5 text-xs text-zinc-400">
                <span class="truncate text-zinc-300" title={a.path}>{basename(a.path)}</span>
                <span class="ml-auto num shrink-0">{a.compressed ? `${bytes(a.size)}, ${bytes(a.disk_size)} on disk` : `${bytes(a.size)}, not compressed yet`}</span>
              </li>
            {/each}
          </ul>
        {/if}
        {#if archives.error}<p class="mt-2 text-xs text-rose-300">Automatic archiving: {archives.error}</p>{/if}
      {/if}
      <div class="mt-3 flex flex-wrap items-center gap-2 text-sm text-zinc-300">
        <label class="flex items-center gap-2">
          <input type="checkbox" class="accent-amber-500" checked={cfg.archive_mb > 0}
            onchange={(e) => (cfg!.archive_mb = e.currentTarget.checked ? 100 : 0)} />
          Archive by itself{cfg.archive_mb > 0 ? ' when the log reaches' : ' when the log gets big'}
        </label>
        {#if cfg.archive_mb > 0}
          <input type="number" min="1" bind:value={cfg.archive_mb} aria-label="Megabytes"
            class="w-24 rounded-md border border-zinc-700 bg-zinc-950 px-2 py-1 text-sm" /> MB
        {/if}
      </div>
      <p class="mt-1 text-xs text-zinc-500">Happens while Eqlytics follows the log, and never during a fight.</p>
      <div class="mt-3 flex gap-2">
        <button disabled={busy} onclick={save} class="rounded-md border border-zinc-700 px-4 py-1.5 text-sm hover:bg-zinc-800 disabled:opacity-40">Save</button>
        <button disabled={busy || !cfg.log_path} onclick={archive}
          class="rounded-md border border-amber-700 px-3 py-1.5 text-sm text-amber-200 hover:bg-amber-950 disabled:opacity-40"
          >{busy ? 'Working…' : 'Archive now'}</button>
      </div>
    </Panel>

    <Panel title="Reparse the whole log">
      <p class="text-sm text-zinc-400">
        Reads the selected log and its archives again from the first line with the current parser. Use it after an update that parses more
        lines or parses them better, so fights you already stored get the fixes too.
      </p>
      {#if !confirmReparse}
        <button disabled={busy || !cfg.log_path || !cfg.data_dir} onclick={() => (confirmReparse = true)}
          class="mt-3 rounded-md border border-rose-800 px-3 py-1.5 text-sm text-rose-200 hover:bg-rose-950 disabled:opacity-40"
          >Reparse whole log…</button
        >
        {#if !cfg.data_dir}<p class="mt-2 text-xs text-zinc-500">Nothing is stored without a data folder, so there is nothing to reparse.</p>{/if}
      {:else}
        <div class="mt-3 rounded-md border border-rose-900 bg-rose-950/40 p-3 text-sm text-rose-100" role="alertdialog" aria-labelledby="reparse-q">
          <p id="reparse-q">
            This deletes all stored fights and events from <span class="font-medium">{basename(cfg.log_path)}</span> and
            its archives, then parses them all again. Fights you renamed, merged or trimmed from this log are deleted too, so make those again
            afterwards. Data from other logs stays.
            {#if running}It stops what runs now ({st?.replay ? 'the replay' : 'following the log'}) and follows this log when done.{:else}It keeps following the log afterwards.{/if}
            A big log takes a minute or so; analytics for it are incomplete until it has caught up.
          </p>
          <div class="mt-3 flex gap-2">
            <button disabled={busy} onclick={reparse}
              class="rounded-md bg-rose-600 px-4 py-1.5 text-sm font-medium text-white hover:bg-rose-500 disabled:opacity-40">Delete and reparse</button>
            <button onclick={() => (confirmReparse = false)} class="rounded-md border border-zinc-700 px-3 py-1.5 text-sm hover:bg-zinc-800">Cancel</button>
          </div>
        </div>
      {/if}
    </Panel>
    <Panel title="Updates">
      {@const u = updates.st}
      <p class="text-sm text-zinc-300">
        You run Eqlytics <span class="num text-zinc-100">{u?.current || version || '…'}</span>.
        {#if u?.available && u.latest}
          <span class="text-sky-300">{u.latest} is available.</span>
        {:else if u?.latest}
          That is the latest release.
        {/if}
      </p>
      {#if u?.checked_at}
        <p class="mt-1 text-xs text-zinc-500">
          Last checked {new Date(u.checked_at).toLocaleString()}. Eqlytics checks GitHub once an hour while it runs.
        </p>
      {/if}
      {#if updates.error || u?.error}<p class="mt-2 text-xs text-rose-300">{updates.error || u?.error}</p>{/if}
      {#if u?.available && !u.can_install && u.reason}
        <p class="mt-2 text-xs text-amber-300">{u.reason}</p>
      {/if}
      <div class="mt-3 flex flex-wrap items-center gap-2">
        <button disabled={!u || u.checking || updates.phase !== ''} onclick={() => updates.check()}
          class="rounded-md border border-zinc-700 px-3 py-1.5 text-sm hover:bg-zinc-800 disabled:opacity-40"
          >{u?.checking ? 'Checking…' : 'Check for updates'}</button
        >
        {#if u?.available && u.can_install}
          <button disabled={updates.phase !== '' || u.installing} onclick={() => updates.install()}
            class="rounded-md bg-sky-500 px-4 py-1.5 text-sm font-medium text-zinc-950 hover:bg-sky-400 disabled:opacity-40"
            >Install {u.latest}</button
          >
        {/if}
        {#if u?.release_url && u.available}
          <a href={u.release_url} target="_blank" rel="noreferrer" class="text-xs text-sky-300 hover:underline">What's new</a>
        {/if}
      </div>
    </Panel>
  {/if}
</div>
