<script setup lang="ts">
// Seek bar drawn as the song's waveform. The canvas is only the picture: an
// invisible range input on top does pointer, touch and keyboard seeking.
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { loadWaveform } from '../composables/waveform'
import { useRoom } from '../stores/room'
import { fmtTime } from '../util'

const props = defineProps<{
  /** position chosen by the user while seeking; null = follow the host clock */
  seeking: number | null
  disabled: boolean
  /** a lower bar (desktop player bar) */
  compact?: boolean
}>()
const emit = defineEmits<{ input: [pos: number]; change: [pos: number] }>()

const BAR = 3 // CSS px
const GAP = 2
const MIN_H = 3
const GROW_MS = 450
const RETRIES = 3
const RETRY_MS = 3000

const room = useRoom()
const videoId = computed(() => room.state?.current?.videoId ?? '')
const duration = computed(() => room.state?.current?.duration ?? 0)
const playing = computed(() => room.state?.status === 'playing')
const value = computed(() => props.seeking ?? room.position)

const box = ref<HTMLDivElement>()
const canvas = ref<HTMLCanvasElement>()
const loading = ref(false)
const hover = ref<number | null>(null) // 0..1 under the mouse
const width = ref(0)

const reduced = window.matchMedia('(prefers-reduced-motion: reduce)')
let peaks: number[] | null = null
let heights: number[] = [] // 0..1 per drawn bar
let shownAt = 0 // when the current shape appeared, for the grow-in
let height = 0
let raf = 0
let observer: ResizeObserver | undefined

function layout() {
  const n = Math.max(1, Math.floor((width.value + GAP) / (BAR + GAP)))
  heights = new Array(n).fill(0)
  if (!peaks) return
  for (let i = 0; i < n; i++) {
    const a = Math.floor((i * peaks.length) / n)
    const b = Math.max(a + 1, Math.floor(((i + 1) * peaks.length) / n))
    let sum = 0
    for (let j = a; j < b; j++) sum += peaks[j]
    heights[i] = sum / (b - a) / 100
  }
}

function draw(now: number) {
  const c = canvas.value
  const g = c?.getContext('2d')
  if (!c || !g || !width.value) return
  const dpr = window.devicePixelRatio || 1
  const w = Math.round(width.value * dpr)
  const h = Math.round(height * dpr)
  if (c.width !== w || c.height !== h) {
    c.width = w
    c.height = h
  }
  g.clearRect(0, 0, w, h)

  const d = duration.value
  const pos = props.seeking ?? room.positionAt(Date.now())
  const head = d > 0 ? Math.min(1, pos / d) * w : 0
  const over = hover.value === null || props.disabled ? null : hover.value * w
  const grow = reduced.matches ? 1 : 1 - Math.pow(1 - Math.min(1, (now - shownAt) / GROW_MS), 3)

  // one path for all bars, then painted in bands so the playhead can cut a bar
  const bars = new Path2D()
  const n = heights.length
  const step = (width.value + GAP) / n
  const bw = Math.max(1, Math.round(BAR * dpr))
  for (let i = 0; i < n; i++) {
    let level = peaks ? heights[i] * grow : 0
    if (loading.value && !reduced.matches) {
      // a soft swell travelling left to right while the host listens to the song
      level = 0.18 * Math.max(0, Math.sin(i / 6 - now / 220)) ** 2
    }
    const bh = Math.round((MIN_H + level * (height - MIN_H)) * dpr)
    bars.roundRect(Math.round(i * step * dpr), Math.round((h - bh) / 2), bw, bh, bw / 2)
  }
  const paint = (from: number, to: number, color: string) => {
    if (to <= from) return
    g.save()
    g.beginPath()
    g.rect(from, 0, to - from, h)
    g.clip()
    g.fillStyle = color
    g.fill(bars)
    g.restore()
  }
  paint(0, w, 'rgb(255 255 255 / 0.22)')
  if (over !== null && over > head) paint(head, over, 'rgb(255 255 255 / 0.45)')
  paint(0, head, getComputedStyle(c).getPropertyValue('--accent') || '#fb4d6d')
  if (over !== null && over < head) paint(over, head, 'rgb(255 255 255 / 0.4)')

  if (d > 0) {
    const lw = Math.round(2 * dpr)
    g.fillStyle = '#fff'
    g.shadowColor = 'rgb(0 0 0 / 0.55)'
    g.shadowBlur = 4 * dpr
    g.beginPath()
    g.roundRect(Math.min(w - lw, Math.max(0, head - lw / 2)), 0, lw, h, lw / 2)
    g.fill()
    g.shadowBlur = 0
  }
}

