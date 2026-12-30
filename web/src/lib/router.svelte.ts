// Hash routes: #/live (default), #/triggers[/id or /new[/folder]], #/analytics[/tab[/...]], #/loot, #/search, #/sql[/query], #/settings.
export type Route = 'live' | 'triggers' | 'analytics' | 'loot' | 'search' | 'sql' | 'settings'

const routes: Route[] = ['live', 'triggers', 'analytics', 'loot', 'search', 'sql', 'settings']

function parse(): { route: Route; params: string[] } {
  const parts = location.hash
    .replace(/^#\/?/, '')
    .split('/')
    .map((p) => decodeURIComponent(p))
  // The SQL console used to be a tab of Analytics.
  if (parts[0] === 'analytics' && parts[1] === 'sql') parts.splice(0, 2, 'sql')
  const r = parts[0] as Route
  return routes.includes(r) ? { route: r, params: parts.slice(1).filter(Boolean) } : { route: 'live', params: [] }
}

class Router {
  route = $state<Route>(parse().route)
  /** Path segments after the route, e.g. ['encounter', logID, '12']. */
  params = $state<string[]>(parse().params)
  constructor() {
    addEventListener('hashchange', () => {
      const p = parse()
      this.route = p.route
      this.params = p.params
    })
  }
}

export const router = new Router()

/** Builds a hash link: href('analytics', 'encounter', id) -> #/analytics/encounter/id */
export function href(...parts: (string | number)[]): string {
  return '#/' + parts.map((p) => encodeURIComponent(String(p))).join('/')
}
