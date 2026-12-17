import { ref, watch } from 'vue'
import { focused } from './presence'
import { apiUrl } from '../api/base'

const SHOW_MS = 3000
/** A jumpscare nobody has looked at for this long is dropped. */
const HOLD_MS = 120_000

/** URL of the image covering the screen right now, null = none. */
export const scare = ref<string | null>(null)

export const scareURL = (name: string) => apiUrl(`/api/jumpscare/${encodeURIComponent(name)}`)

// --- sound ---
// Browsers only let a page make noise after the user has touched it, so one
// AudioContext is created (or woken) on every tap and key press.
let ctx: AudioContext | undefined
let playing: AudioBufferSourceNode | undefined

function unlock() {
  ctx ??= new AudioContext()
  if (ctx.state !== 'running') void ctx.resume()
}
for (const type of ['pointerup', 'keydown'] as const) window.addEventListener(type, unlock, { capture: true })

async function loadSound(name: string): Promise<AudioBuffer | null> {
  try {
    const r = await fetch(scareURL(name))
    if (!r.ok) return null
    const data = await r.arrayBuffer()
    // an offline context decodes without needing a user gesture
    return await new OfflineAudioContext(1, 1, 44100).decodeAudioData(data)
  } catch {
    return null // the picture still shows
  }
}

export function stopSound() {
  playing?.stop()
  playing = undefined
}

/** Plays buffer unless `wanted` turned false while the audio was waking up. */
export function playSound(buffer: AudioBuffer, wanted: () => boolean = () => true) {
  const ac = (ctx ??= new AudioContext())
  // stays pending while the browser blocks audio, hence the `wanted` check
  void ac.resume().then(() => {
    if (!wanted()) return
    stopSound()
    playing = ac.createBufferSource()
    playing.buffer = buffer
    playing.connect(ac.destination)
    playing.start()
  })
}

/** Lets the host hear a sound on this device before sending it. */
export async function previewSound(name: string): Promise<boolean> {
  unlock()
  const buffer = await loadSound(name)
  if (buffer) playSound(buffer)
  return !!buffer
}

// --- showing ---

// only the newest one waits; `ready` = image and sound are downloaded
type Pending = { url: string; at: number; ready: boolean; sound: AudioBuffer | null }
let pending: Pending | null = null
let hide: number | undefined
let shown = 0

function tryShow() {
  if (!pending || !pending.ready || !focused.value) return
  const { url, at, sound } = pending
  pending = null
  if (Date.now() - at > HOLD_MS) return
  // an element in fullscreen would cover the overlay
  if (document.fullscreenElement) void document.exitFullscreen().catch(() => {})
  scare.value = url
  const id = ++shown
  stopSound()
  if (sound) playSound(sound, () => id === shown && scare.value !== null)
  window.clearTimeout(hide)
  hide = window.setTimeout(() => {
    scare.value = null
    stopSound()
  }, SHOW_MS)
}

watch(focused, tryShow)

export function receiveScare(image: string, sound: string) {
  const next: Pending = { url: scareURL(image), at: Date.now(), ready: false, sound: null }
  pending = next
  const picture = new Promise<void>((resolve) => {
    const img = new Image()
    img.onload = () => resolve()
    img.src = next.url
  })
  void Promise.all([picture, sound ? loadSound(sound) : null]).then(([, buffer]) => {
    next.sound = buffer
    next.ready = true
    tryShow()
  })
}
