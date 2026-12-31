<script lang="ts">
  import { untrack } from 'svelte'
  import { clock, grouped } from '../../lib/format'
  import { href } from '../../lib/router.svelte'
  import {
    clean, describe, folderList, formatDuration, lineBody, parseDuration, triggersApi,
    type LineResult, type LogResult, type Pattern, type Timer, type Trigger,
  } from '../../lib/triggers'
  import { triggers } from '../../lib/triggers.svelte'
  import Panel from '../Panel.svelte'
  import ActionsEditor from './ActionsEditor.svelte'
  import SpeechNotice from './SpeechNotice.svelte'

  // The page makes a new editor for each trigger, so the props do not change.
  let { trigger, parent, line: firstLine = '' }: { trigger: Trigger; parent: string; line?: string } = $props()

  let t = $state<Trigger>(untrack(() => structuredClone(trigger)))
  let folder = $state(untrack(() => parent))
  let line = $state(untrack(() => firstLine))
  let saved = $state(untrack(() => (trigger.id ? JSON.stringify(clean(trigger)) : '')))
  let busy = $state(false)
  let error = $state('')

  const now = $derived(JSON.stringify(clean($state.snapshot(t) as Trigger)))
  const dirty = $derived(now !== saved || (!!t.id && folder !== parent))
  $effect(() => {
    triggers.dirty = dirty && !(t.id === '' && !t.match && !t.name)
  })
  $effect(() => () => {
    triggers.dirty = false
  })

  // It was dragged to another folder in the tree.
  $effect(() => {
    folder = parent
  })

  let duration = $state(untrack(() => formatDuration(trigger.timer?.seconds)))
  let warnAt = $state(untrack(() => formatDuration(trigger.timer?.warn_at)))
  const badDuration = $derived(!!t.timer && t.timer.kind !== 'stopwatch' && !(parseDuration(duration) > 0))

  function setTimer(on: boolean) {
    if (!on) t.timer = undefined
    else {
      t.timer = { kind: 'countdown', seconds: 30, again: 'restart' }
      duration = '30'
      warnAt = ''
    }
  }
  function setWarn(text: string) {
    warnAt = text
    const s = parseDuration(text)
    t.timer!.warn_at = s > 0 ? s : undefined
    if (s > 0) t.timer!.warn ??= {}
  }

  // The line is tested while typing.
  let result = $state.raw<LineResult | null>(null)
  let lineError = $state('')
  $effect(() => {
    const body = JSON.parse(now) as Trigger
    const text = line
    const character = triggers.character
    if (!body.match) {
      result = null
      lineError = ''
      return
    }
    body.name ||= 'New trigger'
    let stale = false
    const id = setTimeout(async () => {
      try {
        const r = await triggersApi.line(body, text, character)
        if (stale) return
        result = r
        lineError = ''
      } catch (e) {
        if (stale) return
        result = null
        lineError = (e as Error).message
      }
    }, 200)
    return () => {
      stale = true
      clearTimeout(id)
    }
  })

  let found = $state.raw<LogResult | null>(null)
  let testing = $state(false)
  const current = () => ({ ...clean($state.snapshot(t) as Trigger), name: t.name.trim() || 'New trigger' })
  async function run(f: () => Promise<unknown>) {
    error = ''
    try {
      await f()
    } catch (e) {
      error = (e as Error).message
    }
  }
  const tryIt = () => run(() => triggersApi.preview(current(), line, triggers.character))
  async function testLog() {
    testing = true
    found = null
    await run(async () => (found = await triggersApi.test(current())))
    testing = false
  }

  async function save() {
    busy = true
    error = ''
    try {
      const body = clean($state.snapshot(t) as Trigger)
      let lib = await triggersApi.save(body, folder, triggers.character)
      const id = lib.saved!
      if (t.id && folder !== parent) lib = await triggersApi.move([id], folder)
      saved = now
      triggers.dirty = false
      triggers.lib = lib
      triggers.error = ''
      triggers.notice = `“${body.name}” saved`
      if (folder) triggers.setOpen(folder, true)
      triggers.start = null
      if (!t.id) location.hash = href('triggers', id)
    } catch (e) {
      error = (e as Error).message
    } finally {
      busy = false
    }
  }
  async function remove() {
    if (!confirm(`Delete the trigger “${t.name}” for all characters?`)) return
    if (await triggers.run(() => triggersApi.remove(t.id), `“${t.name}” deleted`)) {
      triggers.dirty = false
      location.hash = href('triggers')
    }
  }
  function copy() {
    if (!triggers.leave()) return
    triggers.start = { trigger: { ...clean($state.snapshot(t) as Trigger), id: '', name: `${t.name} copy` }, line }
    location.hash = href('triggers', 'new', ...(folder ? [folder] : []))
  }

  const example = $derived(t.plain ? 'has been mesmerized' : '^(?<mob>.+) has been mesmerized')
  const field = 'rounded-md border border-zinc-700 bg-zinc-950 px-2 py-1.5 text-sm text-zinc-200'
  const small = 'text-xs text-zinc-400'
  const button = 'rounded-md border border-zinc-700 px-3 py-1.5 text-sm hover:bg-zinc-800 disabled:opacity-40'
  const names = $derived(result?.captured.filter((c) => c.name !== 'c' && !/^\d/.test(c.name)) ?? [])
