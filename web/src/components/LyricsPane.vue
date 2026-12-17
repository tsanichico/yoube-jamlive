<script setup lang="ts">
// Lyrics laid over the video frame (same 16:9 slot). The video underneath stays
// mounted and visible-sized so the synced IFrame never stops. Synced lyrics
// follow the room clock; tapping a line seeks (when playback isn't locked).
// In sync mode a tap instead says "this line is being sung now" and shifts the
// room's lyrics timing to match.
// docked (desktop "Sedang diputar" column): a block in the column instead of an
// overlay, with no backdrop of its own and smaller lines for the narrow width.
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { fmtOffset, useLyrics, useLyricsSync } from '../composables/lyrics'
import { useRoom } from '../stores/room'
import Icon from './Icon.vue'
import LyricsPicker from './LyricsPicker.vue'
import LyricsSyncBar from './LyricsSyncBar.vue'

defineProps<{ docked?: boolean }>()

const room = useRoom()
const lyr = useLyrics()
const { status, synced, plain, activeIndex, source, recordId, artist, track, videoId, offset, effectiveOffset } = lyr
const canSeek = computed(() => room.can('playback'))
// Changing the room's lyrics shares the playback lock.
const canChange = computed(() => room.can('playback') && !!videoId.value)
const pickerOpen = ref(false)

const sync = useLyricsSync(lyr)
const syncing = sync.active
const canSync = computed(() => canChange.value && status.value === 'ready' && synced.value.length > 0 && recordId.value > 0)
watch(canSync, (ok) => !ok && sync.close())
const canTap = computed(() => canSeek.value || syncing.value)

function onKey(ev: KeyboardEvent) {
  if (ev.key === 'Escape' && !pickerOpen.value) sync.close()
}
watch(syncing, (on) => {
  if (on) window.addEventListener('keydown', onKey)
  else window.removeEventListener('keydown', onKey)
})
onBeforeUnmount(() => window.removeEventListener('keydown', onKey))

function tap(t: number) {
  if (syncing.value) sync.tapLine(t)
  else seekTo(t + effectiveOffset.value)
}

const scroller = ref<HTMLDivElement>()
const lineEls: (HTMLElement | null)[] = []

const reduceMotion =
  typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches

// Reading on your own pauses auto-follow for a few seconds.
const PAUSE_MS = 4000
let pausedUntil = 0
let resumeTimer: number | undefined

function center(i: number, smooth: boolean) {
  const box = scroller.value
  const el = lineEls[i]
  if (!box || !el) return
  const top = el.offsetTop - (box.clientHeight - el.offsetHeight) / 2
  box.scrollTo({ top, behavior: smooth && !reduceMotion ? 'smooth' : 'auto' })
}

function follow(smooth = true) {
  if (activeIndex.value >= 0 && Date.now() >= pausedUntil) center(activeIndex.value, smooth)
}

function userScrolled() {
  pausedUntil = Date.now() + PAUSE_MS
  window.clearTimeout(resumeTimer)
  resumeTimer = window.setTimeout(() => follow(), PAUSE_MS + 50)
}

watch(activeIndex, () => follow())
// First paint of a track's lyrics: jump to the current line without animating.
watch(
  () => status.value === 'ready' && synced.value.length,
  async (ready) => {
    if (!ready) return
    await nextTick()
    pausedUntil = 0
    follow(false)
  },
)
onMounted(() => void nextTick(() => follow(false)))
onBeforeUnmount(() => window.clearTimeout(resumeTimer))

function seekTo(t: number) {
  if (canSeek.value) room.send('seek', { pos: t })
}

const skeleton = ['w-4/5', 'w-3/5', 'w-11/12', 'w-2/3', 'w-3/4']
</script>

