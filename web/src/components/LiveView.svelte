<script lang="ts">
  import { live } from '../lib/live.svelte'
  import { ColorMap } from '../lib/colors'
  import { clock, compact, duration, grouped, pct } from '../lib/format'
  import type { Row } from '../lib/types'
  import { href } from '../lib/router.svelte'
  import Panel from './Panel.svelte'
  import RankedBars from './RankedBars.svelte'
  import DpsChart from './DpsChart.svelte'

  type Scope = 'encounter' | 'session'
  let scope = $state<Scope>('encounter')

  const snap = $derived(live.snap)
  const enc = $derived(snap?.encounter ?? null)
  const st = $derived(snap?.status)

  // Colors follow actors for the whole encounter.
  const colors = new ColorMap()
  const colorOf = $derived.by(() => {
    if (!enc) return (_: string) => undefined
    colors.reset(`${enc.id}`)
    const top = enc.series?.actors ?? []
    colors.keep(top)
    for (const a of top) colors.assign(a)
    const snapshot = new Map(top.map((a) => [a, colors.get(a)]))
    return (a: string) => snapshot.get(a)
  })

  const lists = $derived.by(() => {
    const src = scope === 'session' ? snap?.session : enc
    return { damage: src?.damage ?? [], healing: src?.healing ?? [], taken: src?.taken ?? [] }
  })
  // A finished encounter is stored when the fight is over; its hit, miss
  // and crit breakdown is then on the Analytics encounter page.
  const stored = $derived(!!st?.data_dir && !st?.replay)
  const analysisLink = (logId: string, id: number) => href('analytics', 'encounter', logId, id)
  const lastLogId = $derived(enc && !enc.active ? (snap?.recent ?? []).find((r) => r.id === enc.id)?.log_id : undefined)
  const raidDps = $derived(enc ? enc.total_damage / Math.max(1, enc.duration_s) : 0)
  const rollingRaid = $derived((enc?.damage ?? []).reduce((s: number, r: Row) => s + (r.rolling ?? 0), 0))
  // The same enemy name can be fought more than once in an encounter.
  const enemies = $derived.by(() => {
    const m = new Map<string, { name: string; damage: number; killed: boolean; active: boolean }>()
    for (const e of enc?.enemies ?? []) {
      const x = m.get(e.name)
      if (x) {
        x.damage += e.damage
        x.active ||= e.active
        x.killed = x.active ? false : x.killed || e.killed
      } else m.set(e.name, { ...e })
    }
    return [...m.values()].sort((a, b) => b.damage - a.damage)
  })
</script>

