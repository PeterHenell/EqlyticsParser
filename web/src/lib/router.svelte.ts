// Hash routes: #/live (default), #/analytics, #/settings.
export type Route = 'live' | 'analytics' | 'settings'

const routes: Route[] = ['live', 'analytics', 'settings']

function parse(): Route {
  const r = location.hash.replace(/^#\/?/, '') as Route
  return routes.includes(r) ? r : 'live'
}

class Router {
  route = $state<Route>(parse())
  constructor() {
    addEventListener('hashchange', () => (this.route = parse()))
  }
  go(r: Route) {
    location.hash = '/' + r
  }
}

export const router = new Router()
