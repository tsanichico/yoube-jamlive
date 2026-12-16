import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { fetchLyrics, type LyricLine, type LyricsSource } from '../api/lyrics'
import { useRoom } from '../stores/room'
import { apiUrl } from '../api/base'

// Per-device toggle, remembered in localStorage (default off).
const KEY = 'yoube.lyrics'
function readFlag(): boolean {
  try {
    return localStorage.getItem(KEY) === '1'
  } catch {
    return false
  }
}
export const showLyrics = ref(readFlag())
watch(showLyrics, (v) => {
  try {
    localStorage.setItem(KEY, v ? '1' : '0')
  } catch {
    /* private mode */
  }
})

// The host can switch lyrics off with -lyrics=false; /api/info says so.
export const lyricsAvailable = ref(false)
let infoRequested = false
export async function loadLyricsInfo() {
  if (infoRequested) return
  infoRequested = true
  try {
    const info = (await (await fetch(apiUrl('/api/info'))).json()) as { lyrics?: boolean }
    lyricsAvailable.value = info.lyrics === true
  } catch {
    infoRequested = false // offline: try again next time
  }
}

export type LyricsStatus = 'idle' | 'loading' | 'ready' | 'none'

// Highlight a hair early so the line is already lit when it is sung.
const LEAD = 0.25
const MAX_STALE_RETRIES = 4

/**
 * Lyrics of the current track. Only call this from a component that is mounted
 * while the pane is open: that is what makes the fetch lazy.
 */
export function useLyrics() {
  const room = useRoom()
  const videoId = computed(() => room.state?.current?.videoId ?? '')
  const status = ref<LyricsStatus>('idle')
  const synced = ref<LyricLine[]>([])
  const plain = ref('')
  // what is shown and where it came from (for the "Ganti lirik" picker)
  const source = ref<LyricsSource>('auto')
  const recordId = ref(0)
  const artist = ref('')
  const track = ref('')
  // Room-wide timing shift of the synced lines (line i shows at t + offset).
  // preview is this device's unsent adjustment while the sync bar is open.
  const offset = ref(0)
  const preview = ref<number | null>(null)
  const effectiveOffset = computed(() => preview.value ?? offset.value)

  let ctl: AbortController | null = null
  let timer: number | undefined

  function cancel() {
    ctl?.abort()
    ctl = null
    window.clearTimeout(timer)
  }

  // quiet: refetch after someone changed the choice, keeping the old lyrics on
  // screen until the new ones arrive (no skeleton flash).
  async function load(id: string, attempt = 0, quiet = false) {
    cancel()
    ctl = new AbortController()
    if (!quiet) status.value = 'loading'
    const out = await fetchLyrics(id, ctl.signal)
    if (out.kind === 'aborted' || id !== videoId.value) return
    if (out.kind === 'stale') {
      // Our state lags the server's by a moment; the watcher refires if it moves.
      if (attempt < MAX_STALE_RETRIES) timer = window.setTimeout(() => load(id, attempt + 1, quiet), 700)
      else status.value = 'none'
      return
    }
    const d = out.kind === 'ok' ? out.data : undefined
    source.value = d?.source ?? 'auto'
    recordId.value = d?.id ?? 0
    artist.value = d?.artist ?? ''
    track.value = d?.track ?? ''
    offset.value = d?.offset ?? 0
    if (!d?.found) {
      synced.value = []
      plain.value = ''
      status.value = 'none'
      return
    }
    synced.value = d.synced ?? []
    plain.value = d.plain ?? ''
    status.value = 'ready'
  }

  watch(
    videoId,
    (id) => {
      cancel()
      synced.value = []
      plain.value = ''
      source.value = 'auto'
      recordId.value = 0
      offset.value = 0
      preview.value = null
      if (!id) status.value = 'idle'
      else void load(id)
    },
    { immediate: true },
  )
  watch(
    () => room.lyricsRev,
    (rev) => {
      if (rev.videoId && rev.videoId === videoId.value) void load(rev.videoId, 0, true)
    },
  )
  watch(
    () => room.lyricsOffset,
    (m) => {
      if (m.videoId === videoId.value && m.id === recordId.value) offset.value = m.offset
    },
  )
  onBeforeUnmount(cancel)

  /** Index of the line being sung (last line whose time has passed), or -1. */
  const activeIndex = computed(() => {
    const ls = synced.value
    if (!ls.length) return -1
    const p = room.position + LEAD - effectiveOffset.value
    let lo = 0
    let hi = ls.length - 1
    let ans = -1
    while (lo <= hi) {
      const mid = (lo + hi) >> 1
      if (ls[mid].t <= p) {
        ans = mid
        lo = mid + 1
      } else hi = mid - 1
    }
    return ans
  })

  return {
    status,
    synced,
    plain,
    activeIndex,
    source,
    recordId,
    artist,
    track,
    videoId,
    offset,
    preview,
    effectiveOffset,
  }
}

