<script setup lang="ts">
// Shows the current video in a YouTube IFrame, kept in sync with the host's
// mpv clock. Muted by default; "Listen here" plays sound on this device: from
// the IFrame, or, when YouTube cannot play the song here (or "keep playing in
// the background" is on), from the audio file the host serves (/api/audio).
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoom } from '../stores/room'
import { audioLoading, autoListen, listening, localVolume } from '../composables/listen'
import { apiUrl } from '../api/base'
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

// --- sound from the host's audio file, when the IFrame can't give it ---
// (embedding off, YouTube unreachable). The video stream above has no audio
// track, so this element is the only sound on such a song.
const audio = new Audio()
audio.preload = 'auto'
let audioVid = ''
let audioSeekUntil = 0
let audioFails = 0
let audioRetry: number | undefined
// the song whose file failed while it was only wanted for the background: the IFrame takes over
const fileGaveUp = ref('')
const wantAudio = computed(
  () =>
    listening.value &&
    !!current.value &&
    (embedError.value || apiError.value || (backgroundAudio.value && fileGaveUp.value !== current.value.videoId)),
)

function stopAudio() {
  window.clearTimeout(audioRetry)
  if (audioVid) {
    audio.pause()
    audio.removeAttribute('src')
    audio.load()
    audioVid = ''
  }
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
    audioVid = vid
    audioLoading.value = true
    audio.src = apiUrl(`/api/audio?videoId=${encodeURIComponent(vid)}`)
    audio.play().catch(() => {})
    return
  }
  if (audio.readyState < 1) return // metadata not here yet; loadedmetadata continues
  audio.volume = Math.min(1, Math.max(0, localVolume.value / 100))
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

audio.addEventListener('loadedmetadata', () => {
  audioFails = 0
  audio.currentTime = expected()
  audioSeekUntil = Date.now() + 1200
  syncAudio()
})
audio.addEventListener('canplay', () => (audioLoading.value = false))
audio.addEventListener('error', () => {
  if (!audioVid) return // we just cleared it
  // the song changed under the request, or the host could not fetch it: try again a few times
  audioVid = ''
  if (++audioFails > 3) {
    audioLoading.value = false
    if (embedError.value || apiError.value) {
      room.toast('Could not load the audio on this device', 'error')
    } else {
      fileGaveUp.value = current.value?.videoId ?? ''
      room.toast('Background audio is not available for this song, playing from YouTube', 'error')
    }
    return
  }
  audioRetry = window.setTimeout(syncAudio, 2500)
})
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
  if (listening.value && !wantAudio.value) {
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
watch([listening, localVolume, wantAudio], () => {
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
          {{ apiError ? 'The video cannot be loaded on this device.' : 'This video cannot be embedded.' }}<br />
          {{ room.state?.headless ? 'Turn on "Listen here" to hear it.' : 'Audio keeps playing on the host.' }}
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
      {{ room.state?.headless ? 'Loading…' : 'Loading on the host…' }}
    </div>

  </div>
</template>
