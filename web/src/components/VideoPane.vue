<script setup lang="ts">
// Shows the current video in a YouTube IFrame, kept in sync with the host's
// mpv clock. Muted by default; "Dengar di sini" plays sound on this device: from
// the IFrame, or, when YouTube cannot play the song here (or "Tetap putar di latar"
// is on), from the audio file the host serves (/api/audio).
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoom } from '../stores/room'
import { apiUrl } from '../api/base'
import { audioLoading, autoListen, listening, localVolume } from '../composables/listen'
import { backgroundAudio } from '../composables/background'
import { loadYouTube } from '../sync/youtube'
import { fetchVideoUrl } from '../api/videourl'
import Icon from './Icon.vue'

const room = useRoom()
const host = ref<HTMLDivElement>()
const videoEl = ref<HTMLVideoElement>()
const ready = ref(false)
const embedError = ref(false)
const apiError = ref(false)
// direct stream used when the IFrame refuses to embed (error 101/150)
const streamUrl = ref('')

let player: YT.Player | null = null
let loadedId = ''
let seekCooldownUntil = 0
let timer: number | undefined
let streamAbort: AbortController | null = null

const current = computed(() => room.state?.current ?? null)
const status = computed(() => room.state?.status ?? 'idle')
const useStream = computed(() => embedError.value && !!streamUrl.value)
const showFallback = computed(() => !current.value || apiError.value || (embedError.value && !streamUrl.value))

// --- sound from the host's audio file ---
// Used when the IFrame can't give it (embedding off, YouTube unreachable), when
// the song should survive the app being closed, and in a room without a speaker
// while crossfade is on: two files can be mixed here, two IFrames cannot.
// `audio` plays the current song; `spare` holds the next one, preloaded, or the
// previous one while it fades out.
let audio = new Audio()
let spare = new Audio()
let audioVid = ''
let spareVid = ''
let audioSeekUntil = 0
let audioFails = 0
let audioRetry: number | undefined
// the file is what this device plays right now (until then the IFrame keeps the sound)
const fileSounding = ref(false)
// the song whose file failed while the IFrame could play it: the IFrame takes over
const fileGaveUp = ref('')
const mixing = computed(() => !!room.state?.headless && (room.state?.crossfade ?? 0) > 0)
const wantAudio = computed(
  () =>
    listening.value &&
    !!current.value &&
    (embedError.value ||
      apiError.value ||
      ((backgroundAudio.value || mixing.value) && fileGaveUp.value !== current.value.videoId)),
)
const audioSrc = (vid: string) => apiUrl(`/api/audio?videoId=${encodeURIComponent(vid)}`)

// iOS ignores `volume` on media elements; there the fade becomes a switch halfway
const canFade = (() => {
  const t = new Audio()
  t.volume = 0.5
  return t.volume === 0.5
})()
function setGain(el: HTMLAudioElement, g: number) {
  if (canFade) el.volume = Math.min(1, Math.max(0, (localVolume.value / 100) * g))
  el.muted = !canFade && g < 0.7
}

// iOS lets an element make sound only after it was started from a tap, and the
// song that fades in plays on the second element: start both on the first taps.
const SILENT = (() => {
  const n = 800
  const b = new Uint8Array(44 + n).fill(128, 44)
  const d = new DataView(b.buffer)
  const str = (at: number, t: string) => [...t].forEach((c, i) => d.setUint8(at + i, c.charCodeAt(0)))
  str(0, 'RIFF')
  d.setUint32(4, 36 + n, true)
  str(8, 'WAVEfmt ')
  ;[16, 0x00010001, 8000, 8000, 0x00080001].forEach((x, i) => d.setUint32(16 + i * 4, x, true))
  str(36, 'data')
  d.setUint32(40, n, true)
  return 'data:audio/wav;base64,' + btoa(String.fromCharCode(...b))
})()
const unlocked = new WeakSet<HTMLAudioElement>()
function unlockAudio() {
  for (const el of [audio, spare]) {
    if (unlocked.has(el) || out?.el === el) continue
    if (!el.paused) {
      unlocked.add(el)
      continue
    }
    const src = el.getAttribute('src')
    if (src && el === audio) {
      if (status.value === 'playing') el.play().catch(() => {})
      continue
    }
    if (!src) el.src = SILENT
    el.muted = true
    el.play()
      .then(() => {
        unlocked.add(el)
        if (el.getAttribute('src') === SILENT) {
          el.pause()
          el.removeAttribute('src')
          el.load()
        } else if (el === spare) {
          el.pause()
          el.currentTime = 0
        }
      })
      .catch(() => {})
      .finally(() => (el.muted = false))
  }
}
const UNLOCK_ON = ['touchend', 'click', 'keydown'] as const

