import { computed, ref, watch } from 'vue'
import { reducedMotion } from './festive'
import { apiUrl } from '../api/base'

// Bar levels of a whole song for the visualizer under the video. The host
// decodes the audio once (server/internal/spectrum); the client reads the frame
// that belongs to the song position, so the bars follow the song, seeks and
// pauses included. Fetched over HTTP like the waveform, so no mirror in
// protocol.ts. Mirror of spectrum.Encode: the layout is documented there.

export interface Spectrum {
  bars: number
  fps: number
  frames: number
  /** frames x bars bytes, 0..255, bass to treble */
  data: Uint8Array
}

const VERSION = 1
const HEADER = 8
const KEEP = 4 // ~0.5 MB each: the playing song, the next one and a little history

const cache = new Map<string, Spectrum>()
const pending = new Map<string, Promise<Spectrum | null>>()

export function parseSpectrum(buf: ArrayBuffer): Spectrum | null {
  if (buf.byteLength < HEADER) return null
  const v = new DataView(buf)
  const bars = v.getUint8(1)
  const frames = v.getUint32(4, true)
  if (v.getUint8(0) !== VERSION || !bars || buf.byteLength !== HEADER + frames * bars) return null
  return { bars, fps: v.getUint8(2), frames, data: new Uint8Array(buf, HEADER) }
}

/** Levels for the whole song; null when the host has none. */
export function loadSpectrum(videoId: string): Promise<Spectrum | null> {
  const hit = cache.get(videoId)
  if (hit) return Promise.resolve(hit)
  let p = pending.get(videoId)
  if (!p) {
    p = request(videoId).finally(() => pending.delete(videoId))
    pending.set(videoId, p)
  }
  return p
}

async function request(videoId: string): Promise<Spectrum | null> {
  // 409: the server has not caught up with this track yet
  for (let i = 0; i < 4; i++) {
    try {
      const r = await fetch(apiUrl(`/api/spectrum?videoId=${encodeURIComponent(videoId)}`))
      if (r.status === 409) {
        await new Promise((res) => setTimeout(res, 700))
        continue
      }
      if (!r.ok) return null
      const s = parseSpectrum(await r.arrayBuffer())
      if (!s) return null
      cache.set(videoId, s)
      while (cache.size > KEEP) cache.delete(cache.keys().next().value as string)
      return s
    } catch {
      return null
    }
  }
  return null
}

// Per-device toggle, remembered in localStorage (default on).
const KEY = 'yoube.bars'
function readFlag(): boolean {
  try {
    return localStorage.getItem(KEY) !== '0'
  } catch {
    return true
  }
}
export const showBars = ref(readFlag())
watch(showBars, (v) => {
  try {
    localStorage.setItem(KEY, v ? '1' : '0')
  } catch {
    /* private mode */
  }
})

// The host can switch it off with -spectrum=false (or lack ffmpeg); /api/info says so.
export const spectrumAvailable = ref(false)
let infoRequested = false
export async function loadSpectrumInfo() {
  if (infoRequested) return
  infoRequested = true
  try {
    const info = (await (await fetch(apiUrl('/api/info'))).json()) as { spectrum?: boolean }
    spectrumAvailable.value = info.spectrum === true
  } catch {
    infoRequested = false // offline: try again next time
  }
}

// The bars are on screen: the host has them, this device wants them, motion is allowed.
export const barsOn = computed(() => spectrumAvailable.value && showBars.value && !reducedMotion.value)
