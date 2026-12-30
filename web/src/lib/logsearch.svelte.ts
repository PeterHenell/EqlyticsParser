// What was typed and found on the Search tab, kept while switching tabs.
import type { SearchResult } from './logsearch'

export const pageSize = 500
/** logsearch.MaxLimit */
export const maxLimit = 20000

class SearchState {
  /** Path of the log to search; '' until the settings are loaded. */
  log = $state('')
  typed = $state('')
  query = $state('')
  limit = $state(pageSize)
  result = $state.raw<SearchResult | null>(null)
}

export const search = new SearchState()
