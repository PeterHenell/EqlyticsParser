<script lang="ts">
  import { analytics, type CharacterSummary, type Coverage } from '../../lib/analytics'
  import { filter } from '../../lib/filter.svelte'
  import { compact, grouped, pct } from '../../lib/format'
  import FilterBar from './FilterBar.svelte'
  import DataTable from './DataTable.svelte'
  import SqlLink from '../SqlLink.svelte'
  import EChart, { axis, tooltip, type Option } from './EChart.svelte'

  let { characters }: { characters: CharacterSummary[] } = $props()
  let cov = $state<Coverage | null>(null)
  let error = $state('')

  $effect(() => {
    const f = { ...filter.value }
    analytics
      .coverage(f)
      .then((c) => ((cov = c), (error = '')))
      .catch((e) => (error = (e as Error).message))
  })

  const option = $derived.by((): Option | null => {
    if (!cov) return null
    const days = [...cov.by_date].sort((a, b) => a.date.localeCompare(b.date))
    return {
      grid: { left: 56, right: 16, top: 32, bottom: 28 },
      legend: { top: 0, left: 0, textStyle: { color: '#a1a1aa', fontSize: 11 }, itemWidth: 10, itemHeight: 10 },
      tooltip: { ...tooltip, trigger: 'axis', valueFormatter: (v: number) => grouped(v) },
      xAxis: { type: 'category', data: days.map((d) => d.date), ...axis, splitLine: { show: false } },
      yAxis: { type: 'value', ...axis, axisLabel: { ...axis.axisLabel, formatter: (v: number) => compact(v) } },
      series: [
        { name: 'Recognised', type: 'bar', stack: 'l', data: days.map((d) => d.lines - d.unparsed), itemStyle: { color: '#338ced', borderColor: '#18181b', borderWidth: 1 }, barMaxWidth: 28 },
        { name: 'Not recognised', type: 'bar', stack: 'l', data: days.map((d) => d.unparsed), itemStyle: { color: '#e76624', borderRadius: [4, 4, 0, 0], borderColor: '#18181b', borderWidth: 1 }, barMaxWidth: 28 },
      ],
    }
  })
  const panel = 'rounded-xl border border-zinc-800 bg-zinc-900/60 p-4'
</script>

{#snippet shape(s: { shape: string; example: string })}
  <span class="font-mono text-xs text-zinc-300" title={'Example: ' + s.example}>{s.shape}</span>
{/snippet}

<div class="space-y-4">
  <FilterBar {characters} showEnemy={false} />
  {#if error}<p class="text-sm text-rose-300" role="alert">{error}</p>{/if}
  {#if cov}
    <div class="grid grid-cols-2 gap-4 md:grid-cols-4">
      {#each [['Lines', grouped(cov.lines)], ['Recognised', grouped(cov.lines - cov.unparsed)], ['Not recognised', grouped(cov.unparsed)], ['Not recognised share', pct(cov.unparsed, cov.lines)]] as [k, v] (k)}
        <div class={panel}>
          <div class="text-xs text-zinc-500">{k}</div>
          <div class="num mt-1 text-2xl text-zinc-100">{v}</div>
        </div>
      {/each}
    </div>
    <p class="text-xs text-zinc-500">
      Lines that are not recognised are kept as they are, so a later parser version can pick them up when the log is imported again. Most are
      spell effects, item procs and system text without damage or heal amounts.
    </p>
    {#if option && cov.by_date.length > 0}
      <section class={panel}>
        <h2 class="mb-2 text-sm font-medium text-zinc-300"><SqlLink sql={cov.queries?.by_date}>Lines per day</SqlLink></h2>
        <EChart {option} height={240} />
      </section>
    {/if}
    <div class="grid gap-4 xl:grid-cols-[1fr_2fr]">
      <section class={panel}>
        <h2 class="mb-3 text-sm font-medium text-zinc-300"><SqlLink sql={cov.queries?.by_type}>Recognised lines by kind</SqlLink></h2>
        <DataTable
          data={cov.by_type}
          rowKey={(t) => t.type}
          sort={{ id: 'count', desc: true }}
          columns={[
            { id: 'type', header: 'Kind', value: (t) => t.type },
            { id: 'count', header: 'Lines', value: (t) => t.count, text: (t) => grouped(t.count), numeric: true, width: '6rem' },
            { id: 'share', header: 'Share', value: (t) => t.count, text: (t) => pct(t.count, cov!.lines), numeric: true, width: '4rem' },
          ]}
        />
      </section>
      <section class={panel}>
        <h2 class="mb-3 text-sm font-medium text-zinc-300"><SqlLink sql={cov.queries?.shapes}>Most common lines not recognised</SqlLink> <span class="text-xs font-normal text-zinc-500">· numbers shown as N; hover for an example</span></h2>
        <DataTable
          data={cov.shapes}
          rowKey={(s) => s.shape}
          sort={{ id: 'count', desc: true }}
          height={560}
          empty="Every line was recognised"
          columns={[
            { id: 'shape', header: 'Line', value: (s) => s.shape, cell: shape },
            { id: 'count', header: 'Lines', value: (s) => s.count, text: (s) => grouped(s.count), numeric: true, width: '5rem' },
          ]}
        />
      </section>
    </div>
  {:else if !error}
    <div class="py-24 text-center text-zinc-500">Loading…</div>
  {/if}
</div>
