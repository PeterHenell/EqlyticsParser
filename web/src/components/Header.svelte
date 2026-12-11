<script lang="ts">
  import { live } from '../lib/live.svelte'
  import { router, type Route } from '../lib/router.svelte'
  import { basename, compact, pct } from '../lib/format'

  const st = $derived(live.snap?.status)
  const tabs: { id: Route; label: string }[] = [
    { id: 'live', label: 'Live' },
    { id: 'analytics', label: 'Analytics' },
    { id: 'settings', label: 'Settings' },
  ]
  const pill = $derived.by(() => {
    if (!live.connected) return { text: 'Server offline', cls: 'bg-zinc-700 text-zinc-300', dot: 'bg-zinc-400' }
    switch (st?.state) {
      case 'tailing':
        if (st.replay)
          return {
            text: st.replay.done ? 'Replay finished' : `Replay ×${st.replay.speed}`,
            cls: 'bg-violet-500/15 text-violet-300',
            dot: st.replay.done ? 'bg-violet-300' : 'bg-violet-400 animate-pulse',
          }
        return st.caught_up
          ? { text: 'Live', cls: 'bg-emerald-500/15 text-emerald-300', dot: 'bg-emerald-400 animate-pulse' }
          : { text: 'Catching up', cls: 'bg-amber-500/15 text-amber-300', dot: 'bg-amber-400 animate-pulse' }
      case 'starting':
        return { text: 'Starting', cls: 'bg-amber-500/15 text-amber-300', dot: 'bg-amber-400' }
      case 'error':
        return { text: 'Error', cls: 'bg-rose-500/15 text-rose-300', dot: 'bg-rose-400' }
      default:
        return { text: 'Idle', cls: 'bg-zinc-700/60 text-zinc-300', dot: 'bg-zinc-400' }
    }
  })
</script>

<header class="sticky top-0 z-10 border-b border-zinc-800 bg-zinc-950/85 backdrop-blur">
  <div class="mx-auto flex max-w-[1600px] items-center gap-6 px-5 h-12">
    <a href="#/live" class="flex items-center gap-2 font-semibold tracking-tight text-zinc-100">
      <img src="/favicon.svg" alt="" class="w-5 h-5" />Eqlytics
    </a>
    <nav class="flex gap-1 text-sm">
      {#each tabs as t (t.id)}
        <a
          href="#/{t.id}"
          class="rounded-md px-3 py-1.5 {router.route === t.id ? 'bg-zinc-800 text-zinc-100' : 'text-zinc-400 hover:text-zinc-200'}"
          aria-current={router.route === t.id ? 'page' : undefined}>{t.label}</a
        >
      {/each}
    </nav>
    <div class="ml-auto flex items-center gap-4 text-xs text-zinc-400">
      {#if st?.character}
        <span title={st.replay ? st.replay.source : st.log_path}
          ><span class="text-zinc-200">{st.character}</span>{st.server ? ` · ${st.server}` : ''}</span
        >
      {:else if st?.log_path}
        <span>{basename(st.log_path)}</span>
      {/if}
      {#if st && st.state === 'tailing'}
        <span class="num" title="Lines read per second">{compact(st.lines_per_sec)} lines/s</span>
        {#if live.snap && live.snap.lines > 0}
          <span class="num" title="Lines the parser does not recognise">{pct(live.snap.unknown, live.snap.lines)} unparsed</span>
        {/if}
      {/if}
      <span class="inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 {pill.cls}" title={st?.error ?? ''}>
        <span class="w-1.5 h-1.5 rounded-full {pill.dot}"></span>{pill.text}
      </span>
    </div>
  </div>
</header>
