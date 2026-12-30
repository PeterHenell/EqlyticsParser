<script lang="ts">
  import { live } from '../lib/live.svelte'
  import { router, type Route } from '../lib/router.svelte'
  import { basename, compact, pct } from '../lib/format'
  import { api } from '../lib/api'
  import { desktop } from '../lib/desktop'
  import { updates } from '../lib/update.svelte'

  updates.start()
  const upd = $derived(updates.st)

  let quitState = $state<'' | 'stopping' | 'stopped'>('')
  let quitError = $state('')
  async function quit() {
    if (!confirm('Quit Eqlytics? Data read so far is saved. Start the app again to continue.')) return
    quitState = 'stopping'
    quitError = ''
    try {
      await api.quit()
      quitState = 'stopped'
    } catch (e) {
      quitState = ''
      quitError = e instanceof Error ? e.message : String(e)
    }
  }

  const st = $derived(live.snap?.status)
  const tabs: { id: Route; label: string }[] = [
    { id: 'live', label: 'Live' },
    { id: 'triggers', label: 'Triggers' },
    { id: 'analytics', label: 'Analytics' },
    { id: 'loot', label: 'Loot' },
    { id: 'search', label: 'Search' },
    { id: 'sql', label: 'SQL' },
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
          : { text: st.reparse ? 'Reparsing' : 'Catching up', cls: 'bg-amber-500/15 text-amber-300', dot: 'bg-amber-400 animate-pulse' }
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
      {#if upd?.available && upd.latest}
        {#if upd.can_install}
          <button
            type="button"
            onclick={() => updates.install()}
            disabled={updates.phase !== '' || upd.installing}
            class="rounded-md bg-sky-500/15 px-2.5 py-1 text-sky-300 hover:bg-sky-500/25 disabled:opacity-40"
            title={updates.error || `You run ${upd.current}. Click to download and install ${upd.latest}.`}
            >{updates.phase === 'installing' || upd.installing ? 'Updating…' : `Update to ${upd.latest}`}</button
          >
        {:else}
          <a
            href={upd.release_url}
            target="_blank"
            rel="noreferrer"
            class="rounded-md bg-sky-500/15 px-2.5 py-1 text-sky-300 hover:bg-sky-500/25"
            title={upd.reason || 'A newer version is out. Download it from the release page.'}
            >{upd.latest} available</a
          >
        {/if}
      {/if}
      <span class="inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 {pill.cls}" title={st?.error ?? ''}>
        <span class="w-1.5 h-1.5 rounded-full {pill.dot}"></span>{pill.text}
      </span>
      <button
        type="button"
        onclick={quit}
        disabled={!live.connected || quitState !== ''}
        class="rounded-md border border-zinc-700 px-2.5 py-1 text-zinc-300 hover:border-rose-500/60 hover:text-rose-300 disabled:opacity-40 disabled:hover:border-zinc-700 disabled:hover:text-zinc-300"
        title={quitError || (desktop ? 'Save and quit Eqlytics' : 'Stop the Eqlytics server and exit')}>{quitState === 'stopping' ? 'Quitting…' : 'Quit'}</button
      >
    </div>
  </div>
</header>

{#if updates.phase !== ''}
  <div class="fixed inset-0 z-50 flex items-center justify-center bg-zinc-950/95">
    <div class="max-w-md text-center">
      <img src="/favicon.svg" alt="" class="mx-auto mb-4 w-10 h-10 animate-pulse opacity-70" />
      <h1 class="text-lg font-semibold text-zinc-100">
        {updates.phase === 'installing' ? `Downloading Eqlytics ${upd?.latest ?? ''}…` : 'Restarting Eqlytics…'}
      </h1>
      <p class="mt-2 text-sm text-zinc-400">Your data is saved. {desktop ? 'Eqlytics opens again by itself with the new version.' : 'This page reloads by itself when the new version is running.'}</p>
    </div>
  </div>
{/if}

{#if quitState === 'stopped'}
  <div class="fixed inset-0 z-50 flex items-center justify-center bg-zinc-950">
    <div class="max-w-md text-center">
      <img src="/favicon.svg" alt="" class="mx-auto mb-4 w-10 h-10 opacity-70" />
      <h1 class="text-lg font-semibold text-zinc-100">Eqlytics has stopped</h1>
      <p class="mt-2 text-sm text-zinc-400">Your data is saved. You can close this {desktop ? 'window' : 'tab'}. Start Eqlytics again to pick up where you left off.</p>
    </div>
  </div>
{/if}