function release(el: HTMLAudioElement) {
  el.pause()
  el.removeAttribute('src')
  el.load()
  el.playbackRate = 1
}

// --- crossfade ---
// The room says which song fades out (State.mix); this device does the fade.
// The incoming file is held at a fixed distance from where the outgoing file
// really is, not from the clock: that is what keeps the beats together.
let out: {
  el: HTMLAudioElement
  vid: string
  durMs: number
  outAt: number // outgoing position ...
  inAt: number // ... at which the incoming song is here
  ratio: number // incoming seconds per outgoing second
  rate: number // incoming playback speed
  since: number
  t0: number // 0 until both are playing
  fadeMs: number
} | null = null
let mixTimer: number | undefined
let mixSeekUntil = 0

function endMix() {
  window.clearInterval(mixTimer)
  if (!out) return
  release(out.el)
  out = null
  setGain(audio, 1)
}

function mixTick() {
  const o = out
  if (!o) return
  const m = room.state?.mix
  const now = Date.now()
  if ((m && m.videoId !== o.vid) || (!o.t0 && now - o.since > o.durMs + 4000)) return endMix()
  if (status.value !== 'playing') {
    if (!o.el.paused) o.el.pause()
    if (!audio.paused) audio.pause()
    if (o.t0) o.t0 += 50
    else o.since += 50
    return
  }
  if (o.el.paused && !o.el.ended) o.el.play().catch(() => {})
  if (audio.paused) audio.play().catch(() => {})
  const running = !audio.paused && audio.readyState >= 3 && !audio.seeking
  if (!o.t0) {
    if (running && (!m || m.startAt > 0)) {
      o.t0 = now
      const left = Number.isFinite(o.el.duration) ? (o.el.duration - o.el.currentTime) * 1000 - 100 : o.durMs
      o.fadeMs = Math.max(300, Math.min(o.durMs, left))
    } else {
      setGain(o.el, 1)
      setGain(audio, 0)
      return
    }
  }
  const t = (now - o.t0) / o.fadeMs
  if (t >= 1 || o.el.ended) return endMix()
  setGain(o.el, Math.cos((t * Math.PI) / 2))
  setGain(audio, Math.sin((t * Math.PI) / 2))
  if (!running) return
  const target = o.inAt + (o.el.currentTime - o.outAt) * o.ratio
  if (target < 0) return
  const err = audio.currentTime - target
  if (Math.abs(err) > 0.06 && now > mixSeekUntil) {
    audio.currentTime = target + 0.03
    mixSeekUntil = now + 700
  }
  // small errors are closed by speed: a seek would be heard
  const nudge = Math.abs(err) < 0.008 ? 0 : Math.max(-0.05, Math.min(0.05, -err * 1.2))
  audio.playbackRate = o.rate * (1 + nudge)
}

function startMix(el: HTMLAudioElement, vid: string) {
  const m = room.state!.mix!
  const c = room.state!.clock
  const outRate = m.clock.rate || 1
  const rate = c.rate || 1
  out = {
    el,
    vid,
    durMs: m.durMs,
    outAt: m.clock.pos + ((c.at - m.clock.at) / 1000) * outRate,
    inAt: c.pos,
    ratio: rate / outRate,
    rate,
    since: Date.now(),
    t0: 0,
    fadeMs: m.durMs,
  }
  mixSeekUntil = 0
  mixTimer = window.setInterval(mixTick, 50)
}

function preloadNext() {
  if (out) return
  const next = mixing.value ? (room.state?.queue[0]?.videoId ?? '') : ''
  if (next === spareVid || next === audioVid) return
  if (spareVid) release(spare)
  spareVid = next
  if (next) {
    spare.preload = 'auto'
    spare.src = audioSrc(next)
  }
}

function stopAudio() {
  window.clearTimeout(audioRetry)
  endMix()
  if (spareVid) {
    release(spare)
    spareVid = ''
  }
  if (audioVid) {
    release(audio)
    audioVid = ''
  }
  fileSounding.value = false
  audioLoading.value = false
}

