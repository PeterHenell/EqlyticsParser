import { api } from './api'

/** True in the window of eqlytics-desktop, which opens the UI as /?desktop=1. */
export const desktop = new URLSearchParams(location.search).has('desktop')

/** The desktop window has no tabs: links to other sites open in the system browser. */
export function openLinksOutside() {
  document.addEventListener('click', (e) => {
    const a = (e.target as Element | null)?.closest?.('a[target="_blank"]') as HTMLAnchorElement | null
    if (!a) return
    e.preventDefault()
    api.openURL(a.href).catch((err) => console.error(err))
  })
}
