<script lang="ts">
  import { untrack } from 'svelte'
  import { analytics, ApiError, type CharacterSummary, type Loot, type LootEvent, type LootedItem, type MoneyEvent } from '../lib/analytics'
  import { seriesColors } from '../lib/colors'
  import { dateTime } from '../lib/datetime'
  import { filter } from '../lib/filter.svelte'
  import { coins, compact, grouped } from '../lib/format'
  import { live } from '../lib/live.svelte'
  import FilterBar from './analytics/FilterBar.svelte'
  import DataTable from './analytics/DataTable.svelte'
  import EChart, { axis, tooltip, type Option } from './analytics/EChart.svelte'
  import SqlLink from './SqlLink.svelte'

  let characters = $state<CharacterSummary[]>([])
  let loot = $state<Loot | null>(null)
  let error = $state('')
  let noData = $state(false)
  let typed = $state('')
  let search = $state('')
  /** The search the shown results are for. */
  let shownSearch = $state('')
  let everyone = $state(false)

  analytics.overview().then(
    (c) => (characters = c),
    () => {}, // loading the loot below reports the error
  )

  let seq = 0
  async function load() {
    const mine = ++seq
    const q = search
    try {
      const r = await analytics.loot({ ...filter.value }, q, everyone)
      if (mine !== seq) return
      loot = r
      shownSearch = q
      error = ''
      noData = false
    } catch (e) {
      if (mine !== seq) return
      noData = e instanceof ApiError && e.status === 409
      error = (e as Error).message
    }
  }
  $effect(() => {
    load()
  })

  // New loot is saved at least every 30 s while a log is followed.
  $effect(() => {
    const t = setInterval(() => {
      if (!document.hidden && live.snap?.status.state === 'tailing') untrack(load)
    }, 30_000)
    return () => clearInterval(t)
  })

  let timer: ReturnType<typeof setTimeout>
  function onType() {
    clearTimeout(timer)
    timer = setTimeout(() => (search = typed.trim()), 250)
  }
  function searchFor(item: string) {
    clearTimeout(timer)
    typed = search = item
  }

  const fates: Record<string, string> = { looted: 'Looted', inventory: 'Inventory', bank: 'Bank', sold: 'Sold', destroyed: 'Destroyed' }
  const kinds: Record<string, string> = { corpse: 'Corpse', split: 'Group split', received: 'Other' }
  const eventKey = (e: { log_id: string; line_no: number }) => `${e.log_id}:${e.line_no}`

  const tiles = $derived.by((): [string, string, string, string | undefined][] => {
    if (!loot) return []
    const t = loot.totals
    const q = loot.queries
    return [
      ['Items looted', grouped(t.items), `${grouped(t.different_items)} different`, q.totals],
      ['Sold from loot', coins(t.sold_value), `${grouped(t.sold)} items`, q.totals],
      ['Sold to merchants', coins(t.merchants), '', q.totals],
      ['Money looted', coins(t.money_looted), t.other > 0 ? `plus ${coins(t.other)} from quests and other` : '', q.money_total],
    ]
  })
  const lastSeen = $derived(loot?.recent[0])

  const option = $derived.by((): Option | null => {
    if (!loot?.money_days.length) return null
    const days = loot.money_days
    const all: [string, string, (d: (typeof days)[number]) => number][] = [
      ['Money looted', seriesColors[0], (d) => d.looted],
      ['Sold from loot', seriesColors[1], (d) => d.sold_loot],
      ['Sold to merchants', seriesColors[2], (d) => d.merchants],
      ['Quests and other', seriesColors[3], (d) => d.other],
    ]
    return {
      grid: { left: 56, right: 16, top: 32, bottom: 28 },
      legend: { top: 0, left: 0, textStyle: { color: '#a1a1aa', fontSize: 11 }, itemWidth: 10, itemHeight: 10 },
      tooltip: { ...tooltip, trigger: 'axis', valueFormatter: (v: number) => coins(v * 1000) },
      xAxis: { type: 'category', data: days.map((d) => d.date), ...axis, splitLine: { show: false } },
      yAxis: { type: 'value', ...axis, axisLabel: { ...axis.axisLabel, formatter: (v: number) => compact(v) + 'p' } },
      series: all
        .filter(([, , get]) => days.some((d) => get(d) > 0))
        .map(([name, color, get]) => ({
          name,
          type: 'bar',
          stack: 'money',
          data: days.map((d) => get(d) / 1000),
          itemStyle: { color, borderColor: '#18181b', borderWidth: 1 },
          barMaxWidth: 28,
        })),
    } as Option
  })

  const panel = 'rounded-xl border border-zinc-800 bg-zinc-900/60 p-4'
  const h2 = 'mb-3 text-sm font-medium text-zinc-300'
