<script lang="ts">
  import { clock } from '../../lib/format'
  import { href, router } from '../../lib/router.svelte'
  import { blankTrigger, charName, describe, find, rows, triggersApi, type Row } from '../../lib/triggers'
  import { triggers } from '../../lib/triggers.svelte'
  import Panel from '../Panel.svelte'
  import FolderPane from './FolderPane.svelte'
  import TriggerEditor from './TriggerEditor.svelte'

  triggers.refresh()
  $effect(() => {
    const id = setInterval(() => drag || triggers.refresh(), 2000)
    return () => clearInterval(id)
  })

  const lib = $derived(triggers.lib)
  const character = $derived(triggers.character)
  const list = $derived(lib ? rows(lib.root, lib.switches, character, triggers.open, triggers.filter) : [])

  // The address says what is open: #/triggers/<id> or #/triggers/new/<folder>.
  const isNew = $derived(router.params[0] === 'new')
  const chosen = $derived(router.params[0] ?? '')
  const found = $derived(lib && chosen && !isNew ? find(lib.root, chosen) : null)
  const newParent = $derived(isNew && lib && router.params[1] && find(lib.root, router.params[1])?.folder ? router.params[1] : '')
  const near = $derived(isNew ? newParent : found?.folder ? chosen : (found?.above.at(-1) ?? ''))

  function go(...parts: string[]) {
    if (!triggers.leave()) return
    triggers.start = null
    triggers.error = triggers.notice = ''
    notes = []
    location.hash = href('triggers', ...parts)
  }
  function onLink(e: MouseEvent) {
    const a = (e.target as Element).closest?.('a[href^="#"]')
    if (a && !triggers.leave()) e.preventDefault()
  }
  function beforeUnload(e: BeforeUnloadEvent) {
    if (triggers.dirty) e.preventDefault()
  }

  async function newFolder() {
    if (!triggers.leave()) return
    const r = await triggers.run(() => triggersApi.folder({ parent: near, name: 'New folder' }), 'Folder created')
    if (!r?.saved) return
    if (near) triggers.setOpen(near, true)
    location.hash = href('triggers', r.saved)
  }

  let picker = $state<HTMLInputElement>()
  let notes = $state<string[]>([])
  async function importFiles(files: Iterable<File>) {
    if (!triggers.leave()) return
    notes = []
    const done: string[] = []
    let last = ''
    for (const f of files) {
      const r = await triggers.run(() => triggersApi.importPack(f, ''))
      if (!r?.imported) {
        triggers.error = `${f.name}: ${triggers.error}`
        break
      }
      const i = r.imported
      done.push(`${f.name}: ${i.added} added, ${i.updated} updated`)
      notes = [...notes, ...(i.notes ?? [])]
      last = i.folder
    }
    if (!done.length) return
    triggers.notice = done.join('. ') + '. A new folder is off; switch it on for the characters that use it.'
    location.hash = href('triggers', last)
  }
  const hasStarter = $derived(!!lib && !!find(lib.root, 'starter'))
  async function addStarter() {
    if (!triggers.leave()) return
    const r = await triggers.run(() => triggersApi.addStarter(character),
      character ? `Starter set added and switched on for ${charName(character)}` : 'Starter set added. Switch it on for the characters that use it.')
    if (!r?.imported) return
    triggers.setOpen('starter', true)
    location.hash = href('triggers', 'starter')
  }
  async function exportPack(id: string) {
    triggers.error = triggers.notice = ''
    try {
      triggers.notice = 'Saved to ' + (await triggersApi.exportPack(id)).path
    } catch (e) {
      triggers.error = (e as Error).message
    }
  }

  const toggle = (r: Row, on: boolean) => triggers.run(() => triggersApi.toggle(character, r.id, on))
  function copyFrom(from: string) {
    if (from && confirm(`Give ${charName(character)} the same switches as ${charName(from)}?`)) triggers.run(() => triggersApi.copySwitches(from, character), 'Switches copied')
  }

  // Dragging with pointer events works the same in every web view.
  let drag = $state<{ row: Row; x: number; y: number; into: string | null } | null>(null)
  let tree = $state<HTMLElement>()
  let justDragged = false
  function grab(e: PointerEvent, row: Row) {
    if (e.button !== 0 || (e.target as Element).closest('input,[data-chevron]')) return
    const from = { x: e.clientX, y: e.clientY }
    let hover = ''
    let opener: ReturnType<typeof setTimeout> | undefined
    let scroller: ReturnType<typeof setInterval> | undefined
    let speed = 0
    const target = (x: number, y: number): string | null => {
      const el = document.elementFromPoint(x, y)?.closest('[data-row],[data-top]') as HTMLElement | null
      if (!el) return null
      if (el.dataset.top !== undefined) return ''
      const over = list.find((r) => r.id === el.dataset.row)
      if (!over) return null
      const into = over.folder ? over.id : over.parent
      // Not into itself or something inside it.
      const f = find(lib!.root, into)
      return row.folder && (into === row.id || f?.above.includes(row.id)) ? null : into
    }
    const move = (m: PointerEvent) => {
      if (!drag && Math.hypot(m.clientX - from.x, m.clientY - from.y) < 6) return
      const into = target(m.clientX, m.clientY)
      drag = { row, x: m.clientX, y: m.clientY, into }
      const over = into ?? ''
      if (over !== hover) {
        hover = over
        clearTimeout(opener)
        // A closed folder opens when the pointer rests on it.
        if (over && !triggers.open.has(over)) opener = setTimeout(() => triggers.setOpen(over, true), 700)
      }
      const box = tree!.getBoundingClientRect()
      speed = m.clientY < box.top + 30 ? -12 : m.clientY > box.bottom - 30 ? 12 : 0
      scroller ??= setInterval(() => speed && tree?.scrollBy(0, speed), 30)
    }
    const stop = (drop: boolean) => {
      removeEventListener('pointermove', move)
      removeEventListener('pointerup', up)
      removeEventListener('pointercancel', cancel)
      removeEventListener('keydown', key)
      clearTimeout(opener)
      clearInterval(scroller)
      const d = drag
      drag = null
      if (!d) return
      justDragged = true
      setTimeout(() => (justDragged = false))
      if (drop && d.into !== null && d.into !== row.parent) {
        const into = d.into
        if (into) triggers.setOpen(into, true)
        triggers.run(() => triggersApi.move([row.id], into), `“${row.name}” moved to ${into ? `“${find(lib!.root, into)?.folder?.name}”` : 'the top level'}`)
      }
    }
    const up = () => stop(true)
    const cancel = () => stop(false)
    const key = (k: KeyboardEvent) => k.key === 'Escape' && stop(false)
    addEventListener('pointermove', move)
    addEventListener('pointerup', up)
    addEventListener('pointercancel', cancel)
    addEventListener('keydown', key)
  }

  const marks = (r: Row) => {
    const t = r.trigger
    if (!t) return ''
    return [t.splash && 'text', t.sound && 'sound', t.speech && 'speech', t.timer && 'timer'].filter(Boolean).join(', ')
  }
  const problem = $derived(new Map((triggers.status?.problems ?? []).map((p) => [p.trigger, p.reason])))
  const recent = $derived([...(triggers.status?.recent ?? [])].filter((e) => !e.stopped).slice(-8).reverse())
  const button = 'rounded-md border border-zinc-700 px-2.5 py-1 text-xs text-zinc-200 hover:bg-zinc-800 disabled:opacity-40'
  const field = 'rounded-md border border-zinc-700 bg-zinc-950 px-2 py-1.5 text-sm text-zinc-200'
