<script lang="ts">
  import { api } from '../lib/api'
  import { bytes } from '../lib/format'
  import { dragArea } from '../lib/overlayarea'
  import type { AlertStatus, OverlayArea } from '../lib/types'
  import Panel from './Panel.svelte'

  let st = $state<AlertStatus | null>(null)
  let error = $state('')
  let dragging = false
  let saving = 0
  let builtin = $state('chime')

  const set = $derived(st?.settings)
  const load = async () => {
    if (dragging || saving) return
    try {
      const next = await api.overlays()
      if (!dragging && !saving) st = next
    } catch {
      /* the header shows that Eqlytics is gone */
    }
  }
  load()
  // Mute can change in the tray, monitors when one is plugged in, and the
  // voice download goes on by itself.
  $effect(() => {
    const id = setInterval(load, 2000)
    return () => clearInterval(id)
  })

  async function run(f: () => Promise<AlertStatus>) {
    saving++
    error = ''
    try {
      const next = await f()
      if (saving === 1) st = next
    } catch (e) {
      error = (e as Error).message
    } finally {
      saving--
    }
  }
  const save = () => run(() => api.saveOverlays($state.snapshot(st!.settings)))

  const areas = [
    { key: 'timers', name: 'Timers', look: 'border-sky-400 bg-sky-500/25 text-sky-100' },
    { key: 'splash', name: 'Splash texts', look: 'border-amber-400 bg-amber-500/25 text-amber-100' },
  ] as const

  // Areas on a monitor that is not connected show up on the main one.
  const monitorOf = (a: OverlayArea) =>
    st?.monitors.find((m) => m.name === a.monitor) ?? st?.monitors.find((m) => m.primary)

  function drag(e: PointerEvent, key: 'timers' | 'splash', resize: boolean) {
    const box = (e.currentTarget as HTMLElement).closest('[data-monitor]')!.getBoundingClientRect()
    const from = { x: e.clientX, y: e.clientY }
    const start = { ...st!.settings[key] }
    e.preventDefault()
    e.stopPropagation()
    dragging = true
    const move = (m: PointerEvent) =>
      Object.assign(st!.settings[key], dragArea(start, (m.clientX - from.x) / box.width, (m.clientY - from.y) / box.height, resize))
    const up = () => {
      removeEventListener('pointermove', move)
      removeEventListener('pointerup', up)
      removeEventListener('pointercancel', up)
      dragging = false
      save()
    }
    addEventListener('pointermove', move)
    addEventListener('pointerup', up)
    addEventListener('pointercancel', up)
  }

  const arrows: Record<string, [number, number]> = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] }
  function nudge(e: KeyboardEvent, key: 'timers' | 'splash') {
    const by = arrows[e.key]
    if (!by) return
    e.preventDefault()
    Object.assign(st!.settings[key], dragArea(st!.settings[key], by[0] / 100, by[1] / 100, e.shiftKey))
    save()
  }
  const monitorName = (m: { name: string; w: number; h: number; primary: boolean }) =>
    `${m.name}, ${m.w}×${m.h}${m.primary ? ' (main)' : ''}`
  const button = 'rounded-md border border-zinc-700 px-3 py-1.5 text-sm hover:bg-zinc-800 disabled:opacity-40'
</script>