// --- lock screen / notification controls for the file audio ---
// Only while the file is the sound on this device; the IFrame brings its own.
// The controls send the room commands, so they follow the same rules (locks,
// votes) as the buttons; the room state then drives the element.
let mediaVid = ''
function updateMediaSession() {
  if (!('mediaSession' in navigator)) return
  const ms = navigator.mediaSession
  const cur = current.value
  if (!wantAudio.value || !cur) {
    if (mediaVid) {
      mediaVid = ''
      ms.metadata = null
      ms.playbackState = 'none'
    }
    return
  }
  if (cur.videoId !== mediaVid) {
    mediaVid = cur.videoId
    ms.metadata = new MediaMetadata({
      title: cur.title,
      artist: cur.channel,
      album: 'Yoube Jam',
      artwork: cur.thumb ? [{ src: cur.thumb }] : [],
    })
  }
  ms.playbackState = status.value === 'playing' ? 'playing' : 'paused'
  if (cur.duration > 0) {
    try {
      ms.setPositionState({
        duration: cur.duration,
        playbackRate: room.state?.clock.rate || 1,
        position: Math.min(cur.duration, Math.max(0, expected())),
      })
    } catch {
      /* position outside the duration for a moment */
    }
  }
}

const mediaActions: [MediaSessionAction, MediaSessionActionHandler][] = [
  ['play', () => room.can('playback') && room.send('play')],
  ['pause', () => room.can('playback') && room.send('pause')],
  ['previoustrack', () => room.can('playback') && room.send('prev')],
  ['nexttrack', () => room.can('playback') && room.send('next')],
  ['seekto', (d) => room.can('playback') && d.seekTime != null && room.send('seek', { pos: d.seekTime })],
  ['seekbackward', (d) => room.can('playback') && room.send('seek', { pos: Math.max(0, expected() - (d.seekOffset ?? 10)) })],
  ['seekforward', (d) => room.can('playback') && room.send('seek', { pos: expected() + (d.seekOffset ?? 10) })],
]
function setMediaActions(on: boolean) {
  if (!('mediaSession' in navigator)) return
  for (const [a, h] of mediaActions) {
    try {
      navigator.mediaSession.setActionHandler(a, on ? h : null)
    } catch {
      /* action not supported on this browser */
    }
  }
}

function syncAudio() {
  if (!wantAudio.value) {
    audioFails = 0
    stopAudio()
    updateMediaSession()
    return
  }
  updateMediaSession()
  const vid = current.value!.videoId
  if (vid !== audioVid) {
    // a new song (or a retry): the host may still be downloading it, the request waits
    window.clearTimeout(audioRetry)
    endMix()
    const prev = audio
    const prevVid = audioVid
    const fade = room.state?.mix?.videoId === prevVid && !!prevVid && !prev.paused && prev.readyState >= 3
    const preloaded = spareVid === vid
    if (spareVid && !preloaded) release(spare)
    spareVid = ''
    if (fade || preloaded) {
      audio = spare
      spare = prev
    }
    if (fade) startMix(prev, prevVid)
    else if (preloaded && prevVid) release(prev)
    audioVid = vid
    fileSounding.value = false
    audioLoading.value = true
    setGain(audio, fade ? 0 : 1)
    if (!preloaded) audio.src = audioSrc(vid)
    else if (audio.readyState >= 1) {
      audio.currentTime = expected()
      audioSeekUntil = Date.now() + 1200
      if (audio.readyState >= 3) audioLoading.value = false
    }
    audio.playbackRate = room.state?.clock.rate || 1
    audio.play().catch(() => {})
    return
  }
  preloadNext()
  if (out) return // mixTick is in charge until the fade is over
  if (audio.readyState < 1) return // metadata not here yet; loadedmetadata continues
  setGain(audio, 1)
  const shouldPlay = status.value === 'playing'
  if (shouldPlay && audio.paused) audio.play().catch(() => {})
  if (!shouldPlay && !audio.paused) audio.pause()
  const rate = room.state?.clock.rate || 1
  if (audio.playbackRate !== rate) audio.playbackRate = rate
  if (Date.now() < audioSeekUntil || audio.seeking) return
  const drift = audio.currentTime - expected()
  if (Math.abs(drift) > (shouldPlay ? 0.5 : 0.3)) {
    audio.currentTime = expected()
    audioSeekUntil = Date.now() + 1200
  }
}