</script>

<svelte:window onbeforeunload={beforeUnload} onclickcapture={onLink} />

{#if lib}
  <div class="grid items-start gap-4 lg:grid-cols-[minmax(20rem,26rem)_1fr]">
    <div class="space-y-4 lg:sticky lg:top-16">
      <Panel title="Triggers">
        {#snippet aside()}
          <div class="flex gap-1.5">
            <button class={button} onclick={() => go('new', ...(near ? [near] : []))}>New trigger</button>
            <button class={button} onclick={newFolder}>New folder</button>
            <button class={button} onclick={() => picker?.click()} title="A .eqtriggers pack, or a GINA .gtp file">Import</button>
          </div>
        {/snippet}
        <input bind:this={picker} type="file" multiple accept=".eqtriggers,.gtp" class="hidden" data-import
          onchange={(e) => { const files = [...(e.currentTarget.files ?? [])]; e.currentTarget.value = ''; importFiles(files) }} />
        {#if lib.error}<p class="mb-3 rounded-md border border-rose-900 bg-rose-950/50 px-3 py-2 text-xs text-rose-200" role="alert">{lib.error}</p>{/if}
        <div class="flex items-end gap-2">
          <label class="min-w-0 flex-1 text-xs text-zinc-400"
            >Switches of
            <select class="{field} mt-1 w-full" aria-label="Character" value={character} disabled={!lib.characters?.length}
              onchange={(e) => (triggers.picked = e.currentTarget.value === lib.current ? '' : e.currentTarget.value)}>
              {#each lib.characters ?? [] as c (c)}<option value={c}>{charName(c)}{c === lib.current ? ', playing now' : ''}</option>{/each}
            </select></label
          >
          {#if (lib.characters?.length ?? 0) > 1}
            <select class="{field} w-32" aria-label="Copy switches from" value="" onchange={(e) => { const v = e.currentTarget.value; e.currentTarget.value = ''; copyFrom(v) }}>
              <option value="">Copy from…</option>
              {#each lib.characters!.filter((c) => c !== character) as c (c)}<option value={c}>{charName(c)}</option>{/each}
            </select>
          {/if}
        </div>
        {#if !character}
          <p class="mt-2 text-xs text-amber-300">Choose your log in <a class="underline" href="#/settings">Settings</a> first; its character gets the switches.</p>
        {/if}
        <input type="search" class="{field} mt-2 w-full" placeholder="Filter by name or text" aria-label="Filter" bind:value={triggers.filter} />

        <div bind:this={tree} class="mt-2 max-h-[52vh] min-h-24 overflow-auto rounded-md border border-zinc-800 text-sm select-none" data-tree>
          {#each list as r (r.id)}
            {@const open = triggers.filter.trim() !== '' || triggers.open.has(r.id)}
            <div data-row={r.id} role="presentation" onpointerdown={(e) => grab(e, r)}
              class="flex h-7 items-center gap-1.5 pr-2 {chosen === r.id ? 'bg-zinc-800' : 'hover:bg-zinc-800/50'} {drag?.into && drag.into === r.id ? 'ring-1 ring-amber-500 ring-inset' : ''} {drag?.row.id === r.id ? 'opacity-40' : ''}"
              style="padding-left:{0.25 + r.depth * 1.1}rem">
              {#if r.folder}
                <button class="w-4 shrink-0 text-zinc-500 hover:text-zinc-200" data-chevron aria-label="{open ? 'Close' : 'Open'} {r.name}" aria-expanded={open}
                  onclick={() => triggers.setOpen(r.id, !triggers.open.has(r.id))}>{open ? '▾' : '▸'}</button>
              {:else}<span class="w-4 shrink-0"></span>{/if}
              <input type="checkbox" class="shrink-0 accent-amber-500 {r.offBy ? 'opacity-40' : ''}" checked={r.on} disabled={!character}
                aria-label="{r.name} is on" title={r.offBy ? `Off because the folder “${r.offBy}” is off` : r.on ? 'On' : 'Off'}
                onchange={(e) => toggle(r, e.currentTarget.checked)} />
              <button class="min-w-0 flex-1 truncate py-1 text-left {r.on && !r.offBy ? (r.folder ? 'font-medium text-zinc-100' : 'text-zinc-200') : 'text-zinc-500'}"
                onclick={() => justDragged || go(r.id)} ondblclick={() => r.folder && triggers.setOpen(r.id, !triggers.open.has(r.id))}>{r.name}</button>
              {#if problem.has(r.id)}<span class="shrink-0 text-xs text-rose-300" title={problem.get(r.id)}>does not run</span>
              {:else if r.trigger}<span class="shrink-0 text-[11px] text-zinc-500">{marks(r)}</span>{/if}
            </div>
          {:else}
            <p class="p-4 text-sm text-zinc-500">
              {triggers.filter ? 'Nothing matches the filter.' : 'No triggers yet. Make one, import a pack or a GINA file, or start from a line you find on the Search tab.'}
            </p>
          {/each}
          {#if drag}
            <div data-top class="m-1 rounded border border-dashed px-2 py-1.5 text-xs {drag.into === '' ? 'border-amber-500 text-amber-200' : 'border-zinc-700 text-zinc-500'}">Drop here for the top level</div>
          {/if}
        </div>
        <div class="mt-2 flex items-center gap-3 text-xs text-zinc-500">
          <span>{triggers.status?.running ?? 0} running{lib.current ? ` for ${charName(lib.current)}` : ''}</span>
          <button class="ml-auto text-zinc-400 hover:text-zinc-200 disabled:opacity-40" disabled={!list.length && !triggers.filter} onclick={() => exportPack(chosen && !isNew ? chosen : '')}
            title="Saves a file to your Downloads folder, for others to import">{found?.trigger ? 'Export this trigger' : found?.folder ? 'Export this folder' : 'Export all'}</button>
        </div>
      </Panel>
      {#if recent.length}
        <Panel title="Fired last">
          <ul class="space-y-1 text-xs text-zinc-400">
            {#each recent as e, i (i)}
              <li class="truncate" title={describe(e)}><span class="num text-zinc-500">{new Date(e.at).toLocaleTimeString([], { hour12: false })}</span> <span class="text-zinc-200">{e.trigger_name}</span> {describe(e)}</li>
            {/each}
          </ul>
        </Panel>
      {/if}
    </div>

    <div class="min-w-0 space-y-4">
      {#if triggers.error}<p class="rounded-md border border-rose-900 bg-rose-950/50 px-3 py-2 text-sm text-rose-200" role="alert">{triggers.error}</p>{/if}
      {#if triggers.notice}<p class="text-sm break-words text-emerald-300" role="status">{triggers.notice}</p>{/if}
      {#if notes.length}
        <details class="rounded-md border border-amber-900 bg-amber-950/30 px-3 py-2 text-xs text-amber-200">
          <summary>{notes.length === 1 ? '1 thing was' : `${notes.length} things were`} not taken over</summary>
          <ul class="mt-2 max-h-48 list-disc overflow-auto pl-4">{#each notes as n, i (i)}<li>{n}</li>{/each}</ul>
        </details>
      {/if}
      {#if isNew}
        {#key triggers.start ?? newParent}
          <TriggerEditor trigger={triggers.start?.trigger ?? blankTrigger()} line={triggers.start?.line} parent={newParent} />
        {/key}
      {:else if found?.trigger}
        {#key chosen}
          <TriggerEditor trigger={found.trigger} parent={found.above.at(-1) ?? ''} />
        {/key}
      {:else if found?.folder}
        {#key chosen}
          <FolderPane folder={found.folder} parent={found.above.at(-1) ?? ''} />
        {/key}
      {:else}
        <div class="mx-auto max-w-md py-20 text-center">
          <h1 class="text-lg font-medium text-zinc-200">Alerts from your log</h1>
          <p class="mt-2 text-sm text-zinc-400">
            A trigger waits for a text in the log and answers with a timer or a text over the game, a sound or speech. All characters share the
            triggers; each has its own switches.
          </p>
          {#if !hasStarter}
            <button class="mt-5 rounded-md bg-amber-500 px-3 py-1.5 text-sm font-medium text-zinc-950 hover:bg-amber-400" onclick={addStarter}>Add the starter set</button>
            <p class="mt-2 text-xs text-zinc-500">Ready-made triggers for enrage, rampage, broken mesmerize, fading invisibility, tells and more, to use or to change.</p>
          {/if}
          <p class="mt-5 text-sm text-zinc-400">Where they appear, the volume and the voice are in <a class="text-amber-400 hover:underline" href="#/settings">Settings</a>.</p>
        </div>
      {/if}
    </div>
  </div>
  {#if drag}
    <div class="pointer-events-none fixed z-50 rounded-md border border-zinc-600 bg-zinc-900 px-2 py-1 text-xs text-zinc-100 shadow-lg" style="left:{drag.x + 12}px;top:{drag.y + 8}px">{drag.row.name}</div>
  {/if}
{/if}
