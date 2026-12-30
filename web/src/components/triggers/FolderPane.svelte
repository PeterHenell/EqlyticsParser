<script lang="ts">
  import { untrack } from 'svelte'
  import { href } from '../../lib/router.svelte'
  import { countTriggers, folderList, triggersApi, type Folder } from '../../lib/triggers'
  import { triggers } from '../../lib/triggers.svelte'
  import Panel from '../Panel.svelte'

  let { folder, parent }: { folder: Folder; parent: string } = $props()
  let name = $state(untrack(() => folder.name ?? ''))
  let comment = $state(untrack(() => folder.comment ?? ''))
  const count = $derived(countTriggers(folder))
  const changed = $derived(name.trim() !== folder.name || comment !== (folder.comment ?? ''))
  $effect(() => {
    triggers.dirty = false
  })

  // A folder cannot go into itself.
  const targets = $derived.by(() => {
    const own = new Set(folderList(folder).map((f) => f.id))
    return folderList(triggers.lib!.root).filter((f) => f.id === '' || (f.id !== folder.id && !own.has(f.id)))
  })
  const save = () => triggers.run(() => triggersApi.folder({ id: folder.id, name, comment }), 'Folder saved')
  async function remove() {
    const what = count ? ` with ${count === 1 ? 'its trigger' : `its ${count} triggers`}` : ''
    if (!confirm(`Delete the folder “${folder.name}”${what} for all characters?`)) return
    if (await triggers.run(() => triggersApi.remove(folder.id!), 'Folder deleted')) location.hash = href('triggers')
  }
  const field = 'mt-1 w-full rounded-md border border-zinc-700 bg-zinc-950 px-2 py-1.5 text-sm text-zinc-200'
</script>

<Panel title="Folder">
  <form class="space-y-3" onsubmit={(e) => { e.preventDefault(); save() }}>
    <div class="flex flex-wrap gap-2">
      <label class="min-w-48 flex-1 text-xs text-zinc-400">Name <input class={field} bind:value={name} required /></label>
      <label class="min-w-40 flex-1 text-xs text-zinc-400"
        >Inside
        <select class={field} value={parent} onchange={(e) => triggers.run(() => triggersApi.move([folder.id!], e.currentTarget.value), 'Folder moved')}>
          {#each targets as f (f.id)}<option value={f.id}>{f.path}</option>{/each}
        </select></label
      >
    </div>
    <label class="block text-xs text-zinc-400">Notes <textarea class={field} rows="2" bind:value={comment}></textarea></label>
    <p class="text-xs text-zinc-500">{count === 1 ? '1 trigger' : `${count} triggers`} inside. Its switch turns all of them off without changing their own switches.</p>
    <div class="flex flex-wrap gap-2">
      <button class="rounded-md bg-amber-500 px-4 py-1.5 text-sm font-medium text-zinc-950 hover:bg-amber-400 disabled:opacity-40" disabled={!changed || !name.trim()}>Save</button>
      <a href={href('triggers', 'new', folder.id!)} class="rounded-md border border-zinc-700 px-3 py-1.5 text-sm hover:bg-zinc-800">New trigger here</a>
      <button type="button" class="ml-auto rounded-md border border-rose-900 px-3 py-1.5 text-sm text-rose-200 hover:bg-rose-950" onclick={remove}>Delete folder</button>
    </div>
  </form>
</Panel>
