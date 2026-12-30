<script lang="ts">
  import { triggersApi, type Actions } from '../../lib/triggers'
  import { triggers } from '../../lib/triggers.svelte'

  let { actions = $bindable(), label }: { actions: Actions; label: string } = $props()

  const defaultColor = '#ffcc33'
  let picker = $state<HTMLInputElement>()

  const sound = $derived(actions.sound?.file ? 'file:' + actions.sound.file : (actions.sound?.name ?? ''))
  function pickSound(value: string) {
    if (value === 'add') return picker?.click()
    const volume = actions.sound?.volume
    if (!value) actions.sound = undefined
    else actions.sound = value.startsWith('file:') ? { file: value.slice(5), volume } : { name: value, volume }
  }
  async function addSound(e: Event & { currentTarget: HTMLInputElement }) {
    const file = e.currentTarget.files?.[0]
    e.currentTarget.value = ''
    if (!file) return
    const lib = await triggers.run(() => triggersApi.addSound(file), `${file.name} added to your sounds`)
    if (lib?.saved) actions.sound = { file: lib.saved, volume: actions.sound?.volume }
  }
  const field = 'rounded-md border border-zinc-700 bg-zinc-950 px-2 py-1.5 text-sm text-zinc-200'
  const small = 'text-xs text-zinc-400'
</script>

<div class="space-y-2">
  <div class="flex flex-wrap items-end gap-2">
    <label class="min-w-48 flex-1 {small}"
      >Show this text
      <input class="{field} mt-1 w-full" aria-label="{label}: text to show" placeholder="nothing" value={actions.splash?.text ?? ''}
        oninput={(e) => {
          const text = e.currentTarget.value
          if (actions.splash) actions.splash.text = text
          else actions.splash = { text }
        }} /></label
    >
    {#if actions.splash?.text}
      <label class={small}
        >Color
        <input type="color" class="mt-1 block h-[34px] w-12 rounded-md border border-zinc-700 bg-zinc-950 p-1" value={actions.splash.color || defaultColor}
          oninput={(e) => (actions.splash!.color = e.currentTarget.value)} /></label
      >
      <label class={small}
        >Size
        <input type="number" min="10" max="300" class="{field} mt-1 block w-18" value={actions.splash.size || 48}
          oninput={(e) => (actions.splash!.size = Number(e.currentTarget.value) || undefined)} /></label
      >
      <label class={small}
        >Seconds
        <input type="number" min="0.5" max="600" step="0.5" class="{field} mt-1 block w-18" value={actions.splash.seconds || 4}
          oninput={(e) => (actions.splash!.seconds = Number(e.currentTarget.value) || undefined)} /></label
      >
    {/if}
  </div>
  <div class="flex flex-wrap items-end gap-2">
    <label class={small}
      >Play a sound
      <select class="{field} mt-1 block w-52" aria-label="{label}: sound" value={sound}
        onchange={(e) => {
          const v = e.currentTarget.value
          pickSound(v)
          if (v === 'add') e.currentTarget.value = sound
        }}>
        <option value="">no sound</option>
        <optgroup label="Built in">
          {#each triggers.lib?.sounds ?? [] as s (s)}<option value={s}>{s}</option>{/each}
        </optgroup>
        <optgroup label="Your files">
          {#each triggers.lib?.files ?? [] as f (f)}<option value={'file:' + f}>{f}</option>{/each}
          {#if actions.sound?.file && !triggers.lib?.files.includes(actions.sound.file)}
            <option value={sound}>{actions.sound.file} (missing)</option>
          {/if}
          <option value="add">Add a file…</option>
        </optgroup>
      </select></label
    >
    <input bind:this={picker} type="file" accept=".wav,.mp3,.ogg" class="hidden" onchange={addSound} data-add-sound />
    {#if actions.sound}
      <label class={small}
        >Volume, <span class="num">{actions.sound.volume || 100}%</span>
        <input type="range" min="10" max="100" step="10" class="mt-3 mb-2 block w-28 accent-amber-500" value={actions.sound.volume || 100}
          oninput={(e) => (actions.sound!.volume = Number(e.currentTarget.value))} /></label
      >
    {/if}
    <label class="min-w-48 flex-1 {small}"
      >Say this
      <input class="{field} mt-1 w-full" aria-label="{label}: text to say" placeholder="nothing" value={actions.speech?.text ?? ''}
        oninput={(e) => {
          const text = e.currentTarget.value
          if (actions.speech) actions.speech.text = text
          else actions.speech = { text }
        }} /></label
    >
    {#if actions.speech?.text}
      <label class="flex items-center gap-1.5 pb-2 {small}" title="Stops what is being said and says this at once">
        <input type="checkbox" class="accent-amber-500" checked={actions.speech.interrupt ?? false}
          onchange={(e) => (actions.speech!.interrupt = e.currentTarget.checked || undefined)} /> Interrupt</label
      >
    {/if}
  </div>
</div>
