<script setup lang="ts">
// The room's colour: the current thumbnail, blurred and saturated behind
// every glass surface. Crossfades when the song changes. While music plays,
// soft fireflies drift over it and glow with the host's audio levels.
// Christmas theme: snow falls over the room (gusting and swirling on the
// kick while music plays) and the fireflies turn into red, green and gold lights.
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { festiveMotion } from '../composables/festive'
import { BANDS, loadVizInfo, meter, showViz, stepMeter, vizAvailable } from '../composables/viz'
import { useRoom } from '../stores/room'

const props = withDefaults(defineProps<{ contained?: boolean; active?: boolean }>(), { active: true })
const room = useRoom()
const src = computed(() => room.state?.current?.thumb ?? '')
const christmas = computed(() => !!room.state?.christmas)

const canvas = ref<HTMLCanvasElement | null>(null)
const snowCanvas = ref<HTMLCanvasElement | null>(null)
const playing = computed(() => room.state?.status === 'playing')

const COUNT = 90
const SCALE = 0.5 // canvas pixels per CSS pixel: it is soft by design, and cheap
const FRAME_MS = 1000 / 30
const FADE_MS = 700
const TAU = Math.PI * 2
// One glow colour for every firefly: the cover's dominant colour, so they
// belong to the backdrop behind them. Rose (the idle backdrop) until known.
type RGB = [number, number, number]
const ROSE: RGB = [251, 77, 109]
const GOLD: RGB = [245, 196, 81]
// Christmas: each firefly is one bulb of a string of lights
const XMAS: RGB[] = [[224, 35, 58], [34, 163, 90], GOLD, [255, 244, 214]]
let target: RGB = ROSE
const glow: RGB = [...ROSE]

// ---- fireflies ----
interface Fly {
  x: number
  y: number
  a: number // heading
  z: number // depth: size, speed and brightness
  p: number // phase
  b: number // the band this one listens to
  c: number // Christmas colour
}

const flies: Fly[] = Array.from({ length: COUNT }, (_, i) => ({
  x: Math.random(),
  y: Math.random(),
  a: Math.random() * TAU,
  z: 0.3 + Math.random() * 0.7,
  p: Math.random() * TAU,
  b: i % BANDS,
  c: i % XMAS.length,
}))

// ---- snow ----
interface Flake {
  x: number // canvas px
  y: number
  z: number // depth: size, speed and brightness
  p: number // phase
}
let flakes: Flake[] = []
const STILL_FLAKES = 24

function seedFlakes() {
  const n = Math.max(40, Math.min(140, Math.round((W * H) / 3600)))
  const old = flakes
  flakes = Array.from({ length: n }, (_, i) => {
    const f = old[i]
    if (f) return { ...f, x: f.x % W, y: f.y % H }
    return { x: Math.random() * W, y: Math.random() * H, z: 0.3 + Math.random() * 0.7, p: Math.random() * TAU }
  })
}

let ctx: CanvasRenderingContext2D | null = null
let sctx: CanvasRenderingContext2D | null = null
let sprite: HTMLCanvasElement | null = null
let xmasSprites: HTMLCanvasElement[] = []
let flakeSprite: HTMLCanvasElement | null = null
let W = 0
let H = 0
let raf = 0
let last = 0
let t = 0
let gust = 0 // eased sideways wind from the kicks
let gustPush = 0 // the latest kick's push, decaying
let gustDir = 1
let seenKicks = 0

function glowSprite(c: HTMLCanvasElement, [r, g, b]: RGB) {
  const x = c.getContext('2d')!
  x.clearRect(0, 0, 64, 64)
  const gr = x.createRadialGradient(32, 32, 0, 32, 32, 32)
  gr.addColorStop(0, `rgba(${r},${g},${b},1)`)
  gr.addColorStop(0.3, `rgba(${r},${g},${b},0.45)`)
  gr.addColorStop(1, `rgba(${r},${g},${b},0)`)
  x.fillStyle = gr
  x.fillRect(0, 0, 64, 64)
  return c
}
const newSprite = (size: number) => Object.assign(document.createElement('canvas'), { width: size, height: size })

