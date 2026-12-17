<script lang="ts">
  import { analytics, encounterTitle, type EncounterDetail, type EncounterRow } from '../../lib/analytics'
  import { filter } from '../../lib/filter.svelte'
  import { href } from '../../lib/router.svelte'
  import { compare, compareHref, type Pick } from '../../lib/compare.svelte'
  import { actorKpis, compareActors, defaultActor, delta, encounterKpis, skillPairs, type Kpi, type SkillPair } from '../../lib/comparekpi'
  import { compact, duration, ratio, smooth } from '../../lib/format'
  import { dateTime } from '../../lib/datetime'
  import DataTable from './DataTable.svelte'
  import EChart, { axis, tooltip, type Option } from './EChart.svelte'

  /** Route params after 'compare': logA, idA, logB, idB. */
  let { params }: { params: string[] } = $props()

  const pickA = $derived<Pick | undefined>(params[0] && params[1] ? { log_id: params[0], id: Number(params[1]) } : undefined)
  const pickB = $derived<Pick | undefined>(params[2] && params[3] ? { log_id: params[2], id: Number(params[3]) } : undefined)

  let a = $state<EncounterDetail | null>(null)
  let b = $state<EncounterDetail | null>(null)
  let error = $state('')
  let actor = $state('')

  $effect(() => {
    const pa = pickA
    const pb = pickB
    a = b = null
    error = ''
    if (!pa || !pb) return
    Promise.all([analytics.encounter(pa.log_id, pa.id), analytics.encounter(pb.log_id, pb.id)])
      .then(([x, y]) => {
        a = x
        b = y
        if (!compareActors(x, y).includes(actor)) actor = defaultActor(compareActors(x, y))
      })
      .catch((e) => (error = (e as Error).message))
  })

  // Encounters to pick from: the list with the current filters.
  let options = $state<EncounterRow[]>([])
  let search = $state('')
  analytics
    .encounters(filter.value, 2000)
    .then((r) => (options = r.rows))
    .catch(() => {})
  const shown = $derived.by(() => {
    const q = search.trim().toLowerCase()
    const rows = q ? options.filter((r) => encounterTitle(r).toLowerCase().includes(q) || r.primary_enemy.toLowerCase().includes(q)) : options
    return rows.slice(0, 300)
  })
  const key = (p?: Pick) => (p ? `${p.log_id}:${p.id}` : '')
  const label = (r: EncounterRow) => `${encounterTitle(r)} · ${dateTime(r.start)} · ${duration(r.duration_s)}`
  function choose(side: 'a' | 'b', value: string) {
    const r = options.find((o) => key(o) === value)
    if (!r) return
    const next = side === 'a' ? [r, pickB] : [pickA ?? r, r]
    location.hash = compareHref(next[0], next[1]).slice(1)
  }
  function swap() {
    if (pickA && pickB) location.hash = compareHref(pickB, pickA).slice(1)
  }

  const actors = $derived(a && b ? compareActors(a, b) : [])
  const encKpis = $derived(a && b ? encounterKpis(a, b) : [])
  const playerKpis = $derived(a && b && actor ? actorKpis(a, b, actor) : [])
  const skills = $derived(a && b && actor ? skillPairs(a, b, actor) : [])

  // Damage per second over time, both encounters from their start. The
  // picked player when the timeline has them, else everyone's damage.
  const chart = $derived.by((): Option | null => {
    if (!a || !b) return null
    const line = (d: EncounterDetail, name: string, color: string, dashed: boolean) => {
      const t = d.timeline
      const i = t.actors.indexOf(actor)
      const ys = i >= 0 ? t.points[i] : t.raid
      const win = Math.max(1, Math.round(6 / t.step_s))
      return {
        type: 'line',
        name: `${name}${i >= 0 ? '' : ' (everyone)'}`,
        showSymbol: false,
        smooth: 0.25,
        data: smooth(ys, win).map((v, k) => [k * t.step_s, v]),
        lineStyle: { width: 2, type: dashed ? 'dashed' : 'solid' },
        itemStyle: { color },
      }
    }
    return {
      grid: { left: 52, right: 16, top: 36, bottom: 28 },
      tooltip: { ...tooltip, trigger: 'axis', valueFormatter: (v: number) => compact(v) },
      legend: { top: 0, left: 0, textStyle: { color: '#a1a1aa', fontSize: 11 }, itemWidth: 14, itemHeight: 2, icon: 'rect' },
      dataZoom: [{ type: 'inside' }],
      xAxis: { type: 'value', ...axis, axisLabel: { ...axis.axisLabel, formatter: (v: number) => duration(v) }, splitLine: { show: false } },
      yAxis: { type: 'value', ...axis, axisLabel: { ...axis.axisLabel, formatter: (v: number) => compact(v) } },
      series: [line(a, 'A: ' + encounterTitle(a.encounter), '#f59e0b', false), line(b, 'B: ' + encounterTitle(b.encounter), '#38bdf8', true)],
    }
  })

  const deltaClass = (k: Kpi, sign: number) =>
    sign === 0 || !k.better ? 'text-zinc-400' : (sign > 0) === (k.better === 'up') ? 'text-emerald-400' : 'text-rose-400'
  const avg = (total: number, n: number) => (n > 0 ? total / n : 0)
  const panel = 'rounded-xl border border-zinc-800 bg-zinc-900/60 p-4'
