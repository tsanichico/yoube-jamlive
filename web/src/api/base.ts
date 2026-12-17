// Where the backend is. Normally the page and the backend are one origin (the
// Go binary serves both), so every URL stays relative. When the page is hosted
// elsewhere (Vercel, a CDN) the backend's origin comes from, in this order:
//   1. ?backend=https://jam.example.com in the page URL (remembered on this
//      device, so the installed app keeps it; an empty ?backend= forgets it),
//   2. the remembered one,
//   3. VITE_BACKEND_URL at build time.
const KEY = 'yoube.backend'

function origin(v: string | null | undefined): string {
  if (!v) return ''
  try {
    const u = new URL(v)
    return u.protocol === 'http:' || u.protocol === 'https:' ? u.origin : ''
  } catch {
    return ''
  }
}

function resolve(): string {
  if (typeof window === 'undefined') return ''
  try {
    const q = new URLSearchParams(location.search).get('backend')
    if (q !== null) {
      const o = origin(q)
      if (o) localStorage.setItem(KEY, o)
      else localStorage.removeItem(KEY)
      return o
    }
    const stored = origin(localStorage.getItem(KEY))
    if (stored) return stored
  } catch {
    /* private mode: fall through to the build setting */
  }
  return origin(import.meta.env.VITE_BACKEND_URL as string | undefined)
}

/** Origin of the backend, '' when it is the page's own. */
export const backend = resolve()

/** URL for an /api path. The host token in the page URL goes along (host-only endpoints read it). */
export function apiUrl(path: string): string {
  if (typeof window === 'undefined') return path
  const u = new URL(path, backend || location.origin)
  const token = new URLSearchParams(location.search).get('token')
  if (token && !u.searchParams.has('token')) u.searchParams.set('token', token)
  return backend ? u.toString() : u.pathname + u.search
}

/** WebSocket URL of the room. */
export function socketUrl(): string {
  const base = backend ? backend.replace(/^http/, 'ws') : `${location.protocol === 'https:' ? 'wss:' : 'ws:'}//${location.host}`
  const token = new URLSearchParams(location.search).get('token')
  return `${base}/ws${token ? `?token=${encodeURIComponent(token)}` : ''}`
}