function buildSprite() {
  sprite = glowSprite(sprite ?? newSprite(64), glow.map(Math.round) as RGB)
}
function buildStaticSprites() {
  if (!xmasSprites.length) xmasSprites = XMAS.map((c) => glowSprite(newSprite(64), c))
  if (!flakeSprite) {
    flakeSprite = newSprite(16)
    const x = flakeSprite.getContext('2d')!
    const gr = x.createRadialGradient(8, 8, 0, 8, 8, 8)
    gr.addColorStop(0, 'rgba(244,248,255,1)')
    gr.addColorStop(0.45, 'rgba(244,248,255,0.75)')
    gr.addColorStop(1, 'rgba(244,248,255,0)')
    x.fillStyle = gr
    x.fillRect(0, 0, 16, 16)
  }
}

// Dominant colour of a thumbnail: saturation-weighted average, lifted so it
// still glows on the dark scrim. i.ytimg.com allows CORS; if reading fails the
// fireflies simply stay rose.
function pickColour(url: string) {
  if (!url) {
    target = ROSE
    return
  }
  const img = new Image()
  img.crossOrigin = 'anonymous'
  img.onload = () => {
    try {
      const c = document.createElement('canvas')
      c.width = c.height = 16
      const x = c.getContext('2d', { willReadFrequently: true })!
      x.drawImage(img, 0, 0, 16, 16)
      const d = x.getImageData(0, 0, 16, 16).data
      let r = 0
      let g = 0
      let b = 0
      let w = 0
      for (let i = 0; i < d.length; i += 4) {
        const mx = Math.max(d[i], d[i + 1], d[i + 2])
        const mn = Math.min(d[i], d[i + 1], d[i + 2])
        const wt = (mx - mn) / 255 + 0.02 // vivid pixels count most
        r += d[i] * wt
        g += d[i + 1] * wt
        b += d[i + 2] * wt
        w += wt
      }
      let col: RGB = [r / w, g / w, b / w]
      const top = Math.max(...col)
      const k = top > 0 ? 235 / top : 1 // brightest channel to ~235
      col = col.map((v) => Math.min(255, v * k)) as RGB
      target = col
    } catch {
      target = ROSE
    }
  }
  img.onerror = () => (target = ROSE)
  img.src = url
}
watch(src, pickColour, { immediate: true })

function resize() {
  const el = canvas.value
  if (!el) return
  const r = el.getBoundingClientRect()
  W = Math.max(2, Math.round(r.width * SCALE))
  H = Math.max(2, Math.round(r.height * SCALE))
  el.width = W
  el.height = H
  if (snowCanvas.value) {
    snowCanvas.value.width = W
    snowCanvas.value.height = H
  }
  seedFlakes()
  if (snowStill.value) drawStill()
}

// Respect reduced motion and hidden tabs; stop drawing entirely when nothing moves.
let reduce: MediaQueryList | null = null
const reduced = ref(false)
const hidden = ref(false)
const onReduce = () => (reduced.value = !!reduce?.matches)
const onVis = () => (hidden.value = document.visibilityState === 'hidden')
const moving = computed(() => props.active && !reduced.value && !hidden.value)
const fliesOn = computed(() => moving.value && showViz.value && vizAvailable.value && playing.value)
const snowOn = computed(() => moving.value && christmas.value && festiveMotion.value)
// motion off on this device (reduced motion or the opt-out): a still, light flurry
const snowStill = computed(() => christmas.value && (reduced.value || !festiveMotion.value))
const running = computed(() => fliesOn.value || snowOn.value)

// each layer keeps drawing through its CSS fade-out, then goes quiet
let fliesUntil = 0
let snowUntil = 0
watch(fliesOn, (on) => !on && (fliesUntil = performance.now() + FADE_MS))
watch(snowOn, (on) => !on && (snowUntil = performance.now() + FADE_MS))

