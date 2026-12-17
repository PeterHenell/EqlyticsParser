<script lang="ts">
  import { compareHref } from '../../lib/compare.svelte'
  import { analytics, encounterTitle, maxNameLength, type ActorDamage, type ActorHealing, type DamageTypeRow, type EncounterDetail, type SpellRow } from '../../lib/analytics'
  import { href } from '../../lib/router.svelte'
  import { compact, duration, grouped, pct, ratio, smooth } from '../../lib/format'
  import { longDateTime } from '../../lib/datetime'
  import { raidColor, seriesColors } from '../../lib/colors'
  import DataTable from './DataTable.svelte'
  import SqlLink from '../SqlLink.svelte'
  import { forActor } from '../../lib/sql.svelte'
  import EChart, { axis, tooltip, type Option } from './EChart.svelte'

  let { logId, id }: { logId: string; id: number } = $props()

  let d = $state<EncounterDetail | null>(null)
  let error = $state('')
  let dmgActor = $state('')
  let healActor = $state('')
  let breakdown = $state<'skill' | 'type'>('skill')

  $effect(() => {
    d = null
    error = ''
    analytics
      .encounter(logId, id)
      .then((r) => {
        d = r
        dmgActor = r.damage[0]?.actor ?? ''
        healActor = r.healing[0]?.actor ?? ''
      })
      .catch((e) => (error = (e as Error).message))
  })

  // Renaming: the title becomes a text field.
  let editing = $state(false)
  let draft = $state('')
  let saving = $state(false)
  let renameError = $state('')
  function startRename() {
    draft = d?.encounter.name ?? ''
    renameError = ''
    editing = true
  }
  async function saveName(name: string) {
    if (!d) return
    saving = true
    try {
      const r = await analytics.rename(d.encounter.log_id, d.encounter.id, name)
      editing = false
      renameError = ''
      // A rename writes a copy under a new id: follow it.
      if (r.log_id !== d.encounter.log_id || r.id !== d.encounter.id) location.hash = href('analytics', 'encounter', r.log_id, r.id).slice(1)
      else d.encounter.name = r.name
    } catch (err) {
      renameError = (err as Error).message
    } finally {
      saving = false
    }
  }
  async function undo() {
    if (!d) return
    saving = true
    try {
      const r = await analytics.undo(d.encounter.log_id, d.encounter.id)
      location.hash = (r.log_id ? href('analytics', 'encounter', r.log_id, r.id) : href('analytics', 'encounters')).slice(1)
    } catch (err) {
      renameError = (err as Error).message
    } finally {
      saving = false
    }
  }
  const merged = $derived((d?.encounter.sources?.length ?? 0) > 1)
  const focus = (el: HTMLInputElement) => {
    el.focus()
    el.select()
  }

  const e = $derived(d?.encounter)
  const qs = $derived(d?.queries ?? {})
  const byActor = (q: string | undefined, actor: string) => (q && actor ? forActor(q, actor) : q)
  const color = (actor: string) => {
    const i = d?.timeline.actors.indexOf(actor) ?? -1
    return i >= 0 ? seriesColors[i] : undefined
  }
  // The same enemy name is often fought many times (adds): group the chips.
  const enemyGroups = $derived.by(() => {
    const m = new Map<string, { enemy: string; n: number; kills: number; damage: number; secs: number }>()
    for (const f of d?.fights ?? []) {
      const g = m.get(f.enemy) ?? { enemy: f.enemy, n: 0, kills: 0, damage: 0, secs: 0 }
      g.n++
      g.kills += f.killed ? 1 : 0
      g.damage += f.damage_dealt
      g.secs += f.duration_s
      m.set(f.enemy, g)
    }
    return [...m.values()].sort((a, b) => b.damage - a.damage)
  })
  // Melee lands in rounds; average over about 6 s so the lines are readable.
  const win = $derived(d ? Math.max(1, Math.round(6 / d.timeline.step_s)) : 1)
  const xs = $derived(d ? d.timeline.raid.map((_, i) => i * d!.timeline.step_s) : [])
  const fmtX = (v: number | string) => duration(Number(v))
  const lineBase = { type: 'line', showSymbol: false, smooth: 0.25, lineStyle: { width: 2 }, emphasis: { focus: 'series' } }

  const dpsOption = $derived.by((): Option | null => {
    if (!d) return null
    const t = d.timeline
    return {
      grid: { left: 52, right: 16, top: 36, bottom: 28 },
      tooltip: { ...tooltip, trigger: 'axis', valueFormatter: (v: number) => compact(v), axisPointer: { lineStyle: { color: '#52525b' } } },
      legend: { top: 0, left: 0, textStyle: { color: '#a1a1aa', fontSize: 11 }, itemWidth: 14, itemHeight: 2, icon: 'rect' },
      dataZoom: [{ type: 'inside' }],
      xAxis: { type: 'category', data: xs, ...axis, axisLabel: { ...axis.axisLabel, formatter: fmtX }, splitLine: { show: false } },
      yAxis: { type: 'value', ...axis, axisLabel: { ...axis.axisLabel, formatter: (v: number) => compact(v) } },
      series: [
        { ...lineBase, name: 'Raid', data: smooth(t.raid, win), lineStyle: { width: 2, type: 'dashed' }, itemStyle: { color: raidColor } },
        ...t.actors.map((a, i) => ({ ...lineBase, name: a, data: smooth(t.points[i], win), itemStyle: { color: seriesColors[i] } })),
      ],
    }
  })

  const hpOption = $derived.by((): Option | null => {
    if (!d) return null
    const t = d.timeline
    return {
      grid: { left: 52, right: 16, top: 36, bottom: 28 },
      tooltip: { ...tooltip, trigger: 'axis', valueFormatter: (v: number) => compact(v) },
      legend: { top: 0, left: 0, textStyle: { color: '#a1a1aa', fontSize: 11 }, itemWidth: 14, itemHeight: 2, icon: 'rect' },
      dataZoom: [{ type: 'inside' }],
      xAxis: { type: 'category', data: xs, ...axis, axisLabel: { ...axis.axisLabel, formatter: fmtX }, splitLine: { show: false } },
      yAxis: { type: 'value', ...axis, axisLabel: { ...axis.axisLabel, formatter: (v: number) => compact(v) } },
      series: [
        { ...lineBase, name: 'Healing per second', data: smooth(t.healing, win), itemStyle: { color: '#0aac23' } },
        { ...lineBase, name: 'Damage taken per second', data: smooth(t.taken, win), itemStyle: { color: '#eb6263' } },
      ],
    }
  })

  const dmgSpells = $derived((d?.damage_spells ?? []).filter((s) => s.actor === dmgActor))
  const dmgTypes = $derived((d?.damage_types ?? []).filter((t) => t.actor === dmgActor))
  const picked = $derived(d?.damage.find((a) => a.actor === dmgActor))
  // Ways attacks failed, most common first.
  const missOrder = ['miss', 'dodge', 'parry', 'block', 'riposte', 'absorb', 'invulnerable', 'resist', 'other']
  const outcomes = $derived(
    Object.entries(picked?.outcomes ?? {})
      .filter(([, n]) => n > 0)
      .sort((a, b) => b[1] - a[1] || missOrder.indexOf(a[0]) - missOrder.indexOf(b[0])),
  )
  const outcomeLabel: Record<string, string> = {
    miss: 'missed', dodge: 'dodged', parry: 'parried', block: 'blocked', riposte: 'riposted',
    absorb: 'absorbed', invulnerable: 'invulnerable', resist: 'resisted', other: 'other',
  }
  const avg = (total: number, n: number) => (n > 0 ? total / n : 0)
  const healSpells = $derived((d?.heal_spells ?? []).filter((s) => s.actor === healActor))
  const dmgTotal = $derived(d?.damage.reduce((s, a) => s + a.total, 0) ?? 0)
  const healTotal = $derived(d?.healing.reduce((s, a) => s + a.effective, 0) ?? 0)
  const spellTotal = (rows: SpellRow[]) => rows.reduce((s, r) => s + r.total, 0)
  const panel = 'rounded-xl border border-zinc-800 bg-zinc-900/60 p-4'
