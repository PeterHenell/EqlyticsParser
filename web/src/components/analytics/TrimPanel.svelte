<script lang="ts">
  import { analytics, encounterTitle, maxNameLength, type Activity, type EncounterRow } from '../../lib/analytics'
  import { compact, duration, pct } from '../../lib/format'
  import { href } from '../../lib/router.svelte'
  import { bars, kept, moveEnd, parseTime, suggestedRange, trimmedName, type Range } from '../../lib/trim'

  let { encounter, onclose }: { encounter: EncounterRow; onclose: () => void } = $props()

  let act = $state.raw<Activity | null>(null)
  let range = $state<Range>({ from: 0, to: 1 })
  // The panel is made anew for each encounter, so its first title is the one.
  // svelte-ignore state_referenced_locally
  let name = $state(trimmedName(encounterTitle(encounter), maxNameLength))
  let error = $state('')
  let busy = $state(false)

  $effect(() => {
    analytics
      .activity(encounter.log_id, encounter.id)
      .then((a) => {
        range = suggestedRange(a)
        act = a
      })
      .catch((e) => (error = (e as Error).message))
  })

  const suggested = $derived(act ? suggestedRange(act) : null)
  const sum = $derived(act ? kept(act, range) : null)
  const whole = $derived(!act || (range.from === 0 && range.to === act.span_s))
  const chart = $derived(act ? bars(act, 240) : null)
  const top = $derived(chart ? Math.max(1, ...chart.direct.map((v, i) => v + chart.dot[i])) : 1)
  const at = (s: number) => pct100(s / (act?.span_s ?? 1))
  const pct100 = (v: number) => `${v * 100}%`

  let track = $state<HTMLDivElement>()
  let dragging = $state<'from' | 'to' | null>(null)
  function secondAt(ev: PointerEvent): number {
    const box = track!.getBoundingClientRect()
    return ((ev.clientX - box.left) / box.width) * act!.span_s
  }
  function down(ev: PointerEvent) {
    if (ev.button !== 0) return
    ev.preventDefault()
    // Take the handle that was pressed, else the nearest one.
    const s = secondAt(ev)
    const handle = (ev.target as HTMLElement).closest<HTMLElement>('[data-end]')
    dragging = (handle?.dataset.end as 'from' | 'to') ?? (Math.abs(s - range.from) < Math.abs(s - range.to) ? 'from' : 'to')
    track!.setPointerCapture(ev.pointerId)
    track!.querySelector<HTMLElement>(`[data-end=${dragging}]`)?.focus()
    if (!handle) range = moveEnd(range, dragging, s, act!.span_s)
  }
  function move(ev: PointerEvent) {
    if (dragging) range = moveEnd(range, dragging, secondAt(ev), act!.span_s)
  }
  function key(ev: KeyboardEvent, end: 'from' | 'to') {
    const step = ev.shiftKey ? 10 : 1
    const to: Record<string, number> = {
      ArrowLeft: range[end] - step, ArrowDown: range[end] - step, ArrowRight: range[end] + step, ArrowUp: range[end] + step,
      PageDown: range[end] - 10, PageUp: range[end] + 10, Home: 0, End: act!.span_s,
    }
    if (!(ev.key in to)) return
    ev.preventDefault()
    range = moveEnd(range, end, to[ev.key], act!.span_s)
  }
  function typed(ev: Event & { currentTarget: HTMLInputElement }, end: 'from' | 'to') {
    const v = parseTime(ev.currentTarget.value)
    if (v !== null) range = moveEnd(range, end, v, act!.span_s)
    ev.currentTarget.value = duration(range[end])
  }

  async function save() {
    busy = true
    error = ''
    try {
      const r = await analytics.trim(encounter.log_id, encounter.id, range.from, range.to, name)
      location.hash = href('analytics', 'encounter', r.log_id, r.id).slice(1)
    } catch (e) {
      error = (e as Error).message
    } finally {
      busy = false
    }
  }

  const ends = [
    ['from', 'Start'],
    ['to', 'End'],
  ] as const
  const field = 'rounded-md border border-zinc-700 bg-zinc-950 px-2 py-1 text-zinc-50 focus:border-amber-500 focus:outline-none'
</script>

