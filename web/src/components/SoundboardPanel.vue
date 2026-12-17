<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { fetchSounds, fmtDuration, type Sound } from '../composables/sounds'
import { useRoom } from '../stores/room'
import Icon from './Icon.vue'

const room = useRoom()
const canPlay = computed(() => room.can('sound'))

const q = ref('')
const sounds = ref<Sound[]>([])
const loading = ref(true)
const failed = ref(false)
// the query the shown list answers, so the heading never lies mid-typing
const shownQuery = ref('')

let timer: number | undefined
let ctrl: AbortController | undefined

async function load(query: string) {
  ctrl?.abort()
  ctrl = new AbortController()
  const mine = ctrl
  loading.value = true
  failed.value = false
  try {
    const list = await fetchSounds(query, mine.signal)
    if (mine.signal.aborted) return
    sounds.value = list
    shownQuery.value = query
    scheduleRefill(query, list)
  } catch {
    if (mine.signal.aborted) return
    failed.value = true
  } finally {
    if (ctrl === mine) loading.value = false
  }
}

// the host measures durations in the background; ask once more for the rest
let refill: number | undefined
function scheduleRefill(query: string, list: Sound[]) {
  window.clearTimeout(refill)
  if (list.every((s) => s.duration)) return
  refill = window.setTimeout(async () => {
    try {
      const next = await fetchSounds(query)
      if (shownQuery.value === query) sounds.value = next
    } catch {
      /* keep what we have */
    }
  }, 5000)
}

watch(q, (v) => {
  window.clearTimeout(timer)
  timer = window.setTimeout(() => load(v.trim()), 400)
})
function searchNow() {
  window.clearTimeout(timer)
  load(q.value.trim())
}
onMounted(() => load(''))
onBeforeUnmount(() => {
  window.clearTimeout(timer)
  window.clearTimeout(refill)
  ctrl?.abort()
})

// buttons that were just pressed, shown as "terkirim" for a moment
const sent = ref(new Set<string>())
const timers = new Map<string, number>()
function press(s: Sound) {
  if (!canPlay.value) return
  room.send('sound.play', { path: s.path, title: s.title })
  sent.value = new Set(sent.value).add(s.path)
  window.clearTimeout(timers.get(s.path))
  timers.set(
    s.path,
    window.setTimeout(() => {
      const next = new Set(sent.value)
      next.delete(s.path)
      sent.value = next
      timers.delete(s.path)
    }, 900),
  )
}
onBeforeUnmount(() => timers.forEach((t) => window.clearTimeout(t)))

function stopAll() {
  room.send('sound.stop')
}

const heading = computed(() => (shownQuery.value ? `Results for “${shownQuery.value}”` : 'Trending'))
</script>

<template>
  <div class="space-y-3">
    <div class="relative" role="search">
      <Icon name="search" :size="18" class="pointer-events-none absolute left-4 top-1/2 -translate-y-1/2 text-muted" />
      <input
        v-model="q"
        type="search"
        enterkeyhint="search"
        aria-label="Search sounds"
        placeholder="Search sounds, e.g. vine boom"
        class="fill-glass h-12 w-full rounded-full pl-11 pr-4 text-[16px] outline-none transition-shadow placeholder:text-muted focus:shadow-[inset_0_0_0_1.5px_rgb(255_255_255/0.7)] focus-visible:outline-none"
        @keydown.enter.prevent="searchNow"
      />
    </div>

    <p v-if="!canPlay" class="flex items-center gap-1 px-1 text-[13px] text-muted">
      <Icon name="lock" :size="12" /> The host locked the soundboard.
    </p>
    <div v-else class="flex items-center gap-2 px-1">
      <p class="min-w-0 flex-1 text-[13px] text-muted">Sounds play on the host speaker, along with the music.</p>
      <button
        v-if="room.isHost"
        type="button"
        class="press flex h-9 shrink-0 items-center gap-1.5 rounded-full bg-white/[0.07] px-3.5 text-[13px] font-medium text-muted hover:bg-white/10 hover:text-fg"
        aria-label="Stop all soundboard sounds"
        @click="stopAll"
      >
        <Icon name="stop" :size="12" /> Stop
      </button>
    </div>

    <div v-if="loading && !sounds.length" class="grid grid-cols-2 gap-2 sm:max-lg:grid-cols-3 lg:grid-cols-[repeat(auto-fill,minmax(10rem,1fr))]" aria-busy="true" aria-label="Loading sounds">
      <div v-for="i in 8" :key="i" class="h-[72px] animate-pulse rounded-[18px] bg-white/[0.08]" />
    </div>

    <div v-else-if="failed" class="fill-glass flex items-center gap-3 rounded-[18px] p-3">
      <p class="min-w-0 flex-1 text-sm text-muted">Could not load the sound list. Check the host's internet connection.</p>
      <button
        class="press h-9 shrink-0 rounded-full bg-white/[0.07] px-3.5 text-[13px] font-medium text-muted hover:bg-white/10 hover:text-fg"
        @click="load(q.trim())"
      >
        Try again
      </button>
    </div>

    <template v-else>
      <h2 class="px-1 text-[15px] font-semibold">{{ heading }}</h2>
      <p v-if="!sounds.length" class="px-1 text-[13px] text-muted">No sounds for “{{ shownQuery }}”. Try another word.</p>
      <ul
        v-else
        class="grid grid-cols-2 gap-2 transition-opacity sm:max-lg:grid-cols-3 lg:grid-cols-[repeat(auto-fill,minmax(10rem,1fr))]"
        :class="loading ? 'opacity-60' : ''"
        :aria-busy="loading"
      >
        <li v-for="s in sounds" :key="s.path" class="contents">
          <button
            type="button"
            class="press fill-glass group relative flex min-h-[72px] items-center gap-2.5 rounded-[18px] p-3 text-left transition-shadow hover:bg-white/[0.12] disabled:opacity-40"
            :class="sent.has(s.path) ? 'shadow-[inset_0_0_0_1.5px_rgb(var(--accent-rgb)/0.9)]' : ''"
            :disabled="!canPlay"
            :aria-label="`Play sound ${s.title}`"
            @click="press(s)"
          >
            <span
              class="grid size-8 shrink-0 place-items-center rounded-full bg-white/10 text-muted transition-colors group-hover:text-fg"
              :class="sent.has(s.path) ? '!text-accent' : ''"
            >
              <Icon :name="sent.has(s.path) ? 'check' : 'play'" :size="14" />
            </span>
            <span class="min-w-0">
              <span class="block break-words text-[14px] font-medium leading-snug">{{ s.title }}</span>
              <span v-if="s.duration" class="block text-[12px] tabular-nums text-muted">{{ fmtDuration(s.duration) }}</span>
            </span>
          </button>
        </li>
      </ul>
    </template>
  </div>
</template>
