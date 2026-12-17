<script setup lang="ts">
// Bar visualizer under the video. Each bar aims at the level the host measured
// for the song at this exact position. It rises almost at once (a kick lands on
// the frame it happens) and falls back smoothly, so the row reads as one flowing
// picture instead of flicker. Idle (paused, loading, nothing playing) settles to
// a flat row. The canvas is decoration only.
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { pageHidden } from '../composables/festive'
import { barsOn as on, loadSpectrum, loadSpectrumInfo, type Spectrum } from '../composables/spectrum'
import { useRoom } from '../stores/room'

const room = useRoom()
const videoId = computed(() => room.state?.current?.videoId ?? '')
const playing = computed(() => room.state?.status === 'playing')

const BARS = 32
const MIN_H = 3 // CSS px, an idle bar
const box = ref<HTMLDivElement>()
const canvas = ref<HTMLCanvasElement>()
let spec: Spectrum | null = null
let width = 0
let height = 0
let raf = 0
let last = 0
const shown = new Float32Array(BARS) // what is on screen, 0..1
const ATTACK = 25 // ms: time constant of a bar rising
const RELEASE = 140 // ms: time constant of a bar falling
let observer: ResizeObserver | undefined

// moves every bar toward its target; true while any bar is still travelling
function step(row: number, dt: number): boolean {
  const up = 1 - Math.exp(-dt / ATTACK)
  const down = 1 - Math.exp(-dt / RELEASE)
  let moving = false
  for (let b = 0; b < BARS; b++) {
    const target = row < 0 ? 0 : spec!.data[row + Math.min(spec!.bars - 1, Math.floor((b * spec!.bars) / BARS))] / 255
    const d = target - shown[b]
    shown[b] += d * (d > 0 ? up : down)
    if (Math.abs(target - shown[b]) < 0.004) shown[b] = target
    else moving = true
  }
  return moving
}

function draw(now = performance.now()) {
  const c = canvas.value
  const g = c?.getContext('2d')
  if (!c || !g || !width || !height) return
  const dpr = window.devicePixelRatio || 1
  const w = Math.round(width * dpr)
  const h = Math.round(height * dpr)
  if (c.width !== w || c.height !== h) {
    c.width = w
    c.height = h
  }
  g.clearRect(0, 0, w, h)

  // the frame that belongs to this moment of the song
  let row = -1
  if (spec && playing.value && !pageHidden.value) {
    const i = Math.round(room.positionAt(Date.now()) * spec.fps)
    if (i >= 0 && i < spec.frames) row = i * spec.bars
  }
  const gap = Math.max(2, Math.round(width / 160)) * dpr
  const bw = Math.max(1, (w - gap * (BARS - 1)) / BARS)
  const idle = Math.round(MIN_H * dpr)
  const dt = last ? Math.min(100, now - last) : 16
  last = now
  settling = step(row, dt)
  for (let b = 0; b < BARS; b++) {
    const level = shown[b]
    const bh = Math.max(idle, Math.round(idle + level * (h - idle)))
    g.fillStyle = `rgb(255 255 255 / ${(0.28 + 0.62 * level).toFixed(3)})`
    g.beginPath()
    g.roundRect(Math.round(b * (bw + gap)), h - bh, Math.round(bw), bh, Math.min(bw / 2, 4 * dpr))
    g.fill()
  }
  mesh(g, w, h, now)
}

