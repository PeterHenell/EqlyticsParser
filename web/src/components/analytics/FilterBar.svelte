<script lang="ts">
  import type { CharacterSummary } from '../../lib/analytics'
  import { filter } from '../../lib/filter.svelte'

  let {
    characters,
    showEnemy = true,
    showDuration = true,
  }: { characters: CharacterSummary[]; showEnemy?: boolean; showDuration?: boolean } = $props()

  const key = (c: { character: string; server: string }) => (c.character ? `${c.character}|${c.server}` : '')
  let enemy = $state(filter.value.enemy)
  let timer: ReturnType<typeof setTimeout>
  function typed() {
    clearTimeout(timer)
    timer = setTimeout(() => (filter.value.enemy = enemy.trim()), 250)
  }
  function pickChar(v: string) {
    const [character = '', server = ''] = v.split('|')
    filter.value.character = character
    filter.value.server = server
  }
  function lastDays(n: number) {
    const last = characters.reduce((m, c) => (c.last > m ? c.last : m), '')
    if (!last) return
    const to = new Date(last)
    const from = new Date(to.getTime() - (n - 1) * 86400_000)
    filter.value.from = from.toISOString().slice(0, 10)
    filter.value.to = to.toISOString().slice(0, 10)
  }
  const active = $derived(
    !!(
      filter.value.character ||
      filter.value.from ||
      filter.value.to ||
      (showEnemy && filter.value.enemy) ||
      (showDuration && filter.value.min_duration)
    ),
  )
  const input = 'rounded-md border border-zinc-700 bg-zinc-950 px-2.5 py-1.5 text-sm text-zinc-200'
</script>

<div class="flex flex-wrap items-end gap-3" role="search">
  {#if characters.length > 1}
    <label class="text-xs text-zinc-400"
      >Character
      <select class="mt-1 block {input}" value={key(filter.value)} onchange={(e) => pickChar(e.currentTarget.value)}>
        <option value="">All</option>
        {#each characters as c (key(c))}<option value={key(c)}>{c.character} · {c.server}</option>{/each}
      </select>
    </label>
  {/if}
  <label class="text-xs text-zinc-400">From <input type="date" class="mt-1 block {input}" bind:value={filter.value.from} /></label>
  <label class="text-xs text-zinc-400">To <input type="date" class="mt-1 block {input}" bind:value={filter.value.to} /></label>
  <div class="flex gap-1 pb-0.5">
    {#each [[1, 'Last day'], [7, '7 days'], [30, '30 days']] as [n, label] (n)}
      <button class="rounded-md px-2 py-1.5 text-xs text-zinc-400 hover:bg-zinc-800 hover:text-zinc-200" onclick={() => lastDays(n as number)}
        >{label}</button
      >
    {/each}
  </div>
  {#if showEnemy}
    <label class="text-xs text-zinc-400"
      >Enemy
      <input class="mt-1 block w-48 {input}" placeholder="any" bind:value={enemy} oninput={typed} />
    </label>
  {/if}
  {#if showDuration}
    <label class="text-xs text-zinc-400"
      >Longer than
      <select class="mt-1 block {input}" bind:value={filter.value.min_duration}>
        {#each [[0, 'any'], [10, '10 s'], [30, '30 s'], [60, '1 min'], [180, '3 min'], [600, '10 min']] as [v, l] (v)}
          <option value={v}>{l}</option>
        {/each}
      </select>
    </label>
  {/if}
  {#if active}
    <button
      class="pb-2 text-xs text-zinc-500 hover:text-zinc-300"
      onclick={() => {
        filter.reset()
        enemy = ''
      }}>Clear filters</button
    >
  {/if}
</div>
