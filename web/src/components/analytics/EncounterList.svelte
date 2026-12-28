<script lang="ts">
  import { analytics, encounterTitle, maxNameLength, type CharacterSummary, type EncounterRow } from '../../lib/analytics'
  import { compare, compareHref } from '../../lib/compare.svelte'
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
  const picked = $derived(compare.picks.map((p) => rows.find((r) => r.log_id === p.log_id && r.id === p.id)))
  // Merging the ticked encounters into a new, named one.
  let merging = $state(false)
  let mergeName = $state('')
  let mergeError = $state('')
  let busy = $state(false)
  async function merge() {
    busy = true
    try {
      const m = await analytics.merge(compare.picks, mergeName)
      compare.clear()
      merging = false
      mergeName = ''
      mergeError = ''
      location.hash = href('analytics', 'encounter', m.log_id, m.id).slice(1)
    } catch (e) {
      mergeError = (e as Error).message
    } finally {
      busy = false
    }
  }
  const focus = (el: HTMLInputElement) => el.focus()
  const open = (r: EncounterRow) => (location.hash = href('analytics', 'encounter', r.log_id, r.id).slice(1))
</script>

{#snippet enemy(r: EncounterRow)}
  {#if r.is_copy && (r.sources?.length ?? 0) > 1}<span class="mr-1 rounded bg-zinc-800 px-1 text-[10px] uppercase text-zinc-400" title="Merged from {r.sources!.length} encounters">merged</span>{/if}
  {#if r.name}
    <span class="text-amber-200" title="Your name; enemy: {r.primary_enemy}">{r.name}</span>
    <span class="ml-1 text-xs text-zinc-500">{r.primary_enemy}{#if r.enemies > 1} +{r.enemies - 1}{/if}</span>
  {:else}
    <span class="text-zinc-100">{r.primary_enemy}</span>
    {#if r.enemies > 1}<span class="ml-1 text-xs text-zinc-500">+{r.enemies - 1}</span>{/if}
  {/if}
{/snippet}
{#snippet pick(r: EncounterRow)}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <span class="flex items-center justify-center" onclick={(e) => e.stopPropagation()}>
    <input
      type="checkbox"
      class="h-3.5 w-3.5 cursor-pointer accent-amber-500"
      checked={compare.has(r)}
      onchange={() => compare.toggle(r)}
      aria-label="Pick {encounterTitle(r)} to compare"
      title="Pick to compare"
    />
  </span>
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
      <span class="ml-auto flex items-center gap-2 text-xs">
        {#if compare.picks.length === 0}
          <span class="text-zinc-500">Tick encounters to compare or merge them</span>
        {:else}
          <span class="max-w-md truncate text-zinc-400">
            {compare.picks.length} ticked:
            {#each compare.picks as p, i (p.log_id + p.id)}{#if i > 0}<span class="text-zinc-500">, </span>{/if}<span class="text-zinc-200"
                >{picked[i] ? encounterTitle(picked[i]!) : `#${p.id}`}</span
              >{/each}
          </span>
          <button class="text-zinc-500 hover:text-zinc-300" onclick={() => compare.clear()}>Clear</button>
          {#if compare.picks.length <= 2}
            <a
              href={compareHref(compare.picks[0], compare.picks[1])}
              class="rounded-md px-3 py-1 font-medium {compare.picks.length === 2
                ? 'bg-amber-500 text-zinc-950 hover:bg-amber-400'
                : 'border border-zinc-500 bg-zinc-800 text-zinc-100 hover:border-amber-400 hover:text-amber-300'}">{compare.picks.length === 2 ? 'Compare' : 'Compare with…'}</a
            >
          {/if}
          {#if compare.picks.length >= 2}
            <button class="rounded-md border border-zinc-500 bg-zinc-800 px-3 py-1 font-medium text-zinc-100 hover:border-amber-400 hover:text-amber-300" onclick={() => (merging = !merging)}
              >Merge…</button
            >
          {/if}
        {/if}
      </span>
    </header>
    {#if merging && compare.picks.length >= 2}
      <form
        class="mb-3 flex flex-wrap items-center gap-2 rounded-lg border border-zinc-800 bg-zinc-950/60 p-3 text-sm"
        onsubmit={(ev) => {
          ev.preventDefault()
          merge()
        }}
      >
        <span class="text-zinc-300">Merge {compare.picks.length} encounters into one named</span>
        <input
          use:focus
          bind:value={mergeName}
          maxlength={maxNameLength}
          placeholder="e.g. Dummy: burn rotation"
          aria-label="Name of the merged encounter"
          class="w-72 rounded-md border border-zinc-700 bg-zinc-950 px-2 py-1 text-zinc-50 focus:border-amber-500 focus:outline-none"
        />
        <button type="submit" disabled={busy} class="rounded-md bg-amber-500 px-3 py-1 font-medium text-zinc-950 hover:bg-amber-400 disabled:opacity-50">Merge</button>
        <button type="button" class="px-2 py-1 text-zinc-400 hover:text-zinc-200" onclick={() => (merging = false)}>Cancel</button>
        <p class="basis-full text-xs text-zinc-500">
          The merged encounter is a new copy of their rows; the originals stay as they are. Reparsing the log deletes merges, renames and trims.
        </p>
        {#if mergeError}<p class="basis-full text-xs text-rose-300" role="alert">{mergeError}</p>{/if}
      </form>
    {/if}
    <DataTable
      data={rows}
      rowKey={(r) => r.log_id + ':' + r.id}
      sort={{ id: 'start', desc: true }}
      height={620}
      onRowClick={open}
      selected={(r) => compare.has(r)}
      empty={loading ? 'Loading…' : 'No encounters match the filters'}
      columns={[
        { id: 'pick', header: '', value: (r) => (compare.has(r) ? 1 : 0), cell: pick, width: '1.5rem', title: 'Pick two encounters to compare' },
        { id: 'start', header: 'Start', value: (r) => r.start, text: (r) => dateTime(r.start), width: '9.5rem' },
        { id: 'enemy', header: 'Encounter', value: (r) => encounterTitle(r), cell: enemy },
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
