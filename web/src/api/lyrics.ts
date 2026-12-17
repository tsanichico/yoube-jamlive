// Lyrics are fetched over HTTP, not the WebSocket: they are large, per-device,
// and not part of the shared room state (so no mirror in protocol.ts).
// Mirror of server/internal/lyrics (Line, Result) and the /api/lyrics handler.
import { apiUrl } from './base'

export interface LyricLine {
  t: number // seconds from track start
  text: string
}

export type LyricsSource = 'auto' | 'manual' | 'none'

export interface LyricsResult {
  videoId: string
  found: boolean
  synced?: LyricLine[] // set only when the timestamps are trusted
  plain?: string
  source?: LyricsSource // auto match, picked by hand, or hand-marked "no lyrics"
  id?: number // LRCLIB record used
  artist?: string
  track?: string
  offset?: number // room-wide timing shift (s): synced line shows at t + offset
}

// One LRCLIB search hit for picking lyrics by hand (lyrics.Candidate).
export interface LyricCandidate {
  id: number
  artist: string
  track: string
  album?: string
  duration: number
  diff: number // record minus video length, seconds (0 = unknown)
  synced: boolean // picking it gives timed lines
}

export type LyricsOutcome =
  | { kind: 'ok'; data: LyricsResult }
  | { kind: 'stale' } // server's current track is not the one we asked for
  | { kind: 'none' } // nothing playing, lyrics off, or request failed
  | { kind: 'aborted' }

export async function fetchLyrics(videoId: string, signal: AbortSignal): Promise<LyricsOutcome> {
  try {
    const r = await fetch(apiUrl(`/api/lyrics?videoId=${encodeURIComponent(videoId)}`), { signal })
    if (r.status === 409) return { kind: 'stale' }
    if (!r.ok) return { kind: 'none' }
    return { kind: 'ok', data: (await r.json()) as LyricsResult }
  } catch {
    return signal.aborted ? { kind: 'aborted' } : { kind: 'none' }
  }
}

export type LyricsSearchOutcome =
  | { kind: 'ok'; query: string; results: LyricCandidate[] }
  | { kind: 'stale' } // the song changed
  | { kind: 'busy' } // rate limited: one search per second
  | { kind: 'error' }
  | { kind: 'aborted' }

/** Search LRCLIB through the host. An empty q searches the server's best guess. */
export async function searchLyrics(videoId: string, q: string, signal: AbortSignal): Promise<LyricsSearchOutcome> {
  try {
    const qs = new URLSearchParams({ videoId, q })
    const r = await fetch(apiUrl(`/api/lyrics/search?${qs}`), { signal })
    if (r.status === 409 || r.status === 404) return { kind: 'stale' }
    if (r.status === 429) return { kind: 'busy' }
    if (!r.ok) return { kind: 'error' }
    const data = (await r.json()) as { query: string; results: LyricCandidate[] | null }
    return { kind: 'ok', query: data.query, results: data.results ?? [] }
  } catch {
    return signal.aborted ? { kind: 'aborted' } : { kind: 'error' }
  }
}
