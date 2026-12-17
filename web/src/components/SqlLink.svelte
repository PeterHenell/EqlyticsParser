<script lang="ts">
  import type { Snippet } from 'svelte'
  import { sqlHref } from '../lib/sql.svelte'

  // A section title that opens the section's query in the SQL tab. Without
  // a query (an older server) it is plain text.
  let { sql, children }: { sql?: string; children: Snippet } = $props()
</script>

{#if sql}
  <a
    href={sqlHref(sql)}
    class="group/sql inline-flex items-baseline gap-1.5 hover:text-amber-300"
    title="Open this section's query in the SQL tab"
    >{@render children()}<span
      class="rounded border border-zinc-700 px-1 font-mono text-[10px] leading-4 text-zinc-500 group-hover/sql:border-amber-500/60 group-hover/sql:text-amber-300"
      >SQL</span
    ></a
  >
{:else}
  {@render children()}
{/if}