// Sync mode: shift the room's synced lyrics until the lit line matches the
// singing. Every change shows here at once (preview) and is sent as
// lyrics.offset once the adjusting pauses; the server's lyricsOffset then
// confirms it for everyone. A rejected change (lock, song moved on) arrives
// as an error toast and drops the preview back to the room's value.
export const OFFSET_STEP = 0.5
const MAX_OFFSET = 60 // lyrics.MaxOffset
const SEND_DELAY = 600
const CONFIRM_MS = 8000

const round1 = (v: number) => Math.round(v * 10) / 10 || 0
const clampOffset = (v: number) => round1(Math.max(-MAX_OFFSET, Math.min(MAX_OFFSET, v)))

/** "+1,5 dtk", "−0,5 dtk", "0 dtk" (real minus, Indonesian decimal comma). */
export function fmtOffset(v: number): string {
  if (!v) return '0 dtk'
  return (v > 0 ? '+' : '−') + Math.abs(v).toFixed(1).replace('.', ',') + ' dtk'
}

export function useLyricsSync(l: ReturnType<typeof useLyrics>) {
  const room = useRoom()
  const active = ref(false)
  let sendTimer: number | undefined
  let confirmTimer: number | undefined
  let waiting: number | null = null // value sent, not yet confirmed

  function drop() {
    window.clearTimeout(sendTimer)
    window.clearTimeout(confirmTimer)
    sendTimer = undefined
    waiting = null
    l.preview.value = null
  }

  function send() {
    window.clearTimeout(sendTimer)
    sendTimer = undefined
    const v = l.preview.value
    if (v === null) return
    if (v === l.offset.value && waiting === null) {
      l.preview.value = null // nothing to change
      return
    }
    waiting = v
    room.send('lyrics.offset', { videoId: l.videoId.value, id: l.recordId.value, offset: v })
    window.clearTimeout(confirmTimer)
    confirmTimer = window.setTimeout(drop, CONFIRM_MS)
  }

  function set(v: number) {
    l.preview.value = clampOffset(v)
    window.clearTimeout(sendTimer)
    sendTimer = window.setTimeout(send, SEND_DELAY)
  }

  const step = (dir: 1 | -1) => set(l.effectiveOffset.value + dir * OFFSET_STEP)
  const reset = () => set(0)
  /** Line i is being sung right now. */
  const tapLine = (t: number) => set(room.position - t)

  function open() {
    active.value = true
  }
  function close() {
    active.value = false
    if (sendTimer !== undefined) send() // keep the last adjustment
  }

  // The room confirmed a value: ours, or someone else's that wins.
  watch(
    () => room.lyricsOffset,
    (m) => {
      if (m.videoId !== l.videoId.value || m.id !== l.recordId.value) return
      if (waiting !== null && m.offset === waiting && l.preview.value === waiting) {
        window.clearTimeout(confirmTimer)
        waiting = null
        l.preview.value = null
      } else if (waiting === null && sendTimer === undefined) {
        l.preview.value = null
      }
    },
  )
  watch(
    () => room.toasts.at(-1),
    (t, old) => {
      if (waiting !== null && t && t.id !== old?.id && t.kind === 'error') drop()
    },
  )
  // A different song or record makes the adjustment meaningless.
  watch([l.videoId, l.recordId], () => {
    active.value = false
    drop()
  })
  onBeforeUnmount(() => {
    if (sendTimer !== undefined) send()
    window.clearTimeout(sendTimer)
  })

  return { active, step, reset, tapLine, open, close }
}
