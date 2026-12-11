<script lang="ts">
  import type { Row } from '../lib/types'
  import { compact, grouped, pct } from '../lib/format'

  let {
    rows,
    kind,
    rolling = false,
    colorOf = () => undefined,
    limit = 12,
  }: {
    rows: Row[]
    kind: 'damage' | 'healing' | 'taken'
    rolling?: boolean
    colorOf?: (actor: string) => string | undefined
    limit?: number
  } = $props()

  let expanded = $state(false)
  const shown = $derived(expanded ? rows : rows.slice(0, limit))
  const total = $derived(rows.reduce((s, r) => s + r.total, 0))
  const max = $derived(Math.max(1, ...rows.map((r) => r.total + (kind === 'healing' ? (r.overheal ?? 0) : 0))))
  const fill = $derived({ damage: 'bg-amber-500/80', healing: 'bg-emerald-500/80', taken: 'bg-rose-500/80' }[kind])
  const rateLabel = $derived(kind === 'healing' ? 'HPS' : kind === 'taken' ? 'DTPS' : 'DPS')
</script>

{#if rows.length === 0}
  <p class="py-6 text-center text-sm text-zinc-500">Nothing yet</p>
{:else}
  <div class="grid grid-cols-[minmax(0,1fr)_auto_auto] items-center gap-x-3 text-[11px] uppercase tracking-wide text-zinc-500 px-1 pb-1">
    <span>Name</span>
    <span class="text-right w-16">{kind === 'healing' ? 'Effective' : 'Total'}</span>
    <span class="text-right w-24">{rolling ? '10 s / ' : ''}{rateLabel}</span>
  </div>
  <ul class="space-y-0.5">
    {#each shown as r (r.actor)}
      {@const over = kind === 'healing' ? (r.overheal ?? 0) : 0}
      {@const sw = colorOf(r.actor)}
      <li
        class="group relative grid grid-cols-[minmax(0,1fr)_auto_auto] items-center gap-x-3 rounded px-1 py-1 hover:bg-zinc-800/60"
        title={`${r.actor}: ${grouped(r.total)}${over ? ` (+${grouped(over)} overheal, ${pct(over, r.total + over)} of healing cast)` : ''} · ${pct(r.total, total)} of total · ${r.rate.toFixed(1)} ${rateLabel}`}
      >
        <div class="absolute inset-y-1 left-1 right-1 -z-0 flex gap-0.5 pointer-events-none">
          <div class="h-full rounded-r-sm {fill}" style:width="{(r.total / max) * 100}%" style:opacity="0.22"></div>
          {#if over > 0}
            <div class="h-full rounded-r-sm bg-emerald-300" style:width="{(over / max) * 100}%" style:opacity="0.12"></div>
          {/if}
        </div>
        <span class="relative truncate text-sm flex items-center gap-1.5">
          {#if sw}<span class="w-2 h-2 rounded-full shrink-0" style:background={sw}></span>{/if}
          <span class={r.is_player ? 'text-zinc-100' : 'text-zinc-400 italic'}>{r.actor}</span>
          <span class="text-[11px] text-zinc-500 num">{pct(r.total, total)}</span>
        </span>
        <span class="relative num text-right text-sm w-16 text-zinc-200">{compact(r.total)}</span>
        <span class="relative num text-right text-sm w-24 whitespace-nowrap">
          {#if rolling}<span class="text-zinc-500">{compact(r.rolling ?? 0)} /</span>{/if}
          <span class="text-zinc-100">{compact(r.rate)}</span>
        </span>
      </li>
    {/each}
  </ul>
  {#if rows.length > limit}
    <button class="mt-1 w-full text-xs text-zinc-500 hover:text-zinc-300 py-1" onclick={() => (expanded = !expanded)}>
      {expanded ? 'Show fewer' : `Show all ${rows.length}`}
    </button>
  {/if}
{/if}
