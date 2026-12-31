<script lang="ts">
  // Says why a trigger that speaks would stay silent, and offers the voice.
  import { api } from '../../lib/api'
  import type { AlertStatus } from '../../lib/types'
  import VoiceDownload from '../VoiceDownload.svelte'

  let st = $state.raw<AlertStatus | null>(null)
  let error = $state('')
  const load = async () => {
    try {
      st = await api.overlays()
    } catch {
      /* the header shows that Eqlytics is gone */
    }
  }
  load()
  $effect(() => {
    const id = setInterval(load, 2000)
    return () => clearInterval(id)
  })
  async function download() {
    error = ''
    try {
      st = await api.downloadVoice()
    } catch (e) {
      error = (e as Error).message
    }
  }
  const failed = $derived(st?.speech.engine ? st.speech_error : '')
</script>

{#if st}
  {#if st.settings.mute}
    <p class="mt-3 text-xs text-amber-300">Sound and speech are muted in <a class="underline" href="#/settings">Settings</a>.</p>
  {/if}
  {#if failed || error}<p class="mt-3 text-xs text-rose-300" role="alert">Speech: {error || failed}</p>{/if}
  {#if st.speech.download && (!st.speech.engine || failed || st.speech.download.state === 'running')}
    <VoiceDownload speech={st.speech} {download} />
  {:else if !st.speech.engine}
    <p class="mt-3 text-xs text-amber-300">No voice is installed, so triggers cannot speak.</p>
  {/if}
{/if}
