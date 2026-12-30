<script lang="ts">
  import { live } from './lib/live.svelte'
  import { router } from './lib/router.svelte'
  import Header from './components/Header.svelte'
  import LiveView from './components/LiveView.svelte'
  import Settings from './components/Settings.svelte'

  live.connect()
</script>

<Header />
<main class="mx-auto max-w-[1600px] px-5 py-5">
  {#if router.route === 'settings'}
    <Settings />
  {:else if router.route === 'triggers'}
    {#await import('./components/triggers/Triggers.svelte') then m}
      <m.default />
    {/await}
  {:else if router.route === 'analytics'}
    {#await import('./components/analytics/Analytics.svelte') then m}
      <m.default />
    {/await}
  {:else if router.route === 'loot'}
    {#await import('./components/Loot.svelte') then m}
      <m.default />
    {/await}
  {:else if router.route === 'search'}
    {#await import('./components/LogSearch.svelte') then m}
      <m.default />
    {/await}
  {:else if router.route === 'sql'}
    {#await import('./components/SqlView.svelte') then m}
      <m.default />
    {/await}
  {:else}
    <LiveView />
  {/if}
</main>