// frames run only while something moves; otherwise one frame per change
const moving = (now: number) =>
  playing.value || (!reduced.matches && (loading.value || (!!peaks && now - shownAt < GROW_MS)))

function frame(now: number) {
  raf = 0
  draw(now)
  if (moving(now)) schedule()
}
function schedule() {
  if (!raf) raf = requestAnimationFrame(frame)
}

watch(
  videoId,
  async (id) => {
    peaks = null
    loading.value = !!id && duration.value > 0
    layout()
    schedule()
    if (!loading.value) return
    // a miss is not final: the host may still be fetching the song, or the
    // request came before the server caught up. Try again a few times.
    let p = await loadWaveform(id)
    for (let i = 0; !p && i < RETRIES; i++) {
      await new Promise((res) => setTimeout(res, RETRY_MS * (i + 1)))
      if (id !== videoId.value) return
      p = await loadWaveform(id)
    }
    if (id !== videoId.value) return
    peaks = p
    loading.value = false
    shownAt = performance.now()
    layout()
    schedule()
  },
  { immediate: true },
)
// have the next song's shape ready before it starts
watch(
  () => [room.state?.queue[0]?.videoId, loading.value] as const,
  ([next, busy]) => {
    if (next && !busy && room.state?.queue[0]?.duration) void loadWaveform(next)
  },
  { immediate: true },
)
// the theme changes the accent colour, which a paused bar would not pick up
watch([value, playing, duration, hover, () => props.disabled, () => room.state?.christmas], schedule)

onMounted(() => {
  observer = new ResizeObserver(([e]) => {
    width.value = e.contentRect.width
    height = e.contentRect.height
    layout()
    draw(performance.now()) // resizing clears the canvas
  })
  observer.observe(box.value!)
})
onBeforeUnmount(() => {
  observer?.disconnect()
  cancelAnimationFrame(raf)
})

function move(e: PointerEvent) {
  if (e.pointerType !== 'mouse') return
  const r = box.value!.getBoundingClientRect()
  hover.value = Math.min(1, Math.max(0, (e.clientX - r.left) / r.width))
}

// time bubble: under the mouse, or at the finger's position while seeking
const tip = computed(() => {
  const d = duration.value
  if (props.disabled || d <= 0) return null
  const at = props.seeking !== null ? props.seeking / d : hover.value
  if (at === null) return null
  return { left: Math.min(width.value - 22, Math.max(22, at * width.value)), text: fmtTime(at * d) }
})

const num = (e: Event) => Number((e.target as HTMLInputElement).value)
</script>

<template>
  <div ref="box" class="relative w-full" :class="[compact ? 'h-10' : 'h-14', disabled ? 'opacity-60' : '']">
    <canvas ref="canvas" class="absolute inset-0 h-full w-full" aria-hidden="true" />
    <input
      type="range"
      class="wave-input peer absolute inset-0 h-full w-full"
      min="0"
      :max="Math.max(1, duration)"
      step="0.5"
      :value="value"
      :disabled="disabled"
      aria-label="Position"
      :aria-valuetext="fmtTime(value)"
      @input="emit('input', num($event))"
      @change="emit('change', num($event))"
      @pointermove="move"
      @pointerleave="hover = null"
    />
    <span class="pointer-events-none absolute -inset-1 rounded-lg peer-focus-visible:ring-2 peer-focus-visible:ring-white/90" />
    <span
      v-if="tip"
      class="pointer-events-none absolute -top-7 -translate-x-1/2 rounded-full bg-black/80 px-2 py-0.5 text-xs font-medium tabular-nums text-white"
      :style="{ left: tip.left + 'px' }"
    >
      {{ tip.text }}
    </span>
  </div>
</template>
