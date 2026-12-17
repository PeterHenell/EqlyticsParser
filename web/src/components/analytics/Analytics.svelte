<script lang="ts">
  import { analytics, ApiError, type CharacterSummary } from '../../lib/analytics'
  import { router, href } from '../../lib/router.svelte'
  import EncounterList from './EncounterList.svelte'
  import EncounterDetail from './EncounterDetail.svelte'
  import Trends from './Trends.svelte'
  import CoverageTab from './CoverageTab.svelte'
  import Compare from './Compare.svelte'

  type Tab = 'encounters' | 'compare' | 'trends' | 'coverage'
  const tabs: { id: Tab; label: string }[] = [
    { id: 'encounters', label: 'Encounters' },
    { id: 'compare', label: 'Compare' },
    { id: 'trends', label: 'Trends' },
    { id: 'coverage', label: 'Parser coverage' },
  ]
  const tab = $derived((router.params[0] ?? 'encounters') as Tab | 'encounter')

  let characters = $state<CharacterSummary[] | null>(null)
  let error = $state('')
  let noData = $state(false)

  async function load() {
    try {
      characters = await analytics.overview()
      error = ''
      noData = false
    } catch (e) {
      noData = e instanceof ApiError && e.status === 409
      error = (e as Error).message
    }
  }
  load()
</script>

{#if noData}
  <div class="mx-auto max-w-md py-24 text-center">
    <h1 class="text-lg font-medium text-zinc-200">No data folder yet</h1>
    <p class="mt-2 text-sm text-zinc-400">
      Analytics reads the fights Eqlytics saves. Choose a data folder in Settings, then follow a log: the whole log is read and saved, and new fights are
      added as you play.
    </p>
    <a href="#/settings" class="mt-5 inline-block rounded-md bg-amber-500 px-4 py-2 text-sm font-medium text-zinc-950 hover:bg-amber-400"
      >Open settings</a
    >
  </div>
{:else if error}
  <p class="rounded-md border border-rose-900 bg-rose-950/50 px-3 py-2 text-sm text-rose-200" role="alert">{error}</p>
{:else if !characters}
  <div class="py-24 text-center text-zinc-500">Loading…</div>
{:else}
  {#if tab !== 'encounter'}
    <nav class="mb-4 flex gap-1 border-b border-zinc-800" aria-label="Analytics">
      {#each tabs as t (t.id)}
        <a
          href={href('analytics', t.id)}
          class="-mb-px border-b-2 px-3 py-2 text-sm {tab === t.id
            ? 'border-amber-500 text-zinc-100'
            : 'border-transparent text-zinc-400 hover:text-zinc-200'}"
          aria-current={tab === t.id ? 'page' : undefined}>{t.label}</a
        >
      {/each}
    </nav>
  {/if}
  {#if tab === 'encounter'}
    <EncounterDetail logId={router.params[1]} id={Number(router.params[2])} />
  {:else if tab === 'compare'}
    <Compare params={router.params.slice(1)} />
  {:else if tab === 'trends'}
    <Trends {characters} />
  {:else if tab === 'coverage'}
    <CoverageTab {characters} />
  {:else}
    <EncounterList {characters} />
  {/if}
{/if}
