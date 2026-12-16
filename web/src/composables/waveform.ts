// Loudness shape of a song, for the seek bar. Fetched over HTTP like lyrics, so
// no mirror in protocol.ts. Mirror of /api/waveform in server/cmd/youbejam.
import { apiUrl } from '../api/base'

const cache = new Map<string, number[]>()
const pending = new Map<string, Promise<number[] | null>>()

/** Levels 0..100 across the whole song; null when the host has none. */
export function loadWaveform(videoId: string): Promise<number[] | null> {
  const hit = cache.get(videoId)
  if (hit) return Promise.resolve(hit)
  let p = pending.get(videoId)
  if (!p) {
    p = request(videoId).finally(() => pending.delete(videoId))
    pending.set(videoId, p)
  }
  return p
}

async function request(videoId: string): Promise<number[] | null> {
  // 409: the server has not caught up with this track yet
  for (let i = 0; i < 4; i++) {
    try {
      const r = await fetch(apiUrl(`/api/waveform?videoId=${encodeURIComponent(videoId)}`))
      if (r.status === 409) {
        await new Promise((res) => setTimeout(res, 700))
        continue
      }
      if (!r.ok) return null
      const d = (await r.json()) as { peaks?: number[] }
      if (!d.peaks?.length) return null
      cache.set(videoId, d.peaks)
      return d.peaks
    } catch {
      return null
    }
  }
  return null
}