{#if st && set}
  <Panel title="Trigger overlays">
    <label class="flex items-center gap-2 text-sm text-zinc-300">
      <input type="checkbox" class="accent-amber-500" bind:checked={st.settings.show} onchange={save} />
      Show timers and splash texts over the game
    </label>
    {#if error || st.error || st.overlay_error}<p class="mt-2 text-xs text-rose-300" role="alert">{error || st.error || st.overlay_error}</p>{/if}
    {#if st.monitors.length > 0}
      <p class="mt-3 text-xs text-zinc-500">
        Drag an area to move it, and its corner to change the size. With the keyboard: arrow keys, with Shift for the size.
      </p>
      <div class="mt-2 flex flex-wrap gap-3">
        {#each st.monitors as m (m.name)}
          <div class="w-full max-w-sm">
            <div data-monitor class="relative overflow-hidden rounded-md border border-zinc-700 bg-zinc-950" style="aspect-ratio: {m.w} / {m.h}">
              {#each areas as a (a.key)}
                {@const r = st.settings[a.key]}
                {#if monitorOf(r)?.name === m.name}
                  <div role="button" tabindex="0" aria-label="{a.name}: move with the arrow keys" data-area={a.key}
                    class="absolute cursor-move touch-none overflow-hidden rounded border text-[10px] select-none {a.look}"
                    style="left:{r.x * 100}%;top:{r.y * 100}%;width:{r.w * 100}%;height:{r.h * 100}%"
                    onpointerdown={(e) => drag(e, a.key, false)} onkeydown={(e) => nudge(e, a.key)}>
                    <span class="px-1">{a.name}</span>
                    <span class="absolute right-0 bottom-0 h-3 w-3 cursor-nwse-resize touch-none bg-current opacity-60"
                      role="presentation" data-resize onpointerdown={(e) => drag(e, a.key, true)}></span>
                  </div>
                {/if}
              {/each}
            </div>
            {#if st.monitors.length > 1}<p class="mt-1 text-xs text-zinc-500">{monitorName(m)}</p>{/if}
          </div>
        {/each}
      </div>
      <div class="mt-3 grid gap-3 sm:grid-cols-2">
        {#each areas as a (a.key)}
          <div class="flex flex-wrap items-end gap-3">
            {#if st.monitors.length > 1}
              <label class="block text-xs text-zinc-400"
                >{a.name} on
                <select value={monitorOf(st.settings[a.key])?.name} aria-label="{a.name}: monitor"
                  onchange={(e) => { st!.settings[a.key].monitor = e.currentTarget.value; save() }}
                  class="mt-1 block rounded-md border border-zinc-700 bg-zinc-950 px-2 py-1.5 text-sm text-zinc-200">
                  {#each st.monitors as m (m.name)}<option value={m.name}>{monitorName(m)}</option>{/each}
                </select></label
              >
            {/if}
            <label class="block text-xs text-zinc-400"
              >{a.name}: size of the text, <span class="num">{Math.round(st.settings[a.key].scale * 100)}%</span>
              <input type="range" min="0.5" max="3" step="0.1" bind:value={st.settings[a.key].scale} onchange={save} class="mt-2 block w-40 accent-amber-500" /></label
            >
          </div>
        {/each}
      </div>
      <button class="mt-3 {button}" disabled={!st.settings.show} onclick={() => run(() => api.testOverlay({ what: 'overlays' }))}>Show examples</button>
    {/if}
  </Panel>

  <Panel title="Trigger sound and speech">
    <div class="flex flex-wrap items-center gap-4 text-sm text-zinc-300">
      <label class="flex items-center gap-2">
        Volume
        <input type="range" min="0" max="100" step="5" bind:value={st.settings.volume} onchange={save} class="w-40 accent-amber-500" />
        <span class="num w-10 text-zinc-400">{set.volume}%</span>
      </label>
      <label class="flex items-center gap-2">
        <input type="checkbox" class="accent-amber-500" bind:checked={st.settings.mute} onchange={save} /> Mute
      </label>
    </div>
    <div class="mt-3 flex flex-wrap items-center gap-2">
      <select bind:value={builtin} aria-label="Built-in sound" class="rounded-md border border-zinc-700 bg-zinc-950 px-2 py-1.5 text-sm text-zinc-200">
        {#each st.sounds as s (s)}<option value={s}>{s}</option>{/each}
      </select>
      <button class={button} disabled={set.mute} onclick={() => run(() => api.testOverlay({ what: 'sound', name: builtin }))}>Play</button>
      <button class={button} disabled={set.mute || !st.speech.engine}
        onclick={() => run(() => api.testOverlay({ what: 'speech', text: 'Enrage in ten seconds' }))}>Speak a test</button>
      {#if st.speech.voices.length > 1}
        <select bind:value={st.settings.voice} onchange={save} aria-label="Voice"
          class="rounded-md border border-zinc-700 bg-zinc-950 px-2 py-1.5 text-sm text-zinc-200">
          <option value="">Voice picked in Windows</option>
          {#each st.speech.voices as v (v)}<option value={v}>{v}</option>{/each}
        </select>
      {/if}
    </div>
    {#if st.sound_error}<p class="mt-2 text-xs text-rose-300">Sound: {st.sound_error}</p>{/if}
    {#if st.speech_error}<p class="mt-2 text-xs text-rose-300">Speech: {st.speech_error}</p>{/if}
    {#if st.speech.download}
      {@const d = st.speech.download}
      <div class="mt-3 rounded-md border border-zinc-800 p-3 text-sm text-zinc-400">
        <p>
          {st.speech.engine === 'desktop' ? "Triggers speak with your desktop's voice." : 'No voice is installed, so triggers cannot speak.'}
          Eqlytics can download a natural English voice ({bytes(d.bytes)}: the program Piper and its voice, from GitHub). It runs on this
          computer only.
        </p>
        {#if d.state === 'running'}
          <p class="num mt-2 text-zinc-300" role="status">
            {d.done < d.bytes ? `Downloading… ${Math.floor((d.done / d.bytes) * 100)}%` : 'Unpacking…'}
          </p>
        {:else}
          {#if d.error}<p class="mt-2 text-xs text-rose-300">{d.error}</p>{/if}
          <button class="mt-2 {button}" onclick={() => run(api.downloadVoice)}>{d.state === 'failed' ? 'Try again' : 'Download the voice'}</button>
        {/if}
      </div>
    {:else if st.speech.engine === 'piper'}
      <p class="mt-2 text-xs text-zinc-500">Triggers speak with the downloaded Piper voice.</p>
    {:else if !st.speech.engine}
      <p class="mt-2 text-xs text-amber-300">No voice is installed, so triggers cannot speak.</p>
    {/if}
  </Panel>
{/if}
