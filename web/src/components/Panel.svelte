<script lang="ts">
  import type { Snippet } from 'svelte'
  let { title, aside, children, class: cls = '' }: { title: string; aside?: Snippet; children: Snippet; class?: string } =
    $props()
</script>

<section class="rounded-xl border border-zinc-800 bg-zinc-900/60 p-4 {cls}">
  <header class="mb-3 flex items-center gap-2">
    <h2 class="text-sm font-medium text-zinc-300">{title}</h2>
    {#if aside}<div class="ml-auto">{@render aside()}</div>{/if}
  </header>
  {@render children()}
</section>