// both elements take both roles, so each handler asks which one it is
function onAudioEvent(e: Event) {
  const el = e.target as HTMLAudioElement
  if (el !== audio) {
    if (e.type === 'error' && el === spare && spareVid) spareVid = ''
    return
  }
  if (!audioVid) return // we just cleared it
  switch (e.type) {
    case 'loadedmetadata':
      audioFails = 0
      audio.currentTime = expected()
      audioSeekUntil = Date.now() + 1200
      syncAudio()
      break
    case 'canplay':
      audioLoading.value = false
      break
    case 'playing':
      fileSounding.value = true
      break
    case 'error':
      // the song changed under the request, or the host could not fetch it: try again a few times
      audioVid = ''
      fileSounding.value = false
      if (++audioFails > 3) {
        audioLoading.value = false
        if (embedError.value || apiError.value) {
          room.toast('Audio tidak bisa dimuat di perangkat ini', 'error')
        } else {
          fileGaveUp.value = current.value?.videoId ?? ''
          audioFails = 0
          if (!mixing.value) room.toast('Audio latar belum tersedia untuk lagu ini, diputar dari YouTube', 'error')
        }
        return
      }
      audioRetry = window.setTimeout(syncAudio, 2500)
  }
}
for (const el of [audio, spare]) {
  el.preload = 'auto'
  for (const t of ['loadedmetadata', 'canplay', 'playing', 'error']) el.addEventListener(t, onAudioEvent)
}
watch([wantAudio, () => current.value?.videoId], syncAudio, { flush: 'sync' })
// no host speaker: hearing the room means listening on this device, on by default
watch(() => room.state?.headless, (h) => h && autoListen(), { immediate: true })

function expected() {
  return room.positionAt(Date.now())
}

function applyAudio() {
  const v = videoEl.value
  if (v) {
    v.muted = !listening.value
    v.volume = Math.min(1, Math.max(0, localVolume.value / 100))
  }
  if (!player || !ready.value) return
  if (listening.value && (!wantAudio.value || (!fileSounding.value && !embedError.value))) {
    player.unMute()
    player.setVolume(localVolume.value)
  } else {
    player.mute()
  }
}

// Fetch the stream URL for the current video. The server may still be on the
// previous track for a moment (409), so retry briefly like lyrics do.
async function loadStream(vid: string) {
  streamAbort?.abort()
  const ac = (streamAbort = new AbortController())
  for (let i = 0; i < 4; i++) {
    const r = await fetchVideoUrl(vid, ac.signal)
    if (ac.signal.aborted || r.kind === 'aborted') return
    if (r.kind === 'ok') {
      if (current.value?.videoId === vid) streamUrl.value = r.url
      return
    }
    if (r.kind === 'none') return
    await new Promise((res) => setTimeout(res, 700))
    if (ac.signal.aborted) return
  }
}

watch(embedError, (e) => {
  const vid = current.value?.videoId
  if (e && vid) void loadStream(vid)
})

// same drift rules as the IFrame path
function syncStream() {
  const v = videoEl.value
  if (!v || !streamUrl.value) return
  const shouldPlay = status.value === 'playing'
  if (shouldPlay && v.paused) v.play().catch(() => {})
  if (!shouldPlay && !v.paused) v.pause()
  const rate = room.state?.clock.rate || 1
  if (v.playbackRate !== rate) v.playbackRate = rate
  if (Date.now() < seekCooldownUntil || v.readyState < 2 || v.seeking) return
  const drift = v.currentTime - expected()
  if (Math.abs(drift) > (shouldPlay ? 0.8 : 0.4)) {
    v.currentTime = expected()
    seekCooldownUntil = Date.now() + 1500
  }
}

function onStreamReady() {
  applyAudio()
  const v = videoEl.value
  if (v) v.currentTime = expected()
  seekCooldownUntil = Date.now() + 1500
  syncStream()
}

// stream URL expired or blocked: fall back to the thumbnail
function onStreamError() {
  streamUrl.value = ''
}

function sync() {
  if (!player || !ready.value) return
  const vid = current.value?.videoId ?? ''
  if (vid !== loadedId) {
    loadedId = vid
    embedError.value = false
    streamAbort?.abort()
    streamUrl.value = ''
    if (!vid) {
      player.stopVideo()
      return
    }
    applyAudio()
    player.loadVideoById({ videoId: vid, startSeconds: expected() })
    seekCooldownUntil = Date.now() + 2500
    return
  }
  if (embedError.value) {
    syncStream()
    return
  }
  if (!vid) return

  const st = player.getPlayerState()
  const shouldPlay = status.value === 'playing'
  if (shouldPlay && st !== YT.PlayerState.PLAYING && st !== YT.PlayerState.BUFFERING) player.playVideo()
  if (!shouldPlay && (st === YT.PlayerState.PLAYING || st === YT.PlayerState.BUFFERING)) player.pauseVideo()

  if (Date.now() < seekCooldownUntil || st === YT.PlayerState.BUFFERING) return
  const drift = player.getCurrentTime() - expected()
  if (Math.abs(drift) > (shouldPlay ? 0.8 : 0.4)) {
    player.seekTo(expected(), true)
    seekCooldownUntil = Date.now() + 1500
  }
}