</script>

{#snippet actorName(a: { actor: string; is_player: boolean })}
  <span class="inline-flex items-center gap-1.5">
    {#if color(a.actor)}<span class="h-2 w-2 shrink-0 rounded-full" style:background={color(a.actor)}></span>{/if}
    <span class={a.is_player ? 'text-zinc-100' : 'italic text-zinc-400'}>{a.actor || '(unknown)'}</span>
  </span>
{/snippet}
{#snippet share(v: number, total: number, cls: string)}
  <span class="flex items-center justify-end gap-2">
    <span class="h-1.5 w-12 overflow-hidden rounded-full bg-zinc-800"><span class="block h-full {cls}" style:width={pct(v, total)}></span></span>
    <span class="w-10 text-right text-zinc-400">{pct(v, total)}</span>
  </span>
{/snippet}
{#snippet dmgShare(a: ActorDamage)}{@render share(a.total, dmgTotal, 'bg-amber-500')}{/snippet}
{#snippet healShare(a: ActorHealing)}{@render share(a.effective, healTotal, 'bg-emerald-500')}{/snippet}
{#snippet dmgName(a: ActorDamage)}{@render actorName(a)}{/snippet}
{#snippet healName(a: ActorHealing)}{@render actorName(a)}{/snippet}
{#snippet spellShare(s: SpellRow)}{@render share(s.total, spellTotal(dmgSpells), 'bg-amber-500')}{/snippet}
{#snippet typeShare(t: DamageTypeRow)}{@render share(t.total, spellTotal(dmgSpells), 'bg-amber-500')}{/snippet}
{#snippet healSpellShare(s: SpellRow)}{@render share(s.total, spellTotal(healSpells), 'bg-emerald-500')}{/snippet}

<div class="space-y-4">
  <a href={href('analytics', 'encounters')} class="text-sm text-zinc-400 hover:text-zinc-200">← Encounters</a>
  {#if error}
    <p class="rounded-md border border-rose-900 bg-rose-950/50 px-3 py-2 text-sm text-rose-200" role="alert">{error}</p>
  {:else if !d || !e}
    <div class="py-24 text-center text-zinc-500">Loading…</div>
  {:else}
    <section class={panel}>
      <div class="flex flex-wrap items-start gap-x-10 gap-y-3">
        <div class="min-w-0">
          <div class="text-xs text-zinc-400">{longDateTime(e.start)} · {e.character} · {e.server}</div>
          {#if editing}
            <form
              class="mt-1 flex flex-wrap items-center gap-2"
              onsubmit={(ev) => {
                ev.preventDefault()
                saveName(draft)
              }}
            >
              <input
                use:focus
                bind:value={draft}
                maxlength={maxNameLength}
                placeholder={e.primary_enemy}
                aria-label="Encounter name"
                class="w-80 max-w-full rounded-md border border-zinc-700 bg-zinc-950 px-2 py-1 text-lg text-zinc-50 focus:border-amber-500 focus:outline-none"
                onkeydown={(ev) => ev.key === 'Escape' && (editing = false)}
              />
              <button type="submit" disabled={saving} class="rounded-md bg-amber-500 px-3 py-1 text-sm font-medium text-zinc-950 hover:bg-amber-400 disabled:opacity-50"
                >Save</button
              >
              <button type="button" class="px-2 py-1 text-sm text-zinc-400 hover:text-zinc-200" onclick={() => (editing = false)}>Cancel</button>
              {#if e.name && !merged}
                <button type="button" disabled={saving} class="px-2 py-1 text-sm text-zinc-400 hover:text-zinc-200" onclick={() => saveName('')}
                  >Use the enemy name</button
                >
              {/if}
            </form>
            {#if renameError}<p class="mt-1 text-xs text-rose-300" role="alert">{renameError}</p>{/if}
          {:else}
            <div class="mt-1 flex items-baseline gap-3">
              <h1 class="truncate text-2xl font-semibold tracking-tight text-zinc-50">{encounterTitle(e)}</h1>
              <button class="shrink-0 text-xs text-zinc-500 hover:text-amber-300" onclick={startRename} title="Give this encounter your own name, e.g. what a dummy test was about"
                >Rename</button
              >
              <a href={compareHref(e)} class="shrink-0 text-xs text-zinc-500 hover:text-amber-300" title="Compare this encounter with another one">Compare…</a>
              {#if merged}
                <button class="shrink-0 text-xs text-zinc-500 hover:text-amber-300" disabled={saving} onclick={undo} title="Delete this merged copy; the encounters it was made from show again"
                  >Undo merge</button
                >
              {/if}
            </div>
            {#if e.name || merged}<div class="mt-0.5 text-xs text-zinc-500">
                {#if merged}Merged from {e.sources!.length} encounters{" · "}{/if}Enemy: {e.primary_enemy}
              </div>{/if}
            {#if renameError}<p class="mt-1 text-xs text-rose-300" role="alert">{renameError}</p>{/if}
          {/if}
          {#if d.fights.length > 1}
            <div class="mt-2 flex flex-wrap gap-1.5">
              {#each enemyGroups.slice(0, 14) as g (g.enemy)}
                <span class="rounded bg-zinc-800 px-1.5 py-0.5 text-xs text-zinc-300"
                  title="{g.n} fight{g.n > 1 ? 's' : ''}, {g.kills} killed, {grouped(g.damage)} damage">{g.enemy}{#if g.n > 1}<span class="num text-zinc-500"> ×{g.n}</span>{/if}
                  <span class="num text-zinc-500">{g.kills === g.n ? '⚔' : g.kills ? `${g.kills}⚔` : ''}</span></span
                >
              {/each}
              {#if enemyGroups.length > 14}<span class="py-0.5 text-xs text-zinc-500">+{enemyGroups.length - 14} more</span>{/if}
            </div>
          {/if}
        </div>
        <dl class="ml-auto grid grid-cols-3 gap-x-8 gap-y-2 lg:grid-cols-6">
          {#each [['Duration', duration(e.duration_s)], ['Raid DPS', compact(e.dps)], ['Damage', compact(e.damage_dealt)], ['Healing', compact(e.healing)], ['Overheal', pct(e.overheal, e.healing + e.overheal)], ['Taken', compact(e.damage_taken)]] as [k, v] (k)}
            <div>
              <dt class="text-xs text-zinc-500">{k}</dt>
              <dd class="num text-xl text-zinc-100">{v}</dd>
            </div>
          {/each}
        </dl>
      </div>
    </section>

    <div class="grid gap-4 xl:grid-cols-[3fr_2fr]">
      <section class={panel}>
        <h2 class="mb-2 text-sm font-medium text-zinc-300"><SqlLink sql={qs.timeline}>Damage per second</SqlLink></h2>
        {#if dpsOption}<EChart option={dpsOption} height={280} />{/if}
      </section>
      <section class={panel}>
        <h2 class="mb-2 text-sm font-medium text-zinc-300"><SqlLink sql={qs.timeline}>Healing and damage taken per second</SqlLink></h2>
        {#if hpOption}<EChart option={hpOption} height={280} />{/if}
      </section>
    </div>
    <p class="-mt-2 text-xs text-zinc-500">Scroll on a chart to zoom. Lines show a {win * d.timeline.step_s} s average.</p>

    <section class={panel}>
      <h2 class="mb-3 text-sm font-medium text-zinc-300"><SqlLink sql={qs.damage}>Damage done</SqlLink> <span class="text-xs font-normal text-zinc-500">· pick a row for its fight analysis</span></h2>
      <DataTable
        data={d.damage}
        rowKey={(a) => a.actor}
        sort={{ id: 'total', desc: true }}
        onRowClick={(a) => (dmgActor = a.actor)}
        selected={(a) => a.actor === dmgActor}
        height={d.damage.length > 12 ? 12 * 34 : undefined}
        columns={[
          { id: 'actor', header: 'Name', value: (a) => a.actor, cell: dmgName },
          { id: 'total', header: 'Damage', value: (a) => a.total, numeric: true, width: '5rem' },
          { id: 'rate', header: 'DPS', value: (a) => a.rate, numeric: true, width: '4.5rem' },
          { id: 'share', header: 'Share', value: (a) => a.total, numeric: true, cell: dmgShare, width: '6.5rem' },
          { id: 'hits', header: 'Hits', value: (a) => a.hits, text: (a) => grouped(a.hits), numeric: true, width: '4rem' },
          { id: 'misses', header: 'Misses', value: (a) => a.misses, text: (a) => grouped(a.misses), numeric: true, width: '4rem', title: 'Misses, dodges, parries, blocks, ripostes, absorbs and resisted spells' },
          { id: 'acc', header: 'Hit %', value: (a) => a.hits / Math.max(1, a.hits + a.misses), text: (a) => ratio(a.hits, a.hits + a.misses), numeric: true, width: '3.75rem', title: 'Hits out of hits and misses' },
          { id: 'crits', header: 'Crits', value: (a) => a.crits, text: (a) => grouped(a.crits), numeric: true, width: '4rem' },
          { id: 'crit', header: 'Crit %', value: (a) => a.crits / Math.max(1, a.hits), text: (a) => ratio(a.crits, a.hits), numeric: true, width: '3.75rem', title: 'Hits that were critical' },
          { id: 'max', header: 'Max', value: (a) => a.max_hit, numeric: true, width: '4.5rem', title: 'Biggest hit' },
        ]}
      />
    </section>

    <section class={panel} aria-label="Fight analysis">
      <div class="flex flex-wrap items-center gap-x-6 gap-y-3">
        <h2 class="text-sm font-medium text-zinc-300">
          <SqlLink sql={byActor(breakdown === 'skill' ? qs.damage_skills : qs.damage_types, dmgActor)}>Fight analysis</SqlLink> ·
          <span class="text-zinc-100">{dmgActor || '—'}</span>
        </h2>
        <div class="ml-auto inline-flex rounded-md border border-zinc-800 p-0.5 text-xs" role="tablist" aria-label="Break down by">
          {#each [['skill', 'By skill'], ['type', 'By damage type']] as [id, label] (id)}
            <button
              role="tab"
              aria-selected={breakdown === id}
              class="rounded px-3 py-1 {breakdown === id ? 'bg-zinc-800 text-zinc-100' : 'text-zinc-400 hover:text-zinc-200'}"
              onclick={() => (breakdown = id as 'skill' | 'type')}>{label}</button
            >
          {/each}
        </div>
      </div>
      {#if picked}
        <dl class="mt-3 grid grid-cols-3 gap-x-8 gap-y-2 sm:grid-cols-4 lg:grid-cols-7">
          {#each [
            ['Hits', grouped(picked.hits)],
            ['Misses', grouped(picked.misses)],
            ['Hit %', ratio(picked.hits, picked.hits + picked.misses)],
            ['Crits', grouped(picked.crits)],
            ['Crit %', ratio(picked.crits, picked.hits)],
            ['Crit damage', ratio(picked.crit_total ?? 0, picked.total)],
            ['Avg hit', compact(avg(picked.total, picked.hits))],
          ] as [k, v] (k)}
            <div>
              <dt class="text-xs text-zinc-500">{k}</dt>
              <dd class="num text-lg text-zinc-100">{v}</dd>
            </div>
          {/each}
        </dl>
        {#if outcomes.length > 0}
          <p class="mt-2 text-xs text-zinc-400">
            Missed attacks:
            {#each outcomes as [o, n], i (o)}<span class="num text-zinc-200">{grouped(n)}</span> {outcomeLabel[o] ?? o}{i < outcomes.length - 1 ? ' · ' : ''}{/each}
          </p>
        {/if}
      {/if}
      <div class="mt-4">
        {#if breakdown === 'skill'}
          <DataTable
            data={dmgSpells}
            rowKey={(s) => s.spell}
            sort={{ id: 'total', desc: true }}
            height={dmgSpells.length > 15 ? 15 * 34 : undefined}
            empty="Pick someone in Damage done"
            columns={[
              { id: 'spell', header: 'Spell or skill', value: (s) => s.spell },
              { id: 'type', header: 'Type', value: (s) => s.type ?? '', width: '9rem' },
              { id: 'total', header: 'Damage', value: (s) => s.total, numeric: true, width: '5rem' },
              { id: 'share', header: 'Share', value: (s) => s.total, numeric: true, cell: spellShare, width: '6.5rem' },
              { id: 'count', header: 'Hits', value: (s) => s.count, text: (s) => grouped(s.count), numeric: true, width: '3.75rem' },
              { id: 'misses', header: 'Misses', value: (s) => s.misses, text: (s) => grouped(s.misses), numeric: true, width: '4rem' },
              { id: 'acc', header: 'Hit %', value: (s) => s.count / Math.max(1, s.count + s.misses), text: (s) => ratio(s.count, s.count + s.misses), numeric: true, width: '3.75rem' },
              { id: 'crits', header: 'Crits', value: (s) => s.crits, text: (s) => grouped(s.crits), numeric: true, width: '3.75rem' },
              { id: 'crit', header: 'Crit %', value: (s) => s.crits / Math.max(1, s.count), text: (s) => ratio(s.crits, s.count), numeric: true, width: '3.75rem' },
              { id: 'avg', header: 'Avg', value: (s) => avg(s.total, s.count), numeric: true, width: '4rem', title: 'Average hit' },
              { id: 'avgcrit', header: 'Avg crit', value: (s) => avg(s.crit_total ?? 0, s.crits), numeric: true, width: '4.5rem', title: 'Average critical hit' },
              { id: 'min', header: 'Min', value: (s) => s.min ?? 0, numeric: true, width: '4rem', title: 'Smallest hit' },
              { id: 'max', header: 'Max', value: (s) => s.max, numeric: true, width: '4.5rem', title: 'Biggest hit' },
            ]}
          />
        {:else}
          <DataTable
            data={dmgTypes}
            rowKey={(t) => t.type}
            sort={{ id: 'total', desc: true }}
            empty="Pick someone in Damage done"
            columns={[
              { id: 'type', header: 'Damage type', value: (t) => t.type },
              { id: 'total', header: 'Damage', value: (t) => t.total, numeric: true, width: '5rem' },
              { id: 'share', header: 'Share', value: (t) => t.total, numeric: true, cell: typeShare, width: '6.5rem' },
              { id: 'hits', header: 'Hits', value: (t) => t.hits, text: (t) => grouped(t.hits), numeric: true, width: '3.75rem' },
              { id: 'misses', header: 'Misses', value: (t) => t.misses, text: (t) => grouped(t.misses), numeric: true, width: '4rem' },
              { id: 'acc', header: 'Hit %', value: (t) => t.hits / Math.max(1, t.hits + t.misses), text: (t) => ratio(t.hits, t.hits + t.misses), numeric: true, width: '3.75rem' },
              { id: 'crits', header: 'Crits', value: (t) => t.crits, text: (t) => grouped(t.crits), numeric: true, width: '3.75rem' },
              { id: 'crit', header: 'Crit %', value: (t) => t.crits / Math.max(1, t.hits), text: (t) => ratio(t.crits, t.hits), numeric: true, width: '3.75rem' },
              { id: 'avg', header: 'Avg', value: (t) => avg(t.total, t.hits), numeric: true, width: '4rem', title: 'Average hit' },
              { id: 'avgcrit', header: 'Avg crit', value: (t) => avg(t.crit_total, t.crits), numeric: true, width: '4.5rem', title: 'Average critical hit' },
              { id: 'max', header: 'Max', value: (t) => t.max, numeric: true, width: '4.5rem', title: 'Biggest hit' },
            ]}
          />
        {/if}
      </div>
      <p class="mt-2 text-xs text-zinc-500">Pets count for their owner. Misses include dodges, parries, blocks, ripostes, absorbs and resisted spells (the log only shows resists of your own spells).</p>
    </section>

    <div class="grid gap-4 xl:grid-cols-2">
      <section class={panel}>
        <h2 class="mb-3 text-sm font-medium text-zinc-300"><SqlLink sql={qs.healing}>Healing done</SqlLink> <span class="text-xs font-normal text-zinc-500">· pick a row to see its spells</span></h2>
        <DataTable
          data={d.healing}
          rowKey={(a) => a.actor}
          sort={{ id: 'effective', desc: true }}
          onRowClick={(a) => (healActor = a.actor)}
          selected={(a) => a.actor === healActor}
          height={d.healing.length > 15 ? 15 * 34 : undefined}
          empty="No healing"
          columns={[
            { id: 'actor', header: 'Healer', value: (a) => a.actor, cell: healName },
            { id: 'effective', header: 'Effective', value: (a) => a.effective, numeric: true, width: '5rem' },
            { id: 'rate', header: 'HPS', value: (a) => a.rate, numeric: true, width: '4.5rem' },
            { id: 'share', header: 'Share', value: (a) => a.effective, numeric: true, cell: healShare, width: '6.5rem' },
            { id: 'overheal', header: 'Overheal', value: (a) => a.overheal, numeric: true, width: '5rem' },
            { id: 'ohp', header: 'OH %', value: (a) => a.overheal / Math.max(1, a.effective + a.overheal), text: (a) => pct(a.overheal, a.effective + a.overheal), numeric: true, width: '3.5rem', title: 'Share of healing cast that overhealed' },
            { id: 'casts', header: 'Heals', value: (a) => a.casts, numeric: true, width: '3.5rem' },
          ]}
        />
      </section>
      <section class={panel}>
        <h2 class="mb-3 text-sm font-medium text-zinc-300">
          <SqlLink sql={byActor(qs.heal_spells, healActor)}>Healing by spell</SqlLink> · <span class="text-zinc-100">{healActor || '—'}</span>
        </h2>
        <DataTable
          data={healSpells}
          rowKey={(s) => s.spell}
          sort={{ id: 'total', desc: true }}
          height={healSpells.length > 15 ? 15 * 34 : undefined}
          empty="Pick someone in Healing done"
          columns={[
            { id: 'spell', header: 'Spell', value: (s) => s.spell || '(no spell named)' },
            { id: 'total', header: 'Effective', value: (s) => s.total, numeric: true, width: '5rem' },
            { id: 'share', header: 'Share', value: (s) => s.total, numeric: true, cell: healSpellShare, width: '6.5rem' },
            { id: 'overheal', header: 'Overheal', value: (s) => s.overheal ?? 0, numeric: true, width: '5rem' },
            { id: 'count', header: 'Heals', value: (s) => s.count, numeric: true, width: '3.5rem' },
            { id: 'crit', header: 'Crit', value: (s) => s.crits / Math.max(1, s.count), text: (s) => pct(s.crits, s.count), numeric: true, width: '3.5rem' },
            { id: 'max', header: 'Max', value: (s) => s.max, numeric: true, width: '4.5rem' },
          ]}
        />
      </section>

      <section class={panel}>
        <h2 class="mb-3 text-sm font-medium text-zinc-300"><SqlLink sql={qs.taken}>Damage taken</SqlLink></h2>
        <DataTable
          data={d.taken}
          rowKey={(a) => a.actor}
          sort={{ id: 'total', desc: true }}
          height={d.taken.length > 12 ? 12 * 34 : undefined}
          empty="No damage taken"
          columns={[
            { id: 'actor', header: 'Name', value: (a) => a.actor, cell: dmgName },
            { id: 'total', header: 'Taken', value: (a) => a.total, numeric: true, width: '5rem' },
            { id: 'rate', header: 'Per sec', value: (a) => a.rate, numeric: true, width: '4.5rem' },
            { id: 'hits', header: 'Hits', value: (a) => a.hits, numeric: true, width: '3.5rem' },
            { id: 'avoid', header: 'Avoided', value: (a) => a.misses / Math.max(1, a.hits + a.misses), text: (a) => pct(a.misses, a.hits + a.misses), numeric: true, width: '4.5rem', title: 'Attacks that missed or were avoided' },
            { id: 'max', header: 'Max', value: (a) => a.max_hit, numeric: true, width: '4.5rem', title: 'Biggest hit taken' },
          ]}
        />
      </section>
      <section class={panel}>
        <h2 class="mb-3 text-sm font-medium text-zinc-300"><SqlLink sql={qs.heals_received}>Healing received</SqlLink></h2>
        <DataTable
          data={d.heals_received}
          rowKey={(a) => a.actor}
          sort={{ id: 'effective', desc: true }}
          height={d.heals_received.length > 12 ? 12 * 34 : undefined}
          empty="No healing"
          columns={[
            { id: 'actor', header: 'Name', value: (a) => a.actor, cell: healName },
            { id: 'effective', header: 'Effective', value: (a) => a.effective, numeric: true, width: '5rem' },
            { id: 'overheal', header: 'Overheal', value: (a) => a.overheal, numeric: true, width: '5rem' },
            { id: 'ohp', header: 'OH %', value: (a) => a.overheal / Math.max(1, a.effective + a.overheal), text: (a) => pct(a.overheal, a.effective + a.overheal), numeric: true, width: '3.5rem' },
            { id: 'casts', header: 'Heals', value: (a) => a.casts, numeric: true, width: '3.5rem' },
          ]}
        />
      </section>
    </div>
  {/if}
</div>
