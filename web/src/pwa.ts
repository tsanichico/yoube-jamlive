// Installable app: registers the service worker (needs a secure context:
// https or localhost; on plain http://<lan-ip> browsers skip it and the page
// still works as a normal site).
export function registerPwa() {
  if (!('serviceWorker' in navigator) || import.meta.env.DEV) return
  window.addEventListener('load', () => {
    navigator.serviceWorker.register('/sw.js').catch(() => {})
  })
}

/** Opened from the home screen / app launcher instead of a browser tab. */
export const isInstalled: boolean =
  typeof window !== 'undefined' &&
  (window.matchMedia('(display-mode: standalone)').matches ||
    (navigator as Navigator & { standalone?: boolean }).standalone === true)
