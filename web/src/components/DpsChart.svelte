<script lang="ts">
  import uPlot from 'uplot'
  import type { Series } from '../lib/types'
  import { raidColor, totalColor, totalFill } from '../lib/colors'
  import { compact, cumulative, duration, smooth } from '../lib/format'

  let { series, colorOf }: { series: Series; colorOf: (actor: string) => string | undefined } = $props()

  let el: HTMLDivElement
  let plot: uPlot | null = null
  let shape = '' // series names the plot was built for
  let hover = $state<number | null>(null)

  const actors = $derived(series.actors ?? [])
  const xs = $derived(series.raid.map((_, i) => i * series.step_s))
  // Melee lands in rounds, so per-second damage is spiky: plot a trailing
  // average over about 6 s.
  const win = $derived(Math.max(1, Math.round(6 / series.step_s)))
  const raid = $derived(smooth(series.raid, win))
  const points = $derived((series.points ?? []).map((p) => smooth(p, win)))
  // Damage so far, on its own right-hand axis so its growth does not
  // flatten the DPS lines.
  const total = $derived(cumulative(series.raid, series.step_s))
  const data = $derived([xs, total, raid, ...points] as uPlot.AlignedData)

  function build(width: number) {
    plot?.destroy()
    const axis = {
      stroke: '#a1a1aa',
      grid: { stroke: '#27272a', width: 1 },
      ticks: { show: false },
      font: '11px system-ui, sans-serif',
    }
    plot = new uPlot(
      {
        width,
        height: 220,
        padding: [8, 0, 0, 0],
        legend: { show: false },
        cursor: { y: false, points: { size: 8 }, drag: { x: false, y: false } },
        scales: { x: { time: false }, y: { range: (_u, _min, max) => [0, Math.max(1, max)] }, total: { range: (_u, _min, max) => [0, Math.max(1, max)] } },
        axes: [
          { ...axis, incrs: [1, 2, 5, 10, 15, 30, 60, 120, 300, 600, 900, 1800, 3600], values: (_u, v) => v.map((s) => duration(s)) },
          { ...axis, size: 48, values: (_u, v) => v.map((n) => compact(n)) },
          { ...axis, scale: 'total', side: 1, size: 52, stroke: totalColor, grid: { show: false }, values: (_u, v) => v.map((n) => compact(n)) },
        ],
        series: [
          {},
          { label: 'Total damage', scale: 'total', stroke: totalColor, fill: totalFill, width: 1, points: { show: false } },
          { label: 'Raid', stroke: raidColor, width: 2, dash: [6, 4], points: { show: false } },
          ...actors.map((a) => ({ label: a, stroke: colorOf(a) ?? '#71717a', width: 2, points: { show: false } })),
        ],
        hooks: { setCursor: [(u) => (hover = u.cursor.idx ?? null)] },
      },
      data,
      el,
    )
    shape = actors.join('\n')
  }

  $effect(() => {
    const d = data
    const want = actors.join('\n')
    if (!plot || want !== shape) build(el.clientWidth || 600)
    else plot.setData(d)
  })

  $effect(() => {
    const ro = new ResizeObserver(() => plot?.setSize({ width: el.clientWidth, height: 220 }))
    ro.observe(el)
    return () => {
      ro.disconnect()
      plot?.destroy()
      plot = null
    }
  })

  const tip = $derived.by(() => {
    if (hover === null || hover >= xs.length) return null
    const rows = [{ name: 'Raid', color: raidColor, v: raid[hover] }]
    actors.forEach((a, i) => rows.push({ name: a, color: colorOf(a) ?? '#71717a', v: points[i][hover!] }))
    rows.sort((a, b) => (a.name === 'Raid' ? -1 : b.name === 'Raid' ? 1 : b.v - a.v))
    return { t: xs[hover], rows, total: total[hover] }
  })
</script>

<div class="relative">
  <div class="flex flex-wrap gap-x-4 gap-y-1 text-xs text-zinc-400 mb-2" aria-label="Legend">
    <span class="inline-flex items-center gap-1.5">
      <svg width="16" height="4"><line x1="0" y1="2" x2="16" y2="2" stroke={raidColor} stroke-width="2" stroke-dasharray="4 3" /></svg>
      Raid
    </span>
    {#each actors as a (a)}
      <span class="inline-flex items-center gap-1.5">
        <span class="w-3 h-0.5 rounded" style:background={colorOf(a)}></span>{a}
      </span>
    {/each}
    <span class="inline-flex items-center gap-1.5">
      <span class="h-2.5 w-3 rounded-sm border-t" style:background={totalFill} style:border-color={totalColor}></span>
      Total damage <span class="text-zinc-500">(right axis)</span>
    </span>
    <span class="ml-auto text-zinc-500">DPS: {win * series.step_s} s average</span>
  </div>
  <div bind:this={el} class="w-full" onmouseleave={() => (hover = null)} role="img" aria-label="Damage per second and total damage over the encounter"></div>
  {#if tip}
    <div class="pointer-events-none absolute right-16 top-8 rounded-md border border-zinc-700 bg-zinc-900/95 px-3 py-2 text-xs shadow-lg">
      <div class="mb-1 text-zinc-400">{duration(tip.t)}</div>
      <div class="mb-1 flex items-center gap-2 border-b border-zinc-800 pb-1">
        <span class="text-zinc-400">Total damage</span>
        <span class="num ml-auto pl-4 text-zinc-100">{compact(tip.total)}</span>
      </div>
      {#each tip.rows as r (r.name)}
        <div class="flex items-center gap-2">
          <span class="w-2 h-2 rounded-full" style:background={r.color}></span>
          <span class="text-zinc-300">{r.name}</span>
          <span class="num ml-auto pl-4 text-zinc-100">{compact(r.v)}</span>
        </div>
      {/each}
    </div>
  {/if}
</div>
