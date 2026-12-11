<script lang="ts" module>
  import type { Snippet } from 'svelte'

  export interface Col<T> {
    id: string
    header: string
    value: (row: T) => number | string
    /** Right-aligned, sorts descending first. */
    numeric?: boolean
    /** CSS grid track, default minmax(0,1fr) for text and 6.5rem for numbers. */
    width?: string
    /** Display text; default: compact number or the value. */
    text?: (row: T) => string
    cell?: Snippet<[T]>
    title?: string
  }
</script>

<script lang="ts" generics="T extends Record<string, any>">
  import { get } from 'svelte/store'
  import {
    createTable,
    createSortedRowModel,
    rowSortingFeature,
    sortFn_alphanumeric,
    sortFn_basic,
    sortFn_text,
    tableFeatures,
  } from '@tanstack/svelte-table'
  import { createVirtualizer } from '@tanstack/svelte-virtual'
  import { compact } from '../../lib/format'

  let {
    data,
    columns,
    sort,
    onRowClick,
    rowKey,
    height,
    rowHeight = 34,
    empty = 'No rows',
    selected,
  }: {
    data: T[]
    columns: Col<T>[]
    sort?: { id: string; desc: boolean }
    onRowClick?: (row: T) => void
    rowKey: (row: T) => string
    /** Fixed body height in px; set it for long lists (rows are virtualised). */
    height?: number
    rowHeight?: number
    empty?: string
    selected?: (row: T) => boolean
  } = $props()

  const features = tableFeatures({
    rowSortingFeature,
    sortedRowModel: createSortedRowModel(),
    sortFns: { alphanumeric: sortFn_alphanumeric, text: sortFn_text, basic: sortFn_basic },
  })

  // Columns are fixed for a table's lifetime.
  // svelte-ignore state_referenced_locally
  const defs = columns.map((c) => ({
    id: c.id,
    header: c.header,
    accessorFn: (r: T) => c.value(r),
    sortDescFirst: !!c.numeric,
    sortFn: c.numeric ? ('basic' as const) : ('text' as const),
  }))
  // svelte-ignore state_referenced_locally
  const byId = new Map(columns.map((c) => [c.id, c]))
  // svelte-ignore state_referenced_locally
  const template = columns.map((c) => c.width ?? (c.numeric ? '6.5rem' : 'minmax(0,1fr)')).join(' ')

  const table = createTable({
    features,
    columns: defs as never,
    get data() {
      return data
    },
    getRowId: (r: T) => rowKey(r),
    enableSortingRemoval: false,
    // svelte-ignore state_referenced_locally
    initialState: sort ? { sorting: [sort] } : {},
  })

  const rows = $derived(table.getRowModel().rows)

  let scrollEl = $state<HTMLDivElement>()
  const virtual = createVirtualizer<HTMLDivElement, HTMLDivElement>({
    count: 0,
    getScrollElement: () => scrollEl ?? null,
    estimateSize: () => rowHeight,
    overscan: 12,
  })
  $effect(() => {
    get(virtual).setOptions({
      count: rows.length,
      getScrollElement: () => scrollEl ?? null,
      estimateSize: () => rowHeight,
      overscan: 12,
      getItemKey: (i) => rows[i]?.id ?? i,
    })
    get(virtual).measure()
  })
</script>

{#snippet rowView(row: (typeof rows)[number], style: string)}
  {@const r = row.original as T}
  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <div
    class="grid items-center gap-x-3 border-t border-zinc-800/70 px-2 text-sm
      {onRowClick ? 'cursor-pointer hover:bg-zinc-800/60' : ''} {selected?.(r) ? 'bg-zinc-800' : ''}"
    style="grid-template-columns: {template}; height: {rowHeight}px; {style}"
    role={onRowClick ? 'button' : 'row'}
    tabindex={onRowClick ? 0 : undefined}
    onclick={() => onRowClick?.(r)}
    onkeydown={(e) => (e.key === 'Enter' ? onRowClick?.(r) : undefined)}
  >
    {#each columns as c (c.id)}
      <div class="truncate {c.numeric ? 'num text-right' : ''}">
        {#if c.cell}{@render c.cell(r)}{:else if c.text}{c.text(r)}{:else if c.numeric}{compact(Number(c.value(r)))}{:else}{c.value(r)}{/if}
      </div>
    {/each}
  </div>
{/snippet}

<div class="text-zinc-200" role="table">
  <div class="grid gap-x-3 px-2 pb-1.5 text-[11px] uppercase tracking-wide text-zinc-500" style="grid-template-columns: {template}" role="row">
    {#each table.getHeaderGroups()[0].headers as h (h.id)}
      {@const c = byId.get(h.column.id)!}
      {@const s = h.column.getIsSorted()}
      <button
        class="flex items-center gap-1 truncate hover:text-zinc-300 {c.numeric ? 'justify-end' : ''} {s ? 'text-zinc-300' : ''}"
        onclick={h.column.getToggleSortingHandler()}
        title={c.title}
        role="columnheader"
        aria-sort={s === 'asc' ? 'ascending' : s === 'desc' ? 'descending' : 'none'}
      >
        {c.header}<span class="w-2">{s === 'asc' ? '↑' : s === 'desc' ? '↓' : ''}</span>
      </button>
    {/each}
  </div>
  {#if rows.length === 0}
    <p class="border-t border-zinc-800/70 py-6 text-center text-sm text-zinc-500">{empty}</p>
  {:else if height}
    <div bind:this={scrollEl} class="overflow-auto" style:height="{Math.min(height, rows.length * rowHeight + 2)}px">
      <div class="relative w-full" style:height="{$virtual.getTotalSize()}px">
        {#each $virtual.getVirtualItems() as item (item.key)}
          {#if rows[item.index]}
            {@render rowView(rows[item.index], `position:absolute;top:0;left:0;right:0;transform:translateY(${item.start}px)`)}
          {/if}
        {/each}
      </div>
    </div>
  {:else}
    {#each rows as row (row.id)}
      {@render rowView(row, '')}
    {/each}
  {/if}
</div>
