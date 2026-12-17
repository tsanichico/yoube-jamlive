<script setup lang="ts">
// "Ganti lirik": search LRCLIB through the host and pick the right record for
// the whole room. The field starts with the server's best guess and its hits;
// editing it and pressing Cari searches again. The choice is sent as an LRCLIB
// id only (WS lyrics.set); the host fetches the text itself.
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { searchLyrics, type LyricCandidate, type LyricsSource } from '../api/lyrics'
import type { LyricsMode } from '../api/protocol'
import { useRoom } from '../stores/room'
import { fmtTime } from '../util'
import Icon from './Icon.vue'

const props = defineProps<{
  open: boolean
  videoId: string
  currentId: number
  source: LyricsSource
  artist: string
  track: string
}>()
const emit = defineEmits<{ close: [] }>()

const room = useRoom()
const q = ref('')
const results = ref<LyricCandidate[]>([])
const state = ref<'idle' | 'loading' | 'ready' | 'error' | 'busy'>('idle')
const searched = ref('') // query the shown results belong to
const input = ref<HTMLInputElement | null>(null)

// The choice waits for the server's lyricsChanged (or an error toast).
const PENDING_MS = 12000
const pending = ref<{ mode: LyricsMode; id: number } | null>(null)
let pendingTimer: number | undefined

let ctl: AbortController | null = null
let opener: HTMLElement | null = null

async function run(query: string) {
  ctl?.abort()
  ctl = new AbortController()
  state.value = 'loading'
  const out = await searchLyrics(props.videoId, query, ctl.signal)
  if (out.kind === 'aborted') return
  if (out.kind === 'stale') return emit('close') // the song moved on
  if (out.kind === 'busy' || out.kind === 'error') {
    state.value = out.kind
    return
  }
  if (!query) q.value = out.query
  searched.value = out.query
  results.value = out.results
  state.value = 'ready'
}

function submit() {
  const query = q.value.trim()
  if (query) void run(query)
}

function choose(mode: LyricsMode, id = 0) {
  if (pending.value) return
  pending.value = { mode, id }
  window.clearTimeout(pendingTimer)
  pendingTimer = window.setTimeout(() => (pending.value = null), PENDING_MS)
  room.send('lyrics.set', { videoId: props.videoId, mode, id })
}

const settled = () => {
  window.clearTimeout(pendingTimer)
  pending.value = null
}
// Success: the server broadcasts lyricsChanged for this video.
watch(
  () => room.lyricsRev,
  (rev) => {
    if (pending.value && rev.videoId === props.videoId) {
      settled()
      emit('close')
    }
  },
)
// Failure (lock, LRCLIB, too fast) arrives as an error toast.
watch(
  () => room.toasts.at(-1),
  (t, old) => {
    if (pending.value && t && t.id !== old?.id && t.kind === 'error') settled()
  },
)
watch(
  () => props.videoId,
  () => props.open && emit('close'),
)

function onKey(ev: KeyboardEvent) {
  if (ev.key === 'Escape') emit('close')
}
watch(
  () => props.open,
  async (o) => {
    if (o) {
      opener = document.activeElement as HTMLElement | null
      window.addEventListener('keydown', onKey)
      q.value = ''
      results.value = []
      searched.value = ''
      settled()
      void run('')
      await nextTick()
      input.value?.focus({ preventScroll: true })
    } else {
      window.removeEventListener('keydown', onKey)
      ctl?.abort()
      settled()
      opener?.focus?.({ preventScroll: true })
    }
  },
  { immediate: true },
)
onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKey)
  ctl?.abort()
  window.clearTimeout(pendingTimer)
})

const nowLine = computed(() => {
  if (props.source === 'none') return 'Now: marked as having no lyrics'
  if (!props.currentId) return 'Now: no lyrics found yet'
  const what = [props.artist, props.track].filter(Boolean).join(' – ')
  return (props.source === 'manual' ? 'Now (picked manually): ' : 'Now (automatic): ') + what
})

function diffLabel(c: LyricCandidate): string {
  if (!c.duration || c.diff === 0) return ''
  const s = Math.round(Math.abs(c.diff))
  if (s === 0) return 'same length'
  return (c.diff > 0 ? '+' : '−') + s + ' s'
}

const busy = computed(() => pending.value !== null)
</script>

