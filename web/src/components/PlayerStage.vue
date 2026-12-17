<script setup lang="ts">
// The one and only player. It is mounted once and never moves in the DOM, so
// the synced IFrame and "Dengar di sini" never stop; only its classes change:
// - sheet (phones): a full-screen glass sheet that slides off-screen when closed;
// - column (desktop): the "Sedang diputar" glass column on the right;
// - theater (desktop): the same element spanning the page's place, video large.
// Never wrap VideoPane in v-if, a keyed element or a Teleport.
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { reducedMotion } from '../composables/festive'
import { barsOn } from '../composables/spectrum'
import { loadLyricsInfo, lyricsAvailable, showLyrics } from '../composables/lyrics'
import { useMedia } from '../composables/media'
import AmbientBackdrop from './AmbientBackdrop.vue'
import BpmTag from './BpmTag.vue'
import ChristmasGrove from './ChristmasGrove.vue'
import FestiveTrim from './FestiveTrim.vue'
import Icon from './Icon.vue'
import LyricsPane from './LyricsPane.vue'
import MarqueeText from './MarqueeText.vue'
import ListenControl from './ListenControl.vue'
import { useRoom } from '../stores/room'
import { fmtTime } from '../util'
import NowPlaying from './NowPlaying.vue'
import NowPlayingInfo from './NowPlayingInfo.vue'
import SpectrumBars from './SpectrumBars.vue'
import UpNextList from './UpNextList.vue'
import VideoPane from './VideoPane.vue'
import VolumeControl from './VolumeControl.vue'

const props = defineProps<{ sheet: boolean; open: boolean; theater: boolean }>()
const emit = defineEmits<{ close: []; queue: []; theater: [on: boolean] }>()
const room = useRoom()
const upNext = computed(() => room.state?.queue[0] ?? null)
const queueLen = computed(() => room.state?.queue.length ?? 0)
const christmas = computed(() => !!room.state?.christmas)

const lyricsOpen = computed(() => showLyrics.value && lyricsAvailable.value)
onMounted(loadLyricsInfo)

// Desktop column: what fits under the video and the song's info. The lyrics
// come first (the listener asked for them), then the coming songs, then the
// trees. The sizes are estimates in px; the column scrolls if a long title
// proves them wrong.
const isXl = useMedia('(min-width: 1280px)')
const vh = ref(window.innerHeight)
const onResize = () => (vh.value = window.innerHeight)
window.addEventListener('resize', onResize)
const LYRICS_MIN = 200 // the pane's min height plus its gap
const GROVE = 128
const BARS = 52 // the bar visualizer and its gap
const ROW = 52 // one coming song
const free = computed(() => {
  const column = vh.value - (isXl.value ? 136 : 124) // page padding and the player bar
  const video = ((isXl.value ? 396 : 276) * 9) / 16
  // top padding, title row, video, the song's info (two-line title), gaps
  return column - ((christmas.value ? 32 : 8) + 48 + video + 16 + 100 + 16 + 12) - (lyricsOpen.value ? LYRICS_MIN : 0) - (barsOn.value ? BARS : 0)
})
// the trees stand at the foot of the column (never under a wide video), and
// only where one coming song still fits above them
const grove = computed(
  () => !props.sheet && !props.theater && isXl.value && christmas.value && free.value - 88 >= GROVE,
)
const upNextMax = computed(() => {
  const rows = Math.floor((free.value - (grove.value ? GROVE : 0) - 50) / ROW)
  // with the lyrics open a short screen keeps only the list's heading
  return Math.max(lyricsOpen.value ? 0 : 1, Math.min(lyricsOpen.value ? 3 : 5, rows))
})
// where not even that heading fits beside the lyrics, the list gives way to them
const listFits = computed(() => !lyricsOpen.value || free.value >= 0)

const closeBtn = ref<HTMLButtonElement>()
const hidden = computed(() => props.sheet && !props.open)

// theater on/off: the stage settles into its new place
const root = ref<HTMLElement>()
watch(
  () => props.theater,
  () => {
    if (props.sheet || reducedMotion.value) return
    root.value?.animate(
      [
        { opacity: 0.35, transform: 'scale(0.985)' },
        { opacity: 1, transform: 'none' },
      ],
      { duration: 360, easing: 'cubic-bezier(0.32, 0.72, 0, 1)' },
    )
  },
  { flush: 'post' },
)

