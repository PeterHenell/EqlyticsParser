<script lang="ts">
  import { untrack } from 'svelte'
  import { api } from '../lib/api'
  import { clock, basename, bytes, grouped } from '../lib/format'
  import { dateTime } from '../lib/datetime'
  import { dirname, highlight, logSearch, type LogLine } from '../lib/logsearch'
  import { maxLimit, pageSize, search } from '../lib/logsearch.svelte'
  import { href } from '../lib/router.svelte'
  import { fromLine, lineBody } from '../lib/triggers'
  import { triggers } from '../lib/triggers.svelte'
  import type { LogFile } from '../lib/types'
  import DataTable from './analytics/DataTable.svelte'

  let logs = $state<LogFile[]>([])
  let loaded = $state(false)
  let error = $state('')
  let busy = $state(false)
  let context = $state.raw<{ of: LogLine; lines: LogLine[]; index: number } | null>(null)
  let contextError = $state('')

  async function init() {
    try {
      const cfg = await api.config()
      if (!search.log) search.log = cfg.log_path
      const dir = cfg.log_dir || (cfg.log_path ? dirname(cfg.log_path) : '')
      logs = (await api.logs(dir)).logs
      if (!search.log && logs.length) search.log = logs[0].path
    } catch (e) {
      error = (e as Error).message
    }
    loaded = true
  }
  init()

  let abort: AbortController | undefined
  async function run() {
    abort?.abort()
    const { log, query, limit } = search
    if (!log || !query) {
      search.result = null
      busy = false
      return
    }
    const mine = (abort = new AbortController())
    busy = true
    try {
      const r = await logSearch.search(log, query, limit, mine.signal)
      if (mine !== abort) return
      search.result = r
      error = ''
    } catch (e) {
      if (mine !== abort) return
      search.result = null
      error = (e as Error).message
    }
    busy = false
  }

  let timer: ReturnType<typeof setTimeout>
  function submit() {
    clearTimeout(timer)
    search.query = search.typed.trim()
    search.limit = pageSize
    context = null
    contextError = ''
    run()
  }
  function onType() {
    clearTimeout(timer)
    // One letter matches nearly every line; wait for more, or for Enter.
    if (search.typed.trim().length !== 1) timer = setTimeout(submit, 250)
  }
  function more() {
    search.limit = Math.min(search.limit * 4, maxLimit)
    run()
  }

  async function show(line: LogLine) {
    contextError = ''
    try {
      context = { of: line, ...(await logSearch.context(search.log, line)) }
    } catch (e) {
      context = null
      contextError = (e as Error).message
    }
  }
  function createTrigger(line: LogLine) {
    if (!triggers.leave()) return
    triggers.start = { trigger: fromLine(line.text), line: lineBody(line.text) }
    triggers.error = triggers.notice = ''
    location.hash = href('triggers', 'new')
  }
  let contextEl = $state<HTMLElement>()
  $effect(() => {
    if (context) untrack(() => contextEl)?.querySelector('[data-current]')?.scrollIntoView({ block: 'center' })
  })

  const key = (l: LogLine) => `${l.file}:${l.offset}`
  const when = (l: LogLine) => (l.ts ? `${dateTime(l.ts).slice(0, 10)} ${clock(l.ts)}` : '')
  // Sorting by "When" must keep lines of the same second in log order.
  const order = $derived(new Map(search.result?.matches.map((m, i, all) => [key(m), String(all.length - i).padStart(6, '0')])))
  const options = $derived(
    search.log && !logs.some((l) => l.path === search.log) ? [search.log, ...logs.map((l) => l.path)] : logs.map((l) => l.path),
  )
  const input = 'mt-1 block rounded-md border border-zinc-700 bg-zinc-950 px-2.5 py-1.5 text-sm text-zinc-200'
  const panel = 'min-w-0 rounded-xl border border-zinc-800 bg-zinc-900/60 p-4'
</script>

