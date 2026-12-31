<script lang="ts">
  import { bytes } from '../lib/format'
  import type { AlertStatus } from '../lib/types'

  let { speech, download }: { speech: AlertStatus['speech']; download: () => void } = $props()
  const d = $derived(speech.download)
</script>

{#if d}
  <div class="mt-3 rounded-md border p-3 text-sm {speech.engine ? 'border-zinc-800 text-zinc-400' : 'border-amber-900 bg-amber-950/30 text-amber-200'}">
    <p>
      {speech.engine === 'desktop' ? "Triggers speak with your desktop's voice." : 'No voice is installed, so triggers cannot speak.'}
      Eqlytics can download a natural English voice ({bytes(d.bytes)}: the program Piper and its voice, from GitHub). It runs on this
      computer only.
    </p>
    {#if d.state === 'running'}
      <p class="num mt-2 text-zinc-300" role="status">
        {d.done < d.bytes ? `Downloading… ${Math.floor((d.done / d.bytes) * 100)}%` : 'Unpacking…'}
      </p>
    {:else}
      {#if d.error}<p class="mt-2 text-xs text-rose-300">{d.error}</p>{/if}
      <button type="button" class="mt-2 rounded-md border border-zinc-700 px-3 py-1.5 text-sm text-zinc-200 hover:bg-zinc-800" onclick={download}
        >{d.state === 'failed' ? 'Try again' : 'Download the voice'}</button>
    {/if}
  </div>
{/if}
