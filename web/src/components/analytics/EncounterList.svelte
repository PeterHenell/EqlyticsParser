<script lang="ts">
  import { analytics, type CharacterSummary, type EncounterRow } from '../../lib/analytics'
  import { filter } from '../../lib/filter.svelte'
  import { href } from '../../lib/router.svelte'
  import { compact, duration, grouped, pct } from '../../lib/format'
  import { dateTime } from '../../lib/datetime'
  import FilterBar from './FilterBar.svelte'
  import DataTable, { type Col } from './DataTable.svelte'
  import SqlLink from '../SqlLink.svelte'

  let { characters }: { characters: CharacterSummary[] } = $props()

  let rows = $state<EncounterRow[]>([])
  let total = $state(0)
  let sql = $state<string | undefined>()
  let loading = $state(true)
  let error = $state('')
  let seq = 0

  $effect(() => {
    const f = { ...filter.value }
    const mine = ++seq
    loading = true
    analytics
      .encounters(f)
      .then((r) => {
        if (mine !== seq) return
        rows = r.rows
        total = r.total
        sql = r.sql
        error = ''
      })
      .catch((e) => mine === seq && (error = (e as Error).message))
      .finally(() => mine === seq && (loading = false))
  })

  const sums = $derived(
    rows.reduce((s, r) => ({ secs: s.secs + r.duration_s, dmg: s.dmg + r.damage_dealt, kills: s.kills + r.kills }), { secs: 0, dmg: 0, kills: 0 }),
  )
  const multiChar = $derived(characters.length > 1)
  const open = (r: EncounterRow) => (location.hash = href('analytics', 'encounter', r.log_id, r.id).slice(1))
</script>

{#snippet enemy(r: EncounterRow)}
  <span class="text-zinc-100">{r.primary_enemy}</span>
  {#if r.enemies > 1}<span class="ml-1 text-xs text-zinc-500">+{r.enemies - 1}</span>{/if}
{/snippet}
{#snippet over(r: EncounterRow)}
  <span class="text-zinc-400">{pct(r.overheal, r.healing + r.overheal)}</span>
{/snippet}
{#snippet kills(r: EncounterRow)}
  <span class={r.kills ? 'text-zinc-200' : 'text-zinc-600'}>{r.kills}</span>
{/snippet}

<div class="space-y-4">
  <FilterBar {characters} />
  {#if characters.length === 0}
    <p class="text-sm text-zinc-400">The data folder has no fights yet. Follow a log in Settings to fill it.</p>
  {/if}
  {#if error}<p class="text-sm text-rose-300" role="alert">{error}</p>{/if}

  <section class="rounded-xl border border-zinc-800 bg-zinc-900/60 p-4">
    <header class="mb-3 flex flex-wrap items-baseline gap-x-6 gap-y-1 text-sm">
      <h2 class="font-medium text-zinc-300"><SqlLink {sql}>Encounters</SqlLink></h2>
      <span class="num text-zinc-400"
        >{grouped(total)} encounter{total === 1 ? '' : 's'}{#if rows.length < total}, showing the newest {grouped(rows.length)}{/if}</span
      >
      <span class="num text-zinc-400">{duration(sums.secs)} in combat</span>
      <span class="num text-zinc-400">{compact(sums.dmg)} damage</span>
      <span class="num text-zinc-400">{grouped(sums.kills)} kills</span>
      {#if loading}<span class="text-xs text-zinc-500">Loading…</span>{/if}
    </header>
    <DataTable
      data={rows}
      rowKey={(r) => r.log_id + ':' + r.id}
      sort={{ id: 'start', desc: true }}
      height={620}
      onRowClick={open}
      empty={loading ? 'Loading…' : 'No encounters match the filters'}
      columns={[
        { id: 'start', header: 'Start', value: (r) => r.start, text: (r) => dateTime(r.start), width: '9.5rem' },
        { id: 'enemy', header: 'Enemy', value: (r) => r.primary_enemy, cell: enemy },
        { id: 'duration', header: 'Duration', value: (r) => r.duration_s, text: (r) => duration(r.duration_s), numeric: true, width: '5.5rem' },
        { id: 'dps', header: 'Raid DPS', value: (r) => r.dps, numeric: true },
        { id: 'damage', header: 'Damage', value: (r) => r.damage_dealt, numeric: true },
        { id: 'healing', header: 'Healing', value: (r) => r.healing, numeric: true },
        { id: 'overheal', header: 'Overheal', value: (r) => r.overheal / Math.max(1, r.healing + r.overheal), numeric: true, cell: over, width: '5.5rem', title: 'Share of healing cast that overhealed' },
        { id: 'taken', header: 'Taken', value: (r) => r.damage_taken, numeric: true },
        { id: 'kills', header: 'Kills', value: (r) => r.kills, numeric: true, cell: kills, width: '3.5rem' },
        ...(multiChar ? [{ id: 'char', header: 'Character', value: (r: EncounterRow) => r.character, width: '8rem' } as Col<EncounterRow>] : []),
      ]}
    />
  </section>
</div>