function drawFlies(dt: number) {
  if (!ctx) return
  const { eased, bass, kick, mid, treble } = meter
  const xmas = christmas.value
  if (!xmas) {
    // ease toward the cover's colour (about a second, like the backdrop's crossfade)
    let moved = false
    for (let i = 0; i < 3; i++) {
      const dlt = target[i] - glow[i]
      if (Math.abs(dlt) > 0.5) {
        glow[i] += dlt * Math.min(1, dt * 3)
        moved = true
      }
    }
    if (moved || !sprite) buildSprite()
  }

  ctx.globalCompositeOperation = 'source-over'
  ctx.clearRect(0, 0, W, H)
  ctx.globalCompositeOperation = 'screen'

  // bass pulse: a wide soft light behind the fireflies that swells with the
  // bass and snaps on each kick (gold at Christmas)
  const strength = bass * 0.5 + kick * 0.3
  if (strength > 0.01) {
    const cx = W / 2
    const cy = H * 0.42
    const rad = Math.min(W, H) * (0.4 + bass * 0.3 + kick * 0.12)
    const [r, g, b] = xmas ? GOLD : glow.map(Math.round)
    const gr = ctx.createRadialGradient(cx, cy, 0, cx, cy, rad)
    gr.addColorStop(0, `rgba(${r},${g},${b},${Math.min(0.75, strength)})`)
    gr.addColorStop(0.5, `rgba(${r},${g},${b},${Math.min(0.75, strength) * 0.35})`)
    gr.addColorStop(1, `rgba(${r},${g},${b},0)`)
    ctx.fillStyle = gr
    ctx.fillRect(0, 0, W, H)
  }

  const px = SCALE * 2 * 2.6
  for (const f of flies) {
    // wander: the heading meanders, the mids make them travel a little faster
    f.a += Math.sin(t * 0.7 + f.p * 5) * 2.2 * dt
    const speed = (0.005 + mid * 0.005) * f.z
    f.x += Math.cos(f.a) * speed * dt * 8
    f.y += Math.sin(f.a) * speed * dt * 8
    if (f.x < 0) f.x = 1
    else if (f.x > 1) f.x = 0
    if (f.y < 0) f.y = 1
    else if (f.y > 1) f.y = 0
    // blink on its own rhythm, brightened by its own band
    const blink = (0.5 + 0.5 * Math.sin(t * (0.8 + f.z * 1.4) + f.p * 7)) ** 2
    const alpha = (0.1 + blink * 0.5 + eased[f.b] * 0.9) * f.z
    const r = (2 + f.z * 5 + treble * 7 * f.z) * px * (0.8 + eased[f.b] * 0.8) * 0.5
    ctx.globalAlpha = Math.min(1, alpha)
    ctx.drawImage(xmas ? xmasSprites[f.c] : sprite!, f.x * W - r, f.y * H - r, r * 2, r * 2)
  }
  ctx.globalAlpha = 1
}

function drawSnow(dt: number) {
  if (!sctx || !flakeSprite) return
  const { bass, kick, mid, treble } = meter
  // each kick throws a gust, alternating sides, and spins the flakes round the middle.
  // Counted, not sampled, so a slow device that misses the kick's peak frame still gusts.
  if (meter.kicks !== seenKicks) {
    seenKicks = meter.kicks
    gustDir = -gustDir
    gustPush = 80 * gustDir
  }
  gustPush *= Math.exp(-dt * 3)
  gust += (gustPush - gust) * Math.min(1, dt * 6)
  const wind = Math.sin(t * 0.1) * 10 + gust
  const sway = 10 + mid * 34
  const fall = 1 + bass * 0.9
  const cx = W / 2
  const cy = H * 0.45
  const spin = kick * 0.9
  sctx.clearRect(0, 0, W, H)
  for (const f of flakes) {
    let vx = wind * f.z + Math.sin(t * (0.6 + f.z * 0.5) + f.p) * sway
    let vy = (18 + 40 * f.z) * fall
    if (spin > 0.02) {
      vx += -(f.y - cy) * spin
      vy += (f.x - cx) * spin
    }
    f.x += vx * SCALE * dt
    f.y += vy * SCALE * dt
    const r = 1 + f.z * 2.6
    if (f.y > H + r) {
      f.y = -r
      f.x = Math.random() * W
    } else if (f.y < -r * 4) f.y = H + r
    if (f.x < -r) f.x += W + 2 * r
    else if (f.x > W + r) f.x -= W + 2 * r
    // small, far flakes glint with the treble
    const glint = treble * 0.5 * (1 - f.z) * (0.5 + 0.5 * Math.sin(t * 9 + f.p * 3))
    sctx.globalAlpha = Math.min(1, 0.35 + f.z * 0.5 + glint)
    sctx.drawImage(flakeSprite, f.x - r, f.y - r, r * 2, r * 2)
  }
  sctx.globalAlpha = 1
}

function drawStill() {
  ctxs()
  if (!sctx || !flakeSprite || !W) return
  sctx.clearRect(0, 0, W, H)
  for (const f of flakes.slice(0, STILL_FLAKES)) {
    const r = 1 + f.z * 2.6
    // fainter than falling snow: a still flake must not read as a mark on a control
    sctx.globalAlpha = 0.18 + f.z * 0.3
    sctx.drawImage(flakeSprite, f.x - r, f.y - r, r * 2, r * 2)
  }
  sctx.globalAlpha = 1
}

