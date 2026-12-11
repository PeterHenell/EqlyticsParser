<script lang="ts">
  import { live } from './lib/live.svelte'
  import { router } from './lib/router.svelte'
  import Header from './components/Header.svelte'
  import LiveView from './components/LiveView.svelte'
  import Settings from './components/Settings.svelte'
  import Analytics from './components/Analytics.svelte'

  live.connect()
</script>

<Header />
<main class="mx-auto max-w-[1600px] px-5 py-5">
  {#if router.route === 'settings'}
    <Settings />
  {:else if router.route === 'analytics'}
    <Analytics />
  {:else}
    <LiveView />
  {/if}
</main>