</script>

{#snippet pattern(p: Pattern, label: string, hint: string)}
  <div class="flex flex-wrap items-end gap-2">
    <label class="min-w-64 flex-1 {small}"
      >{label}
      <input class="{field} mt-1 w-full font-mono" spellcheck="false" placeholder={hint} bind:value={p.match} /></label
    >
    <label class={small}
      >is
      <select class="{field} mt-1 block" aria-label="{label}: kind of text" value={p.plain ? 'plain' : 'regexp'} onchange={(e) => (p.plain = e.currentTarget.value === 'plain' || undefined)}>
        <option value="plain">plain text</option>
        <option value="regexp">a regular expression</option>
      </select></label
    >
    <label class="flex items-center gap-1.5 pb-2 {small}">
      <input type="checkbox" class="accent-amber-500" checked={p.case_sensitive ?? false} onchange={(e) => (p.case_sensitive = e.currentTarget.checked || undefined)} />
      Match case</label
    >
  </div>
{/snippet}

<form class="space-y-4" onsubmit={(e) => { e.preventDefault(); save() }}>
  <Panel title={t.id ? 'Trigger' : 'New trigger'}>
    {#snippet aside()}
      <div class="flex items-center gap-2">
        {#if t.id}
          <button type="button" class="text-xs text-zinc-400 hover:text-zinc-200" onclick={copy}>Copy</button>
          <button type="button" class="text-xs text-zinc-400 hover:text-rose-300" onclick={remove}>Delete</button>
        {/if}
      </div>
    {/snippet}
    <div class="space-y-3">
      <div class="flex flex-wrap gap-2">
        <label class="min-w-48 flex-1 {small}">Name <input class="{field} mt-1 w-full" bind:value={t.name} required placeholder="e.g. Mez" /></label>
        <label class="min-w-40 flex-1 {small}"
          >Folder
          <select class="{field} mt-1 w-full" bind:value={folder}>
            {#each folderList(triggers.lib!.root) as f (f.id)}<option value={f.id}>{f.path}</option>{/each}
          </select></label
        >
      </div>
      {@render pattern(t, 'When a line of the log has', example)}
      <p class="text-xs text-zinc-500">
        <code>{'{C}'}</code> is your character's name.
        {#if !t.plain}
          <code>{'{S}'}</code> stands for any text and <code>{'{N}'}</code> for a number. Use what a part found in any text below:
          <code>{'(?<mob>.+)'}</code> becomes <code>{'${mob}'}</code>.
        {/if}
      </p>
    </div>
  </Panel>

  <Panel title="Then">
    <ActionsEditor bind:actions={t} label="On a match" />
    {#if [t, t.timer?.warn, t.timer?.end].some((a) => a?.speech?.text.trim())}<SpeechNotice />{/if}
  </Panel>

  <Panel title="Timer">
    {#snippet aside()}
      <label class="flex items-center gap-2 text-xs text-zinc-300">
        <input type="checkbox" class="accent-amber-500" checked={!!t.timer} onchange={(e) => setTimer(e.currentTarget.checked)} /> Start a timer</label
      >
    {/snippet}
    {#if t.timer}
      {@const tm = t.timer as Timer}
      <div class="space-y-4">
        <div class="flex flex-wrap items-end gap-2">
          <label class="min-w-40 flex-1 {small}">Name on the bar <input class="{field} mt-1 w-full" bind:value={tm.name} placeholder={t.name || "the trigger's name"} /></label>
          <label class={small}
            >Kind
            <select class="{field} mt-1 block" bind:value={tm.kind}>
              <option value="countdown">counts down</option>
              <option value="repeat">counts down, again and again</option>
              <option value="stopwatch">counts up</option>
            </select></label
          >
          {#if tm.kind !== 'stopwatch'}
            <label class={small}
              >Time
              <input class="{field} mt-1 block w-24 {badDuration ? 'border-rose-600' : ''}" placeholder="1:30" aria-invalid={badDuration} title="Seconds, or minutes:seconds"
                bind:value={() => duration, (v) => { duration = v; const s = parseDuration(v); if (s > 0) tm.seconds = s }} /></label
            >
          {/if}
          <label class={small}
            >Color
            <input type="color" class="mt-1 block h-[34px] w-12 rounded-md border border-zinc-700 bg-zinc-950 p-1" value={tm.color || '#3b82f6'}
              oninput={(e) => (tm.color = e.currentTarget.value)} /></label
          >
          <label class={small}
            >When it runs already
            <select class="{field} mt-1 block" bind:value={tm.again}>
              <option value="restart">start the one with this name again</option>
              <option value="restart_all">replace all of this trigger</option>
              <option value="ignore">leave it running</option>
              <option value="another">add another one</option>
            </select></label
          >
        </div>
        {#if tm.kind !== 'stopwatch'}
          <div class="rounded-md border border-zinc-800 p-3">
            <label class="flex items-center gap-2 text-sm text-zinc-300"
              >Warn when this is left: <input class="{field} w-24" placeholder="never" bind:value={() => warnAt, setWarn} /></label
            >
            {#if tm.warn_at && tm.warn}
              <div class="mt-3"><ActionsEditor bind:actions={tm.warn} label="Warning" /></div>
            {/if}
          </div>
          <div class="rounded-md border border-zinc-800 p-3">
            <label class="flex items-center gap-2 text-sm text-zinc-300">
              <input type="checkbox" class="accent-amber-500" checked={!!tm.end} onchange={(e) => (tm.end = e.currentTarget.checked ? {} : undefined)} /> Do something when it ends</label
            >
            {#if tm.end}<div class="mt-3"><ActionsEditor bind:actions={tm.end} label="At the end" /></div>{/if}
          </div>
        {/if}
        <div class="rounded-md border border-zinc-800 p-3">
          <p class="text-sm text-zinc-300">Stop the timer early</p>
          {#each tm.end_early ?? [] as p, i (p)}
            <div class="mt-2 flex items-end gap-2">
              <div class="min-w-0 flex-1">{@render pattern(p, 'when a line has', '^${mob} is no longer mesmerized')}</div>
              <button type="button" class="pb-2 text-xs text-zinc-400 hover:text-rose-300" onclick={() => tm.end_early!.splice(i, 1)}>Remove</button>
            </div>
          {/each}
          <button type="button" class="mt-2 text-xs text-amber-400 hover:underline" onclick={() => (tm.end_early = [...(tm.end_early ?? []), { match: '' }])}>Add a line that stops it</button>
          {#if tm.end_early?.length}
            <p class="mt-2 text-xs text-zinc-500">
              Capture the same name as above, such as <code>{'(?<mob>.+)'}</code>, to stop only the timer of that one.
            </p>
          {/if}
        </div>
      </div>
    {:else}
      <p class="text-xs text-zinc-500">A bar that counts down over the game, for a mez, a respawn or a cooldown.</p>
    {/if}
  </Panel>

  <Panel title="Try it">
    <label class="block {small}"
      >A line from the log
      <input class="{field} mt-1 w-full" bind:value={() => line, (v) => (line = lineBody(v))} placeholder="Paste a line, or test on your log and click a line it finds" /></label
    >
    {#if lineError}
      <p class="mt-2 text-xs text-rose-300" role="alert">{lineError}</p>
    {:else if line && result}
      {#if result.matches}
        <p class="mt-2 text-xs text-emerald-300" role="status">
          The line matches.
          {#each names as c (c.name)}<span class="ml-2 text-zinc-400"><code class="text-zinc-200">{'${' + c.name + '}'}</code> is “{c.text}”</span>{/each}
        </p>
        {#if result.events?.length}
          <p class="mt-1 text-xs text-zinc-400">It {result.events.map(describe).join(', ')}.</p>
        {/if}
      {:else}
        <p class="mt-2 text-xs text-amber-300" role="status">The line does not match.</p>
      {/if}
    {/if}
    <div class="mt-3 flex flex-wrap items-center gap-2">
      <button type="button" class={button} disabled={!t.match || !!lineError} onclick={tryIt}>Show and play it</button>
      <button type="button" class={button} disabled={!t.match || !!lineError || testing} onclick={testLog}>{testing ? 'Reading the log…' : 'Test on my log'}</button>
      {#if found}
        <span class="text-xs text-zinc-400" role="status"
          >{found.total === 0 ? 'No line matches' : `${grouped(found.total)} ${found.total === 1 ? 'line matches' : 'lines match'}`} of {grouped(found.lines)}{found.files > 1 ? `, archives included` : ''}{found.total > found.hits.length ? `; the newest ${found.hits.length} are shown` : ''}.
          {#each found.problems ?? [] as p, i (i)}<span class="text-rose-300">{p.reason}</span>{/each}</span
        >
      {/if}
    </div>
    {#if found?.hits.length}
      <ul class="mt-3 max-h-64 overflow-auto rounded-md border border-zinc-800" data-hits>
        {#each found.hits as h, i (i)}
          <li>
            <button type="button" class="flex w-full gap-3 px-3 py-1 text-left text-xs hover:bg-zinc-800" onclick={() => (line = h.line)} title={h.events.map(describe).join(', ')}>
              <span class="num shrink-0 text-zinc-500">{h.at.slice(0, 10)} {clock(h.at)}</span>
              <span class="min-w-0 break-words text-zinc-300">{h.line}</span>
            </button>
          </li>
        {/each}
      </ul>
    {/if}
  </Panel>

  <Panel title="Notes">
    <textarea class="{field} w-full" rows="2" aria-label="Notes" bind:value={t.comment}></textarea>
  </Panel>

  <div class="sticky bottom-0 -mx-1 flex items-center gap-3 border-t border-zinc-800 bg-zinc-950/95 px-1 py-3">
    <button class="rounded-md bg-amber-500 px-4 py-1.5 text-sm font-medium text-zinc-950 hover:bg-amber-400 disabled:opacity-40" disabled={busy || !dirty || badDuration}
      >{t.id ? 'Save' : 'Create trigger'}</button
    >
    {#if error}<p class="text-sm text-rose-300" role="alert">{error}</p>
    {:else if badDuration}<p class="text-xs text-rose-300">Give the timer a time, such as 90 or 1:30.</p>
    {:else if dirty && t.id}<p class="text-xs text-zinc-500">Not saved yet</p>{/if}
  </div>
</form>