// --- drag down to dismiss ---
const dy = ref(0)
let startY = 0
let startT = 0
let dragging = false
function down(e: PointerEvent) {
  if (!props.sheet || e.button !== 0) return
  if ((e.target as HTMLElement).closest('input, a, [data-no-drag]')) return
  if (e.currentTarget !== e.target && (e.target as HTMLElement).closest('button')) return
  dragging = true
  startY = e.clientY
  startT = performance.now()
  ;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
}
function move(e: PointerEvent) {
  if (dragging) dy.value = Math.max(0, e.clientY - startY)
}
function up() {
  if (!dragging) return
  dragging = false
  const v = dy.value / Math.max(1, performance.now() - startT) // px/ms
  if (dy.value > 140 || (dy.value > 40 && v > 0.6)) emit('close')
  dy.value = 0
}

function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape') emit('close')
}
watch(
  () => props.sheet && props.open,
  async (on) => {
    document.documentElement.style.overflow = on ? 'hidden' : ''
    if (on) {
      window.addEventListener('keydown', onKey)
      await nextTick()
      closeBtn.value?.focus({ preventScroll: true })
    } else window.removeEventListener('keydown', onKey)
  },
)
onBeforeUnmount(() => {
  window.removeEventListener('resize', onResize)
  window.removeEventListener('keydown', onKey)
  document.documentElement.style.overflow = ''
})
</script>

