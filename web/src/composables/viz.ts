import { ref, watch } from 'vue'
import { apiUrl } from '../api/base'

// Audio levels the host measures from its own output (server/internal/viz),
// used to make the backdrop's fireflies move with the music.

export const BANDS = 8

/** Latest band levels, 0..1, bass to treble. Plain array: updated ~30x/s and read per frame, never reactive. */
export const levels = new Float32Array(BANDS)
/** performance.now() of the last frame received; 0 = never. */
export const vizClock = { at: 0 }
/** No frame from the server for this long = treat as silence. */
export const STALE_MS = 1200

const wakers = new Set<() => void>()
/** Called when frames start arriving again after a silence (to restart sleeping loops). */
export function onVizWake(cb: () => void): () => void {
  wakers.add(cb)
  return () => wakers.delete(cb)
}

export function pushViz(bands: number[]) {
  for (let i = 0; i < BANDS; i++) levels[i] = Math.min(1, Math.max(0, (bands[i] ?? 0) / 100))
  const now = performance.now()
  const woke = now - vizClock.at > STALE_MS
  vizClock.at = now
  if (woke) for (const cb of wakers) cb()
}

/**
 * The levels shaped for drawing: eased (fast up, slow down), plus bass, a kick
 * detector, mids and treble. Shared by every animation loop, so stepping it
 * from two loops in one frame does not count a kick twice.
 */
export const meter = {
  eased: new Float32Array(BANDS),
  bass: 0,
  kick: 0, // 1 on a kick, decays
  kicks: 0, // counts kicks: a loop compares it to react to every kick, whatever its frame rate
  mid: 0,
  treble: 0,
  live: false,
  at: 0,
}
let lastBass = 0
function avg(a: number, b: number) {
  let s = 0
  for (let i = a; i <= b; i++) s += meter.eased[i]
  return s / (b - a + 1)
}
/** Advance the meter to `now` (tuned for ~30 steps a second); cheap to call more often. */
export function stepMeter(now: number) {
  // always fresh: a loop woken by the first frame must not read a stale "silent"
  meter.live = now - vizClock.at < STALE_MS
  if (now - meter.at < 26) return meter
  meter.at = now
  const e = meter.eased
  for (let i = 0; i < BANDS; i++) {
    const target = meter.live ? levels[i] : 0
    e[i] += (target - e[i]) * (target > e[i] ? 0.55 : 0.12)
  }
  meter.bass = avg(0, 1)
  if (meter.bass - lastBass > 0.16) {
    meter.kick = 1
    meter.kicks++
  }
  lastBass = meter.bass
  meter.kick *= 0.88
  meter.mid = avg(2, 4)
  meter.treble = avg(5, 7)
  return meter
}

// Per-device toggle, remembered in localStorage (default on).
const KEY = 'yoube.viz'
function readFlag(): boolean {
  try {
    return localStorage.getItem(KEY) !== '0'
  } catch {
    return true
  }
}
export const showViz = ref(readFlag())
watch(showViz, (v) => {
  try {
    localStorage.setItem(KEY, v ? '1' : '0')
  } catch {
    /* private mode */
  }
})

// The host can switch it off with -viz=false (or lacks pw-record); /api/info says so.
export const vizAvailable = ref(false)
let infoRequested = false
export async function loadVizInfo() {
  if (infoRequested) return
  infoRequested = true
  try {
    const info = (await (await fetch(apiUrl('/api/info'))).json()) as { viz?: boolean }
    vizAvailable.value = info.viz === true
  } catch {
    infoRequested = false // offline: try again next time
  }
}