<template>
  <div
    role="region"
    aria-label="Lyrics"
    data-no-drag
    class="overflow-hidden"
    :class="
      docked
        ? 'fill-glass relative flex min-h-0 flex-col rounded-[18px]'
        : 'absolute inset-0 z-10 rounded-[22px] bg-[#0b0a10]/90 shadow-[inset_0_0_0_0.5px_rgb(255_255_255/0.1)]'
    "
  >
    <!-- synced -->
    <div
      v-if="status === 'ready' && synced.length"
      ref="scroller"
      class="no-scrollbar relative overflow-y-auto overscroll-contain [-webkit-mask-image:linear-gradient(to_bottom,transparent,black_16%,black_84%,transparent)] [mask-image:linear-gradient(to_bottom,transparent,black_16%,black_84%,transparent)]"
      :class="docked ? 'min-h-0 flex-1 px-1' : 'h-full px-3'"
      @wheel.passive="userScrolled"
      @touchmove.passive="userScrolled"
      @keydown="userScrolled"
    >
      <div aria-hidden="true" class="h-[42%] shrink-0" />
      <button
        v-for="(l, i) in synced"
        :key="i"
        :ref="(el) => (lineEls[i] = el as HTMLElement | null)"
        type="button"
        class="block w-full rounded-[14px] px-3 text-left font-semibold leading-tight text-balance break-words transition-colors duration-200 ease-out"
        :class="[
          docked ? 'py-1.5 text-[17px] tracking-[-0.01em]' : 'py-2 text-[22px] tracking-[-0.02em]',
          i === activeIndex ? 'text-fg' : 'text-muted',
          canTap ? 'cursor-pointer hover:bg-white/[0.06] hover:text-fg' : 'cursor-default',
          syncing && i === activeIndex ? 'shadow-[inset_0_0_0_1px_rgb(255_255_255/0.18)]' : '',
        ]"
        :aria-current="i === activeIndex ? 'true' : undefined"
        :aria-disabled="!canTap"
        :aria-description="syncing ? 'Tap when this line is sung' : undefined"
        :tabindex="canTap ? 0 : -1"
        @click="tap(l.t)"
      >
        {{ l.text }}
      </button>
      <div aria-hidden="true" class="h-[42%] shrink-0" />
    </div>

    <!-- plain text (no trusted timestamps) -->
    <div
      v-else-if="status === 'ready'"
      class="no-scrollbar overflow-y-auto overscroll-contain"
      :class="docked ? 'min-h-0 flex-1 px-4 pb-5 pt-2' : 'h-full px-5 pb-8 pt-16'"
    >
      <p
        class="whitespace-pre-line text-balance break-words font-medium leading-relaxed text-fg"
        :class="docked ? 'text-[15px]' : 'text-[18px]'"
      >
        {{ plain }}
      </p>
    </div>

    <!-- loading: skeleton lines, not a spinner -->
    <div
      v-else-if="status === 'loading'"
      class="flex flex-col justify-center gap-4 px-6"
      :class="docked ? 'min-h-0 flex-1' : 'h-full'"
      aria-busy="true"
      aria-label="Loading lyrics"
    >
      <span
        v-for="(w, i) in skeleton"
        :key="i"
        class="block h-6 animate-pulse rounded-full bg-white/10"
        :class="w"
        :style="{ animationDelay: i * 120 + 'ms' }"
      />
    </div>

    <!-- empty / not found -->
    <div
      v-else
      class="flex flex-col items-center justify-center gap-2 text-center"
      :class="docked ? 'min-h-0 flex-1 px-4 py-4' : 'h-full px-8'"
    >
      <Icon name="lyrics" :size="28" class="text-muted" />
      <p class="text-[17px] font-semibold">
        {{ status === 'idle' ? 'No song yet' : source === 'none' ? 'Marked as having no lyrics' : 'Lyrics not found' }}
      </p>
      <p class="max-w-[28ch] text-[13px] text-muted">
        {{
          status === 'idle'
            ? 'Play a song first to see its lyrics.'
            : source === 'none'
              ? 'Someone in the room marked this song as having no lyrics.'
              : 'This song is not on LRCLIB yet, or the video title is too different.'
        }}
      </p>
      <button
        v-if="status === 'none' && canChange"
        class="press fill-glass mt-2 flex h-11 items-center gap-2 rounded-full px-4 text-[13px] font-medium text-fg hover:bg-white/[0.12]"
        @click="pickerOpen = true"
      >
        <Icon name="search" :size="16" />
        Search for lyrics yourself
      </button>
    </div>

    <!-- top-left, sync mode: what a tap does now -->
    <p
      v-if="syncing"
      class="flex h-8 items-center rounded-full bg-white/[0.07] px-3 text-[12px] font-medium text-fg shadow-[inset_0_0_0_0.5px_rgb(255_255_255/0.1)]"
      :class="docked ? 'order-first mx-2 mt-2 shrink-0 self-start' : 'absolute left-3 top-3 max-w-[calc(100%-5rem)]'"
    >
      Tap the line being sung
    </p>

    <!-- top-left: change the room's lyrics, sync them, plain-only note -->
    <!-- docked sits inside the column's glass, so its buttons are quiet text, never a second glass -->
    <div
      v-else-if="status === 'ready'"
      class="flex flex-wrap items-center"
      :class="docked ? 'order-first shrink-0 gap-0.5 px-1 pt-1' : 'absolute left-3 top-3 max-w-[calc(100%-5rem)] gap-2'"
    >
      <button
        v-if="canChange"
        class="press flex h-11 items-center gap-1.5 rounded-full pl-3 pr-4 text-[13px] font-medium"
        :class="docked ? 'text-muted hover:bg-white/10 hover:text-fg' : 'glass-clear text-fg hover:bg-white/[0.12]'"
        :title="source === 'manual' ? 'Picked manually: ' + artist + ' – ' + track : 'Wrong lyrics? Pick the right ones'"
        @click="pickerOpen = true"
      >
        <Icon name="edit" :size="16" />
        Change lyrics
      </button>
      <button
        v-if="canSync"
        class="press flex h-11 items-center gap-1.5 rounded-full pl-3 pr-4 text-[13px] font-medium"
        :class="docked ? 'text-muted hover:bg-white/10 hover:text-fg' : 'glass-clear text-fg hover:bg-white/[0.12]'"
        :title="offset ? 'Lyrics timing shifted ' + fmtOffset(offset) : 'Highlighted line off? Shift the timing'"
        @click="sync.open()"
      >
        <Icon name="timer" :size="16" />
        Sync
        <span v-if="offset" class="tabular-nums text-muted">{{ fmtOffset(offset) }}</span>
      </button>
      <span
        v-if="!synced.length"
        class="flex h-8 items-center rounded-full px-3 text-[12px] font-medium text-muted"
        :class="docked ? '' : 'fill-glass'"
      >
        No timestamps
      </span>
    </div>

    <Transition
      enter-from-class="translate-y-2 opacity-0"
      leave-to-class="translate-y-2 opacity-0"
      enter-active-class="transition duration-300 ease-[cubic-bezier(0.16,1,0.3,1)]"
      leave-active-class="transition duration-150 ease-out"
    >
      <LyricsSyncBar
        v-if="syncing"
        data-esc-owner
        :flat="docked"
        :value="effectiveOffset"
        @step="sync.step"
        @reset="sync.reset"
        @close="sync.close()"
      />
    </Transition>

    <LyricsPicker
      :open="pickerOpen"
      :video-id="videoId"
      :current-id="recordId"
      :source="source"
      :artist="artist"
      :track="track"
      @close="pickerOpen = false"
    />
  </div>
</template>
