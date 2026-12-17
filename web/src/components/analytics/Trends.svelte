<script lang="ts">
  import { analytics, encounterTitle, type Actor, type CharacterSummary, type TrendPoint } from '../../lib/analytics'
  import { filter } from '../../lib/filter.svelte'
  import { href } from '../../lib/router.svelte'
  import { compact, duration, escapeHtml, pct } from '../../lib/format'
  import { dateTime } from '../../lib/datetime'
  import FilterBar from './FilterBar.svelte'
  import DataTable from './DataTable.svelte'
  import EChart, { axis, tooltip, type Option } from './EChart.svelte'

  let { characters }: { characters: CharacterSummary[] } = $props()

  type Metric = 'dps' | 'hps' | 'damage_share'
  const metrics: { id: Metric; label: string }[] = [
    { id: 'dps', label: 'DPS' },
    { id: 'hps', label: 'HPS' },
    { id: 'damage_share', label: 'Share of raid damage' },
  ]
  let metric = $state<Metric>('dps')
  let actors = $state<Actor[]>([])
  let actor = $state('')
  let typed = $state('')
  let points = $state<TrendPoint[]>([])
  let error = $state('')
  let loading = $state(false)

  $effect(() => {
    const f = { ...filter.value }
    analytics
      .actors(f)
      .then((a) => {
        actors = a
        if (!actor || !a.some((x) => x.name === actor)) {
          actor = a[0]?.name ?? ''
          typed = actor
        }
      })
      .catch((e) => (error = (e as Error).message))
  })

  let seq = 0
  $effect(() => {
    const f = { ...filter.value }
    const who = actor
    if (!who) {
      points = []
      return
    }
    const mine = ++seq
    loading = true
    analytics
      .trend(f, who)
      .then((p) => mine === seq && ((points = p), (error = '')))
      .catch((e) => mine === seq && (error = (e as Error).message))
      .finally(() => mine === seq && (loading = false))
  })

  function pick() {
    const a = actors.find((x) => x.name.toLowerCase() === typed.trim().toLowerCase())
    if (a) actor = a.name
  }

  const fmt = (v: number) => (metric === 'damage_share' ? pct(v, 1) : compact(v))
  const values = $derived(points.map((p) => p[metric]))
  const avg = $derived.by(() => {
    // Duration-weighted, so a 5 s add does not count like a 10 min boss.
    const secs = points.reduce((s, p) => s + p.duration_s, 0)
    if (!secs) return 0
    if (metric === 'dps') return points.reduce((s, p) => s + p.damage, 0) / secs
    if (metric === 'hps') return points.reduce((s, p) => s + p.healing, 0) / secs
    return points.reduce((s, p) => s + p.damage_share * p.duration_s, 0) / secs
  })
  const best = $derived(points.length ? Math.max(...values) : 0)

  const option = $derived.by((): Option => ({
    grid: { left: 56, right: 16, top: 16, bottom: 52 },
    tooltip: {
      ...tooltip,
      trigger: 'item',
      formatter: (p: { dataIndex: number }) => {
        const t = points[p.dataIndex]
        return `<b>${escapeHtml(encounterTitle(t))}</b><br>${dateTime(t.start)} · ${duration(t.duration_s)}<br>${metrics.find((m) => m.id === metric)!.label}: <b>${fmt(t[metric])}</b>`
      },
    },
    dataZoom: [{ type: 'inside' }, { type: 'slider', height: 18, bottom: 8, borderColor: '#3f3f46', textStyle: { color: '#71717a' } }],
    xAxis: { type: 'time', ...axis, splitLine: { show: false } },
    yAxis: { type: 'value', ...axis, axisLabel: { ...axis.axisLabel, formatter: (v: number) => fmt(v) } },
    series: [
      {
        type: 'scatter',
        symbolSize: (_: unknown, p: { dataIndex: number }) => Math.max(6, Math.min(16, Math.sqrt(points[p.dataIndex].duration_s) * 1.2)),
        itemStyle: { color: '#338ced', opacity: 0.85, borderColor: '#18181b', borderWidth: 1 },
        // Floating log time is shown as written: treat it as UTC everywhere.
        data: points.map((p) => [p.start, p[metric]]),
        markLine: {
          symbol: 'none',
          silent: true,
          lineStyle: { color: '#d4d4d8', type: 'dashed', width: 1 },
          label: { color: '#a1a1aa', formatter: () => `average ${fmt(avg)}`, position: 'insideEndTop' },
          data: [{ yAxis: avg }],
        },
      },
    ],
    useUTC: true,
  }))
  const open = (p: TrendPoint) => (location.hash = href('analytics', 'encounter', p.log_id, p.id).slice(1))