<template>
  <Teleport to="body">
    <Transition
      enter-from-class="opacity-0"
      leave-to-class="opacity-0"
      enter-active-class="transition duration-300"
      leave-active-class="transition duration-200"
    >
      <div
        v-if="open"
        class="fixed inset-0 z-50 flex items-end justify-center bg-black/50 p-3 sm:items-center sm:p-6"
        @click.self="emit('close')"
      >
        <div
          class="glass-thick flex max-h-[min(40rem,calc(100dvh-1.5rem))] w-full max-w-xl flex-col overflow-hidden rounded-[28px]"
          role="dialog"
          aria-modal="true"
          aria-labelledby="lyrics-picker-title"
        >
          <header class="flex items-start gap-3 px-5 pb-3 pt-5">
            <div class="min-w-0 flex-1">
              <h2 id="lyrics-picker-title" class="text-[20px] font-semibold tracking-[-0.015em]">Change lyrics</h2>
              <p class="mt-0.5 text-balance break-words text-[13px] text-muted">{{ nowLine }}</p>
            </div>
            <button
              class="press -mr-2 -mt-1 flex h-11 w-11 shrink-0 items-center justify-center rounded-full text-muted hover:bg-white/10 hover:text-fg"
              aria-label="Close"
              @click="emit('close')"
            >
              <Icon name="x" :size="20" />
            </button>
          </header>

          <form class="flex gap-2 px-5 pb-3" role="search" @submit.prevent="submit">
            <label class="relative min-w-0 flex-1">
              <Icon name="search" :size="18" class="pointer-events-none absolute left-4 top-1/2 -translate-y-1/2 text-muted" />
              <input
                ref="input"
                v-model="q"
                type="search"
                enterkeyhint="search"
                maxlength="100"
                placeholder="Artist and song title"
                aria-label="Search lyrics on LRCLIB"
                class="fill-glass h-12 w-full rounded-full pl-11 pr-4 text-[16px] outline-none placeholder:text-muted focus:shadow-[inset_0_0_0_1.5px_rgb(255_255_255/0.7)] focus-visible:outline-none"
              />
            </label>
            <button
              type="submit"
              class="press h-12 shrink-0 rounded-full bg-accent-fill px-5 text-[15px] font-semibold text-accent-fg shadow-[inset_0_1px_0_rgb(255_255_255/0.3)] disabled:opacity-40"
              :disabled="!q.trim() || state === 'loading'"
            >
              Search
            </button>
          </form>

          <div class="min-h-0 flex-1 overflow-y-auto overscroll-contain px-3 pb-2" :aria-busy="state === 'loading'">
            <!-- loading -->
            <div v-if="state === 'loading'" class="space-y-1 px-2 py-1" aria-label="Searching lyrics">
              <div v-for="i in 4" :key="i" class="flex items-center gap-3 py-2.5">
                <div class="min-w-0 flex-1 space-y-2">
                  <span class="block h-4 w-3/5 animate-pulse rounded-full bg-white/10" :style="{ animationDelay: i * 120 + 'ms' }" />
                  <span class="block h-3 w-2/5 animate-pulse rounded-full bg-white/[0.07]" :style="{ animationDelay: i * 120 + 'ms' }" />
                </div>
              </div>
            </div>

            <!-- error / rate limited -->
            <div v-else-if="state === 'error' || state === 'busy'" class="flex flex-col items-center gap-3 px-6 py-10 text-center">
              <p class="text-[15px] font-medium">
                {{ state === 'busy' ? 'Too fast. Wait a moment, then search again.' : 'Could not reach LRCLIB.' }}
              </p>
              <button
                class="press fill-glass h-9 rounded-full px-4 text-[13px] font-medium text-muted hover:text-fg"
                @click="q.trim() ? submit() : run('')"
              >
                Try again
              </button>
            </div>

            <!-- no hits -->
            <div v-else-if="state === 'ready' && !results.length" class="px-6 py-10 text-center">
              <p class="text-[15px] font-medium">No results for “{{ searched }}”</p>
              <p class="mx-auto mt-1 max-w-[34ch] text-[13px] text-muted">Try just the title, or another spelling of the artist's name.</p>
            </div>

            <!-- results -->
            <ul v-else-if="state === 'ready'" class="space-y-0.5" aria-label="Lyrics results">
              <li v-for="c in results" :key="c.id">
                <button
                  class="press flex w-full items-center gap-3 rounded-[18px] px-3 py-2.5 text-left hover:bg-white/[0.06] disabled:cursor-default"
                  :class="c.id === currentId && source === 'manual' ? 'bg-white/[0.06]' : ''"
                  :disabled="busy"
                  :aria-current="c.id === currentId && source !== 'none' ? 'true' : undefined"
                  @click="choose('pick', c.id)"
                >
                  <div class="min-w-0 flex-1">
                    <p class="break-words text-[15px] font-medium leading-snug">{{ c.track }}</p>
                    <p class="mt-0.5 break-words text-[13px] text-muted">
                      {{ c.artist }}<template v-if="c.album"> · {{ c.album }}</template>
                    </p>
                    <p class="mt-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-[12px] font-medium tabular-nums text-muted">
                      <span
                        class="rounded-full px-2 py-0.5"
                        :class="c.synced ? 'bg-white/[0.14] text-fg' : 'fill-glass text-muted'"
                      >
                        {{ c.synced ? 'Synced' : 'Text only' }}
                      </span>
                      <span v-if="c.duration">{{ fmtTime(c.duration) }}</span>
                      <span v-if="diffLabel(c)" class="text-faint">{{ diffLabel(c) }}</span>
                    </p>
                  </div>
                  <span class="flex h-11 w-11 shrink-0 items-center justify-center">
                    <span
                      v-if="pending?.mode === 'pick' && pending.id === c.id"
                      class="h-5 w-5 animate-spin rounded-full border-2 border-white/25 border-t-white"
                      aria-label="Saving"
                    />
                    <Icon
                      v-else-if="c.id === currentId && source !== 'none'"
                      name="check"
                      :size="20"
                      class="text-accent"
                      aria-label="In use now"
                    />
                  </span>
                </button>
              </li>
            </ul>
          </div>

          <footer class="flex flex-wrap items-center gap-2 border-t border-line px-5 py-3">
            <p class="mr-auto text-[12px] text-faint">Applies to everyone in the room. Source: LRCLIB.</p>
            <button
              class="press fill-glass h-11 rounded-full px-4 text-[13px] font-medium text-muted hover:text-fg disabled:opacity-40"
              :disabled="busy || source === 'none'"
              @click="choose('none')"
            >
              {{ pending?.mode === 'none' ? 'Saving…' : 'No lyrics' }}
            </button>
            <button
              class="press fill-glass h-11 rounded-full px-4 text-[13px] font-medium text-muted hover:text-fg disabled:opacity-40"
              :disabled="busy || source === 'auto'"
              @click="choose('auto')"
            >
              {{ pending?.mode === 'auto' ? 'Saving…' : 'Back to automatic' }}
            </button>
          </footer>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>