// A soft mesh of colour poured into the bars: the bars drawn above are the mask
// (their alpha stays), the blobs drift slowly, and every colour is held low in
// saturation so the row stays calm.
const MESH_OPEN = {
  base: '#d9d9d9',
  blobs: [
    ['#ffffff', 0.1, 0.35, 0.5, 0.0],
    ['#9a9a9a', 0.4, 0.75, 0.45, 1.7],
    ['#ebebeb', 0.7, 0.3, 0.5, 3.1],
    ['#bdbdbd', 0.95, 0.7, 0.45, 4.6],
  ],
} as const
const MESH_TWITCH = {
  base: '#a98ae6',
  blobs: [
    ['#c9a8ff', 0.1, 0.35, 0.5, 0.0],
    ['#8f7be0', 0.4, 0.75, 0.45, 1.7],
    ['#d79ad0', 0.7, 0.3, 0.5, 3.1],
    ['#9aa6e8', 0.95, 0.7, 0.45, 4.6],
  ],
} as const
const MESH = {
  base: '#a3a9d4',
  blobs: [
    ['#d9a3b6', 0.1, 0.35, 0.5, 0.0],
    ['#8ec5c8', 0.4, 0.75, 0.45, 1.7],
    ['#9a97dc', 0.7, 0.3, 0.5, 3.1],
    ['#e2bb9e', 0.95, 0.7, 0.45, 4.6],
  ],
  xmas: {
    base: '#b9c4a8',
    blobs: [
      ['#d8959b', 0.1, 0.35, 0.5, 0.0],
      ['#8fc1a2', 0.4, 0.75, 0.45, 1.7],
      ['#e0cf94', 0.7, 0.3, 0.5, 3.1],
      ['#d8959b', 0.95, 0.7, 0.45, 4.6],
    ],
  },
} as const
function mesh(g: CanvasRenderingContext2D, w: number, h: number, now: number) {
  const xmas = document.documentElement.dataset.theme === 'christmas'
  const twitch = document.documentElement.dataset.skin === 'twitch'
  const pal = document.documentElement.dataset.skin === 'openstate' ? MESH_OPEN : twitch ? MESH_TWITCH : xmas ? MESH.xmas : MESH
  const t = now / 1000
  g.globalCompositeOperation = 'source-in'
  g.fillStyle = pal.base
  g.fillRect(0, 0, w, h)
  g.globalCompositeOperation = 'source-atop'
  for (const [color, x, y, r, phase] of pal.blobs) {
    const cx = (x + 0.08 * Math.sin(t * 0.35 + phase)) * w
    const cy = (y + 0.25 * Math.cos(t * 0.3 + phase)) * h
    const rad = r * w
    const grad = g.createRadialGradient(cx, cy, 0, cx, cy, rad)
    grad.addColorStop(0, color)
    grad.addColorStop(1, color + '00')
    g.fillStyle = grad
    g.fillRect(0, 0, w, h)
  }
  g.globalCompositeOperation = 'source-over'
}

let settling = false
const live = () => (on.value && playing.value && !!spec && !pageHidden.value) || settling
function frame(now: number) {
  raf = 0
  draw(now)
  if (live()) schedule()
  else last = 0
}
function schedule() {
  if (!raf) raf = requestAnimationFrame(frame)
}

watch(
  [videoId, on],
  async ([id, enabled]) => {
    spec = null
    schedule()
    if (!id || !enabled) return
    const s = await loadSpectrum(id)
    if (id !== videoId.value) return
    spec = s
    schedule()
  },
  { immediate: true },
)
// have the next song's bars ready before it starts
watch(
  () => [room.state?.queue[0]?.videoId, !!spec, on.value] as const,
  ([next, ready, enabled]) => {
    if (enabled && ready && next && room.state?.queue[0]?.duration) void loadSpectrum(next)
  },
)
// play, pause and seek change what is drawn (a seek while paused stays flat)
watch([playing, pageHidden], schedule)
// the position jumps when the host seeks or the clock is re-aimed
watch(() => room.state?.clock.at, schedule)

// the box only exists once the host has said it has bars and this device wants them
watch(
  box,
  (el, prev) => {
    if (prev) observer?.unobserve(prev)
    if (el) observer?.observe(el)
    schedule()
  },
  { flush: 'post' },
)

onMounted(() => {
  void loadSpectrumInfo()
  observer = new ResizeObserver(([e]) => {
    width = e.contentRect.width
    height = e.contentRect.height
    draw() // resizing clears the canvas
  })
  if (box.value) observer.observe(box.value)
})
onBeforeUnmount(() => {
  observer?.disconnect()
  cancelAnimationFrame(raf)
})
</script>

<template>
  <div v-if="on" ref="box" class="relative h-10 w-full" aria-hidden="true">
    <canvas ref="canvas" class="absolute inset-0 h-full w-full" />
  </div>
</template>