</script>

<div class="space-y-4">
  <FilterBar {characters} />
  {#if error}<p class="text-sm text-rose-300" role="alert">{error}</p>{/if}
  <section class="rounded-xl border border-zinc-800 bg-zinc-900/60 p-4">
    <div class="mb-3 flex flex-wrap items-end gap-4">
      <label class="text-xs text-zinc-400"
        >Player
        <input
          list="trend-actors"
          class="mt-1 block w-56 rounded-md border border-zinc-700 bg-zinc-950 px-2.5 py-1.5 text-sm text-zinc-200"
          bind:value={typed}
          onchange={pick}
          oninput={pick}
        />
        <datalist id="trend-actors">
          {#each actors as a (a.name)}<option value={a.name}>{compact(a.damage)} damage · {compact(a.healing)} healing</option>{/each}
        </datalist>
      </label>
      <div class="inline-flex rounded-md border border-zinc-800 p-0.5 text-xs" role="tablist" aria-label="Metric">
        {#each metrics as m (m.id)}
          <button role="tab" aria-selected={metric === m.id}
            class="rounded px-3 py-1 {metric === m.id ? 'bg-zinc-800 text-zinc-100' : 'text-zinc-400 hover:text-zinc-200'}"
            onclick={() => (metric = m.id)}>{m.label}</button
          >
        {/each}
      </div>
      <div class="ml-auto flex gap-8 text-right">
        <div><div class="text-xs text-zinc-500">Encounters</div><div class="num text-lg text-zinc-100">{points.length}</div></div>
        <div><div class="text-xs text-zinc-500">Average</div><div class="num text-lg text-zinc-100">{fmt(avg)}</div></div>
        <div><div class="text-xs text-zinc-500">Best</div><div class="num text-lg text-zinc-100">{fmt(best)}</div></div>
      </div>
    </div>
    {#if points.length}
      <EChart {option} height={320} onclick={(p) => open(points[p.dataIndex])} />
      <p class="mt-1 text-xs text-zinc-500">One dot per encounter; bigger dots are longer fights. The average is weighted by fight length. Click a dot to open the encounter.</p>
    {:else}
      <p class="py-16 text-center text-sm text-zinc-500">{loading ? 'Loading…' : actor ? `No encounters for ${actor} with these filters` : 'No players found'}</p>
    {/if}
  </section>
  {#if points.length}
    <section class="rounded-xl border border-zinc-800 bg-zinc-900/60 p-4">
      <DataTable
        data={points}
        rowKey={(p) => p.log_id + ':' + p.id}
        sort={{ id: 'start', desc: true }}
        height={420}
        onRowClick={open}
        columns={[
          { id: 'start', header: 'Start', value: (p) => p.start, text: (p) => dateTime(p.start), width: '9.5rem' },
          { id: 'enemy', header: 'Encounter', value: (p) => encounterTitle(p) },
          { id: 'duration', header: 'Duration', value: (p) => p.duration_s, text: (p) => duration(p.duration_s), numeric: true, width: '5.5rem' },
          { id: 'damage', header: 'Damage', value: (p) => p.damage, numeric: true },
          { id: 'dps', header: 'DPS', value: (p) => p.dps, numeric: true },
          { id: 'share', header: 'Share', value: (p) => p.damage_share, text: (p) => pct(p.damage_share, 1), numeric: true, width: '4.5rem' },
          { id: 'healing', header: 'Healing', value: (p) => p.healing, numeric: true },
          { id: 'hps', header: 'HPS', value: (p) => p.hps, numeric: true },
        ]}
      />
    </section>
  {/if}
</div>