{#snippet marked(text: string)}{#each highlight(text, search.result?.terms ?? []) as p, i (i)}{#if p.hit}<mark
        class="rounded-sm bg-amber-500/25 text-amber-200">{p.text}</mark
      >{:else}{p.text}{/if}{/each}{/snippet}
{#snippet lineCell(l: LogLine)}<span title={l.text}>{@render marked(l.text)}</span>{/snippet}

{#if loaded && !search.log && !error}
  <div class="mx-auto max-w-md py-24 text-center">
    <h1 class="text-lg font-medium text-zinc-200">No log chosen yet</h1>
    <p class="mt-2 text-sm text-zinc-400">Choose your log file in Settings, then search it here.</p>
    <a href="#/settings" class="mt-5 inline-block rounded-md bg-amber-500 px-4 py-2 text-sm font-medium text-zinc-950 hover:bg-amber-400"
      >Open settings</a
    >
  </div>
{:else}
  <div class="space-y-4">
    <form
      class="flex flex-wrap items-end gap-3"
      onsubmit={(e) => {
        e.preventDefault()
        submit()
      }}
    >
      <label class="text-xs text-zinc-400"
        >Search the log
        <!-- svelte-ignore a11y_autofocus -->
        <input type="search" autofocus class="{input} w-96 max-w-full" placeholder="e.g. tells you opal" bind:value={search.typed} oninput={onType} />
      </label>
      <label class="text-xs text-zinc-400"
        >Log
        <select class={input} bind:value={search.log} onchange={submit}>
          {#each options as p (p)}<option value={p}>{basename(p)}</option>{/each}
        </select>
      </label>
      <p class="pb-2 text-xs text-zinc-500">
        Finds lines with all the words. Use "quotes" for an exact phrase, such as "tells you" or a date like "Aug 15".
      </p>
    </form>

    {#if error}
      <p class="rounded-md border border-rose-900 bg-rose-950/50 px-3 py-2 text-sm text-rose-200" role="alert">{error}</p>
    {/if}

    {#if search.result}
      {@const r = search.result}
      <p class="text-sm text-zinc-300" aria-live="polite">
        {grouped(r.total)}
        {r.total === 1 ? 'line' : 'lines'}{r.matches.length < r.total ? `, newest ${grouped(r.matches.length)} shown` : ''}
        <span class="text-zinc-500">
          · searched {bytes(r.bytes)}{r.files > 1 ? ` in ${r.files} files, archives included,` : ''} in {(r.ms / 1000).toFixed(2)} s</span
        >
        {#if r.matches.length < r.total}
          {#if search.limit < maxLimit}
            <button type="button" class="ml-2 text-amber-400 hover:underline disabled:opacity-40" disabled={busy} onclick={more}>Show more</button>
          {:else}
            <span class="ml-2 text-zinc-500">Add a word to narrow it down.</span>
          {/if}
        {/if}
      </p>
      <div class="grid gap-4 {context || contextError ? 'xl:grid-cols-2' : ''}">
        <section class={panel}>
          <DataTable
            data={r.matches}
            rowKey={key}
            sort={{ id: 'ts', desc: true }}
            height={640}
            rowHeight={28}
            empty="No lines found"
            onRowClick={show}
            selected={(l) => !!context && key(context.of) === key(l)}
            columns={[
              { id: 'ts', header: 'When', value: (l: LogLine) => order.get(key(l)) ?? '', text: when, width: '10rem' },
              { id: 'text', header: 'Line (click for the lines around it)', value: (l: LogLine) => l.text, cell: lineCell },
            ]}
          />
        </section>
        {#if contextError}
          <p class="text-sm text-rose-300" role="alert">{contextError}</p>
        {:else if context}
          <section class={panel}>
            <div class="mb-2 flex items-center gap-3 text-xs text-zinc-500">
              <h2 class="text-sm font-medium text-zinc-300">Around this line</h2>
              <span class="truncate" title={context.of.file}>{context.of.file}</span>
              <button type="button" class="ml-auto shrink-0 text-amber-400 hover:underline" onclick={() => createTrigger(context!.of)}>Create trigger from this line</button>
              <button type="button" class="text-zinc-400 hover:text-zinc-200" onclick={() => (context = null)}>Close</button>
            </div>
            <div bind:this={contextEl} class="max-h-[640px] overflow-auto text-sm">
              {#each context.lines as l, i (l.offset)}
                <div
                  class="flex gap-3 px-2 py-0.5 {i === context.index ? 'bg-zinc-800 text-zinc-100' : 'text-zinc-400'}"
                  data-current={i === context.index ? '' : undefined}
                >
                  <span class="num shrink-0 text-zinc-500" title={when(l)}>{l.ts ? clock(l.ts) : ''}</span>
                  <span class="min-w-0 break-words">{@render marked(l.text)}</span>
                </div>
              {/each}
            </div>
          </section>
        {/if}
      </div>
    {:else if busy}
      <div class="py-24 text-center text-zinc-500">Searching…</div>
    {/if}
  </div>
{/if}