<section class="rounded-xl border border-amber-500/40 bg-zinc-900/60 p-4" aria-label="Trim encounter">
  <div class="flex flex-wrap items-baseline gap-x-4 gap-y-1">
    <h2 class="text-sm font-medium text-zinc-300">Trim encounter</h2>
    <span class="text-xs text-zinc-500">Drag the handles to the part to keep</span>
    <span class="ml-auto flex items-center gap-3 text-xs text-zinc-400">
      <span class="inline-flex items-center gap-1.5"><span class="h-2 w-2 rounded-sm bg-amber-500"></span>Hits</span>
      <span class="inline-flex items-center gap-1.5"><span class="h-2 w-2 rounded-sm bg-sky-500"></span>Damage over time</span>
    </span>
  </div>

  {#if act && chart && sum && suggested}
    <div class="mt-3 px-2">
      <!-- svelte-ignore a11y_no_static_element_interactions -->
      <div
        bind:this={track}
        class="relative h-32 cursor-ew-resize touch-none select-none border-b border-zinc-700"
        onpointerdown={down}
        onpointermove={move}
        onpointerup={() => (dragging = null)}
        onpointercancel={() => (dragging = null)}
      >
        <svg class="absolute inset-0 h-full w-full" viewBox="0 0 {act.span_s} {top}" preserveAspectRatio="none" aria-hidden="true">
          {#each chart.direct as v, i (i)}
            {@const w = Math.min(chart.step, act.span_s - i * chart.step) * 0.85}
            {#if v > 0}<rect x={i * chart.step} y={top - v} width={w} height={v} class="fill-amber-500" />{/if}
            {#if chart.dot[i] > 0}<rect x={i * chart.step} y={top - v - chart.dot[i]} width={w} height={chart.dot[i]} class="fill-sky-500" />{/if}
          {/each}
        </svg>
        <div class="absolute inset-y-0 left-0 bg-zinc-950/75" style:width={at(range.from)}></div>
        <div class="absolute inset-y-0 right-0 bg-zinc-950/75" style:width={at(act.span_s - range.to)}></div>
        {#each ends as [end, label] (end)}
          <div
            role="slider"
            tabindex="0"
            data-end={end}
            aria-label="{label} of the part to keep"
            aria-valuemin={0}
            aria-valuemax={act.span_s}
            aria-valuenow={range[end]}
            aria-valuetext={duration(range[end])}
            class="group absolute inset-y-0 -ml-2 flex w-4 justify-center outline-none"
            style:left={at(range[end])}
            onkeydown={(ev) => key(ev, end)}
          >
            <span class="h-full w-0.5 bg-zinc-100 group-focus:bg-amber-300"></span>
            <span class="absolute top-1/2 h-8 w-2.5 -translate-y-1/2 rounded-sm bg-zinc-100 ring-amber-400 group-focus:ring-2"></span>
          </div>
        {/each}
      </div>
      <div class="num mt-1 flex justify-between text-xs text-zinc-500"><span>0:00</span><span>{duration(act.span_s)}</span></div>
    </div>

    <div class="mt-3 flex flex-wrap items-end gap-x-8 gap-y-3">
      <div class="flex items-end gap-3 text-sm">
        {#each ends as [end, label] (end)}
          <label class="text-xs text-zinc-500"
            >{label}
            <input
              value={duration(range[end])}
              onchange={(ev) => typed(ev, end)}
              title="Minutes and seconds from the start of the encounter"
              class="num mt-0.5 block w-20 text-sm {field}"
            /></label
          >
        {/each}
        {#if suggested.to < act.span_s && range.to !== suggested.to}
          <button type="button" class="py-1.5 text-xs text-zinc-400 hover:text-zinc-200" onclick={() => (range = moveEnd(range, 'to', suggested!.to, act!.span_s))}>End at last attack</button>
        {/if}
        {#if !whole}
          <button type="button" class="py-1.5 text-xs text-zinc-400 hover:text-zinc-200" onclick={() => (range = { from: 0, to: act!.span_s })}>Select all</button>
        {/if}
      </div>
      <dl class="flex gap-8" aria-label="The part to keep">
        {#each [['Duration', duration(sum.duration), duration(encounter.duration_s)], ['Raid DPS', compact(sum.dps), compact(encounter.dps)], ['Damage', compact(sum.damage), pct(sum.damage, encounter.damage_dealt)]] as [k, v, was], i (k)}
          <div>
            <dt class="text-xs text-zinc-500">{k}</dt>
            <dd class="num text-lg text-zinc-100">{v} <span class="text-xs text-zinc-500">{i < 2 ? `was ${was}` : `${was} kept`}</span></dd>
          </div>
        {/each}
      </dl>
    </div>
    {#if range.to === suggested.to && range.to < act.span_s}
      <p class="mt-2 text-xs text-zinc-400">The end is at the last attack. After it, no one attacks for the remaining {duration(act.span_s - range.to)}.</p>
    {/if}

    <form
      class="mt-4 flex flex-wrap items-center gap-2 border-t border-zinc-800 pt-3 text-sm"
      onsubmit={(ev) => {
        ev.preventDefault()
        save()
      }}
    >
      <label class="flex min-w-0 items-center gap-2 text-zinc-300">Name <input bind:value={name} maxlength={maxNameLength} class="w-96 min-w-0 {field}" /></label>
      <button
        type="submit"
        disabled={busy || whole || !name.trim()}
        class="rounded-md bg-amber-500 px-3 py-1 font-medium text-zinc-950 hover:bg-amber-400 disabled:opacity-50">Save trimmed encounter</button
      >
      <button type="button" class="px-2 py-1 text-zinc-400 hover:text-zinc-200" onclick={onclose}>Cancel</button>
      <p class="basis-full text-xs text-zinc-500">Saves a new copy of the part you keep; this encounter stays as it is. Reparsing the log deletes trimmed copies.</p>
    </form>
  {:else if !error}
    <p class="py-8 text-center text-sm text-zinc-500">Loading…</p>
  {/if}
  {#if error}<p class="mt-2 text-xs text-rose-300" role="alert">{error}</p>{/if}
</section>