<template>
  <section
    ref="root"
    :aria-label="sheet ? 'Player' : undefined"
    :aria-labelledby="sheet ? undefined : 'stage-title'"
    :role="sheet && open ? 'dialog' : undefined"
    :aria-modal="sheet && open ? 'true' : undefined"
    :aria-hidden="hidden ? 'true' : undefined"
    :inert="hidden ? true : undefined"
    :class="
      sheet
        ? [
            'fixed inset-0 z-40 overflow-hidden rounded-t-[28px] shadow-[0_-20px_60px_-20px_rgb(0_0_0/0.8),inset_0_1px_0_rgb(255_255_255/0.16)]',
            dy ? '' : 'transition-transform duration-500 ease-glass',
            open ? '' : 'translate-y-[105%]',
          ]
        : 'glass relative flex min-h-0 flex-col overflow-hidden rounded-[28px]'
    "
    :style="dy ? { transform: `translateY(${dy}px)` } : undefined"
  >
    <AmbientBackdrop v-if="sheet" contained :active="open" />
    <FestiveTrim v-if="!sheet" cap lights />
    <div
      :class="
        sheet
          ? 'relative flex h-full flex-col overflow-y-auto overscroll-contain px-5 pb-[calc(env(safe-area-inset-bottom)+1.5rem)] pt-[env(safe-area-inset-top)]'
          : [
              'flex min-h-0 flex-1 flex-col overflow-y-auto px-3 pb-3',
              christmas ? 'pt-8' : 'pt-2',
              grove ? '[mask-image:linear-gradient(to_bottom,#000_calc(100%-1.25rem),transparent)]' : '',
            ]
      "
    >
      <!-- sheet grabber: drag down or tap to close -->
      <div
        v-if="sheet"
        class="flex shrink-0 touch-none flex-col items-center pb-2 pt-2"
        @pointerdown="down"
        @pointermove="move"
        @pointerup="up"
        @pointercancel="up"
      >
        <span class="h-1.5 w-10 rounded-full bg-white/30" />
        <div class="mt-1 flex w-full items-center">
          <button
            ref="closeBtn"
            class="press -ml-2 flex h-11 w-11 items-center justify-center rounded-full text-muted hover:bg-white/10 hover:text-fg"
            aria-label="Close the player"
            @click="emit('close')"
          >
            <Icon name="chevronDown" :size="26" />
          </button>
        </div>
      </div>
      <!-- desktop: the column's title. It also leaves Santa room to land on the video below -->
      <div v-else class="flex h-11 shrink-0 items-center justify-between gap-2 pl-2">
        <h2 id="stage-title" class="text-[17px] font-semibold">Now playing</h2>
        <button
          class="press flex h-11 w-11 items-center justify-center rounded-full text-muted hover:bg-white/10 hover:text-fg"
          :aria-label="theater ? 'Shrink the video' : 'Enlarge the video'"
          :title="theater ? 'Shrink the video (Esc)' : 'Enlarge the video'"
          @click="emit('theater', !theater)"
        >
          <Icon :name="theater ? 'shrink' : 'expand'" :size="20" />
        </button>
      </div>

      <div
        class="w-full"
        :class="
          sheet
            ? 'mx-auto flex flex-1 flex-col gap-6 pt-2'
            : theater
              ? [
                  'mx-auto grid min-h-0 flex-1 content-start gap-x-4 gap-y-4 pt-1',
                  lyricsOpen ? 'grid-cols-[minmax(0,1fr)_300px] grid-rows-[auto_minmax(0,1fr)]' : 'grid-cols-1',
                ]
              : 'flex min-h-0 flex-1 flex-col gap-4 pt-1'
        "
      >
        <div
          class="relative"
          :class="[
            sheet
              ? 'mx-auto w-full'
              : theater
                ? 'col-start-1 row-start-1 mx-auto w-[min(100%,calc((100dvh-22rem)*16/9))]'
                : 'w-full shrink-0',
            sheet && !lyricsOpen ? 'touch-none' : '',
          ]"
          @pointerdown="down"
          @pointermove="move"
          @pointerup="up"
          @pointercancel="up"
        >
          <!-- Santa lands on the top edge of this box -->
          <div data-santa-pad>
            <VideoPane />
          </div>
          <LyricsPane v-if="lyricsOpen && sheet" />
          <button
            v-if="lyricsAvailable && sheet"
            data-no-drag
            class="press absolute right-3 top-3 z-20 flex h-11 w-11 items-center justify-center rounded-full"
            :class="showLyrics ? 'bg-white text-[#16141c] shadow-[0_6px_16px_-8px_rgb(0_0_0/0.6)]' : 'glass-clear text-fg hover:bg-white/[0.12]'"
            :aria-pressed="showLyrics"
            :aria-label="showLyrics ? 'Hide lyrics' : 'Show lyrics'"
            :title="showLyrics ? 'Hide lyrics' : 'Show lyrics'"
            @click="showLyrics = !showLyrics"
          >
            <Icon name="lyrics" :size="20" />
          </button>
        </div>

        <!-- phones: the whole transport lives in the sheet -->
        <div v-if="sheet" class="mx-auto w-full space-y-5">
          <NowPlaying />
          <div class="flex flex-col gap-4">
            <VolumeControl v-if="!room.state?.headless" />
            <ListenControl />
          </div>
        </div>
        <!-- desktop: the transport is in PlayerBar; here is what plays -->
        <NowPlayingInfo
          v-else
          :compact="!theater"
          class="shrink-0 px-1"
          :class="theater ? 'col-start-1 row-start-2 mx-auto w-[min(100%,calc((100dvh-22rem)*16/9))]' : ''"
        />

        <!-- phone sheet and theater: under the title (desktop has it above "Berikutnya") -->
        <SpectrumBars
          v-if="sheet || theater"
          class="shrink-0 px-1"
          :class="theater ? 'col-start-1 row-start-3 mx-auto w-[min(100%,calc((100dvh-22rem)*16/9))]' : ''"
        />

        <LyricsPane
          v-if="lyricsOpen && !sheet"
          docked
          :class="theater ? 'col-start-2 row-span-2 row-start-1 min-h-0' : 'min-h-[9rem] flex-1'"
        />

        <!-- mt-auto: it keeps its place at the foot whether or not the lyrics are open; the bars sit right above its divider -->
        <div v-if="!sheet && !theater" class="mt-auto shrink-0">
          <SpectrumBars class="px-1 pb-3" />
          <UpNextList v-if="listFits" class="border-t border-line pt-1" :max="upNextMax" @queue="emit('queue')" />
        </div>

        <button
          v-if="sheet"
          class="press fill-glass mt-auto flex w-full items-center gap-3 rounded-[22px] p-2 pr-4 text-left hover:bg-white/[0.1]"
          @click="emit('queue')"
        >
          <img v-if="upNext" :src="upNext.thumb" alt="" class="h-11 w-[72px] shrink-0 rounded-[10px] object-cover" />
          <span v-else class="flex h-11 w-11 shrink-0 items-center justify-center rounded-[12px] bg-white/10 text-muted">
            <Icon name="list" :size="20" />
          </span>
          <span class="min-w-0 flex-1">
            <span class="block text-[13px] font-medium text-muted">
              {{ upNext ? `Up next · ${queueLen} ${queueLen === 1 ? 'song' : 'songs'}` : 'The queue is empty' }}
            </span>
            <MarqueeText :text="upNext ? upNext.title : 'Open the queue to add songs'" class="text-[15px] font-medium" />
          </span>
          <span class="flex shrink-0 flex-col items-end gap-0.5 text-[13px] text-muted">
            <span v-if="upNext?.duration" class="tabular-nums">{{ fmtTime(upNext.duration) }}</span>
            <BpmTag v-if="upNext?.bpm" :bpm="upNext.bpm" :shift="room.state?.nextSync" />
          </span>
        </button>
      </div>
    </div>
    <ChristmasGrove v-if="grove" />
  </section>
</template>
