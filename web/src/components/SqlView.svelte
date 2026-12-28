<script lang="ts">
  import { untrack } from 'svelte'
  import { analytics, ApiError, type ConsoleResult } from '../lib/analytics'
  import { router } from '../lib/router.svelte'
  import { defaultQuery, sqlState } from '../lib/sql.svelte'
  import { grouped } from '../lib/format'

  const examples: [string, string][] = [
    ['Top damage dealers', defaultQuery],
    ['Biggest crits', `SELECT ts, source, target, spell, amount
FROM events
WHERE list_contains(modifiers, 'Critical')
ORDER BY amount DESC LIMIT 20`],
    ['Longest encounters', `SELECT start_ts, primary_enemy, duration_s, damage_dealt / duration_s AS dps, kills
FROM encounters ORDER BY duration_s DESC LIMIT 20`],
    ['Loot', `SELECT ts, source AS looter, item, item_qty, verb AS went_to, amount AS sold_copper
FROM events
WHERE event_type = 'loot' AND NOT starts_with(log_id, 'copy')
ORDER BY ts DESC`],
    ['Tables and columns', `SELECT table_name, column_name, data_type FROM information_schema.columns ORDER BY 1, ordinal_position`],
  ]

  let result = $state<ConsoleResult | null>(null)
  let error = $state('')
  let noData = $state(false)
  let running = $state(false)
  let seq = 0

  async function run() {
    const mine = ++seq
    running = true
    error = ''
    noData = false
    try {
      const r = await analytics.sql(sqlState.query)
      if (mine === seq) result = r
    } catch (e) {
      if (mine !== seq) return
      error = (e as Error).message
      noData = e instanceof ApiError && e.status === 409
      result = null
    } finally {
      if (mine === seq) running = false
    }
  }

  // #/sql/<query> (a section title in Analytics): fill in the query and run
  // it, then drop it from the address so edits are not undone on reload.
  $effect(() => {
    const q = router.params[0]
    if (!q) return
    untrack(() => {
      sqlState.query = q
      history.replaceState(null, '', '#/sql')
      router.params = []
      run()
    })
  })

  function show(v: unknown): string {
    if (v === null || v === undefined) return '∅'
    if (typeof v === 'number') return Number.isInteger(v) ? grouped(v) : v.toFixed(2)
    if (typeof v === 'string' && /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d/.test(v)) return v.replace('T', ' ').replace(/(\.\d+)?Z$/, '')
    if (typeof v === 'object') return JSON.stringify(v)
    return String(v)
  }

  const rows = $derived(Math.min(30, Math.max(7, sqlState.query.split('\n').length + 1)))
</script>


<div class="space-y-4">
  <section class="rounded-xl border border-zinc-800 bg-zinc-900/60 p-4">
    <div class="mb-2 flex flex-wrap items-center gap-2 text-xs">
      <span class="text-zinc-500">Examples:</span>
      {#each examples as [label, q] (label)}
        <button class="rounded border border-zinc-700 px-2 py-0.5 text-zinc-300 hover:bg-zinc-800" onclick={() => ((sqlState.query = q), run())}>{label}</button>
      {/each}
    </div>
    <textarea
      bind:value={sqlState.query}
      spellcheck="false"
      {rows}
      aria-label="SQL query"
      class="w-full rounded-md border border-zinc-700 bg-zinc-950 p-3 font-mono text-sm text-zinc-200"
      onkeydown={(e) => {
        if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
          e.preventDefault()
          run()
        }
      }}
    ></textarea>
    <div class="mt-2 flex items-center gap-3">
      <button disabled={running} onclick={run}
        class="rounded-md bg-amber-500 px-4 py-1.5 text-sm font-medium text-zinc-950 hover:bg-amber-400 disabled:opacity-40">Run</button>
      <span class="text-xs text-zinc-500"
        >Ctrl+Enter · one read-only SELECT · views: events, unparsed, combats, encounters, players · at most 1,000 rows · the title of each section in
        Analytics and Loot opens its query here</span
      >
      {#if result}<span class="ml-auto text-xs text-zinc-400 num">{grouped(result.rows.length)} rows{result.truncated ? ' (cut at 1,000)' : ''} in {result.ms} ms</span>{/if}
    </div>
  </section>
  {#if noData}
    <p class="text-sm text-zinc-400">Queries read the fights Eqlytics saves. <a href="#/settings" class="text-amber-400 hover:underline">Choose a data folder in Settings</a>, then follow a log.</p>
  {:else if error}<pre class="whitespace-pre-wrap rounded-md border border-rose-900 bg-rose-950/50 px-3 py-2 text-sm text-rose-200" role="alert">{error}</pre>{/if}
  {#if result}
    <section class="overflow-auto rounded-xl border border-zinc-800 bg-zinc-900/60" style="max-height: 640px">
      <table class="w-full text-sm">
        <thead class="sticky top-0 bg-zinc-900 text-left text-[11px] uppercase tracking-wide text-zinc-500">
          <tr>{#each result.columns as c, i (i)}<th class="px-3 py-2 font-normal {typeof result.rows[0]?.[i] === 'number' ? 'text-right' : ''}">{c}</th>{/each}</tr>
        </thead>
        <tbody>
          {#each result.rows as row, i (i)}
            <tr class="border-t border-zinc-800/70">
              {#each row as v, j (j)}
                <td class="max-w-md truncate px-3 py-1.5 {typeof v === 'number' ? 'num text-right' : ''} {v === null ? 'text-zinc-600' : 'text-zinc-200'}" title={show(v)}>{show(v)}</td>
              {/each}
            </tr>
          {/each}
        </tbody>
      </table>
    </section>
  {/if}
</div>