{#if !snap}
  <div class="py-24 text-center text-zinc-500">Connecting to the server…</div>
{:else if !enc && st?.state !== 'tailing'}
  <div class="mx-auto max-w-md py-24 text-center">
    <h1 class="text-lg font-medium text-zinc-200">No log is being followed</h1>
    <p class="mt-2 text-sm text-zinc-400">Pick your EverQuest log in Settings to see fights as they happen, or replay an old log.</p>
    <a href="#/settings" class="mt-5 inline-block rounded-md bg-amber-500 px-4 py-2 text-sm font-medium text-zinc-950 hover:bg-amber-400"
      >Open settings</a
    >
  </div>
{:else if !enc}
  <div class="py-24 text-center text-zinc-500">
    Waiting for the first fight… <span class="num">{grouped(st?.line_no ?? 0)}</span> lines read.
  </div>
{:else}
  <div class="grid gap-4 xl:grid-cols-[minmax(0,1fr)_320px]">
    <div class="space-y-4 min-w-0">
      <!-- Current encounter -->
      <section class="rounded-xl border border-zinc-800 bg-zinc-900/60 p-4">
        <div class="flex flex-wrap items-start gap-x-8 gap-y-3">
          <div class="min-w-0">
            <div class="flex items-center gap-2 text-xs text-zinc-400">
              {#if enc.active}
                <span class="inline-flex items-center gap-1 rounded bg-rose-500/15 px-1.5 py-0.5 text-rose-300"
                  ><span class="w-1.5 h-1.5 rounded-full bg-rose-400 animate-pulse"></span>In combat</span
                >
              {:else}
                <span class="rounded bg-zinc-800 px-1.5 py-0.5">Last encounter</span>
              {/if}
              <span class="num">{clock(enc.start)}</span>
              {#if stored && lastLogId}
                <a href={analysisLink(lastLogId, enc.id)} class="text-amber-400 hover:text-amber-300">Fight analysis →</a>
              {/if}
            </div>
            <h1 class="mt-1 truncate text-2xl font-semibold tracking-tight text-zinc-50">{enc.primary_enemy || '—'}</h1>
            {#if enemies.length > 1}
              <div class="mt-2 flex flex-wrap gap-1.5">
                {#each enemies.slice(0, 8) as e (e.name)}
                  <span
                    class="rounded px-1.5 py-0.5 text-xs {e.killed
                      ? 'bg-zinc-800 text-zinc-500 line-through'
                      : e.active
                        ? 'bg-zinc-800 text-zinc-200'
                        : 'bg-zinc-800/60 text-zinc-400'}"
                    title="{grouped(e.damage)} damage{e.killed ? ', killed' : ''}">{e.name}</span
                  >
                {/each}
                {#if enemies.length > 8}<span class="text-xs text-zinc-500 py-0.5">+{enemies.length - 8} more</span>{/if}
              </div>
            {/if}
          </div>
          <dl class="ml-auto grid grid-cols-2 gap-x-8 gap-y-2 sm:grid-cols-4">
            <div>
              <dt class="text-xs text-zinc-500">Duration</dt>
              <dd class="num text-xl text-zinc-100">{duration(enc.duration_s)}</dd>
            </div>
            <div>
              <dt class="text-xs text-zinc-500">Raid DPS</dt>
              <dd class="num text-xl text-zinc-100">
                {compact(raidDps)}
                {#if enc.active}<span class="text-xs text-zinc-500" title="Last 10 seconds">{compact(rollingRaid)} now</span>{/if}
              </dd>
            </div>
            <div>
              <dt class="text-xs text-zinc-500">Damage</dt>
              <dd class="num text-xl text-zinc-100">{compact(enc.total_damage)}</dd>
            </div>
            <div>
              <dt class="text-xs text-zinc-500">Healing</dt>
              <dd class="num text-xl text-zinc-100">
                {compact(enc.total_healing)}
                {#if enc.total_overheal > 0}<span class="text-xs text-zinc-500" title="Overhealing"
                    >{pct(enc.total_overheal, enc.total_healing + enc.total_overheal)} overheal</span
                  >{/if}
              </dd>
            </div>
          </dl>
        </div>
      </section>

      {#if enc.series && enc.series.raid.length > 1}
        <Panel title="Damage per second and total damage">
          <DpsChart series={enc.series} {colorOf} />
        </Panel>
      {/if}

      <div class="flex items-center gap-2">
        <div class="inline-flex rounded-md border border-zinc-800 p-0.5 text-xs" role="tablist" aria-label="Scope">
          {#each [['encounter', 'This encounter'], ['session', 'Whole session']] as [id, label] (id)}
            <button
              role="tab"
              aria-selected={scope === id}
              class="rounded px-3 py-1 {scope === id ? 'bg-zinc-800 text-zinc-100' : 'text-zinc-400 hover:text-zinc-200'}"
              onclick={() => (scope = id as Scope)}>{label}</button
            >
          {/each}
        </div>
        <span class="text-xs text-zinc-500">Pets count for their owner. Italic names are not known players.</span>
      </div>

      <div class="grid gap-4 md:grid-cols-2 2xl:grid-cols-3">
        <Panel title="Damage done">
          <RankedBars rows={lists.damage} kind="damage" rolling={scope === 'encounter' && enc.active} {colorOf} />
        </Panel>
        <Panel title="Healing done">
          <RankedBars rows={lists.healing} kind="healing" />
        </Panel>
        <Panel title="Damage taken">
          <RankedBars rows={lists.taken} kind="taken" />
        </Panel>
      </div>

      {#if scope === 'encounter' && (enc.spells?.length ?? 0) > 0}
        <Panel title="Top heals">
          <table class="w-full text-sm">
            <thead class="text-[11px] uppercase tracking-wide text-zinc-500">
              <tr><th class="text-left font-normal pb-1">Healer</th><th class="text-left font-normal">Spell</th><th class="text-right font-normal">Effective</th><th class="text-right font-normal">Overheal</th></tr>
            </thead>
            <tbody>
              {#each enc.spells!.slice(0, 10) as s (s.actor + s.spell)}
                <tr class="border-t border-zinc-800/70">
                  <td class="py-1 text-zinc-200">{s.actor}</td>
                  <td class="text-zinc-400">{s.spell || '—'}</td>
                  <td class="num text-right">{compact(s.total)}</td>
                  <td class="num text-right text-zinc-400">{compact(s.overheal)} <span class="text-zinc-500 text-xs">{pct(s.overheal, s.total + s.overheal)}</span></td>
                </tr>
              {/each}
            </tbody>
          </table>
        </Panel>
      {/if}
    </div>

    <aside class="space-y-4">
      <Panel title="Recent encounters">
        {#if (snap.recent?.length ?? 0) === 0}
          <p class="text-sm text-zinc-500">None finished yet</p>
        {:else}
          <ul class="space-y-1 text-sm">
            {#each snap.recent!.slice(0, 15) as r (r.log_id + r.id)}
              <li class="rounded px-2 py-1.5 hover:bg-zinc-800/60">
                <div class="flex items-baseline gap-2">
                  {#if stored}
                    <a href={analysisLink(r.log_id, r.id)} class="truncate text-zinc-200 hover:text-amber-300" title="Open the fight analysis">{r.primary_enemy}</a>
                  {:else}
                    <span class="truncate text-zinc-200">{r.primary_enemy}</span>
                  {/if}
                  <span class="num ml-auto text-xs text-zinc-500">{clock(r.start)}</span>
                </div>
                <div class="num flex gap-3 text-xs text-zinc-400">
                  <span>{duration(r.duration_s)}</span>
                  <span>{compact(r.damage_dealt / Math.max(1, r.duration_s))} DPS</span>
                  <span>{compact(r.healing)} heal</span>
                  {#if r.kills > 0}<span>{r.kills} kill{r.kills > 1 ? 's' : ''}</span>{/if}
                </div>
              </li>
            {/each}
          </ul>
        {/if}
      </Panel>
      <Panel title="Kills and deaths">
        {#if (snap.feed?.length ?? 0) === 0}
          <p class="text-sm text-zinc-500">Nothing yet</p>
        {:else}
          <ul class="space-y-1 text-sm">
            {#each [...snap.feed!].reverse().slice(0, 20) as f, i (i)}
              <li class="flex items-baseline gap-2" title={f.text}>
                <span class="num text-xs text-zinc-500">{clock(f.ts)}</span>
                {#if f.kind === 'death'}
                  <span class="text-rose-300">✝ {f.actor} died</span>
                {:else if f.kind === 'pet_death'}
                  <span class="text-zinc-500">✝ {f.actor} died</span>
                {:else}
                  <span class="text-zinc-300">⚔ {f.actor}</span>
                {/if}
              </li>
            {/each}
          </ul>
        {/if}
      </Panel>
    </aside>
  </div>
{/if}
