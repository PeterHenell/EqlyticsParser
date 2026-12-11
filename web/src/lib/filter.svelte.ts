import { emptyFilter, type Filter } from './analytics'

// The analytics filter, shared by the tabs and kept while switching views.
class FilterState {
  value = $state<Filter>(emptyFilter())
  reset() {
    this.value = emptyFilter()
  }
}

export const filter = new FilterState()