function frame(now: number) {
  raf = requestAnimationFrame(frame)
  if (now - last < FRAME_MS) return
  const dt = Math.min(0.1, (now - last) / 1000)
  last = now
  t += dt
  stepMeter(now)
  if (fliesOn.value || now < fliesUntil) drawFlies(dt)
  if (snowOn.value || now < snowUntil) drawSnow(dt)
}

function ctxs() {
  if (canvas.value) ctx ??= canvas.value.getContext('2d')
  if (snowCanvas.value) sctx ??= snowCanvas.value.getContext('2d')
  buildStaticSprites()
}

function start() {
  if (raf || !canvas.value) return
  ctxs()
  if (!sprite) buildSprite()
  resize()
  last = performance.now()
  raf = requestAnimationFrame(frame)
}
function stop() {
  cancelAnimationFrame(raf)
  raf = 0
}

let stopTimer = 0
watch(
  running,
  (on) => {
    window.clearTimeout(stopTimer)
    if (on) start()
    else {
      // let the canvases fade out (CSS), then stop the loop and clear them
      stopTimer = window.setTimeout(() => {
        stop()
        ctx?.clearRect(0, 0, W, H)
        sctx?.clearRect(0, 0, W, H)
        if (snowStill.value) drawStill()
      }, FADE_MS)
    }
  },
  { flush: 'post' },
)
watch(
  snowStill,
  (on) => {
    if (on) {
      if (!W) resize()
      drawStill()
    } else if (!snowOn.value) sctx?.clearRect(0, 0, W, H)
  },
  { flush: 'post' },
)

onMounted(() => {
  loadVizInfo()
  reduce = window.matchMedia('(prefers-reduced-motion: reduce)')
  onReduce()
  onVis()
  reduce.addEventListener('change', onReduce)
  document.addEventListener('visibilitychange', onVis)
  window.addEventListener('resize', resize)
  if (running.value) start()
  else if (snowStill.value) {
    ctxs()
    resize()
  }
})
onBeforeUnmount(() => {
  window.clearTimeout(stopTimer)
  stop()
  reduce?.removeEventListener('change', onReduce)
  document.removeEventListener('visibilitychange', onVis)
  window.removeEventListener('resize', resize)
})
</script>

<template>
  <div
    class="pointer-events-none inset-0 overflow-hidden bg-bg"
    :class="contained ? 'absolute' : 'fixed -z-10'"
    aria-hidden="true"
  >
    <!-- idle room: rose and deep night (Christmas: red, pine and gold) -->
    <div
      class="ambient-color absolute inset-0"
      style="
        background:
          radial-gradient(60% 50% at 18% 12%, var(--idle-1), transparent 70%),
          radial-gradient(55% 45% at 85% 30%, var(--idle-2), transparent 70%),
          radial-gradient(70% 60% at 50% 100%, var(--idle-3), transparent 70%);
      "
    />
    <Transition
      enter-active-class="transition-opacity duration-[1200ms] ease-out"
      leave-active-class="transition-opacity duration-[1200ms] ease-in"
      enter-from-class="opacity-0"
      leave-to-class="opacity-0"
    >
      <img
        v-if="src"
        :key="src"
        :src="src"
        alt=""
        class="ambient-color absolute inset-0 h-full w-full scale-150 object-cover opacity-90 blur-[90px] saturate-[1.8]"
      />
    </Transition>
    <!-- fireflies: glow with the music, fade away when it stops -->
    <canvas
      ref="canvas"
      class="ambient-flies absolute inset-0 h-full w-full transition-opacity duration-700 ease-out"
      :class="fliesOn ? 'opacity-100' : 'opacity-0'"
    />
    <!-- scrim keeps text on glass legible over any thumbnail -->
    <div
      class="ambient-color absolute inset-0"
      style="background: linear-gradient(180deg, rgb(11 10 16 / 0.5) 0%, rgb(11 10 16 / 0.62) 45%, rgb(11 10 16 / 0.82) 100%)"
    />
    <!-- snow: above the scrim so it stays white; the glass still blurs it -->
    <canvas
      ref="snowCanvas"
      class="absolute inset-0 h-full w-full transition-opacity duration-700 ease-out"
      :class="snowOn || snowStill ? 'opacity-100' : 'opacity-0'"
    />
  </div>
</template>