// undocumented tapi stabil; preferensi akun YouTube bisa menyalakan caption otomatis
function killCaptions() {
  try {
    const p = player as unknown as { unloadModule(m: string): void; setOption(m: string, k: string, v: unknown): void }
    p.setOption('captions', 'track', {})
    p.unloadModule('captions')
  } catch {
    /* abaikan */
  }
}

onMounted(async () => {
  for (const t of UNLOCK_ON) document.addEventListener(t, unlockAudio, true)
  setMediaActions(true)
  try {
    const yt = await loadYouTube()
    if (!host.value) return
    player = new yt.Player(host.value, {
      width: '100%',
      height: '100%',
      playerVars: {
        autoplay: 1,
        controls: 0,
        disablekb: 1,
        fs: 0,
        iv_load_policy: 3,
        cc_load_policy: 0,
        playsinline: 1,
        rel: 0,
        mute: 1,
      },
      events: {
        onReady: () => {
          ready.value = true
          player!.mute()
          killCaptions()
          sync()
        },
        // modul captions dimuat belakangan per video, jadi unload lagi saat API/state berubah
        onApiChange: killCaptions,
        onStateChange: (e) => {
          if (e.data === YT.PlayerState.PLAYING) killCaptions()
        },
        onError: (e) => {
          // 2: bad id, 5: html5, 100: not found, 101/150: embedding disabled
          if ([2, 5, 100, 101, 150].includes(e.data as number)) embedError.value = true
        },
      },
    })
  } catch {
    apiError.value = true
  }
  timer = window.setInterval(() => {
    sync()
    syncAudio()
  }, 1000)
})

onBeforeUnmount(() => {
  for (const t of UNLOCK_ON) document.removeEventListener(t, unlockAudio, true)
  window.clearInterval(timer)
  stopAudio()
  updateMediaSession()
  setMediaActions(false)
  streamAbort?.abort()
  player?.destroy()
})

watch(
  () => [current.value?.videoId, status.value, room.state?.clock.at],
  () => {
    sync()
    syncAudio()
  },
)
watch([listening, localVolume, wantAudio, fileSounding], () => {
  applyAudio()
  syncAudio()
})
</script>

<template>
  <div class="relative aspect-video w-full overflow-hidden rounded-[22px] shadow-[0_24px_60px_-24px_rgb(0_0_0/0.8),inset_0_0_0_0.5px_rgb(255_255_255/0.1)] lg:rounded-[18px]" :class="current ? 'bg-black' : 'fill-glass'">
    <div class="absolute inset-0" :class="{ invisible: showFallback || useStream }">
      <div ref="host" class="h-full w-full" />
    </div>
    <video
      v-if="useStream"
      ref="videoEl"
      :src="streamUrl"
      class="absolute inset-0 h-full w-full object-contain"
      muted
      autoplay
      playsinline
      referrerpolicy="no-referrer"
      @loadedmetadata="onStreamReady"
      @error="onStreamError"
    />
    <!-- clicks go to our controls, not to the YouTube player -->
    <div class="absolute inset-0" />

    <div v-if="showFallback" class="absolute inset-0 flex items-center justify-center">
      <template v-if="current">
        <img :src="current.thumb" alt="" class="absolute inset-0 h-full w-full scale-110 object-cover opacity-50 blur-xl" />
        <div class="relative px-6 text-center text-sm text-white/85">
          <img :src="current.thumb" alt="" class="mx-auto mb-3 w-40 rounded-xl shadow-[0_12px_30px_-10px_rgb(0_0_0/0.7)]" />
          {{ apiError ? 'Video tidak bisa dimuat di perangkat ini.' : 'Video ini tidak bisa di-embed.' }}<br />
          {{ room.state?.headless ? 'Nyalakan "Dengar di sini" untuk mendengarnya.' : 'Audio tetap jalan di host.' }}
        </div>
      </template>
      <div v-else class="px-6 text-center text-white/60">
        <Icon name="music" :size="40" class="mx-auto mb-3" />
        <p class="text-sm">Nothing is playing. Search for a song and add it to the queue.</p>
      </div>
    </div>

    <div
      v-if="status === 'loading' && current && !showFallback"
      class="glass-clear absolute left-3 top-3 rounded-full px-3 py-1.5 text-xs font-medium text-white"
    >
      {{ room.state?.headless ? 'Memuat…' : 'Memuat di host…' }}
    </div>

  </div>
</template>
