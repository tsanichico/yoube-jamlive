import type { AddItem } from './api/protocol'

export function fmtTime(sec: number): string {
  if (!isFinite(sec) || sec < 0) sec = 0
  sec = Math.floor(sec)
  const h = Math.floor(sec / 3600)
  const m = Math.floor((sec % 3600) / 60)
  const s = sec % 60
  const ss = String(s).padStart(2, '0')
  return h > 0 ? `${h}:${String(m).padStart(2, '0')}:${ss}` : `${m}:${ss}`
}

export function fmtFreq(f: number): string {
  return f >= 1000 ? `${f / 1000}k` : String(f)
}

/** Calls fn at most once per `ms`, always delivering the last value. */
export function throttle<A extends unknown[]>(fn: (...a: A) => void, ms: number) {
  let last = 0
  let timer: number | undefined
  let pending: A | null = null
  return (...a: A) => {
    pending = a
    const wait = ms - (Date.now() - last)
    if (wait <= 0) {
      last = Date.now()
      window.clearTimeout(timer)
      timer = undefined
      fn(...a)
      pending = null
    } else if (timer === undefined) {
      timer = window.setTimeout(() => {
        timer = undefined
        last = Date.now()
        if (pending) fn(...pending)
        pending = null
      }, wait)
    }
  }
}

export function looksLikeYouTube(s: string): boolean {
  s = s.trim()
  return /^[A-Za-z0-9_-]{11}$/.test(s) || /(youtube\.com|youtu\.be)\//i.test(s)
}

const compact = new Intl.NumberFormat('en-US', { notation: 'compact', maximumFractionDigits: 1 })

/** "2.1M"; '' when unknown. */
export function fmtCount(n: number | undefined): string {
  return n && n > 0 ? compact.format(n) : ''
}

/** "2.1M views"; '' when unknown. */
export function fmtViews(n: number | undefined): string {
  return n && n > 0 ? `${compact.format(n)} views` : ''
}

export function looksLikePlaylist(s: string): boolean {
  s = s.trim()
  return /(youtube\.com|youtu\.be)\//i.test(s) && /[?&]list=[A-Za-z0-9_-]{10,}/.test(s)
}

export function looksLikeChannel(s: string): boolean {
  s = s.trim()
  return /youtube\.com\/(channel\/UC[A-Za-z0-9_-]{22}|@[^\s/?#]{3,})/i.test(s)
}

/**
 * "3 years ago" (short: "3y ago") for an upload time in unix seconds; ''
 * when unknown. Counts calendar months and years in UTC, the way yt-dlp builds
 * the time from YouTube's "3 years ago": with fixed-length years, a video from
 * exactly one year ago (365 days) would read "11 months ago".
 */
export function fmtAgo(sec: number | undefined, short = false, now = Date.now()): string {
  if (!sec || sec <= 0 || sec * 1000 > now) return ''
  const a = new Date(sec * 1000)
  const b = new Date(now)
  let months = (b.getUTCFullYear() - a.getUTCFullYear()) * 12 + b.getUTCMonth() - a.getUTCMonth()
  if (b.getUTCDate() < a.getUTCDate()) months--
  const days = Math.floor((now - sec * 1000) / 86_400_000)
  const ago = (n: number, short1: string, long1: string) =>
    short ? `${n}${short1} ago` : `${n} ${long1}${n === 1 ? '' : 's'} ago`
  if (months >= 12) return ago(Math.floor(months / 12), 'y', 'year')
  if (months >= 1) return ago(months, 'mo', 'month')
  if (days >= 7) return ago(Math.floor(days / 7), 'w', 'week')
  if (days >= 1) return ago(days, 'd', 'day')
  return 'today'
}

/** The song fields a queue.add carries, from a search result or a queue item. */
export function toAddItem(v: {
  videoId: string
  title: string
  channel: string
  channelId?: string
  duration: number
  views: number
  uploaded?: number
}): AddItem {
  return {
    videoId: v.videoId,
    title: v.title,
    channel: v.channel,
    channelId: v.channelId,
    duration: v.duration,
    views: v.views,
    uploaded: v.uploaded,
  }
}

const plain = (s: string) => s.toLowerCase().replace(/[^\p{L}\p{N}]+/gu, '')

/** A channel the query names: same name, or the query is the start of it. */
export function channelMatches(title: string, q: string): boolean {
  const name = plain(title)
  const query = plain(q)
  return query.length >= 2 && name.startsWith(query)
}

export type SearchRow<S, L, C> = { song: S } | { list: L } | { chan: C }

// Search rows: playlists sit among the songs at fixed slots (2nd, 5th, 8th
// row), other channels at the 6th and 10th. Fewer songs than slots: the
// leftovers go to the end. The first `top` channels (the ones the query
// names) go above everything.
export const PLAYLIST_SLOTS = [1, 4, 7]
export const CHANNEL_SLOTS = [5, 9]
export function interleave<S, L, C = never>(songs: S[], lists: L[], chans: C[] = [], top = 0): SearchRow<S, L, C>[] {
  const rows: SearchRow<S, L, C>[] = chans.slice(0, top).map((chan) => ({ chan }))
  const rest = chans.slice(top)
  let s = 0
  let l = 0
  let c = 0
  for (let i = 0; s < songs.length || l < lists.length || c < rest.length; i++) {
    if (l < lists.length && (PLAYLIST_SLOTS[l] === i || s >= songs.length)) rows.push({ list: lists[l++] })
    else if (c < rest.length && (CHANNEL_SLOTS[c] === i || s >= songs.length)) rows.push({ chan: rest[c++] })
    else rows.push({ song: songs[s++] })
  }
  return rows
}
