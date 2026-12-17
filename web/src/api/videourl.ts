// Direct stream URL for a video whose YouTube embed is disabled (IFrame error
// 101/150). Fetched over HTTP, not the WebSocket: it is per-device, short-lived,
// and not part of the shared room state (so no mirror in protocol.ts).
// Mirror of the /api/videourl handler in server/cmd/youbejam/main.go.
import { apiUrl } from './base'

export type VideoUrlOutcome =
  | { kind: 'ok'; url: string }
  | { kind: 'stale' } // server's current track is not the one we asked for
  | { kind: 'none' } // nothing playing or yt-dlp failed
  | { kind: 'aborted' }

export async function fetchVideoUrl(videoId: string, signal: AbortSignal): Promise<VideoUrlOutcome> {
  try {
    const r = await fetch(apiUrl(`/api/videourl?id=${encodeURIComponent(videoId)}`), { signal })
    if (r.status === 409) return { kind: 'stale' }
    if (!r.ok) return { kind: 'none' }
    const d = (await r.json()) as { url?: string }
    return d.url ? { kind: 'ok', url: d.url } : { kind: 'none' }
  } catch {
    return signal.aborted ? { kind: 'aborted' } : { kind: 'none' }
  }
}