</script>

{#snippet kpiTable(rows: Kpi[])}
  <table class="w-full text-sm">
    <thead>
      <tr class="text-[11px] uppercase tracking-wide text-zinc-500">
        <th class="py-1 text-left font-normal"></th>
        <th class="py-1 text-right font-normal text-amber-400/80">A</th>
        <th class="py-1 text-right font-normal text-sky-400/80">B</th>
        <th class="py-1 text-right font-normal" title="B compared with A">B vs A</th>
      </tr>
    </thead>
    <tbody>
      {#each rows as k (k.label)}
        {@const dl = delta(k.a, k.b)}
        <tr class="border-t border-zinc-800/70">
          <td class="py-1.5 text-zinc-300" title={k.title}>{k.label}</td>
          <td class="num py-1.5 text-right text-zinc-100">{k.ta}</td>
          <td class="num py-1.5 text-right text-zinc-100">{k.tb}</td>
          <td class="num py-1.5 text-right {deltaClass(k, dl.sign)}">{dl.text}</td>
        </tr>
      {/each}
    </tbody>
  </table>
{/snippet}

{#snippet pair(v: number | undefined, w: number | undefined, fmt: (n: number) => string)}
  <span class="text-amber-200/90">{v === undefined ? '—' : fmt(v)}</span>
  <span class="text-zinc-600">/</span>
  <span class="text-sky-200/90">{w === undefined ? '—' : fmt(w)}</span>
{/snippet}
{#snippet skDamage(p: SkillPair)}{@render pair(p.a?.total, p.b?.total, compact)}{/snippet}
{#snippet skDps(p: SkillPair)}{@render pair(p.a ? p.dpsA : undefined, p.b ? p.dpsB : undefined, compact)}{/snippet}
{#snippet skHits(p: SkillPair)}{@render pair(p.a?.count, p.b?.count, (n) => String(n))}{/snippet}
{#snippet skHitPct(p: SkillPair)}
  <span class="text-amber-200/90">{p.a ? ratio(p.a.count, p.a.count + p.a.misses) : '—'}</span>
  <span class="text-zinc-600">/</span>
  <span class="text-sky-200/90">{p.b ? ratio(p.b.count, p.b.count + p.b.misses) : '—'}</span>
{/snippet}
{#snippet skCrit(p: SkillPair)}
  <span class="text-amber-200/90">{p.a ? ratio(p.a.crits, p.a.count) : '—'}</span>
  <span class="text-zinc-600">/</span>
  <span class="text-sky-200/90">{p.b ? ratio(p.b.crits, p.b.count) : '—'}</span>
{/snippet}
{#snippet skAvg(p: SkillPair)}{@render pair(p.a ? avg(p.a.total, p.a.count) : undefined, p.b ? avg(p.b.total, p.b.count) : undefined, compact)}{/snippet}
{#snippet skMax(p: SkillPair)}{@render pair(p.a?.max, p.b?.max, compact)}{/snippet}

<div class="space-y-4">
  <section class={panel}>
    <h2 class="mb-3 text-sm font-medium text-zinc-300">Compare two encounters</h2>
    <div class="grid gap-3 lg:grid-cols-[1fr_auto_1fr_auto] lg:items-end">
      {#each [['a', 'A', pickA, 'border-amber-500/60'], ['b', 'B', pickB, 'border-sky-500/60']] as [side, name, p, border] (side)}
        <label class="block min-w-0 text-xs text-zinc-400">
          {name}
          <select
            class="mt-1 block w-full truncate rounded-md border {border} bg-zinc-950 px-2 py-1.5 text-sm text-zinc-100"
            value={key(p as Pick | undefined)}
            onchange={(ev) => choose(side as 'a' | 'b', (ev.currentTarget as HTMLSelectElement).value)}
          >
            <option value="" disabled>Pick an encounter…</option>
            {#if p && !shown.some((r) => key(r) === key(p as Pick))}
              {@const cur = side === 'a' ? a : b}
              <option value={key(p as Pick)}>{cur ? label(cur.encounter) : 'Loading…'}</option>
            {/if}
            {#each shown as r (key(r))}
              <option value={key(r)}>{label(r)}</option>
            {/each}
          </select>
        </label>
        {#if side === 'a'}
          <button class="rounded-md border border-zinc-700 px-2 py-1.5 text-sm text-zinc-400 hover:text-zinc-200" onclick={swap} disabled={!pickA || !pickB} title="Swap A and B"
            >⇄</button
          >
        {/if}
      {/each}
      <input
        bind:value={search}
        placeholder="Search names…"
        aria-label="Search the encounter pickers"
        class="rounded-md border border-zinc-700 bg-zinc-950 px-2 py-1.5 text-sm text-zinc-100 focus:border-amber-500 focus:outline-none"
      />
    </div>
    <p class="mt-2 text-xs text-zinc-500">
      The pickers list encounters matching the filters on the Encounters tab. You can also tick two encounters there and press Compare.
    </p>
  </section>

  {#if error}
    <p class="rounded-md border border-rose-900 bg-rose-950/50 px-3 py-2 text-sm text-rose-200" role="alert">{error}</p>
  {:else if pickA && pickB && (!a || !b)}
    <div class="py-16 text-center text-zinc-500">Loading…</div>
  {:else if a && b}
    <div class="grid gap-4 md:grid-cols-2">
      {#each [[a, 'A', 'text-amber-400'], [b, 'B', 'text-sky-400']] as [d, name, cls] (name)}
        {@const e = (d as EncounterDetail).encounter}
        <a href={href('analytics', 'encounter', e.log_id, e.id)} class="{panel} block hover:border-zinc-700">
          <div class="text-xs text-zinc-400"><span class="font-semibold {cls}">{name}</span> · {dateTime(e.start)} · {e.character}</div>
          <div class="mt-1 truncate text-lg font-semibold text-zinc-50">{encounterTitle(e)}</div>
          {#if e.name}<div class="text-xs text-zinc-500">Enemy: {e.primary_enemy}</div>{/if}
        </a>
      {/each}
    </div>

    <div class="grid gap-4 xl:grid-cols-2">
      <section class={panel}>
        <h2 class="mb-2 text-sm font-medium text-zinc-300">Whole encounter</h2>
        {@render kpiTable(encKpis)}
      </section>
      <section class={panel}>
        <div class="mb-2 flex items-center gap-3">
          <h2 class="text-sm font-medium text-zinc-300">Player</h2>
          <select bind:value={actor} class="rounded-md border border-zinc-700 bg-zinc-950 px-2 py-1 text-sm text-zinc-100" aria-label="Player to compare">
            {#each actors as x (x)}<option value={x}>{x}</option>{/each}
          </select>
        </div>
        {#if actor}{@render kpiTable(playerKpis)}{:else}<p class="text-sm text-zinc-500">No players in these encounters</p>{/if}
      </section>
    </div>

    <section class={panel}>
      <h2 class="mb-2 text-sm font-medium text-zinc-300">Damage per second over time · {actor || 'everyone'}</h2>
      {#if chart}<EChart option={chart} height={260} />{/if}
      <p class="mt-1 text-xs text-zinc-500">Both lines start at their encounter's start. Lines show a 6 s average.</p>
    </section>

    <section class={panel}>
      <h2 class="mb-3 text-sm font-medium text-zinc-300">
        Skills · <span class="text-zinc-100">{actor || '—'}</span>
        <span class="ml-2 text-xs font-normal"><span class="text-amber-300">A</span> <span class="text-zinc-600">/</span> <span class="text-sky-300">B</span></span>
      </h2>
      <DataTable
        data={skills}
        rowKey={(p) => p.spell}
        sort={{ id: 'damage', desc: true }}
        height={skills.length > 15 ? 15 * 34 : undefined}
        empty="No damage by this player"
        columns={[
          { id: 'spell', header: 'Spell or skill', value: (p) => p.spell },
          { id: 'type', header: 'Type', value: (p) => p.type, width: '8rem' },
          { id: 'damage', header: 'Damage', value: (p) => (p.a?.total ?? 0) + (p.b?.total ?? 0), numeric: true, cell: skDamage, width: '8.5rem' },
          { id: 'dps', header: 'DPS', value: (p) => p.dpsA + p.dpsB, numeric: true, cell: skDps, width: '7.5rem' },
          { id: 'hits', header: 'Hits', value: (p) => (p.a?.count ?? 0) + (p.b?.count ?? 0), numeric: true, cell: skHits, width: '6.5rem' },
          { id: 'acc', header: 'Hit %', value: (p) => p.a?.count ?? 0, numeric: true, cell: skHitPct, width: '7rem' },
          { id: 'crit', header: 'Crit %', value: (p) => p.a?.crits ?? 0, numeric: true, cell: skCrit, width: '7rem' },
          { id: 'avg', header: 'Avg hit', value: (p) => avg(p.a?.total ?? 0, p.a?.count ?? 0), numeric: true, cell: skAvg, width: '7.5rem' },
          { id: 'max', header: 'Max', value: (p) => p.a?.max ?? 0, numeric: true, cell: skMax, width: '7.5rem' },
        ]}
      />
    </section>
  {:else}
    <p class="py-10 text-center text-sm text-zinc-500">Pick two encounters above{compare.picks.length ? '' : ', or tick two on the Encounters tab'}.</p>
  {/if}
</div>