</script>

{#snippet itemName(r: { item: string })}<span title={r.item}>{r.item}</span>{/snippet}
{#snippet fate(e: LootEvent)}
  <span class={e.fate === 'sold' ? 'text-amber-300' : e.fate === 'destroyed' ? 'text-zinc-500' : 'text-zinc-300'}>{fates[e.fate] ?? e.fate}</span>
{/snippet}

{#snippet moneyTable(rows: MoneyEvent[], sort: { id: string; desc: boolean })}
  <DataTable
    data={rows}
    rowKey={eventKey}
    {sort}
    height={360}
    empty="No money in these dates"
    columns={[
      { id: 'ts', header: 'When', value: (m: MoneyEvent) => m.ts, text: (m: MoneyEvent) => dateTime(m.ts), width: '9rem' },
      { id: 'kind', header: 'From', value: (m: MoneyEvent) => kinds[m.kind] ?? m.kind },
      { id: 'copper', header: 'Money', value: (m: MoneyEvent) => m.copper, text: (m: MoneyEvent) => coins(m.copper), numeric: true, width: '10rem' },
    ]}
  />
{/snippet}

{#if noData}
  <div class="mx-auto max-w-md py-24 text-center">
    <h1 class="text-lg font-medium text-zinc-200">No data folder yet</h1>
    <p class="mt-2 text-sm text-zinc-400">Loot is read from what Eqlytics saves. Choose a data folder in Settings, then follow a log.</p>
    <a href="#/settings" class="mt-5 inline-block rounded-md bg-amber-500 px-4 py-2 text-sm font-medium text-zinc-950 hover:bg-amber-400"
      >Open settings</a
    >
  </div>
{:else}
  <div class="space-y-4">
    <div class="flex flex-wrap items-end gap-3">
      <label class="text-xs text-zinc-400"
        >Search items
        <input
          type="search"
          class="mt-1 block w-72 rounded-md border border-zinc-700 bg-zinc-950 px-2.5 py-1.5 text-sm text-zinc-200"
          placeholder="Was it looted? e.g. fire opal"
          bind:value={typed}
          oninput={onType}
        />
      </label>
      <FilterBar {characters} showEnemy={false} showDuration={false} />
      <label class="flex items-center gap-2 pb-2 text-xs text-zinc-400" title="Official servers also log what others in the group or raid loot">
        <input type="checkbox" class="accent-amber-500" bind:checked={everyone} />Include other players' loot
      </label>
    </div>

    {#if error}
      <p class="rounded-md border border-rose-900 bg-rose-950/50 px-3 py-2 text-sm text-rose-200" role="alert">{error}</p>
    {/if}
    {#if !loot}
      {#if !error}<div class="py-24 text-center text-zinc-500">Loading…</div>{/if}
    {:else if !loot.has_loot}
      <div class="mx-auto max-w-md py-24 text-center">
        <h1 class="text-lg font-medium text-zinc-200">No loot saved yet</h1>
        <p class="mt-2 text-sm text-zinc-400">
          Items and money show up here as you loot them. For loot from before this version, use
          <a href="#/settings" class="text-amber-400 hover:underline">Reparse the whole log</a> in Settings.
        </p>
      </div>
    {:else}
      {#if shownSearch}
        <p class="text-sm text-zinc-300" aria-live="polite">
          {#if lastSeen}
            Yes: “{shownSearch}” matches {grouped(loot.totals.different_items)}
            {loot.totals.different_items === 1 ? 'item' : 'items'}, looted {grouped(loot.totals.items)}
            {loot.totals.items === 1 ? 'time' : 'times'}. Last: <span class="text-zinc-100">{lastSeen.item}</span>, {dateTime(lastSeen.ts)}.
          {:else}
            Nothing matching “{shownSearch}” was looted{filter.value.character || filter.value.from || filter.value.to ? ' with these filters' : ''}.
          {/if}
        </p>
      {/if}

      <div class="grid grid-cols-2 gap-4 lg:grid-cols-4">
        {#each tiles as [k, v, note, sql] (k)}
          <div class={panel}>
            <h2 class="text-xs text-zinc-400"><SqlLink {sql}>{k}</SqlLink></h2>
            <div class="num mt-1 text-xl text-zinc-100">{v}</div>
            <div class="mt-0.5 h-4 text-xs text-zinc-500">{note}</div>
          </div>
        {/each}
      </div>

      <div class="grid gap-4 xl:grid-cols-2">
        <section class={panel}>
          <h2 class={h2}>
            <SqlLink sql={loot.queries.items}>Looted items</SqlLink>
            <span class="text-xs font-normal text-zinc-500">· most looted first; click one to see each time</span>
          </h2>
          <DataTable
            data={loot.items}
            rowKey={(i) => i.item}
            sort={{ id: 'count', desc: true }}
            height={520}
            empty="No items found"
            onRowClick={(i) => searchFor(i.item)}
            columns={[
              { id: 'item', header: 'Item', value: (i: LootedItem) => i.item, cell: itemName },
              { id: 'count', header: 'Looted', value: (i: LootedItem) => i.count, text: (i: LootedItem) => grouped(i.count), numeric: true, width: '4.5rem' },
              { id: 'last', header: 'Last looted', value: (i: LootedItem) => i.last, text: (i: LootedItem) => dateTime(i.last), width: '8.5rem' },
              { id: 'best', header: 'Best price', value: (i: LootedItem) => i.best_price, text: (i: LootedItem) => (i.sold ? coins(i.best_price) : ''), numeric: true, width: '6rem' },
              { id: 'total', header: 'Sold for', value: (i: LootedItem) => i.sold_value, text: (i: LootedItem) => (i.sold ? coins(i.sold_value) : ''), numeric: true, width: '6.5rem', title: 'Total from selling it in the loot window' },
            ]}
          />
        </section>
        <section class={panel}>
          <h2 class={h2}>
            <SqlLink sql={loot.queries.recent}>Recently looted</SqlLink>
            {#if loot.totals.items > loot.recent.length}<span class="text-xs font-normal text-zinc-500">· latest {grouped(loot.recent.length)}</span>{/if}
          </h2>
          {#key everyone}
            <DataTable
              data={loot.recent}
              rowKey={eventKey}
              sort={{ id: 'ts', desc: true }}
              height={520}
              empty="No items found"
              columns={[
                { id: 'ts', header: 'When', value: (e: LootEvent) => e.ts, text: (e: LootEvent) => dateTime(e.ts), width: '8.5rem' },
                { id: 'item', header: 'Item', value: (e: LootEvent) => e.item, text: (e: LootEvent) => (e.qty > 1 ? `${e.item} ×${e.qty}` : e.item) },
                ...(everyone ? [{ id: 'looter', header: 'Looter', value: (e: LootEvent) => e.looter, width: '6.5rem' }] : []),
                { id: 'fate', header: 'Went to', value: (e: LootEvent) => e.fate, cell: fate, width: '5.5rem' },
                { id: 'copper', header: 'Sold for', value: (e: LootEvent) => e.copper, text: (e: LootEvent) => (e.fate === 'sold' ? coins(e.copper) : ''), numeric: true, width: '7rem' },
              ]}
            />
          {/key}
        </section>
      </div>

      {#if option}
        <section class={panel}>
          <h2 class={h2}><SqlLink sql={loot.queries.money_days}>Money per day</SqlLink></h2>
          <EChart {option} height={240} />
        </section>
      {/if}
      <div class="grid gap-4 xl:grid-cols-2">
        <section class={panel}>
          <h2 class={h2}><SqlLink sql={loot.queries.money_top}>Biggest money drops</SqlLink></h2>
          {@render moneyTable(loot.money_top, { id: 'copper', desc: true })}
        </section>
        <section class={panel}>
          <h2 class={h2}><SqlLink sql={loot.queries.money_recent}>Latest money</SqlLink></h2>
          {@render moneyTable(loot.money_recent, { id: 'ts', desc: true })}
        </section>
      </div>
    {/if}
  </div>
{/if}
